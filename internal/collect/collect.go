// Package collect es el colector del agent: muestrea cada tanto el host
// (/proc y /sys), las métricas de los contenedores, las unidades de
// systemd, las LXC y VMs de Proxmox y el SMART de los discos, y guarda la
// última muestra para que el hub la pida (agent.SystemSource).
//
// Las velocidades (CPU, red, disco) salen de comparar dos muestras
// seguidas, así que la primera muestra no se publica: hasta la segunda,
// System().At es cero.
package collect

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/procfs"
)

// ContainerCounters son los contadores acumulados de un contenedor que
// corre, como los da la API de stats de Docker. El colector saca las
// velocidades comparando dos lecturas.
type ContainerCounters struct {
	ID, Name string
	// CPUUsage es el tiempo de CPU del contenedor y SystemUsage el del
	// host entero, en nanosegundos; OnlineCPUs, los núcleos que ve.
	CPUUsage, SystemUsage uint64
	OnlineCPUs            int
	Mem, MemLimit         uint64
	NetRx, NetTx          uint64
	Read, Write           uint64
}

// DockerStats da los contadores de los contenedores que corren. Lo cumple
// *docker.Client.
type DockerStats interface {
	Stats(ctx context.Context) ([]ContainerCounters, error)
}

// UnitSource da las unidades de systemd. Lo cumple *systemd.Reader.
type UnitSource interface {
	Units(ctx context.Context) ([]agent.Unit, error)
}

// Options configura el colector. Lo que es nil o false no se lee.
type Options struct {
	Interval time.Duration // cada cuánto se muestrea; 15 s si es cero
	Proc     string        // carpeta de /proc; "/proc" si está vacío
	Sys      string        // carpeta de /sys; "/sys" si está vacío
	// HostFS es dónde está montada la raíz del host cuando el agent corre
	// en un contenedor ("/hostfs"): los sistemas de archivos se buscan
	// debajo y se muestran sin ese prefijo. Vacío: el agent corre en el
	// host y se usan sus montajes.
	HostFS  string
	Docker  DockerStats
	Units   UnitSource
	Proxmox bool // lee las LXC y VMs con pvesh
	SMART   bool // lee el SMART de los discos con smartctl (necesita root)
	Logger  *slog.Logger
}

// Collector guarda la última muestra. Se crea con New y corre con Run.
type Collector struct {
	opts Options
	log  *slog.Logger
	// lxc: el agent corre en una LXC, que ve la carga, los sensores y los
	// contadores de disco del host (/proc/loadavg, /sys/class/hwmon y
	// /proc/diskstats no están separados por contenedor). Se omiten: ya
	// salen en el host.
	lxc bool

	// Lo que solo toca la goroutine de Run, sin lock.
	prev       *rawSample
	prevStats  map[string]ContainerCounters
	smartAt    time.Time
	smartCache []agent.SMARTDisk
	guestsAt   time.Time
	guestCache []agent.Guest
	guestErr   string
	storageAt  time.Time
	storage    proxmoxStorage
	storageErr string
	fsCache    []agent.FSUsage

	// Lo que puede tardar o no volver (ver job).
	statsJob   job[[]ContainerCounters]
	unitsJob   job[[]agent.Unit]
	guestsJob  job[[]agent.Guest]
	storageJob job[proxmoxStorage]
	smartJob   job[[]agent.SMARTDisk]
	fsJob      job[[]agent.FSUsage]

	mu  sync.RWMutex
	cur agent.System
}

// rawSample son los contadores del host en un momento.
type rawSample struct {
	at    time.Time
	cpu   procfs.CPUTimes
	net   []procfs.NetDev
	disks []procfs.DiskStat
}

// New arma el colector. Los datos que no cambian (modelo de CPU, kernel)
// se leen acá.
func New(opts Options) *Collector {
	if opts.Interval <= 0 {
		opts.Interval = 15 * time.Second
	}
	opts.Proc = cmpOr(opts.Proc, "/proc")
	opts.Sys = cmpOr(opts.Sys, "/sys")
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	c := &Collector{opts: opts, log: opts.Logger, lxc: InLXC(opts.Proc, "/run/systemd/container")}
	if c.lxc {
		c.log.Info("running in an LXC: no load, temperatures or disk counters (they belong to the host)")
	}
	c.cur.Docker = opts.Docker != nil
	return c
}

// InLXC dice si el proceso corre en una LXC: systemd lo deja escrito en
// /run/systemd/container, y el entorno del proceso 1 lo trae como
// container=lxc (leerlo pide root, como corre el agent nativo).
func InLXC(proc, runContainer string) bool {
	if b, err := os.ReadFile(runContainer); err == nil && strings.TrimSpace(string(b)) == "lxc" {
		return true
	}
	b, err := os.ReadFile(filepath.Join(proc, "1/environ"))
	if err != nil {
		return false
	}
	for _, kv := range strings.Split(string(b), "\x00") {
		if kv == "container=lxc" {
			return true
		}
	}
	return false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// System da la última muestra publicada. Cumple agent.SystemSource.
func (c *Collector) System() agent.System {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cur
}

// Run muestrea enseguida y después cada intervalo, hasta que se cancele
// ctx. Un pánico en una vuelta se registra y la siguiente vuelve a probar.
func (c *Collector) Run(ctx context.Context) {
	t := time.NewTicker(c.opts.Interval)
	defer t.Stop()
	for {
		c.safeSample(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *Collector) safeSample(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			c.log.Error("panic in the collector", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	c.sample(ctx, time.Now())
}

// sample toma una muestra y, si hay una anterior, publica la nueva.
func (c *Collector) sample(ctx context.Context, now time.Time) {
	var (
		sys  agent.System
		errs []string
	)
	fail := func(what string, err error) {
		errs = append(errs, what+": "+err.Error())
	}
	sys.Docker = c.opts.Docker != nil
	sys.Host = c.hostInfo()
	sys.Memory = c.memory()

	// Lo lento (Docker, systemd, pvesh, smartctl, statfs) corre al mismo
	// tiempo que la lectura de /proc, y la muestra lo espera hasta wait. Lo
	// que venía demorado de una vuelta anterior no se espera: se usa si ya
	// terminó, y así una fuente trabada no atrasa las demás.
	timer, cancel := context.WithTimeout(ctx, c.opts.Interval*2/3)
	defer cancel()
	wait := func(started bool) <-chan struct{} {
		if started {
			return timer.Done()
		}
		return closed
	}
	var statsNew, unitsNew bool
	if c.opts.Docker != nil {
		c.statsJob.ready() // una lectura demorada ya es vieja
		statsNew = c.statsJob.start(ctx, c.opts.Interval, c.opts.Docker.Stats)
	}
	if c.opts.Units != nil {
		c.unitsJob.ready()
		unitsNew = c.unitsJob.start(ctx, c.opts.Interval, c.opts.Units.Units)
	}
	// Con las VMs de la vuelta anterior; en la primera muestra todavía no hay.
	storageNew, guestsNew, smartNew := false, false, false
	if guests := c.guestCache; c.opts.Proxmox && guests != nil && now.Sub(c.storageAt) >= smartEvery {
		node := sys.Host.Hostname
		if storageNew = c.storageJob.start(ctx, time.Minute, func(ctx context.Context) (proxmoxStorage, error) {
			return readStorage(ctx, node, guests)
		}); storageNew {
			c.storageAt = now
		}
	}
	if c.opts.Proxmox && now.Sub(c.guestsAt) >= guestsEvery {
		if guestsNew = c.guestsJob.start(ctx, 20*time.Second, readGuests); guestsNew {
			c.guestsAt = now
		}
	}
	if c.opts.SMART && now.Sub(c.smartAt) >= smartEvery {
		if smartNew = c.smartJob.start(ctx, smartEvery, func(ctx context.Context) ([]agent.SMARTDisk, error) {
			return readSMART(ctx, c.opts.Sys, now), nil
		}); smartNew {
			c.smartAt = now
		}
	}
	fsNew := c.fsJob.start(ctx, c.opts.Interval, func(context.Context) ([]agent.FSUsage, error) {
		return c.filesystems(), nil
	})

	raw, err := c.readRaw(now)
	if err != nil {
		fail("proc", err)
	}
	var metrics *agent.HostMetrics
	if raw != nil && c.prev != nil {
		metrics = c.hostMetrics(c.prev, raw)
	}
	if raw != nil {
		c.prev = raw
	}

	if c.opts.Docker != nil {
		if stats, err := c.statsJob.wait(wait(statsNew)); err != nil {
			fail("docker", err)
		} else {
			sys.Containers = c.containerRates(stats, now)
		}
	}
	if c.opts.Units != nil {
		if units, err := c.unitsJob.wait(wait(unitsNew)); err != nil {
			fail("systemd", err)
		} else if sys.Units = units; units == nil {
			sys.Units = []agent.Unit{}
		}
	}
	// El espacio que no llegó queda con el valor anterior: sin él parecería
	// que el disco se desmontó.
	if fs, err := c.fsJob.wait(wait(fsNew)); err == nil {
		c.fsCache = fs
	} else {
		fail("statfs", err)
	}
	if metrics != nil {
		metrics.FS = c.fsCache
	}
	if c.opts.Proxmox {
		if c.storageJob.ch != nil {
			if st, err := c.storageJob.wait(wait(storageNew)); late(err, now.Sub(c.storageAt)) {
				// sigue en curso
			} else if err != nil {
				c.storageErr = err.Error()
			} else {
				c.storage, c.storageErr = st, ""
			}
		}
		if c.guestsJob.ch != nil {
			if g, err := c.guestsJob.wait(wait(guestsNew)); late(err, now.Sub(c.guestsAt)) {
				// sigue en curso
			} else if err != nil {
				c.guestErr = err.Error()
			} else {
				c.guestCache, c.guestErr = g, ""
			}
		}
		if c.guestErr != "" {
			errs = append(errs, "proxmox: "+c.guestErr)
		}
		sys.Guests = c.guestCache
		if c.storageErr != "" {
			errs = append(errs, "proxmox: "+c.storageErr)
		}
		sys.Pools = c.storage.pools
	}
	if c.opts.SMART {
		if c.smartJob.ch != nil {
			if disks, err := c.smartJob.wait(wait(smartNew)); late(err, now.Sub(c.smartAt)) {
				// sigue en curso
			} else if err != nil {
				fail("smartctl", err)
			} else {
				c.smartCache = disks
			}
		}
		sys.SMART = slices.Clone(c.smartCache)
		for i, d := range sys.SMART {
			if g, ok := c.storage.disks[d.Device]; ok {
				sys.SMART[i].VMID, sys.SMART[i].Guest = g.VMID, g.Name
			}
		}
	}
	sys.Errors = errs
	if metrics == nil {
		// Primera muestra: sin velocidades todavía. Lo demás (unidades,
		// LXC) ya vale, pero At queda en cero.
		c.publish(sys)
		return
	}
	sys.At, sys.Metrics = now, metrics
	c.publish(sys)
}

func (c *Collector) publish(s agent.System) {
	if len(s.Errors) > 0 {
		c.log.Debug("sample with errors", "errors", s.Errors)
	}
	c.mu.Lock()
	c.cur = s
	c.mu.Unlock()
}

// guestsEvery y smartEvery: pvesh tarda (es Perl) y smartctl no cambia
// rápido, así que no corren en cada muestra.
const (
	guestsEvery = 30 * time.Second
	smartEvery  = 10 * time.Minute
	// lateAfter es cuánto puede tardar una de ellas sin que sea un problema.
	lateAfter = time.Minute
)

// late dice si una lectura espaciada sigue en curso dentro de lo normal:
// mientras tanto valen los datos anteriores, sin avisar nada.
func late(err error, elapsed time.Duration) bool {
	return errors.Is(err, errLate) && elapsed < lateAfter
}

func (c *Collector) open(name string) (*os.File, error) {
	return os.Open(filepath.Join(c.opts.Proc, name))
}

func (c *Collector) readFile(name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(c.opts.Proc, name))
	return string(b), err
}

// readRaw lee los contadores de /proc. Sin /proc/stat no hay muestra.
func (c *Collector) readRaw(now time.Time) (*rawSample, error) {
	r := &rawSample{at: now}
	f, err := c.open("stat")
	if err != nil {
		return nil, err
	}
	r.cpu, _, err = procfs.ParseStat(f)
	f.Close()
	if err != nil {
		return nil, err
	}
	if f, err := c.open("net/dev"); err == nil {
		r.net, _ = procfs.ParseNetDev(f)
		f.Close()
	}
	if f, err := c.open("diskstats"); err == nil {
		r.disks, _ = procfs.ParseDiskstats(f)
		f.Close()
	}
	return r, nil
}

// hostMetrics arma las métricas entre dos muestras, más lo que se lee en
// el momento (memoria, carga, temperaturas). Las temperaturas se leen acá y
// no en un job: si un sensor no contesta, la muestra no sale y el hub ve que
// los datos no avanzan, en vez de recibir una temperatura vieja como nueva.
func (c *Collector) hostMetrics(prev, cur *rawSample) *agent.HostMetrics {
	el := cur.at.Sub(prev.at)
	m := &agent.HostMetrics{CPU: procfs.CPUPercent(prev.cpu, cur.cpu)}

	// En una LXC, /proc/loadavg es el del host: lxcfs solo la separa con
	// -l, que Proxmox no usa. Se omite, como las temperaturas.
	if s, err := c.readFile("loadavg"); err == nil && !c.lxc {
		var l [3]float64
		l[0], l[1], l[2], _ = procfs.ParseLoadavg(s)
		m.Load = &l
	}
	if f, err := c.open("meminfo"); err == nil {
		if mem, err := procfs.ParseMeminfo(f); err == nil {
			m.MemTotal, m.MemUsed = mem.Total, mem.Used()
			m.SwapTotal, m.SwapUsed = mem.SwapTotal, mem.SwapUsed()
		}
		f.Close()
	}

	before := map[string]procfs.NetDev{}
	for _, d := range prev.net {
		before[d.Name] = d
	}
	for _, d := range cur.net {
		p, ok := before[d.Name]
		if !ok || !ShowInterface(d.Name) {
			continue
		}
		m.Net = append(m.Net, agent.NetRate{Name: d.Name, Rx: procfs.Rate(p.RxBytes, d.RxBytes, el), Tx: procfs.Rate(p.TxBytes, d.TxBytes, el)})
	}
	beforeDisk := map[string]procfs.DiskStat{}
	for _, d := range prev.disks {
		beforeDisk[d.Name] = d
	}
	for _, d := range cur.disks {
		p, ok := beforeDisk[d.Name]
		if !ok || !procfs.WholeDisk(d.Name) || c.lxc {
			continue
		}
		m.Disks = append(m.Disks, agent.DiskRate{Name: d.Name, Read: procfs.Rate(p.ReadBytes, d.ReadBytes, el), Write: procfs.Rate(p.WriteBytes, d.WriteBytes, el)})
	}
	if temps, err := procfs.ReadHwmon(os.DirFS(filepath.Join(c.opts.Sys, "class/hwmon"))); err == nil && !c.lxc {
		for i, label := range sensorLabels(temps) {
			t := temps[i]
			m.Temps = append(m.Temps, agent.TempValue{Chip: t.Chip, Label: label, Celsius: t.Celsius, Limit: t.Limit, Disk: t.Disk})
		}
	}
	return m
}

// sensorLabels da el nombre de cada sensor. Dos chips iguales (dos módulos
// de RAM, dos GPUs) dan sensores con el mismo chip y nombre: el segundo
// lleva " (2)", así cada uno es una serie distinta. Se numeran por la ruta
// del dispositivo, porque el número de hwmon puede cambiar en cada arranque
// y los historiales se cruzarían.
func sensorLabels(temps []procfs.Temp) []string {
	order := make([]int, len(temps))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return strings.Compare(temps[a].Path, temps[b].Path) })
	labels := make([]string, len(temps))
	seen := map[string]int{}
	for _, i := range order {
		t := temps[i]
		labels[i] = t.Label
		k := t.Chip + "/" + t.Label
		if seen[k]++; seen[k] > 1 {
			labels[i] = fmt.Sprintf("%s (%d)", t.Label, seen[k])
		}
	}
	return labels
}

// ShowInterface dice si una interfaz de red se muestra. Se dejan afuera
// la de loopback y las que crean Docker y Proxmox para cada contenedor o
// invitado (veth, tap, puentes de firewall): son muchas, van y vienen, y
// su tráfico ya pasa por la interfaz física o el puente principal.
func ShowInterface(name string) bool {
	if name == "lo" {
		return false
	}
	for _, p := range []string{"veth", "tap", "fwbr", "fwpr", "fwln", "docker", "br-", "virbr"} {
		if strings.HasPrefix(name, p) {
			return false
		}
	}
	return true
}

// filesystems da el espacio de los sistemas de archivos de disco, uno por
// dispositivo (un btrfs con varios subvolúmenes montados sale una vez, en
// el punto de montaje más corto).
func (c *Collector) filesystems() []agent.FSUsage {
	f, err := c.open("self/mounts")
	if err != nil {
		return nil
	}
	mounts, err := procfs.ParseMounts(f)
	f.Close()
	if err != nil {
		return nil
	}
	prefix := strings.TrimRight(c.opts.HostFS, "/")
	type cand struct {
		m    procfs.Mount
		show string // punto de montaje en el host
	}
	var cands []cand
	for _, m := range mounts {
		if !procfs.RealFS(m.FSType) {
			continue
		}
		// Docker monta archivos sueltos (/etc/hosts, /etc/resolv.conf)
		// con el dispositivo del disco: no son un sistema de archivos.
		if fi, err := os.Stat(m.Point); err != nil || !fi.IsDir() {
			continue
		}
		show := m.Point
		if prefix != "" {
			rest, ok := strings.CutPrefix(m.Point, prefix)
			if !ok || (rest != "" && rest[0] != '/') {
				continue
			}
			show = cmpOr(rest, "/")
		}
		cands = append(cands, cand{m, show})
	}
	slices.SortStableFunc(cands, func(a, b cand) int { return len(a.show) - len(b.show) })
	seen := map[string]bool{}
	var out []agent.FSUsage
	for _, cd := range cands {
		if seen[cd.m.Device] {
			continue
		}
		seen[cd.m.Device] = true
		total, used, err := statfs(cd.m.Point)
		if err != nil || total == 0 {
			continue
		}
		u := agent.FSUsage{Mount: cd.show, Device: cd.m.Device, FSType: cd.m.FSType, Total: total, Used: used}
		if disk := diskOf(c.opts.Sys, cd.m.Device); disk != "" {
			u.DiskSize = diskSize(c.opts.Sys, disk)
			u.Virtual = strings.HasPrefix(readSys(c.opts.Sys, "block/"+disk+"/device/model"), "QEMU")
		}
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b agent.FSUsage) int { return strings.Compare(a.Mount, b.Mount) })
	return out
}

// hostInfo lee lo que casi no cambia. Se relee en cada muestra porque es
// barato y el uptime sí cambia.
func (c *Collector) hostInfo() agent.HostInfo {
	var h agent.HostInfo
	if s, err := c.readFile("sys/kernel/hostname"); err == nil {
		h.Hostname = strings.TrimSpace(s)
	}
	if s, err := c.readFile("sys/kernel/osrelease"); err == nil {
		h.Kernel = strings.TrimSpace(s)
	}
	if f, err := c.open("cpuinfo"); err == nil {
		h.CPUModel, h.Threads, _ = procfs.ParseCPUInfo(f)
		f.Close()
	}
	if s, err := c.readFile("uptime"); err == nil {
		if d, err := procfs.ParseUptime(s); err == nil {
			h.UptimeS = d.Seconds()
		}
	}
	return h
}

// containerRates pasa los contadores de Docker a velocidades, comparando
// con los de la muestra anterior. Un contenedor que se ve por primera vez
// (o que reinició: sus contadores volvieron atrás) sale con CPU y
// velocidades en cero hasta la próxima muestra.
func (c *Collector) containerRates(stats []ContainerCounters, now time.Time) []agent.ContainerStats {
	el := c.opts.Interval
	out := make([]agent.ContainerStats, 0, len(stats))
	next := make(map[string]ContainerCounters, len(stats))
	for _, s := range stats {
		next[s.ID] = s
		cs := agent.ContainerStats{ID: s.ID, Name: s.Name, Mem: s.Mem, MemLimit: s.MemLimit}
		if p, ok := c.prevStats[s.ID]; ok {
			cs.CPU = ContainerCPU(p, s)
			cs.NetRx, cs.NetTx = procfs.Rate(p.NetRx, s.NetRx, el), procfs.Rate(p.NetTx, s.NetTx, el)
			cs.Read, cs.Write = procfs.Rate(p.Read, s.Read, el), procfs.Rate(p.Write, s.Write, el)
		}
		out = append(out, cs)
	}
	c.prevStats = next
	slices.SortFunc(out, func(a, b agent.ContainerStats) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// ContainerCPU es la cuenta de docker stats: la parte del tiempo de CPU del
// host que usó el contenedor, por los núcleos. 100 es un núcleo entero.
func ContainerCPU(prev, cur ContainerCounters) float64 {
	if cur.CPUUsage < prev.CPUUsage || cur.SystemUsage <= prev.SystemUsage {
		return 0
	}
	cpus := max(cur.OnlineCPUs, 1)
	return float64(cur.CPUUsage-prev.CPUUsage) / float64(cur.SystemUsage-prev.SystemUsage) * float64(cpus) * 100
}

// readSys lee un archivo de /sys sin el salto de línea.
func readSys(sys, name string) string {
	b, err := os.ReadFile(filepath.Join(sys, name))
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(b))
}

// diskSize es la capacidad de un disco: /sys la cuenta en sectores de 512.
func diskSize(sys, disk string) uint64 {
	n, _ := strconv.ParseUint(readSys(sys, "block/"+disk+"/size"), 10, 64)
	return n * 512
}

// diskOf da el disco entero de una partición ("/dev/sda1" → "sda"); "" si
// el dispositivo no es de un disco (LVM, ZFS).
func diskOf(sys, device string) string {
	name, ok := strings.CutPrefix(device, "/dev/")
	if !ok {
		return ""
	}
	for _, disk := range wholeDisks(sys) {
		if name == disk {
			return disk
		}
		if _, err := os.Stat(filepath.Join(sys, "block", disk, name)); err == nil {
			return disk
		}
	}
	return ""
}

// wholeDisks lista los discos enteros de /sys/block.
func wholeDisks(sys string) []string {
	entries, err := fs.ReadDir(os.DirFS(sys), "block")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if procfs.WholeDisk(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}
