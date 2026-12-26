package hub

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
)

// Un host personal conserva la marca cuando cae y cuando vuelve: el poller
// rearma su estado en cada respuesta.
func TestPollerHostPersonal(t *testing.T) {
	p := NewPoller(&config.Config{Hosts: map[string]config.Host{
		"pc": {Agent: "http://pc:9101", Personal: true},
		"vm": {Agent: "http://vm:9101"},
	}}, slog.New(slog.DiscardHandler))
	pc := &fakeAgent{}
	p.agents = map[string]agentClient{"pc": pc, "vm": &fakeAgent{}}
	now := time.Unix(1_800_000_000, 0)
	p.now = func() time.Time { return now }

	check := func(when string, ok bool) {
		t.Helper()
		p.poll(context.Background())
		for _, h := range p.Snapshot().Hosts {
			if want := h.Name == "pc"; h.Personal != want {
				t.Errorf("%s: %s con Personal = %v", when, h.Name, h.Personal)
			}
			if h.Name == "pc" && h.OK != ok {
				t.Errorf("%s: pc con OK = %v", when, h.OK)
			}
		}
	}
	check("arriba", true)
	pc.set(nil, errors.New("no route to host"))
	check("apagada", false)
	pc.set(nil, nil)
	check("de vuelta", true)
}

// Una PC apagada no es un problema en la portada; un servidor, sí.
func TestPortadaSinAvisoDePCApagada(t *testing.T) {
	srv := testServer(t, Snapshot{At: time.Now(), Hosts: []HostStatus{
		{Name: "pc", Err: "no route to host", Personal: true},
		{Name: "vm", Err: "connection refused"},
	}})
	got := portadaData(t, loggedIn(t, srv), srv).HostProblems
	if len(got) != 1 || got[0].Name != "vm" {
		t.Errorf("HostProblems = %+v", got)
	}
}

// personalTick le pasa al motor un host personal que responde.
func (b *alarmBench) personalTick(d time.Duration, sys agent.System) {
	b.now = b.now.Add(d)
	b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{{Name: "pc", OK: true, LastOK: b.now, Personal: true}},
		Systems: map[string]agent.System{"pc": sys}})
}

func (b *alarmBench) personalHold(d time.Duration, sys agent.System) {
	for range int(d / (15 * time.Second)) {
		b.personalTick(15*time.Second, sys)
	}
}

func temps(ts ...agent.TempValue) agent.System {
	return agent.System{Metrics: &agent.HostMetrics{Temps: ts}}
}

func cpuTemp(c float64) agent.TempValue {
	return agent.TempValue{Chip: "k10temp", Label: "Tctl", Celsius: c}
}

func gpuTemp(c float64) agent.TempValue {
	return agent.TempValue{Chip: "amdgpu", Label: "junction", Celsius: c, Limit: 110}
}

func TestPCApagadaSinAlarma(t *testing.T) {
	b := newAlarmBench(t)
	off := func() {
		b.now = b.now.Add(15 * time.Second)
		b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{{Name: "pc", Err: "x", LastOK: b.now.Add(-time.Hour), Personal: true}}})
	}
	for range 40 {
		off()
	}
	if got := b.e.Active(); len(got) != 0 || len(b.sent) != 0 {
		t.Errorf("%+v, %q", got, b.sent)
	}
}

// Una alarma de agent o de memoria abierta antes de marcar el host como
// personal se cierra sola.
func TestPersonalCierraLoDeAntes(t *testing.T) {
	b := newAlarmBench(t)
	full := agent.System{Metrics: &agent.HostMetrics{MemTotal: 100, MemUsed: 99}}
	for range 60 {
		b.tick(15*time.Second, full)
	}
	if b.level("mem/pve") != levelCrit {
		t.Fatal("sin la alarma de memoria de partida")
	}
	b.now = b.now.Add(15 * time.Second)
	b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{{Name: "pve", OK: true, LastOK: b.now, Personal: true}},
		Systems: map[string]agent.System{"pve": full}})
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("sigue abierta: %+v", got)
	}
}

func TestPersonalSinAlarmaDeMemoria(t *testing.T) {
	b := newAlarmBench(t)
	b.personalHold(time.Hour, agent.System{Metrics: &agent.HostMetrics{MemTotal: 100, MemUsed: 99}})
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestPersonalTemperatura(t *testing.T) {
	b := newAlarmBench(t)
	const key = "temp/pc"
	// La placa de video es la más caliente, pero le faltan 15 °C.
	b.personalHold(time.Hour, temps(cpuTemp(60), gpuTemp(95)))
	if got := b.level(key); got != "" {
		t.Fatalf("placa a 95 de 110: %q", got)
	}
	// La CPU no publica límite: se le suponen 105.
	b.personalTick(15*time.Second, temps(cpuTemp(95), gpuTemp(95)))
	b.personalHold(10*time.Minute-15*time.Second, temps(cpuTemp(95), gpuTemp(95)))
	if got := b.level(key); got != "" {
		t.Fatalf("antes de los 10 min: %q", got)
	}
	b.personalTick(15*time.Second, temps(cpuTemp(95), gpuTemp(95)))
	active := b.e.Active()
	if len(active) != 1 || active[0].Level != levelWarn || !strings.Contains(active[0].Detail, "k10temp · Tctl: 95 °C (límite 105 °C)") {
		t.Fatalf("a los 10 min: %+v", active)
	}
	// Margen de 5: a 91 sigue abierta, a 89 se cierra.
	b.personalTick(15*time.Second, temps(cpuTemp(91)))
	if b.level(key) == "" {
		t.Error("a 91 °C ya se cerró")
	}
	b.personalTick(15*time.Second, temps(cpuTemp(89)))
	if b.level(key) != "" {
		t.Error("a 89 °C sigue abierta")
	}
	// Un crítico queda en la campanita y no va a Telegram, ni al resolverse.
	b.personalHold(3*time.Minute, temps(gpuTemp(110)))
	if got := b.level(key); got != levelCrit {
		t.Fatalf("placa en su límite: %q", got)
	}
	b.personalTick(15*time.Second, temps(gpuTemp(50)))
	if b.level(key) != "" || len(b.sent) != 0 {
		t.Errorf("%q, Telegram: %q", b.level(key), b.sent)
	}
}

func TestPersonalNVMe(t *testing.T) {
	disk := 75.0
	sys := func(limit float64) agent.System {
		s := temps(agent.TempValue{Chip: "nvme", Label: "Composite", Celsius: disk, Limit: limit, Disk: "nvme0"})
		s.SMART = []agent.SMARTDisk{
			{Device: "/dev/nvme0n1", Serial: "N1", TempC: &disk},
			{Device: "/dev/sda", Serial: "S1", TempC: &disk},
		}
		return s
	}
	// Con límite propio va como sensor: a 75 de 88 calla. El disco SATA
	// conserva su regla y la crítica va a Telegram.
	b := newAlarmBench(t)
	b.personalHold(time.Hour, sys(87.85))
	if got := b.e.Active(); len(got) != 1 || got[0].Key != "disk-temp/pc/S1" {
		t.Errorf("%+v", got)
	}
	if strings.Join(b.sent, "|") != "abre disk-temp/pc/S1" {
		t.Errorf("Telegram: %q", b.sent)
	}
	// Sin límite publicado no se le quita la regla de disco.
	b = newAlarmBench(t)
	b.personalHold(time.Hour, sys(0))
	if b.level("disk-temp/pc/N1") != levelCrit {
		t.Errorf("%+v", b.e.Active())
	}
}

// Con dos NVMe, el que no publica límite conserva la regla de disco.
func TestPersonalDosNVMe(t *testing.T) {
	hot := 75.0
	s := temps(agent.TempValue{Chip: "nvme", Label: "Composite", Celsius: hot, Limit: 87.85, Disk: "nvme0"},
		agent.TempValue{Chip: "nvme", Label: "Composite (2)", Celsius: hot, Disk: "nvme1"})
	s.SMART = []agent.SMARTDisk{
		{Device: "/dev/nvme0n1", Serial: "N1", TempC: &hot},
		{Device: "/dev/nvme1n1", Serial: "N2", TempC: &hot},
	}
	b := newAlarmBench(t)
	b.personalHold(time.Hour, s)
	if got := b.e.Active(); len(got) != 1 || got[0].Key != "disk-temp/pc/N2" {
		t.Errorf("%+v", got)
	}
}

func TestPersonalDiscoQueFalla(t *testing.T) {
	b := newAlarmBench(t)
	no := false
	b.personalTick(15*time.Second, agent.System{SMART: []agent.SMARTDisk{{Device: "/dev/nvme0", Serial: "N1", Passed: &no}}})
	if b.level("smart/pc/N1") != levelCrit || strings.Join(b.sent, "|") != "abre smart/pc/N1" {
		t.Errorf("%+v, Telegram: %q", b.e.Active(), b.sent)
	}
}

// Un disco extraíble lleno en una PC va a Telegram como en un servidor, y
// sacarlo cierra la alarma.
func TestPersonalDiscoExtraible(t *testing.T) {
	b := newAlarmBench(t)
	const key = "fs/pc//run/media/usuario/USB"
	usb := agent.System{Metrics: &agent.HostMetrics{FS: []agent.FSUsage{{Mount: "/run/media/usuario/USB", Total: 100, Used: 99}}}}
	b.personalTick(15*time.Second, usb)
	b.personalTick(15*time.Second, agent.System{Metrics: &agent.HostMetrics{}})
	if got, want := strings.Join(b.sent, "|"), "abre "+key+"|resuelve "+key; got != want {
		t.Errorf("Telegram: %q, quería %q", got, want)
	}
}

func TestHardwarePersonal(t *testing.T) {
	warn := func(personal bool, ts ...agent.TempValue) bool {
		t.Helper()
		hw := buildHardware(Snapshot{Hosts: []HostStatus{{Name: "pc", Personal: personal}},
			Systems: map[string]agent.System{"pc": temps(ts...)}}, time.Now())
		if hw[0].Personal != personal {
			t.Errorf("Personal = %v", hw[0].Personal)
		}
		for _, tl := range hw[0].Tiles {
			if tl.ID == "tile:temp" {
				return tl.Warn
			}
		}
		t.Fatal("sin el mosaico de temperatura")
		return false
	}
	if warn(true, cpuTemp(90), gpuTemp(95)) {
		t.Error("en alerta con 15 °C de margen")
	}
	if !warn(true, cpuTemp(95)) || !warn(true, gpuTemp(100)) {
		t.Error("sin alerta a 10 °C del límite")
	}
	if !warn(false, cpuTemp(80)) {
		t.Error("un servidor cambió de umbral")
	}
}

// En alerta, el mosaico muestra el sensor que la causa y no el más caliente.
func TestHardwarePersonalSensorEnAlerta(t *testing.T) {
	ram := agent.TempValue{Chip: "spd5118", Label: "temp1", Celsius: 76, Limit: 85}
	hw := buildHardware(Snapshot{Hosts: []HostStatus{{Name: "pc", Personal: true}},
		Systems: map[string]agent.System{"pc": temps(gpuTemp(95), ram)}}, time.Now())
	for _, tl := range hw[0].Tiles {
		if tl.ID == "tile:temp" {
			if !strings.HasPrefix(tl.Value, "76") || !strings.Contains(tl.Sub, "spd5118") {
				t.Errorf("%+v", tl)
			}
			return
		}
	}
	t.Fatal("sin el mosaico de temperatura")
}
