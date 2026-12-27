package hub

import (
	"context"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"iter"
	"log/slog"
	"maps"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
	"github.com/ImJustDoingMyPart/maestro/internal/journal"
	"github.com/ImJustDoingMyPart/maestro/internal/selfid"
)

// agentClient es lo que el hub necesita de un agent. Lo cumple
// *agent.Client; los tests pasan uno falso.
type agentClient interface {
	Containers(ctx context.Context) ([]agent.Container, error)
	Logs(ctx context.Context, id string, opts agent.LogOptions) (iter.Seq2[agent.LogLine, error], error)
	StackFiles(ctx context.Context, project string) (agent.StackFiles, error)
	CheckStackFile(ctx context.Context, project, name, content string) (agent.CheckResult, error)
	WriteStackFile(ctx context.Context, project, name, content, hash string) (agent.WriteResult, error)
	StackAction(ctx context.Context, project, action string) (iter.Seq2[agent.ActionEvent, error], error)
	System(ctx context.Context) (agent.System, error)
	Journal(ctx context.Context, units []string, n int, after string) (journal.Page, error)
	Stacks(ctx context.Context) ([]agent.StackInfo, error)
}

// HostStatus es cómo le fue al último pedido a un agent.
type HostStatus struct {
	Name   string    `json:"name"`
	OK     bool      `json:"ok"`
	Err    string    `json:"err"`    // vacío si OK
	LastOK time.Time `json:"lastOK"` // cero si nunca respondió
	// Personal viene de la config (ver config.Host).
	Personal bool `json:"personal"`
	// AgentDown: no respondió el agent, pero la máquina está prendida (ver
	// agent.MachineUp).
	AgentDown bool `json:"agentDown"`
	// Stale: el agent responde, pero su última muestra es vieja porque el
	// colector se trabó.
	Stale bool `json:"stale"`
}

// Fresh dice si los datos del host son de ahora.
func (h HostStatus) Fresh() bool { return h.OK && !h.Stale }

// staleAfter es cuánto puede pasar sin una muestra nueva (el agent toma una
// cada 15 s).
const staleAfter = time.Minute

// Discovered es algo que un agent encontró y que no va solo a la portada:
// una unidad o un timer de systemd, una LXC o una VM de Proxmox. Va a la
// bandeja de Descubiertos, de donde "Mostrar" lo pasa a la portada. Lo
// llenan los agents desde la etapa 7; hasta entonces la lista está vacía.
type Discovered struct {
	Host   string `json:"host"`
	Kind   string `json:"kind"`   // "unit", "timer", "lxc" o "vm"
	Name   string `json:"name"`   // nombre de la unidad o del timer, o VMID de la LXC o VM
	Label  string `json:"label"`  // lo que se muestra: el nombre de la unidad o de la LXC o VM
	State  State  `json:"state"`  // con la misma regla que el monitor (status.Evaluate)
	Reason string `json:"reason"` // motivo del estado; vacío si está arriba
	Detail string `json:"detail"` // descripción de la unidad, "corrió hace 3 horas", …
	// InFile es el ID del servicio de maestro.yaml que declara esta misma
	// unidad (host y unit); vacío si ninguno. Entonces la tarjeta es la
	// del archivo y la de la bandeja no se suma.
	InFile string `json:"inFile"`
}

// Key es la clave de la tarjeta: "found:<host>/<tipo>/<nombre>".
func (d Discovered) Key() string { return "found:" + d.Host + "/" + d.Kind + "/" + d.Name }

// Snapshot es la foto que muestra la portada.
type Snapshot struct {
	Services   []catalog.Service
	Discovered []Discovered
	Hosts      []HostStatus // ordenados por nombre
	// Systems es la última muestra de cada host que tiene colector (los
	// agents de antes de la etapa 7 no tienen). No se modifica: cada foto
	// trae un mapa nuevo.
	Systems map[string]agent.System
	At      time.Time // cero hasta la primera vuelta
}

// HostOK dice si el agent de host respondió en la última vuelta.
func (s Snapshot) HostOK(host string) bool {
	for _, h := range s.Hosts {
		if h.Name == host {
			return h.OK
		}
	}
	return false
}

type hostState struct {
	status     HostStatus
	containers []agent.Container // los últimos que se conocen, aunque el agent haya dejado de responder
	system     *agent.System     // la última muestra; nil si el agent no tiene colector
	sampleAt   time.Time         // cuándo llegó esa muestra, en la hora del hub: la del agent puede estar corrida
	stacks     []agent.StackInfo // los stacks de su carpeta; nil si no la tiene
}

// Poller consulta a los agents cada intervalo y arma la lista de servicios.
type Poller struct {
	agents map[string]agentClient
	file   map[string]catalog.FileService
	ui     map[string]catalog.FileService // externos de la interfaz; protegido por mu
	shown  map[string]bool                // descubiertos que se muestran; protegido por mu
	// layout es lo del archivo que solo usa la portada (stacks: y
	// groups:). No cambia después de NewPoller.
	layout   fileLayout
	catalog  *catalog.Catalog
	interval time.Duration
	timeout  time.Duration
	// arranque es el margen después de Run en el que un agent que todavía
	// no respondió no cuenta como caído (el hub y los agents se levantan a
	// la vez y el agent puede tardar un poco más); en ese lapso se le
	// vuelve a preguntar cada reintento.
	arranque  time.Duration
	reintento time.Duration
	// gracia es cuánto se espera en cada vuelta a un host que ya no
	// respondía: apagado, tarda segundos en fallar y demoraría los datos
	// de todos.
	gracia time.Duration
	desde  time.Time // cuándo empezó Run; protegido por mu
	logger *slog.Logger
	now    func() time.Time
	// onPoll recibe cada foto nueva (el monitor). Se fija antes de Run.
	onPoll func(Snapshot)

	// Los pedidos en curso: uno por host como mucho. results tiene lugar
	// para todos, así ninguno queda bloqueado al terminar. inFlight y tried
	// (los que ya contestaron o fallaron alguna vez) son solo de poll.
	results  chan pollResult
	inFlight map[string]bool
	tried    map[string]bool

	mu    sync.RWMutex
	hosts map[string]*hostState
	snap  Snapshot
}

// NewPoller arma un poller con un cliente por host de la config.
func NewPoller(cfg *config.Config, logger *slog.Logger) *Poller {
	agents := make(map[string]agentClient, len(cfg.Hosts))
	for name, h := range cfg.Hosts {
		agents[name] = agent.NewClient(h.Agent, h.Token, h.CertSHA256)
	}
	p := newPoller(agents, cfg.FileServices(), logger)
	p.layout = fileLayout{Stacks: cfg.Stacks, Groups: cfg.Groups}
	for name, h := range cfg.Hosts {
		p.hosts[name].status.Personal = h.Personal
	}
	return p
}

// fileLayout es lo de maestro.yaml que solo usa la portada.
type fileLayout struct {
	Stacks map[string]config.Stack // por "<host>/<proyecto>"
	Groups []string                // orden de los grupos; vacío si no lo fija
}

// FileLayout da las secciones stacks: y groups: del archivo.
func (p *Poller) FileLayout() fileLayout { return p.layout }

func newPoller(agents map[string]agentClient, file map[string]catalog.FileService, logger *slog.Logger) *Poller {
	p := &Poller{
		agents:    agents,
		file:      file,
		catalog:   catalog.New(logger),
		interval:  15 * time.Second,
		timeout:   10 * time.Second,
		arranque:  30 * time.Second,
		reintento: 2 * time.Second,
		gracia:    time.Second,
		results:   make(chan pollResult, len(agents)),
		inFlight:  make(map[string]bool, len(agents)),
		tried:     make(map[string]bool, len(agents)),
		logger:    logger,
		now:       time.Now,
		hosts:     make(map[string]*hostState, len(agents)),
	}
	for name := range agents {
		p.hosts[name] = &hostState{status: HostStatus{Name: name}}
	}
	return p
}

// Logs abre los logs de un contenedor pidiéndoselos al agent de su host.
func (p *Poller) Logs(ctx context.Context, host, containerID string, opts agent.LogOptions) (iter.Seq2[agent.LogLine, error], error) {
	a, ok := p.agents[host] // el mapa no cambia después de newPoller: se lee sin lock
	if !ok {
		return nil, fmt.Errorf(i18n.T("host %q has no agent", "el host %q no tiene agent"), host)
	}
	return a.Logs(ctx, containerID, opts)
}

// Journal pide el journal de unas unidades al agent de host.
func (p *Poller) Journal(ctx context.Context, host string, units []string, n int, after string) (journal.Page, error) {
	a, err := p.agent(host)
	if err != nil {
		return journal.Page{}, err
	}
	return a.Journal(ctx, units, n, after)
}

// errNoAgent es un host que no está en la config.
var errNoAgent = i18n.NewError("the host has no agent", "el host no tiene agent")

func (p *Poller) agent(host string) (agentClient, error) {
	a, ok := p.agents[host]
	if !ok {
		return nil, fmt.Errorf("%w: %q", errNoAgent, host)
	}
	return a, nil
}

// StackFiles lee los archivos de un stack del host.
func (p *Poller) StackFiles(ctx context.Context, host, project string) (agent.StackFiles, error) {
	a, err := p.agent(host)
	if err != nil {
		return agent.StackFiles{}, err
	}
	return a.StackFiles(ctx, project)
}

// CheckStackFile valida un archivo de un stack del host sin escribirlo.
func (p *Poller) CheckStackFile(ctx context.Context, host, project, name, content string) (agent.CheckResult, error) {
	a, err := p.agent(host)
	if err != nil {
		return agent.CheckResult{}, err
	}
	return a.CheckStackFile(ctx, project, name, content)
}

// WriteStackFile escribe un archivo de un stack del host.
func (p *Poller) WriteStackFile(ctx context.Context, host, project, name, content, hash string) (agent.WriteResult, error) {
	a, err := p.agent(host)
	if err != nil {
		return agent.WriteResult{}, err
	}
	return a.WriteStackFile(ctx, project, name, content, hash)
}

// StackAction corre una acción de compose en un stack del host.
func (p *Poller) StackAction(ctx context.Context, host, project, action string) (iter.Seq2[agent.ActionEvent, error], error) {
	a, err := p.agent(host)
	if err != nil {
		return nil, err
	}
	return a.StackAction(ctx, project, action)
}

// Snapshot devuelve la última foto. Se puede llamar desde cualquier goroutine.
func (p *Poller) Snapshot() Snapshot {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.snap
}

// Run consulta enseguida y después cada intervalo, hasta que se cancele
// ctx. Al arrancar, mientras algún agent no respondió nunca, reintenta
// antes (ver arranque).
func (p *Poller) Run(ctx context.Context) {
	p.mu.Lock()
	p.desde = p.now()
	p.mu.Unlock()
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		p.safePoll(ctx)
		var pronto <-chan time.Time
		if p.esperandoArranque() {
			pronto = time.After(p.reintento)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-pronto:
		}
	}
}

// esperandoArranque dice si sigue el margen de arranque y algún agent
// todavía no respondió nunca.
func (p *Poller) esperandoArranque() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.desde.IsZero() || p.now().Sub(p.desde) >= p.arranque {
		return false
	}
	for _, h := range p.hosts {
		if h.status.LastOK.IsZero() {
			return true
		}
	}
	return false
}

// safePoll corre una vuelta con recover: un pánico en una vuelta se registra
// y la siguiente vuelve a intentar, en vez de tirar abajo el hub entero.
func (p *Poller) safePoll(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("panic in the poller", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	p.poll(ctx)
	if p.onPoll != nil {
		p.onPoll(p.Snapshot())
	}
}

// pollResult es lo que contestó un agent en una vuelta.
type pollResult struct {
	host   string
	cs     []agent.Container
	err    error
	sys    *agent.System
	sysErr error
	stacks []agent.StackInfo
	stErr  error
}

// poll pide los contenedores a todos los agents a la vez y rearma la foto.
// Espera a los que venían respondiendo y a los nuevos; a los demás, hasta
// gracia: su pedido sigue en curso y lo que conteste entra en la vuelta
// siguiente. Lo llama una sola goroutine.
func (p *Poller) poll(ctx context.Context) {
	var got []pollResult
	take := func(r pollResult) {
		delete(p.inFlight, r.host)
		p.tried[r.host] = true
		got = append(got, r)
	}
	// Lo que llegó entre dos vueltas.
	for len(p.results) > 0 {
		take(<-p.results)
	}

	waiting := map[string]bool{} // los que se esperan sin límite propio
	p.mu.RLock()
	for name, h := range p.hosts {
		waiting[name] = h.status.OK || !p.tried[name]
	}
	p.mu.RUnlock()
	for _, r := range got {
		waiting[r.host] = r.err == nil
	}
	pending := 0
	for name := range p.agents {
		if waiting[name] {
			pending++
		}
	}

	for name, a := range p.agents {
		if !p.inFlight[name] {
			p.inFlight[name] = true
			go p.query(ctx, name, a)
		}
	}
	grace := time.NewTimer(p.gracia)
	defer grace.Stop()
	late := grace.C
	for len(p.inFlight) > 0 && (pending > 0 || late != nil) {
		select {
		case r := <-p.results:
			if waiting[r.host] {
				pending--
			}
			take(r)
		case <-late:
			late = nil
		}
	}

	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range got {
		h := p.hosts[r.host]
		wasFailing := h.status.Err != ""
		if r.err != nil {
			// Al arrancar, uno que todavía no respondió nunca no está
			// caído: se le vuelve a preguntar enseguida (ver Run).
			if h.status.LastOK.IsZero() && !p.desde.IsZero() && now.Sub(p.desde) < p.arranque {
				continue
			}
			// Se avisa al cambiar de estado, no en cada vuelta.
			if !wasFailing {
				p.logger.Warn("agent not responding", "host", r.host, "err", r.err)
			}
			h.status.OK, h.status.Err, h.status.Stale = false, r.err.Error(), false
			h.status.AgentDown = agent.MachineUp(r.err)
			continue // se quedan los contenedores de la vuelta anterior
		}
		if wasFailing {
			p.logger.Info("agent responding again", "host", r.host)
		}
		h.status = HostStatus{Name: r.host, OK: true, LastOK: now, Personal: h.status.Personal}
		h.containers = r.cs
		switch {
		case r.sys != nil:
			// Se compara con distinto y no con posterior: la hora de una
			// máquina puede ir para atrás.
			if h.system == nil || !r.sys.At.Equal(h.system.At) {
				h.sampleAt = now
			}
			h.system = r.sys
		case isNotImplemented(r.sysErr):
			h.system = nil // un agent viejo, sin /v1/system
		default:
			p.logger.Debug("host sample", "host", r.host, "err", r.sysErr)
		}
		switch {
		case r.stErr == nil:
			h.stacks = r.stacks
		case isNotImplemented(r.stErr):
			h.stacks = nil // sin --stacks-dir, o un agent viejo
		default:
			p.logger.Debug("host stacks", "host", r.host, "err", r.stErr)
		}
	}

	p.rebuildLocked(now)
}

// query consulta a un agent y deja lo que contestó en results.
func (p *Poller) query(ctx context.Context, name string, a agentClient) {
	res := pollResult{host: name}
	// recover solo atrapa pánicos de su propia goroutine: el de safePoll no
	// ve los de acá, y un pánico sin atrapar en cualquier goroutine termina
	// el proceso. Por eso cada una tiene el suyo y lo convierte en un error
	// de ese host.
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("panic while querying an agent", "host", name, "panic", r, "stack", string(debug.Stack()))
			res.err = fmt.Errorf("panic: %v", r)
		}
		p.results <- res
	}()
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	res.cs, res.err = a.Containers(ctx)
	if res.err != nil {
		return
	}
	sys, err := a.System(ctx)
	res.sysErr = err
	if err == nil {
		res.sys = &sys
	}
	res.stacks, res.stErr = a.Stacks(ctx)
}

// rebuildLocked rearma la foto con los últimos contenedores de cada host,
// sin pedirles nada a los agents. Se llama con mu tomado.
func (p *Poller) rebuildLocked(at time.Time) {
	var all []catalog.Container
	var found []Discovered
	hosts := make([]HostStatus, 0, len(p.hosts))
	systems := map[string]agent.System{}
	for _, name := range slices.Sorted(maps.Keys(p.hosts)) {
		h := p.hosts[name]
		h.status.Stale = h.status.OK && h.system != nil && at.Sub(h.sampleAt) > staleAfter
		hosts = append(hosts, h.status)
		if h.system != nil {
			systems[name] = *h.system
			found = append(found, discoveredFrom(name, *h.system, h.status.OK, at)...)
		}
		for _, c := range h.containers {
			all = append(all, catalog.Container{
				Host: name, ID: c.ID, Name: c.Name, Image: c.Image,
				State: c.State, Health: c.Health, Restarts: c.Restarts,
				ExitCode: c.ExitCode, StartedAt: c.StartedAt, Labels: c.Labels,
				LastExitCode: c.LastExitCode, LastExitAt: c.LastExitAt, LastExitRequested: c.LastExitRequested,
				Error: c.Error, OOMKilled: c.OOMKilled, RestartPolicy: c.RestartPolicy, Self: c.Self || (c.ID != "" && c.ID == selfid.ID()),
			})
		}
	}
	file := p.file
	if len(p.ui) > 0 {
		// El archivo gana: un externo de la interfaz con una clave que
		// también está en el archivo no cuenta.
		file = maps.Clone(p.file)
		if file == nil {
			file = map[string]catalog.FileService{}
		}
		for k, fs := range p.ui {
			if _, ok := file[k]; !ok {
				fs.FromUI = true
				file[k] = fs
			}
		}
	}
	services := p.catalog.BuildWithDown(all, file, p.downLocked())
	declared := declaredUnits(services)
	for i, d := range found {
		found[i].InFile = declared[d.Host+"/"+d.Name]
		if p.shown[d.Key()] && found[i].InFile == "" {
			services = append(services, foundService(d))
		}
	}
	p.snap = Snapshot{Services: services, Discovered: found, Hosts: hosts, Systems: systems, At: at}
}

// downLocked son los servicios de los stacks bajados: los de la carpeta de
// stacks de cada host que no tienen ningún contenedor ahí (con contenedores
// detenidos no es bajado: es detenido). Con mu tomado.
func (p *Poller) downLocked() []catalog.DownService {
	var out []catalog.DownService
	for _, name := range slices.Sorted(maps.Keys(p.hosts)) {
		h := p.hosts[name]
		if len(h.stacks) == 0 {
			continue
		}
		running := map[string]bool{}
		for _, c := range h.containers {
			if proj := c.Labels["com.docker.compose.project"]; proj != "" {
				running[proj] = true
			}
		}
		for _, st := range h.stacks {
			if running[st.Project] {
				continue
			}
			// Sin poder leer el compose no se sabe qué servicios tiene:
			// va una tarjeta con el nombre del stack, para que no
			// desaparezca.
			if len(st.Services) == 0 && st.Err != "" {
				out = append(out, catalog.DownService{Host: name, Project: st.Project, Service: st.Project, Err: st.Err})
				continue
			}
			for _, svc := range st.Services {
				out = append(out, catalog.DownService{Host: name, Project: st.Project, Service: svc.Name, Labels: svc.Labels})
			}
		}
	}
	return out
}

// SetShown cambia qué descubiertos se muestran (pasan a ser servicios) y
// rearma la foto enseguida, como SetUIServices.
func (p *Poller) SetShown(shown map[string]bool) {
	p.mu.Lock()
	p.shown = shown
	p.rebuildLocked(p.snap.At)
	snap := p.snap
	p.mu.Unlock()
	if p.onPoll != nil {
		p.onPoll(snap)
	}
}

// isNotImplemented dice si el agent contestó que no tiene la ruta (404 de
// un agent viejo, 501 de uno sin colector).
func isNotImplemented(err error) bool {
	return agent.IsStatus(err, http.StatusNotFound) || agent.IsStatus(err, http.StatusNotImplemented)
}

// SetUIServices cambia los servicios externos creados desde la interfaz y
// rearma la foto enseguida (también el monitor, que arranca o para sus
// checks), sin esperar la próxima vuelta.
func (p *Poller) SetUIServices(ui map[string]catalog.FileService) {
	p.mu.Lock()
	p.ui = ui
	p.rebuildLocked(p.snap.At)
	snap := p.snap
	p.mu.Unlock()
	if p.onPoll != nil {
		p.onPoll(snap)
	}
}

// FileKeys dice qué claves de servicio declara el archivo.
func (p *Poller) FileKeys() map[string]bool {
	out := make(map[string]bool, len(p.file))
	for k := range p.file { // p.file no cambia después de newPoller
		out[k] = true
	}
	return out
}

// describe es el texto chico de la tarjeta: la descripción declarada o, si no
// hay, de dónde sale el servicio.
func describe(svc catalog.Service) string {
	if svc.Description != "" {
		return svc.Description
	}
	switch svc.Source {
	case catalog.SourceCompose, catalog.SourceContainer:
		if len(svc.Containers) > 1 {
			return fmt.Sprintf(i18n.T("%s · %d replicas", "%s · %d réplicas"), shortImage(svc.Containers[0].Image), len(svc.Containers))
		}
		if len(svc.Containers) == 1 {
			return shortImage(svc.Containers[0].Image)
		}
	case catalog.SourceSystemd:
		return svc.Unit
	}
	return ""
}

// shortImage saca el digest de una imagen para mostrarla:
// "valkey/valkey:9@sha256:c123…" → "valkey/valkey:9", y una imagen que es
// solo un digest ("sha256:860aeb…", sin nombre) → "sha256:860aeb5d63ce".
func shortImage(image string) string {
	if name, _, found := strings.Cut(image, "@sha256:"); found {
		return name
	}
	if digest, found := strings.CutPrefix(image, "sha256:"); found && len(digest) > 12 {
		return "sha256:" + digest[:12]
	}
	return image
}

// sourceIcon es el ícono genérico de cada fuente, para cuando no hay logo
// (ver logos.go).
func sourceIcon(src catalog.Source) string {
	switch src {
	case catalog.SourceSystemd:
		return "settings"
	case catalog.SourceExternal:
		return "public"
	case catalog.SourceGuest:
		return guestIcon
	default:
		return "deployed_code"
	}
}
