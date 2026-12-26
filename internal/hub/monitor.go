package hub

import (
	"context"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/checks"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

const (
	// keepRaw es cuánto se guardan los resultados crudos de los checks;
	// después quedan los resúmenes por hora.
	keepRaw = 7 * 24 * time.Hour
	// keepHourly es cuánto se guardan los resúmenes por hora.
	keepHourly = 365 * 24 * time.Hour
	// compactEvery es cada cuánto se compacta.
	compactEvery = time.Hour
	// storeTimeout acota cada escritura en la base.
	storeTimeout = 5 * time.Second
)

// checkState es lo acumulado de un check: lo que status necesita, más el
// último resultado para mostrar.
type checkState struct {
	results    int
	failures   int
	last       checks.Result
	certExpiry time.Time // del último resultado bueno
}

// containerSeen es lo que se recuerda de un contenedor entre vueltas para
// ver si reinició.
type containerSeen struct {
	startedAt time.Time
	// up es si en la última vuelta corría o estaba en "restarting": un
	// arranque nuevo después de eso es un reinicio; después de "exited" es
	// alguien que lo volvió a levantar.
	up bool
	// lastExit es el exit code visto en "restarting" desde el último
	// arranque. Docker lo borra al arrancar, así que solo se conoce si el
	// hub llegó a ver ese estado.
	lastExit    *int
	restartedAt time.Time // cero si el hub no lo vio reiniciar
	restartExit *int
}

// Monitor junta los checks, el estado de los contenedores y los eventos.
// Recibe cada foto del poller (Update) y cada resultado de un check, guarda
// los resultados y los cambios de estado en la base y responde el estado
// actual de cada servicio.
type Monitor struct {
	store  *store.Store
	runner *checks.Runner
	params status.Params
	logger *slog.Logger
	now    func() time.Time
	// notify recibe cada cambio de estado guardado (el que avisa a
	// Telegram); nil si no hay a quién avisar. Se llama con mu tomado: no
	// puede bloquear. Se fija antes de la primera Update.
	notify func(catalog.Service, store.StateEvent)

	mu         sync.Mutex
	services   map[string]catalog.Service
	hostOK     map[string]bool
	systems    map[string]agent.System // última muestra de cada host (unidades, LXC)
	checks     map[checks.Key]*checkState
	containers map[string]*containerSeen // por ID de contenedor
	current    map[string]status.Status  // último estado calculado
	recorded   map[string]status.Status  // último estado guardado como evento
	subs       map[string]map[chan store.StateEvent]struct{}
	onDemand   map[string]bool // lo puesto desde la interfaz (onDemandOn)
	// off son los servicios que pueden estar apagados y lo están, según la
	// última vez que su host contestó: sus checks no dicen nada.
	off map[string]bool
}

// NewMonitor arma el monitor y lee de la base lo que hace falta para seguir
// donde quedó: las últimas fallas de cada check y el último estado guardado
// de cada servicio. Los checks corren hasta que se cancele ctx.
func NewMonitor(ctx context.Context, st *store.Store, logger *slog.Logger) (*Monitor, error) {
	m := &Monitor{
		store:      st,
		params:     status.DefaultParams,
		logger:     logger,
		now:        time.Now,
		services:   map[string]catalog.Service{},
		hostOK:     map[string]bool{},
		checks:     map[checks.Key]*checkState{},
		containers: map[string]*containerSeen{},
		current:    map[string]status.Status{},
		recorded:   map[string]status.Status{},
		subs:       map[string]map[chan store.StateEvent]struct{}{},
		off:        map[string]bool{},
	}

	// Con los últimos FailThreshold resultados alcanza para saber si un
	// check está caído; uno más para que el conteo no se corte justo ahí.
	latest, err := st.LatestCheckResults(ctx, m.params.FailThreshold+1)
	if err != nil {
		return nil, err
	}
	// Vienen del más nuevo al más viejo dentro de cada check.
	for _, r := range latest {
		k := checks.Key{Service: r.Service, Kind: catalog.CheckKind(r.Kind)}
		cs := m.checks[k]
		if cs == nil {
			cs = &checkState{last: fromStored(r), failures: -1}
			m.checks[k] = cs
		}
		cs.results++
		if r.OK {
			if cs.failures < 0 {
				cs.failures = cs.results - 1
			}
			if cs.certExpiry.IsZero() {
				cs.certExpiry = r.CertExpiry
			}
		}
	}
	for _, cs := range m.checks {
		if cs.failures < 0 { // ninguno bueno entre los leídos
			cs.failures = cs.results
		}
	}

	events, err := st.LastStateEvents(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		m.recorded[e.Service] = recordedStatus(e)
	}

	m.runner = checks.NewRunner(ctx, checks.Options{
		Sink:   m.onResult,
		Logger: logger,
		LastPush: func(k checks.Key) time.Time {
			ctx, cancel := context.WithTimeout(ctx, storeTimeout)
			defer cancel()
			at, err := st.LastOK(ctx, k.Service, string(k.Kind))
			if err != nil {
				logger.Warn("reading the last push", "service", k.Service, "err", err)
			}
			return at
		},
	})
	return m, nil
}

// recordedStatus pasa un evento guardado al Status con el que se compara el
// próximo. Un evento a Up guarda "arriba" o "volvió a responder" como
// motivo, pero un Status Up no tiene motivos: si se lo dejara, el próximo
// Up (sin motivo) parecería distinto.
func recordedStatus(e store.StateEvent) status.Status {
	s := status.Status{State: status.State(e.To)}
	if s.State != status.Up {
		s.Reasons = []string{e.Reason}
	}
	return s
}

func fromStored(r store.CheckResult) checks.Result {
	return checks.Result{
		Key: checks.Key{Service: r.Service, Kind: catalog.CheckKind(r.Kind)},
		At:  r.At, OK: r.OK, Latency: r.Latency, Detail: r.Detail, CertExpiry: r.CertExpiry,
	}
}

// Run compacta la base cada hora hasta que se cancele ctx, y al salir
// espera a que terminen los checks.
func (m *Monitor) Run(ctx context.Context) {
	defer m.runner.Wait()
	m.compact(ctx)
	ticker := time.NewTicker(compactEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.compact(ctx)
		}
	}
}

func (m *Monitor) compact(ctx context.Context) {
	defer m.recoverLog("compactar")
	now := m.now()
	n, err := m.store.Compact(ctx, now.Add(-keepRaw), now.Add(-keepHourly))
	if err != nil {
		m.logger.Error("compacting results", "err", err)
		return
	}
	if n > 0 {
		m.logger.Info("results compacted", "rows", n)
	}
}

// Push registra la llamada de un script; down y msg son el status=down y
// el msg de Uptime Kuma (el script avisa que falló). Dice si el token es de
// algún check.
func (m *Monitor) Push(token string, down bool, msg string) bool {
	return m.runner.Push(token, checks.Ping{At: m.now(), Down: down, Msg: msg})
}

// Update recibe una foto nueva del poller: actualiza los servicios, los
// checks que corren y el estado de todos.
func (m *Monitor) Update(snap Snapshot) {
	defer m.recoverLog("updating state")
	var specs []checks.Spec
	onDemand := m.loadOnDemand()

	m.mu.Lock()
	m.onDemand = onDemand
	m.services = make(map[string]catalog.Service, len(snap.Services))
	seen := make(map[string]bool)
	for _, svc := range snap.Services {
		m.services[svc.ID] = svc
		for _, c := range svc.Checks {
			specs = append(specs, checks.Spec{Service: svc.ID, Check: c})
		}
		for _, c := range svc.Containers {
			seen[c.ID] = true
			m.trackContainer(c, snap.HostOK(c.Host))
		}
	}
	for id := range m.containers {
		if !seen[id] {
			delete(m.containers, id)
		}
	}
	for _, h := range snap.Hosts {
		m.hostOK[h.Name] = h.OK
	}
	m.systems = snap.Systems
	for id := range m.current {
		if _, ok := m.services[id]; !ok {
			delete(m.current, id)
		}
	}
	for id := range m.off {
		if _, ok := m.services[id]; !ok {
			delete(m.off, id)
		}
	}
	for id := range m.services {
		m.evaluate(id)
	}
	m.mu.Unlock()

	m.runner.Sync(specs) // fuera del lock: Sync no llama de vuelta, pero no hace falta tenerlo
}

// loadOnDemand lee qué servicios pueden estar apagados según la interfaz. Si
// la base falla, sigue lo que había.
func (m *Monitor) loadOnDemand() map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	v, err := m.store.OnDemand(ctx)
	if err != nil {
		m.logger.Error("reading on demand services", "err", err)
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.onDemand
	}
	return v
}

// ReloadOnDemand aplica ya un cambio hecho desde la interfaz, sin esperar la
// próxima vuelta.
func (m *Monitor) ReloadOnDemand() {
	v := m.loadOnDemand()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onDemand = v
	for id := range m.services {
		m.evaluate(id)
	}
}

// bootGrace es cuánto tarda, como mucho, en contestar un servicio que se
// prende seguido (OnDemand): hasta ahí, un check que falla no dice nada.
const bootGrace = 2 * time.Minute

// booting dice si un servicio que puede estar apagado se prendió recién. Se
// llama con mu tomado.
func (m *Monitor) booting(svc catalog.Service) bool {
	return onDemandOn(svc, m.onDemand) && slices.ContainsFunc(svc.Containers, func(c catalog.Container) bool {
		return m.now().Sub(c.StartedAt) < bootGrace
	})
}

// quickRestart es cuánto puede pasar entre que un contenedor termina y
// vuelve a arrancar para contarlo como reinicio sin haberlo visto caer (el
// hub recién arranca y no tiene la vuelta anterior).
const quickRestart = time.Minute

// trackContainer anota la hora de arranque y si reinició. Con el host sin
// responder los datos son viejos y no se tocan.
//
// Reinicio es una hora de arranque nueva en un contenedor que en la vuelta
// anterior estaba arriba (corriendo o en "restarting"); si estaba detenido,
// es alguien que lo levantó, no un reinicio. La primera vez que se ve un
// contenedor no hay vuelta anterior: cuenta como reinicio si el agent lo
// vio terminar menos de quickRestart antes de su arranque. Una salida que
// alguien pidió (docker stop o restart, compose restart, un despliegue,
// el apagado del server) no es un reinicio: el servicio no se degrada por
// eso. El exit code
// sale del evento "die" que vio el agent o, si no, del estado
// "restarting" que vio el hub.
func (m *Monitor) trackContainer(c catalog.Container, hostOK bool) {
	if !hostOK {
		return
	}
	up := c.State == "running" || c.State == "restarting"
	cs := m.containers[c.ID]
	if cs == nil {
		cs = &containerSeen{startedAt: c.StartedAt, up: up}
		m.containers[c.ID] = cs
		if c.State == "running" && c.LastExitCode != nil && !c.StartedAt.IsZero() &&
			!c.LastExitRequested && !c.LastExitAt.After(c.StartedAt) && c.StartedAt.Sub(c.LastExitAt) < quickRestart {
			code := *c.LastExitCode
			cs.restartedAt, cs.restartExit = c.StartedAt, &code
		}
		return
	}
	if c.State == "restarting" {
		code := c.ExitCode
		cs.lastExit = &code
	}
	if cs.up && !cs.startedAt.IsZero() && c.StartedAt.After(cs.startedAt) {
		exit := cs.lastExit
		seen := c.LastExitCode != nil && c.LastExitAt.After(cs.startedAt) && !c.LastExitAt.After(c.StartedAt)
		if seen {
			code := *c.LastExitCode
			exit = &code
		}
		if !seen || !c.LastExitRequested {
			cs.restartedAt, cs.restartExit = c.StartedAt, exit
		}
		cs.lastExit = nil
	}
	if c.StartedAt.After(cs.startedAt) {
		cs.startedAt = c.StartedAt
	}
	cs.up = up
}

// onResult guarda un resultado y recalcula el estado de su servicio. Lo
// llaman las goroutines de los checks.
func (m *Monitor) onResult(r checks.Result) {
	m.mu.Lock()
	svc := m.services[r.Service]
	skip := m.off[r.Service] || (!r.OK && m.booting(svc))
	m.mu.Unlock()
	if skip {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	if err := m.store.AddCheckResult(ctx, store.CheckResult{
		Service: r.Service, Kind: string(r.Kind), At: r.At, OK: r.OK,
		Latency: r.Latency, Detail: r.Detail, CertExpiry: r.CertExpiry,
	}); err != nil {
		m.logger.Error("saving a check result", "service", r.Service, "kind", r.Kind, "err", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	cs := m.checks[r.Key]
	if cs == nil {
		cs = &checkState{}
		m.checks[r.Key] = cs
	}
	cs.results++
	cs.last = r
	if r.OK {
		cs.failures = 0
		cs.certExpiry = r.CertExpiry
	} else {
		cs.failures++
	}
	// Uno que puede estar apagado se apaga entre dos vueltas: la falla de un
	// check espera a la próxima, que dice si el contenedor sigue ahí.
	if svc, ok := m.services[r.Service]; ok && (r.OK || !onDemandOn(svc, m.onDemand)) {
		m.evaluate(r.Service)
	}
}

// evaluate recalcula el estado de un servicio y, si cambió, guarda el
// evento y avisa a quien esté mirando. Se llama con m.mu tomado.
func (m *Monitor) evaluate(id string) {
	svc := m.services[id]
	svc.OnDemand = onDemandOn(svc, m.onDemand)
	in := buildInput(svc, m.hostOK[svc.Host], unitFor(svc, m.systems),
		func(containerID string) *containerSeen { return m.containers[containerID] },
		func(k checks.Key) *checkState { return m.checks[k] })

	now := m.now()
	next := status.Evaluate(in, now, m.params)
	if in.HostOK {
		m.off[id] = svc.OnDemand && next.State == status.Stopped
		if m.off[id] {
			// Al prenderse, los checks empiezan de cero.
			for _, c := range svc.Checks {
				delete(m.checks, checks.Key{Service: id, Kind: c.Kind})
			}
		}
	}
	m.current[id] = next
	ev, ok := status.Change(m.recorded[id], next)
	if !ok {
		return
	}
	m.recorded[id] = next

	e := store.StateEvent{Service: id, At: now, From: string(ev.From), To: string(ev.To), Reason: ev.Reason}
	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	evID, err := m.store.AddStateEvent(ctx, e)
	if err != nil {
		m.logger.Error("saving a state change", "service", id, "err", err)
	}
	e.ID = evID
	m.logger.Info("state change", "service", id, "from", ev.From, "to", ev.To, "reason", ev.Reason)
	if m.notify != nil {
		m.notify(svc, e)
	}
	for ch := range m.subs[id] {
		select {
		case ch <- e:
		default: // quien mira está atrasado: se pierde este, no se traba el monitor
		}
	}
}

// buildInput arma lo que status.Evaluate necesita de un servicio. unit es
// su unidad o invitado (nil si no sale de uno). restarted y check pueden
// ser nil (sin reinicios vistos, sin resultados).
func buildInput(svc catalog.Service, hostOK bool, unit *status.Unit, restarted func(containerID string) *containerSeen, check func(checks.Key) *checkState) status.Input {
	in := status.Input{
		FromContainers: svc.Source == catalog.SourceCompose || svc.Source == catalog.SourceContainer,
		HostOK:         hostOK,
		Unit:           unit,
		StackDown:      svc.StackDown,
		StackBroken:    svc.StackErr != "",
		OnDemand:       svc.OnDemand,
	}
	for _, c := range svc.Containers {
		sc := status.Container{Name: c.Name, State: c.State, Health: c.Health, ExitCode: c.ExitCode, Error: startError(c.Error),
			StopRequested: c.LastExitRequested && !c.LastExitAt.Before(c.StartedAt), OOMKilled: c.OOMKilled, RestartPolicy: c.RestartPolicy}
		if restarted != nil {
			if seen := restarted(c.ID); seen != nil {
				sc.RestartedAt, sc.RestartExit = seen.restartedAt, seen.restartExit
			}
		}
		in.Containers = append(in.Containers, sc)
	}
	for _, c := range svc.Checks {
		sc := status.Check{Kind: string(c.Kind)}
		if check != nil {
			if cs := check(checks.Key{Service: svc.ID, Kind: c.Kind}); cs != nil {
				sc.Results, sc.Failures, sc.Detail, sc.CertExpiry = cs.results, cs.failures, cs.last.Detail, cs.certExpiry
			}
		}
		in.Checks = append(in.Checks, sc)
	}
	return in
}

// startErrorMax acota el error de Docker en un motivo, que va a la portada y a
// Telegram.
const startErrorMax = 160

// startError deja del error de Docker lo que dice qué falló: los de red
// empiezan nombrando el endpoint y su ID, entre paréntesis. Puede repetir el
// comando del contenedor, así que va censurado y sin lo que cita, salvo una
// ruta o el nombre de un programa.
func startError(s string) string {
	if i := strings.LastIndex(s, "): "); i >= 0 {
		s = s[i+len("): "):]
	}
	var red redact.Redactor
	r := []rune(oneLine(hideQuoted(red.Text(s), true)))
	if len(r) > startErrorMax {
		return string(r[:startErrorMax]) + "…"
	}
	return string(r)
}

// Status es el estado actual de un servicio. Unknown con "sin datos
// todavía" si el monitor todavía no lo evaluó.
func (m *Monitor) Status(id string) status.Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.current[id]; ok {
		return s
	}
	return status.Status{State: status.Unknown, Reasons: []string{i18n.T("no data yet", "sin datos todavía")}}
}

// Recovered dice si un servicio está bien después de un comando que terminó
// en since, y si no, por qué. No alcanza con mirar Status: un reinicio de
// antes lo deja degradado diez minutos, igual que el último de los que venía
// haciendo cuando el cambio lo arregló (por eso solo cuentan los de los
// últimos verifyStable), y un check que pasó antes del cambio
// no dice nada de cómo quedó. Los push no cuentan, porque su próxima llamada
// puede tardar días, ni un certificado por vencer.
func (m *Monitor) Recovered(id string, since time.Time) (ok bool, reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	svc, found := m.services[id]
	if !found {
		return false, i18n.T("the service no longer exists", "el servicio ya no existe")
	}
	svc.OnDemand = onDemandOn(svc, m.onDemand)
	in := buildInput(svc, m.hostOK[svc.Host], unitFor(svc, m.systems),
		func(containerID string) *containerSeen {
			if cs := m.containers[containerID]; cs != nil && cs.restartedAt.After(since) && m.now().Sub(cs.restartedAt) < verifyStable {
				return cs
			}
			return nil
		},
		func(k checks.Key) *checkState {
			cs := m.checks[k]
			if cs == nil || k.Kind == catalog.CheckPush {
				return nil
			}
			// Un certificado por vencer tampoco lo arregla un cambio.
			c := *cs
			c.certExpiry = time.Time{}
			return &c
		})
	stale := ""
	for _, c := range svc.Checks {
		if c.Kind == catalog.CheckPush {
			continue
		}
		if cs := m.checks[checks.Key{Service: id, Kind: c.Kind}]; cs == nil || cs.last.At.Before(since) {
			stale = fmt.Sprintf(i18n.T("check %s has not run since the change", "el check %s no volvió a correr desde el cambio"), c.Kind)
		}
	}
	switch st := status.Evaluate(in, m.now(), m.params); {
	case st.State != status.Up:
		return false, st.Reason()
	case stale != "":
		return false, stale
	}
	return true, ""
}

// recheckEvery es cada cuánto se repite, como mucho, un check que falla
// mientras se comprueba un cambio: el intervalo de siempre, para que apurarlo
// no junte antes las fallas seguidas que dan el servicio por caído.
const recheckEvery = checks.DefaultInterval

// Recheck apura los checks de un servicio después de un comando que terminó
// en since: los que no corrieron desde entonces y los que fallan y tienen un
// intervalo largo. Espera a que sus contenedores estén corriendo, porque
// antes la falla no diría nada.
func (m *Monitor) Recheck(id string, since time.Time) {
	m.mu.Lock()
	var kick []checks.Key
	svc := m.services[id]
	ready := !slices.ContainsFunc(svc.Containers, func(c catalog.Container) bool {
		return c.State != "running" || c.Health == "starting" || c.StartedAt.After(m.now().Add(-startGrace))
	})
	for _, c := range svc.Checks {
		if !ready || c.Kind == catalog.CheckPush {
			continue
		}
		k := checks.Key{Service: id, Kind: c.Kind}
		if cs := m.checks[k]; cs == nil || cs.last.At.Before(since) || (cs.failures > 0 && m.now().Sub(cs.last.At) >= recheckEvery) {
			kick = append(kick, k)
		}
	}
	m.mu.Unlock()
	for _, k := range kick {
		m.runner.Kick(k)
	}
}

// startGrace es lo que se le da a un contenedor recién arrancado antes de
// apurar sus checks.
const startGrace = 5 * time.Second

// CheckView es el último resultado de un check, para mostrar.
type CheckView struct {
	Kind     catalog.CheckKind
	Target   string // vacío en push: es el token
	Last     checks.Result
	Results  int // 0: todavía no corrió
	Failures int
	// Deadline (solo push) es cuánto cubre cada llamada: el intervalo más
	// la gracia.
	Deadline time.Duration
}

// Checks da el estado de los checks declarados de un servicio, en el orden
// del catálogo.
func (m *Monitor) Checks(id string) []CheckView {
	m.mu.Lock()
	defer m.mu.Unlock()
	svc, ok := m.services[id]
	if !ok {
		return nil
	}
	out := make([]CheckView, 0, len(svc.Checks))
	for _, c := range svc.Checks {
		v := CheckView{Kind: c.Kind, Target: c.Target}
		if c.Kind == catalog.CheckDNS && c.Resolver != "" {
			v.Target += i18n.T(" at ", " en ") + c.Resolver
		}
		if c.Kind == catalog.CheckPush {
			v.Target = ""
			v.Deadline = checks.Spec{Service: id, Check: c}.PushDeadline()
		}
		if cs := m.checks[checks.Key{Service: id, Kind: c.Kind}]; cs != nil {
			v.Last, v.Results, v.Failures = cs.last, cs.results, cs.failures
		}
		out = append(out, v)
	}
	return out
}

// Subscribe devuelve un canal con los cambios de estado de un servicio a
// partir de ahora. Hay que llamar a cancel al dejar de leer.
func (m *Monitor) Subscribe(id string) (<-chan store.StateEvent, func()) {
	ch := make(chan store.StateEvent, 16)
	m.mu.Lock()
	if m.subs[id] == nil {
		m.subs[id] = map[chan store.StateEvent]struct{}{}
	}
	m.subs[id][ch] = struct{}{}
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		delete(m.subs[id], ch)
		if len(m.subs[id]) == 0 {
			delete(m.subs, id)
		}
		m.mu.Unlock()
	}
}

// History da los resultados de los checks y los cambios de estado de un
// servicio desde since.
func (m *Monitor) History(ctx context.Context, id string, since time.Time) ([]store.CheckResult, []store.StateEvent, error) {
	results, err := m.store.CheckResults(ctx, id, since)
	if err != nil {
		return nil, nil, err
	}
	events, err := m.Events(ctx, id, since)
	return results, events, err
}

// Events da solo los cambios de estado de un servicio desde since.
func (m *Monitor) Events(ctx context.Context, id string, since time.Time) ([]store.StateEvent, error) {
	return m.store.StateEvents(ctx, id, since, maxEvents)
}

// RecentEvents da los cambios de estado de todos los servicios desde since.
func (m *Monitor) RecentEvents(ctx context.Context, since time.Time) ([]store.StateEvent, error) {
	return m.store.StateEventsSince(ctx, since)
}

// maxEvents es cuántos cambios de estado se muestran como mucho.
const maxEvents = 500

func (m *Monitor) recoverLog(what string) {
	if r := recover(); r != nil {
		m.logger.Error("panic in "+what, "panic", r, "stack", string(debug.Stack()))
	}
}
