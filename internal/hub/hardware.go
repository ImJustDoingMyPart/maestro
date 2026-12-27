package hub

import (
	"cmp"
	"encoding/json"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/icons"
)

// chartSpec es un gráfico de la página: sus series y en qué unidad.
type chartSpec struct {
	Title  string `json:"title"`
	Unit   string `json:"unit"` // pct, cores, bytes, rate, temp, plain (ver web/src/charts.ts)
	Stack  bool   `json:"stack"`
	Series string `json:"series"` // JSON [{key, label}] para data-series
	ID     string `json:"id"`     // "chart:cpu" en Hardware (modo edición); vacío en Métricas
	Hidden bool   `json:"hidden"` // oculto desde el modo edición
}

type chartLine struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func newChart(title, unit string, lines ...chartLine) chartSpec {
	b, _ := json.Marshal(lines) // no falla: son strings
	return chartSpec{Title: title, Unit: unit, Series: string(b)}
}

// withID le pone la clave del modo edición a un gráfico de Hardware.
func (c chartSpec) withID(id string) chartSpec {
	c.ID = "chart:" + id
	return c
}

// hwCard es una tarjeta de Hardware: los mosaicos de arriba, los sistemas
// de archivos, los discos y las LXC y VMs tienen todos las mismas partes en
// el mismo lugar. Arriba, un ícono, el título, un dato al lado y, si tiene,
// el estado (el punto y la palabra, como en la portada); en el medio, un
// número grande con su unidad; abajo, una barra (vacía si no aplica, para
// que midan lo mismo) y una línea de detalle.
type hwCard struct {
	ID     string     `json:"id"`     // "tile:cpu": su clave en el modo edición; vacío si no se ordena
	Hidden bool       `json:"hidden"` // oculto desde el modo edición
	Icon   string     `json:"icon"`   // de Material Symbols
	Logo   *icons.Ref `json:"logo"`
	Title  string     `json:"title"`
	Aside  string     `json:"aside"` // al lado del título: "LXC 102"
	Value  string     `json:"value"`
	Unit   string     `json:"unit"` // "129" y "MB": el número va grande y la unidad chica
	HasBar bool       `json:"hasBar"`
	Pct    float64    `json:"pct"`  // para la barra, de 0 a 100
	Warn   bool       `json:"warn"` // pasa del 90 % (o 80 °C)
	Sub    string     `json:"sub"`
	// State y StateLabel: el estado, si tiene ("" si no).
	State      State  `json:"state"`
	StateLabel string `json:"stateLabel"`
	StateTitle string `json:"stateTitle"`
	Href       string `json:"href"`
	// Key e IconSet: para "Cambiar ícono" (LXC y VMs).
	Key     string `json:"key"`
	IconSet string `json:"iconSet"`
}

// tile es un mosaico de arriba: una hwCard que se ordena y se oculta.
type tile = hwCard

// splitUnit separa "129 MB" en "129" y "MB".
func splitUnit(s string) (value, unit string) {
	if i := strings.LastIndex(s, " "); i > 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

func newTile(id, label, icon, value, sub string, p float64, warn bool) tile {
	v, u := splitUnit(value)
	return tile{ID: "tile:" + id, Title: label, Icon: icon, Value: v, Unit: u, Sub: sub, HasBar: true, Pct: p, Warn: warn}
}

// itemID arma la clave del modo edición de una tarjeta: lo que no entra en
// hwItem (un espacio en un punto de montaje) pasa a "_".
func itemID(kind, name string) string {
	b := []byte(name)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._/@-", c) >= 0) {
			b[i] = '_'
		}
	}
	if len(b) > 100 {
		b = b[:100]
	}
	return kind + ":" + string(b)
}

func (f fsRow) card() hwCard {
	return hwCard{ID: itemID("fs", f.Mount), Icon: "folder_open", Title: f.Mount, Value: strings.TrimSuffix(f.PctText, " %"), Unit: "%",
		HasBar: true, Pct: f.Pct, Warn: f.Warn, Sub: f.sub()}
}

func (f fsRow) sub() string {
	parts := []string{f.Used + i18n.T(" of ", " de ") + f.Total}
	if f.Virtual {
		parts = append(parts, i18n.T("virtual", "virtual"))
	}
	return strings.Join(append(parts, f.Device, f.FSType), " · ")
}

// card de un espacio común: la barra es lo ocupado de verdad.
func (p poolRow) card() hwCard {
	return hwCard{ID: itemID("pool", p.Name), Icon: "database", Title: p.Name, Aside: p.Total,
		Value: strings.TrimSuffix(p.PctText, " %"), Unit: "%", HasBar: true, Pct: p.Pct, Warn: p.Warn,
		Sub: p.Used + i18n.T(" used · ", " usados · ") + p.Assigned + i18n.T(" assigned", " asignados")}
}

func (d smartRow) card() hwCard {
	c := hwCard{ID: itemID("disk", d.Device), Icon: "hard_drive", Title: d.Device, Aside: d.Size, Value: "–", State: d.State, StateTitle: i18n.T("SMART self-assessment: ", "Autoevaluación SMART: ") + d.Verdict}
	switch d.State {
	case StateUp:
		c.StateLabel = i18n.T("Healthy", "Sano")
	case StateDegraded:
		c.StateLabel = i18n.T("Bad sectors", "Sectores malos")
	case StateDown:
		c.StateLabel = i18n.T("Failing", "Falla")
	default:
		c.StateLabel = i18n.T("No data", "Sin datos")
	}
	if d.TempC != nil {
		c.Value, c.Unit = fmt.Sprintf("%.0f", *d.TempC), "°C"
		c.HasBar, c.Pct, c.Warn = true, math.Min(100, math.Max(0, *d.TempC)), *d.TempC >= 60
	}
	var sub []string
	for _, s := range []string{d.GivenTo, d.Model, d.Hours, d.Sectors, d.Note} {
		if s != "" {
			sub = append(sub, s)
		}
	}
	c.Sub = strings.Join(sub, " · ")
	return c
}

func (g guestRow) card() hwCard {
	c := hwCard{ID: itemID("guest", fmt.Sprint(g.VMID)), Icon: g.Icon, Title: g.Name, Aside: fmt.Sprintf("%s %d", g.Kind, g.VMID), Value: "–",
		State: g.State, StateLabel: g.Status, Href: g.Href, Key: g.Key, Logo: g.Logo, IconSet: g.IconSet}
	if g.Mem != "" {
		used, total, _ := strings.Cut(g.Mem, i18n.T(" of ", " de "))
		c.Value, c.Unit = splitUnit(used)
		c.HasBar, c.Pct, c.Warn = true, g.MemPct, g.MemPct >= 90
		c.Sub = i18n.T("RAM of ", "RAM de ") + total + " · CPU " + g.CPU
	} else {
		c.Sub = i18n.T("no usage data", "sin datos de uso")
	}
	return c
}

type fsRow struct {
	Mount   string  `json:"mount"`
	Device  string  `json:"device"`
	FSType  string  `json:"fsType"`
	Used    string  `json:"used"`
	Total   string  `json:"total"`
	Pct     float64 `json:"pct"`
	PctText string  `json:"pctText"`
	Warn    bool    `json:"warn"`
	// Virtual: un disco que puso QEMU y no es uno físico entregado entero.
	Virtual  bool `json:"virtual"`
	diskSize uint64
}

type poolRow struct {
	Name     string  `json:"name"`
	Total    string  `json:"total"`
	Used     string  `json:"used"`
	Assigned string  `json:"assigned"`
	Pct      float64 `json:"pct"`
	PctText  string  `json:"pctText"`
	Warn     bool    `json:"warn"`
}

type smartRow struct {
	TempC   *float64 `json:"tempC"`
	Device  string   `json:"device"`
	Model   string   `json:"model"`
	Serial  string   `json:"serial"`
	State   State    `json:"state"` // up: pasó; down: falló o sectores malos; unknown: sin dato
	Verdict string   `json:"verdict"`
	Temp    string   `json:"temp"`
	Hours   string   `json:"hours"`
	Sectors string   `json:"sectors"`
	Note    string   `json:"note"`
	Size    string   `json:"size"`
	GivenTo string   `json:"givenTo"` // "entero a Debian"
}

type guestRow struct {
	Kind    string     `json:"kind"`
	Name    string     `json:"name"`
	Status  string     `json:"status"`
	Icon    string     `json:"icon"`
	Logo    *icons.Ref `json:"logo"`
	Key     string     `json:"key"` // clave del descubierto e ícono elegido
	IconSet string     `json:"iconSet"`
	VMID    int        `json:"vmid"`
	Href    string     `json:"href"` // su página (descubierto)
	State   State      `json:"state"`
	CPU     string     `json:"cpu"`
	Mem     string     `json:"mem"`
	MemPct  float64    `json:"memPct"`
}

type containerUse struct {
	Name     string `json:"name"`
	Href     string `json:"href"`
	CPU      string `json:"cpu"`
	Mem      string `json:"mem"`
	NetRx    string `json:"netRx"`
	NetTx    string `json:"netTx"`
	cpu, mem float64
	rx, tx   float64
}

// stackUse es una fila de "Lo que más memoria usa": un stack de compose
// con la suma de sus contenedores (que se despliegan, como en la portada),
// o un contenedor suelto.
type stackUse struct {
	containerUse
	Logo    *icons.Ref     `json:"logo"`
	Icon    string         `json:"icon"`
	Members []containerUse `json:"members"` // vacío: un contenedor suelto
	key     string         // la de "Cambiar ícono", para el logo elegido
	hint    iconHint
}

// hostHardware es un host en la página de Hardware.
type hostHardware struct {
	Name      string         `json:"name"`
	OK        bool           `json:"ok"`
	Personal  bool           `json:"personal"`  // PC de uso diario: sin respuesta es apagada
	AgentDown bool           `json:"agentDown"` // no responde el agent, pero la máquina está prendida
	Stale     bool           `json:"stale"`     // responde, pero sus datos no avanzan
	NoSystem  bool           `json:"noSystem"`  // el agent no manda métricas (es de antes de la etapa 7)
	Waiting   bool           `json:"waiting"`   // manda, pero todavía no tiene dos muestras
	Info      agent.HostInfo `json:"info"`
	// Guest y GuestOf: qué es y en qué host corre ("VM 100", "pve"), si es
	// una VM o LXC de un Proxmox que también está en Maestro.
	Guest       string      `json:"guest"`
	GuestOf     string      `json:"guestOf"`
	Uptime      string      `json:"uptime"`
	At          time.Time   `json:"at"`
	Errors      []string    `json:"errors"`
	Tiles       []tile      `json:"tiles"`
	Charts      []chartSpec `json:"charts"`
	FS          []fsRow     `json:"fs"`
	FSChart     *chartSpec  `json:"fsChart"`
	Pools       []poolRow   `json:"pools"`
	SMART       []smartRow  `json:"smart"`
	RAM         string      `json:"ram"` // "2 × 16 GB Patriot DDR5-6000 · 2 de 4 ranuras"
	Guests      []guestRow  `json:"guests"`
	GuestCharts []chartSpec `json:"guestCharts"`
	Containers  []stackUse  `json:"containers"` // los stacks y contenedores que más memoria usan
	MoreCount   int         `json:"moreCount"`  // cuántos más corren
	// Storage son los sistemas de archivos y los discos; GuestCards, las LXC
	// y VMs: como tarjetas, igual que los mosaicos.
	Storage    []hwCard `json:"storage"`
	GuestCards []hwCard `json:"guestCards"`
	// Sections son las secciones, en el orden en que se ven: lo de
	// siempre (almacenamiento primero) o el elegido en el modo edición.
	Sections []hwSection `json:"sections"`
}

// hwSection es una sección de Hardware que se ordena y se oculta.
type hwSection struct {
	ID     string `json:"id"` // "section:storage"
	Title  string `json:"title"`
	Hidden bool   `json:"hidden"`
}

// sections arma las secciones que tiene el host, en el orden de siempre.
func (h *hostHardware) sections() {
	add := func(id, title string, ok bool) {
		if ok {
			h.Sections = append(h.Sections, hwSection{ID: "section:" + id, Title: title})
		}
	}
	add("storage", i18n.T("Storage", "Almacenamiento"), len(h.Storage) > 0)
	add("tiles", i18n.T("Now", "Ahora"), len(h.Tiles) > 0)
	add("charts", i18n.T("Over time", "En el tiempo"), len(h.Charts) > 0)
	add("guests", i18n.T("LXCs and VMs", "LXC y VMs"), len(h.GuestCards) > 0)
	add("containers", i18n.T("Top memory users", "Lo que más memoria usa"), len(h.Containers) > 0)
}

// maxLines es cuántas líneas tiene como mucho un gráfico: los colores de
// la paleta de web/src/charts.ts.
const maxLines = 8

// maxContainerRows es cuántas filas (stacks o contenedores sueltos) se
// listan por host.
const maxContainerRows = 10

// hardwarePage muestra un host por vez (?host=), con pestañas para pasar a
// los demás. Sin host o con uno que no existe, el primero.
func (s *server) hardwarePage(w http.ResponseWriter, r *http.Request) {
	snap := s.poller.Snapshot()
	hw := buildHardware(snap, time.Now())
	// Los hosts van en el orden elegido; el primero es el que se ve sin
	// ?host=. Los que no están en el orden (nuevos), al final.
	if st, ok := s.prefs.(hwLayoutStore); ok {
		order, err := st.HWHosts(r.Context())
		if err != nil {
			s.logger.Error("reading the host order", "err", err)
		}
		pos := func(name string) int {
			if i := slices.Index(order, name); i >= 0 {
				return i
			}
			return len(order)
		}
		slices.SortStableFunc(hw, func(a, b hostHardware) int { return cmp.Compare(pos(a.Name), pos(b.Name)) })
	}
	chosen := s.chosenIcons(r.Context())
	for i := range hw {
		hw[i].cards(s.icons, chosen)
	}
	sel := r.URL.Query().Get("host")
	if !slices.ContainsFunc(hw, func(h hostHardware) bool { return h.Name == sel }) && len(hw) > 0 {
		sel = hw[0].Name
	}
	editable := false
	if st, ok := s.prefs.(hwLayoutStore); ok && sel != "" {
		editable = true
		layout, err := st.HWLayout(r.Context(), sel)
		if err != nil {
			s.logger.Error("reading the Hardware layout", "host", sel, "err", err)
		}
		for i := range hw {
			if hw[i].Name == sel {
				applyHWLayout(&hw[i], layout)
			}
		}
	}
	s.page(w, r, http.StatusOK, pageData{
		Title:    "Hardware",
		Hardware: hw, HWHost: sel, Live: editable,
	})
}

// cards arma las tarjetas de almacenamiento y de LXC y VMs, con el logo de
// cada LXC o VM: el elegido desde la interfaz o el que se adivina por su
// nombre.
func (h *hostHardware) cards(r *icons.Resolver, chosen map[string]string) {
	for _, f := range h.FS {
		h.Storage = append(h.Storage, f.card())
	}
	for _, p := range h.Pools {
		h.Storage = append(h.Storage, p.card())
	}
	for _, d := range h.SMART {
		h.Storage = append(h.Storage, d.card())
	}
	for _, g := range h.Guests {
		g.IconSet = chosen[g.Key]
		g.Logo, g.Icon = logoFor(r, iconHint{spec: g.IconSet, hints: []string{g.Name}}, g.Icon)
		h.GuestCards = append(h.GuestCards, g.card())
	}
	for i := range h.Containers {
		c := &h.Containers[i]
		c.Logo, c.Icon = logoFor(r, c.hint.withOverride(chosen[c.key], false), c.Icon)
	}
	h.sections()
}

// buildHardware arma la página con la última foto.
func buildHardware(snap Snapshot, now time.Time) []hostHardware {
	byContainer := map[string]catalog.Service{} // ID de contenedor → su servicio
	for _, svc := range snap.Services {
		for _, c := range svc.Containers {
			byContainer[c.ID] = svc
		}
	}
	shownFound := map[string]bool{}
	for _, svc := range snap.Services {
		if isFound(svc.ID) {
			shownFound[svc.ID] = true
		}
	}

	var out []hostHardware
	for _, h := range snap.Hosts {
		hh := hostHardware{Name: h.Name, OK: h.OK, Personal: h.Personal, AgentDown: h.AgentDown, Stale: h.Stale}
		sys, ok := snap.Systems[h.Name]
		if !ok {
			hh.NoSystem = true
			out = append(out, hh)
			continue
		}
		hh.Info, hh.At, hh.Errors = sys.Host, sys.At, sys.Errors
		if sys.Host.UptimeS > 0 {
			hh.Uptime = ago(time.Duration(sys.Host.UptimeS * float64(time.Second)))
		}
		m := sys.Metrics
		if m == nil {
			hh.Waiting = true
		} else {
			hh.Tiles = hostTiles(sys, m, h.Personal)
			hh.Charts = hostCharts(h.Name, m)
			hh.FS, hh.FSChart = fsRows(h.Name, m.FS)
		}
		hh.SMART = smartRows(sys.SMART)
		hh.Pools = poolRows(sys.Pools)
		hh.RAM = memoryLine(sys.Memory)
		hh.Guests, hh.GuestCharts = guestRows(h.Name, sys.Guests, shownFound)
		hh.Containers, hh.MoreCount = topStacks(h.Name, sys.Containers, byContainer)
		out = append(out, hh)
	}
	for i := range out {
		if host, g, ok := guestOf(out[i].Name, snap.Systems); ok {
			out[i].Guest, out[i].GuestOf = fmt.Sprintf("%s %d", foundKindLabel(g.Kind), g.VMID), host
		}
	}
	markVirtual(out, snap.Systems)
	return out
}

// guestOf dice qué VM o LXC es un host y en qué Proxmox corre. Se reconoce
// por el nombre (el del host o el de maestro.yaml). Si coincide con más de
// una, no se sabe cuál es; y una máquina que declara sus módulos de RAM o que
// tiene VMs propias es física, aunque se llame igual que una.
func guestOf(name string, systems map[string]agent.System) (host string, guest agent.Guest, ok bool) {
	own := systems[name]
	if own.Memory != nil || len(own.Guests) > 0 {
		return "", agent.Guest{}, false
	}
	n := 0
	for node, sys := range systems {
		for _, g := range sys.Guests {
			if g.Name != "" && (strings.EqualFold(g.Name, own.Host.Hostname) || strings.EqualFold(g.Name, name)) {
				host, guest = node, g
				n++
			}
		}
	}
	if n != 1 {
		return "", agent.Guest{}, false
	}
	return host, guest, true
}

// markVirtual marca los sistemas de archivos que están en un disco virtual
// de verdad. Desde adentro de una VM, un disco físico entregado entero se ve
// igual que uno virtual: se distingue porque el Proxmox dice cuáles entregó,
// y el disco se reconoce por su capacidad. Sin un Proxmox que nombre a la VM,
// no se marca nada.
func markVirtual(hosts []hostHardware, systems map[string]agent.System) {
	for i := range hosts {
		h := &hosts[i]
		host, g, ok := guestOf(h.Name, systems)
		known := ok && g.Kind == "vm"
		var passed []uint64
		if known {
			for _, d := range systems[host].SMART {
				if d.VMID == g.VMID {
					passed = append(passed, d.Size)
				}
			}
		}
		for j := range h.FS {
			f := &h.FS[j]
			f.Virtual = known && f.Virtual && !slices.Contains(passed, f.diskSize)
		}
	}
}

// memoryLine describe la RAM instalada en una línea, para la cabecera del
// host, al lado del modelo de la CPU: los módulos iguales juntos y cuántas
// ranuras están ocupadas. Vacía si el agent no la manda.
func memoryLine(mem *agent.Memory) string {
	if mem == nil || len(mem.Modules) == 0 {
		return ""
	}
	var names []string
	count := map[string]int{}
	for _, m := range mem.Modules {
		size := humanBytes(float64(m.Size))
		// Un módulo mide GB enteros: "16 GB" y no "16,0 GB".
		if gb := m.Size >> 30; gb > 0 && m.Size == gb<<30 {
			size = fmt.Sprintf("%d GB", gb)
		}
		// La del nombre es la mayor: con XMP o EXPO, la que declara el
		// módulo puede ser la de base, menor que la que usa.
		kind := m.Type
		if v := max(m.SpeedMTs, m.RatedMTs); v > 0 {
			kind = fmt.Sprintf("%s-%d", m.Type, v)
		}
		parts := []string{size, brandName(m.Manufacturer), kind, casLatency(m.Type, m.Part)}
		name := strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " ")
		if m.SpeedMTs > 0 && m.SpeedMTs < m.RatedMTs {
			name += fmt.Sprintf(i18n.T(" at %d MT/s", " a %d MT/s"), m.SpeedMTs)
		}
		if count[name]++; count[name] == 1 {
			names = append(names, name)
		}
	}
	for i, n := range names {
		if count[n] > 1 {
			names[i] = fmt.Sprintf("%d × %s", count[n], n)
		}
	}
	// Con espacios duros: en el celular la cuenta baja entera de línea.
	n := len(mem.Modules)
	return strings.Join(names, " + ") + fmt.Sprintf(i18n.T(" · %d\u00a0of\u00a0%d\u00a0slots", " · %d\u00a0de\u00a0%d\u00a0ranuras"), n, max(mem.Slots, n))
}

var (
	hexMaker = regexp.MustCompile(`^(0x)?[0-9A-Fa-f]*[0-9][0-9A-Fa-f]*$`)
	casCode  = regexp.MustCompile(`(?:^|[^A-Za-z])CL?(\d\d)(?:\D|$)`)
)

// brandName da la marca como se escribe: "PATRIOT" pasa a "Patriot". Las
// siglas de hasta cinco letras (ADATA) quedan igual, y un código JEDEC sin
// traducir ("04CB") no dice nada y se omite.
func brandName(s string) string {
	if hexMaker.MatchString(s) {
		return ""
	}
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 5 && !strings.ContainsFunc(w, func(r rune) bool { return r < 'A' || r > 'Z' }) {
			words[i] = w[:1] + strings.ToLower(w[1:])
		}
	}
	return strings.Join(words, " ")
}

// casLatency saca la latencia del código del módulo, donde muchos
// fabricantes la escriben como "C16". La placa no la informa. Vacía si el
// código no la trae o si el número no puede ser la de ese tipo de memoria.
func casLatency(kind, part string) string {
	lo, hi := 0, -1
	switch kind {
	case "DDR3":
		lo, hi = 7, 14
	case "DDR4":
		lo, hi = 10, 24
	case "DDR5":
		lo, hi = 26, 60
	}
	for _, m := range casCode.FindAllStringSubmatch(part, -1) {
		if n, _ := strconv.Atoi(m[1]); n >= lo && n <= hi {
			return fmt.Sprintf("CL%d", n)
		}
	}
	return ""
}

func poolRows(pools []agent.Pool) []poolRow {
	var out []poolRow
	for _, p := range pools {
		v := pct(float64(p.Used), float64(p.Total))
		out = append(out, poolRow{Name: p.Name, Total: humanBytes(float64(p.Total)), Used: humanBytes(float64(p.Used)),
			Assigned: humanBytes(float64(p.Assigned)), Pct: v, PctText: fmtPct(v), Warn: v >= 90})
	}
	return out
}

func pct(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return math.Min(100, a*100/b)
}

func fmtPct(v float64) string { return i18n.Decimal(fmt.Sprintf("%.0f %%", v)) }

func fmtRate(v float64) string { return humanBytes(v) + "/s" }

func hostTiles(sys agent.System, m *agent.HostMetrics, personal bool) []tile {
	cores := ""
	if sys.Host.Threads > 0 {
		cores = plural(sys.Host.Threads, i18n.T("thread", "hilo"), i18n.T("threads", "hilos"))
	}
	memPct := pct(float64(m.MemUsed), float64(m.MemTotal))
	ts := []tile{
		newTile("cpu", "CPU", "speed", fmtPct(m.CPU), cores, m.CPU, m.CPU >= 90),
		newTile("ram", "RAM", "memory_alt", humanBytes(float64(m.MemUsed)), i18n.T("of ", "de ")+humanBytes(float64(m.MemTotal)), memPct, memPct >= 90),
	}
	if m.SwapTotal > 0 {
		p := pct(float64(m.SwapUsed), float64(m.SwapTotal))
		ts = append(ts, newTile("swap", "Swap", "swap_horiz", humanBytes(float64(m.SwapUsed)), i18n.T("of ", "de ")+humanBytes(float64(m.SwapTotal)), p, p >= 90))
	}
	// La barra de la carga es la carga de 1 minuto sobre los hilos: 100 %
	// es tener todos ocupados. Una LXC no la manda (sería la del host).
	if l := m.Load; l != nil {
		load := i18n.T(fmt.Sprintf("%.2f · %.2f · %.2f", l[0], l[1], l[2]), strings.ReplaceAll(fmt.Sprintf("%.2f · %.2f · %.2f", l[0], l[1], l[2]), ".", ","))
		var loadPct float64
		if sys.Host.Threads > 0 {
			loadPct = pct(l[0], float64(sys.Host.Threads))
		}
		ts = append(ts, newTile("load", i18n.T("Load", "Carga"), "monitor_heart", i18n.Decimal(fmt.Sprintf("%.2f", l[0])), load+i18n.T(" over 1, 5 and 15 min", " en 1, 5 y 15 min"), loadPct, loadPct >= 90))
	}
	if len(m.Temps) > 0 {
		hot := slices.MaxFunc(m.Temps, func(a, b agent.TempValue) int { return cmp.Compare(a.Celsius, b.Celsius) })
		warn := hot.Celsius >= 80
		note := i18n.T("highest: ", "la más alta: ") + hot.Chip + " · " + hot.Label
		if personal {
			// El margen de la alarma, contra el límite de cada sensor. En
			// alerta se muestra el que la causa, que puede no ser el más
			// caliente.
			t, over, ok := closestSensor(m.Temps)
			if warn = ok && over >= personalTempRule.warnAt; warn {
				hot = t
				note = fmt.Sprintf(i18n.T("near its %.0f °C limit: ", "cerca de su límite de %.0f °C: "), sensorLimit(t)) + t.Chip + " · " + t.Label
			}
		}
		ts = append(ts, newTile("temp", i18n.T("Temperature", "Temperatura"), "thermostat", fmt.Sprintf("%.0f °C", hot.Celsius), note, math.Min(100, math.Max(0, hot.Celsius)), warn))
	}
	return ts
}

func hostCharts(host string, m *agent.HostMetrics) []chartSpec {
	charts := []chartSpec{
		newChart("CPU", "pct", chartLine{hostKey(host, "cpu"), "CPU"}).withID("cpu"),
	}
	mem := []chartLine{{hostKey(host, "mem"), "RAM"}}
	if m.SwapTotal > 0 {
		mem = append(mem, chartLine{hostKey(host, "swap"), "Swap"})
	}
	charts = append(charts, newChart(i18n.T("Memory", "Memoria"), "bytes", mem...).withID("mem"))
	var net []chartLine
	for _, n := range m.Net[:min(len(m.Net), maxLines/2)] {
		net = append(net, chartLine{hostKey(host, "net/"+n.Name+"/rx"), n.Name + i18n.T(" receives", " recibe")}, chartLine{hostKey(host, "net/"+n.Name+"/tx"), n.Name + i18n.T(" sends", " envía")})
	}
	if len(net) > 0 {
		charts = append(charts, newChart(i18n.T("Network", "Red"), "rate", net...).withID("net"))
	}
	var disk []chartLine
	for _, d := range m.Disks[:min(len(m.Disks), maxLines/2)] {
		disk = append(disk, chartLine{hostKey(host, "disk/"+d.Name+"/r"), d.Name + i18n.T(" reads", " lee")}, chartLine{hostKey(host, "disk/"+d.Name+"/w"), d.Name + i18n.T(" writes", " escribe")})
	}
	if len(disk) > 0 {
		charts = append(charts, newChart(i18n.T("Disks", "Discos"), "rate", disk...).withID("disk"))
	}
	return append(charts, tempCharts(host, m.Temps)...)
}

// tempGroups son los grupos de sensores de temperatura, cada uno con su
// gráfico, en este orden. Un chip que no está en ninguno va a la placa.
var tempGroups = []struct {
	id, en, es string
	chips      []string
}{
	{"temp-cpu", "Processor", "Procesador", []string{"coretemp", "k10temp", "zenpower", "cpu_thermal", "cpu-thermal"}},
	{"temp-gpu", "Graphics card", "Placa de video", []string{"amdgpu", "nouveau", "radeon", "i915", "xe"}},
	{"temp-mem", "Memory", "Memoria", []string{"spd5118", "jc42"}},
	{"temp-disk", "Disks", "Discos", []string{"nvme", "drivetemp"}},
	{"temp-board", "Motherboard", "Placa madre", nil},
}

// tempCharts arma un gráfico de temperaturas por grupo de sensores
// (procesador, placa de video, memoria, discos, placa madre). Cada uno
// tiene como mucho maxLines líneas, una por color de la paleta: si hay
// más, van las más calientes. Las líneas van por nombre y no por
// temperatura, así cada sensor conserva su color.
func tempCharts(host string, temps []agent.TempValue) []chartSpec {
	group := func(chip string) int {
		for i, g := range tempGroups {
			if slices.Contains(g.chips, chip) {
				return i
			}
		}
		return len(tempGroups) - 1
	}
	byGroup := make([][]agent.TempValue, len(tempGroups))
	for _, t := range temps {
		g := group(t.Chip)
		byGroup[g] = append(byGroup[g], t)
	}
	var charts []chartSpec
	for i, ts := range byGroup {
		if len(ts) == 0 {
			continue
		}
		title := i18n.T("Temperatures · ", "Temperaturas · ") + i18n.T(tempGroups[i].en, tempGroups[i].es)
		if len(ts) > maxLines {
			hot := slices.Clone(ts)
			slices.SortStableFunc(hot, func(a, b agent.TempValue) int { return cmp.Compare(b.Celsius, a.Celsius) })
			title += fmt.Sprintf(i18n.T(" (the %d highest of %d)", " (las %d más altas de %d)"), maxLines, len(ts))
			ts = hot[:maxLines]
		}
		slices.SortStableFunc(ts, func(a, b agent.TempValue) int {
			return cmp.Or(cmp.Compare(a.Chip, b.Chip), natural(a.Label, b.Label))
		})
		oneChip := !slices.ContainsFunc(ts, func(t agent.TempValue) bool { return t.Chip != ts[0].Chip })
		var lines []chartLine
		for _, t := range ts {
			label := t.Chip + " · " + t.Label
			if oneChip {
				label = t.Label
			}
			lines = append(lines, chartLine{hostKey(host, "temp/"+t.Chip+"/"+t.Label), label})
		}
		charts = append(charts, newChart(title, "temp", lines...).withID(tempGroups[i].id))
	}
	return charts
}

func fsRows(host string, fs []agent.FSUsage) ([]fsRow, *chartSpec) {
	var rows []fsRow
	var lines []chartLine
	for _, f := range fs {
		p := pct(float64(f.Used), float64(f.Total))
		rows = append(rows, fsRow{Mount: f.Mount, Device: f.Device, FSType: f.FSType,
			Used: humanBytes(float64(f.Used)), Total: humanBytes(float64(f.Total)), Pct: p, PctText: fmtPct(p), Warn: p >= 90,
			Virtual: f.Virtual, diskSize: f.DiskSize})
		lines = append(lines, chartLine{hostKey(host, "fs/"+f.Mount), f.Mount})
	}
	if len(lines) == 0 {
		return rows, nil
	}
	c := newChart(i18n.T("Used space", "Espacio usado"), "bytes", lines...).withID("fs")
	return rows, &c
}

func smartRows(disks []agent.SMARTDisk) []smartRow {
	var out []smartRow
	for _, d := range disks {
		r := smartRow{Device: d.Device, Model: d.Model, Serial: d.Serial, Note: d.Note, State: StateUnknown, Verdict: i18n.T("no data", "sin dato")}
		if d.Passed != nil {
			if *d.Passed {
				r.State, r.Verdict = StateUp, i18n.T("passed", "pasó")
			} else {
				r.State, r.Verdict = StateDown, i18n.T("failed", "falló")
			}
		}
		r.TempC = d.TempC
		if d.Size > 0 {
			r.Size = humanBytes(float64(d.Size))
		}
		if d.Guest != "" {
			r.GivenTo = i18n.T("whole to ", "entero a ") + d.Guest
		}
		if d.TempC != nil {
			r.Temp = fmt.Sprintf("%.0f °C", *d.TempC)
		}
		if d.PowerOnHours != nil {
			r.Hours = ago(time.Duration(*d.PowerOnHours)*time.Hour) + i18n.T(" powered on", " encendido")
		}
		var bad []string
		add := func(label string, v *int64) {
			if v != nil && *v > 0 {
				bad = append(bad, fmt.Sprintf("%d %s", *v, label))
			}
		}
		add(i18n.T("reallocated", "reasignados"), d.Reallocated)
		add(i18n.T("pending", "pendientes"), d.Pending)
		add(i18n.T("uncorrectable", "incorregibles"), d.Uncorrectable)
		if len(bad) > 0 {
			r.Sectors = strings.Join(bad, " · ")
			if r.State == StateUp {
				r.State = StateDegraded
			}
			r.Sectors = i18n.T("sectors: ", "sectores ") + r.Sectors
		} else if d.Reallocated != nil || d.Uncorrectable != nil {
			r.Sectors = i18n.T("no bad sectors", "sin sectores malos")
		}
		out = append(out, r)
	}
	return out
}

func guestRows(host string, guests []agent.Guest, shown map[string]bool) ([]guestRow, []chartSpec) {
	var rows []guestRow
	var cpu, mem []chartLine
	for _, g := range guests {
		d := Discovered{Host: host, Kind: g.Kind, Name: fmt.Sprint(g.VMID)}
		r := guestRow{Kind: foundKindLabel(g.Kind), Name: g.Name, VMID: g.VMID, Status: g.Status, Icon: kindIcon(g.Kind), Href: servicePath(d.Key()), Key: d.Key()}
		switch g.Status {
		case "running":
			r.State, r.Status = StateUp, i18n.T("Running", "Encendida")
			r.CPU = fmtPct(g.CPU)
			r.Mem = humanBytes(float64(g.Mem)) + i18n.T(" of ", " de ") + humanBytes(float64(g.MaxMem))
			r.MemPct = pct(float64(g.Mem), float64(g.MaxMem))
		case "stopped":
			r.State, r.Status = StateDown, i18n.T("Off", "Apagada")
		default:
			r.State = StateDegraded
		}
		rows = append(rows, r)
		label := fmt.Sprintf("%d %s", g.VMID, g.Name)
		cpu = append(cpu, chartLine{guestKey(host, g.VMID, "cpu"), label})
		mem = append(mem, chartLine{guestKey(host, g.VMID, "mem"), label})
	}
	if len(rows) == 0 {
		return nil, nil
	}
	c := newChart(i18n.T("LXC and VM CPU (of their cores)", "CPU de LXC y VMs (de sus núcleos)"), "pct", cpu...).withID("guests-cpu")
	m := newChart(i18n.T("LXC and VM RAM", "RAM de LXC y VMs"), "bytes", mem...).withID("guests-mem")
	m.Stack = true
	return rows, []chartSpec{c, m}
}

// topStacks junta los contenedores de un host por stack de compose (un
// contenedor sin stack va solo) y devuelve los que más memoria usan, con la
// suma de sus contenedores, y cuántos más hay.
func topStacks(host string, cs []agent.ContainerStats, svcs map[string]catalog.Service) ([]stackUse, int) {
	var out []stackUse
	byProject := map[string]int{} // proyecto → índice en out
	for _, c := range cs {
		svc, known := svcs[c.ID]
		u := containerUse{Name: c.Name, cpu: c.CPU, mem: float64(c.Mem), rx: c.NetRx, tx: c.NetTx}
		if known {
			u.Href = servicePath(svc.ID)
		}
		if !known || svc.Project == "" {
			out = append(out, stackUse{containerUse: u, Icon: "deployed_code", hint: iconHint{hints: []string{c.Name}}})
			if known {
				last := &out[len(out)-1]
				last.Name, last.key, last.hint = svc.Name, serviceKey(svc.ID), serviceHint(svc)
			}
			continue
		}
		i, ok := byProject[svc.Project]
		if !ok {
			i = len(out)
			byProject[svc.Project] = i
			out = append(out, stackUse{
				containerUse: containerUse{Name: svc.Project, Href: stackPath(host, svc.Project)},
				Icon:         "stacks", key: stackKey(host, svc.Project), hint: iconHint{hints: []string{svc.Project}},
			})
		}
		g := &out[i]
		g.Members = append(g.Members, u)
		g.cpu, g.mem, g.rx, g.tx = g.cpu+u.cpu, g.mem+u.mem, g.rx+u.rx, g.tx+u.tx
	}
	for i := range out {
		g := &out[i]
		// Un stack de un solo contenedor es una fila común, con el link
		// a su servicio.
		if len(g.Members) == 1 {
			g.Href, g.Members = g.Members[0].Href, nil
		}
		slices.SortFunc(g.Members, byMem)
		for j := range g.Members {
			g.Members[j].format()
		}
		g.format()
	}
	slices.SortFunc(out, func(a, b stackUse) int { return byMem(a.containerUse, b.containerUse) })
	if len(out) > maxContainerRows {
		return out[:maxContainerRows], len(out) - maxContainerRows
	}
	return out, 0
}

func byMem(a, b containerUse) int {
	return cmp.Or(cmp.Compare(b.mem, a.mem), cmp.Compare(a.Name, b.Name))
}

func (u *containerUse) format() {
	u.CPU, u.Mem, u.NetRx, u.NetTx = fmtPct(u.cpu), humanBytes(u.mem), fmtRate(u.rx), fmtRate(u.tx)
}

// serviceCharts son los gráficos de la pestaña Métricas de un servicio:
// uno por métrica, con una línea por réplica.
func serviceCharts(svc catalog.Service) []chartSpec {
	if len(svc.Containers) == 0 {
		return nil
	}
	lines := func(metric string, suffix string) []chartLine {
		var ls []chartLine
		for _, c := range svc.Containers {
			ls = append(ls, chartLine{containerKey(c.Host, c.Name, metric), c.Name + suffix})
		}
		return ls
	}
	net := append(lines("rx", i18n.T(" receives", " recibe")), lines("tx", i18n.T(" sends", " envía"))...)
	disk := append(lines("r", i18n.T(" reads", " lee")), lines("w", i18n.T(" writes", " escribe"))...)
	return []chartSpec{
		newChart(i18n.T("CPU (100 % is one core)", "CPU (100 % es un núcleo)"), "cores", lines("cpu", "")...),
		newChart(i18n.T("Memory", "Memoria"), "bytes", lines("mem", "")...),
		newChart(i18n.T("Network", "Red"), "rate", net...),
		newChart(i18n.T("Disk", "Disco"), "rate", disk...),
	}
}

// natural compara dos nombres con los números por su valor: "Core 2" va
// antes que "Core 10".
func natural(a, b string) int {
	for a != "" && b != "" {
		na, ra := leadingNumber(a)
		nb, rb := leadingNumber(b)
		if na >= 0 && nb >= 0 {
			if c := cmp.Compare(na, nb); c != 0 {
				return c
			}
			a, b = ra, rb
			continue
		}
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

// leadingNumber da el número con que empieza s y el resto; -1 si no
// empieza con un dígito.
func leadingNumber(s string) (int, string) {
	i := 0
	for i < len(s) && i < 9 && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return -1, s
	}
	n, _ := strconv.Atoi(s[:i])
	return n, s[i:]
}
