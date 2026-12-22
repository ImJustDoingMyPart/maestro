package hub

import (
	"context"
	"errors"
	"iter"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/journal"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
)

// fakeAgent devuelve lo que se le cargue; se puede cambiar entre vueltas.
type fakeAgent struct {
	mu  sync.Mutex
	cs  []agent.Container
	err error
	sys *agent.System
	// journal contesta Journal; nil: error.
	journal func(units []string, n int, after string) (journal.Page, error)
	stacks  []agent.StackInfo // nil: el agent no tiene carpeta de stacks (501)
}

func (f *fakeAgent) Containers(context.Context) ([]agent.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cs, f.err
}

func (f *fakeAgent) Logs(context.Context, string, agent.LogOptions) (iter.Seq2[agent.LogLine, error], error) {
	return nil, errors.New("fakeAgent no tiene logs")
}

func (f *fakeAgent) StackFiles(context.Context, string) (agent.StackFiles, error) {
	return agent.StackFiles{}, errors.New("fakeAgent no tiene stacks")
}

func (f *fakeAgent) CheckStackFile(context.Context, string, string, string) (agent.CheckResult, error) {
	return agent.CheckResult{}, errors.New("fakeAgent no tiene stacks")
}

func (f *fakeAgent) WriteStackFile(context.Context, string, string, string, string) (agent.WriteResult, error) {
	return agent.WriteResult{}, errors.New("fakeAgent no tiene stacks")
}

func (f *fakeAgent) StackAction(context.Context, string, string) (iter.Seq2[agent.ActionEvent, error], error) {
	return nil, errors.New("fakeAgent no tiene stacks")
}

func (f *fakeAgent) System(context.Context) (agent.System, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sys == nil {
		return agent.System{}, errors.New("fakeAgent sin colector")
	}
	return *f.sys, nil
}

func (f *fakeAgent) set(cs []agent.Container, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cs, f.err = cs, err
}

func composeContainer(name, project, service, state, health string) agent.Container {
	return agent.Container{
		ID: "id-" + name, Name: name, Image: "img/" + service, State: state, Health: health,
		Labels: map[string]string{
			"com.docker.compose.project": project,
			"com.docker.compose.service": service,
		},
	}
}

func TestPollerAgentQueFallaYVuelve(t *testing.T) {
	vm := &fakeAgent{cs: []agent.Container{composeContainer("jellyfin", "media", "jellyfin", "running", "healthy")}}
	lxc := &fakeAgent{err: errors.New("connection refused")}
	p := newPoller(map[string]agentClient{"vm": vm, "lxc": lxc}, nil, slog.New(slog.DiscardHandler))
	t0 := time.Unix(1_800_000_000, 0)
	p.now = func() time.Time { return t0 }

	p.poll(context.Background())
	snap := p.Snapshot()
	if len(snap.Services) != 1 || snap.Services[0].ID != "media/jellyfin" || snap.Services[0].Host != "vm" {
		t.Fatalf("servicios = %+v", snap.Services)
	}
	if !snap.HostOK("vm") || snap.HostOK("lxc") {
		t.Errorf("hosts = %+v", snap.Hosts)
	}
	if got := snapState(snap.Services[0].ID, snap); got != StateUp {
		t.Errorf("estado = %s, quería up", got)
	}

	// El vm deja de responder: el servicio sigue en la lista (con los datos
	// viejos) pero sin datos en el semáforo.
	vm.set(nil, errors.New("timeout"))
	p.now = func() time.Time { return t0.Add(15 * time.Second) }
	p.poll(context.Background())
	snap = p.Snapshot()
	if len(snap.Services) != 1 {
		t.Fatalf("el servicio desapareció al caerse el agent: %+v", snap.Services)
	}
	if got := snapState(snap.Services[0].ID, snap); got != StateUnknown {
		t.Errorf("estado con el agent caído = %s, quería unknown", got)
	}
	for _, h := range snap.Hosts {
		if h.Name == "vm" && (h.OK || h.Err != "timeout" || !h.LastOK.Equal(t0)) {
			t.Errorf("estado del host vm = %+v", h)
		}
	}

	// Vuelve.
	vm.set([]agent.Container{composeContainer("jellyfin", "media", "jellyfin", "exited", "")}, nil)
	p.poll(context.Background())
	snap = p.Snapshot()
	if !snap.HostOK("vm") {
		t.Error("vm sigue caído después de responder")
	}
	if got := snapState(snap.Services[0].ID, snap); got != StateDown {
		t.Errorf("estado = %s, quería down", got)
	}
}

func TestPollerSobreviveAUnPanico(t *testing.T) {
	p := newPoller(map[string]agentClient{"vm": panicAgent{&fakeAgent{}}}, nil, slog.New(slog.DiscardHandler))
	p.safePoll(context.Background()) // no tiene que propagar el pánico
	snap := p.Snapshot()
	if snap.HostOK("vm") || len(snap.Hosts) != 1 || !strings.Contains(snap.Hosts[0].Err, "boom") {
		t.Errorf("el pánico no quedó como error del host: %+v", snap.Hosts)
	}
}

// panicAgent toma de fakeAgent los métodos que no redefine.
type panicAgent struct{ *fakeAgent }

func (panicAgent) Containers(context.Context) ([]agent.Container, error) { panic("boom") }

func (panicAgent) Logs(context.Context, string, agent.LogOptions) (iter.Seq2[agent.LogLine, error], error) {
	panic("boom")
}

func TestShortImage(t *testing.T) {
	for in, want := range map[string]string{
		"jellyfin/jellyfin:latest":                                      "jellyfin/jellyfin:latest",
		"docker.io/valkey/valkey:9@sha256:c123e3715db63d06d4ad6964884":  "docker.io/valkey/valkey:9",
		"sha256:860aeb5d63ce509508f6dcfb2bc8a1c1dd2bc60555b562b45ce90e": "sha256:860aeb5d63ce",
		"sha256:corto": "sha256:corto",
	} {
		if got := shortImage(in); got != want {
			t.Errorf("shortImage(%q) = %q, quería %q", in, got, want)
		}
	}
}

// Una unidad declarada en el archivo (host y unit) que también se muestra
// desde la bandeja no se suma dos veces: la tarjeta es la del archivo, y
// la bandeja la marca como suya. "nginx" es "nginx.service".
func TestPollerUnidadDelArchivoNoSeRepite(t *testing.T) {
	vm := &fakeAgent{sys: &agent.System{Units: []agent.Unit{
		{Name: "restic-backup.timer", Active: "active"},
		{Name: "nginx.service", Active: "active"},
		{Name: "otra.service", Active: "active"},
	}}}
	file := map[string]catalog.FileService{
		"restic": {Name: "Backups", Host: "vm", Unit: "restic-backup.timer"},
		"nginx":  {Host: "vm", Unit: "nginx"},
	}
	p := newPoller(map[string]agentClient{"vm": vm}, file, slog.New(slog.DiscardHandler))
	p.SetShown(map[string]bool{
		"found:vm/timer/restic-backup.timer": true,
		"found:vm/unit/otra.service":         true,
	})
	p.poll(context.Background())
	snap := p.Snapshot()

	var ids []string
	for _, s := range snap.Services {
		ids = append(ids, s.ID)
	}
	slices.Sort(ids)
	if want := []string{"found:vm/unit/otra.service", "nginx", "restic"}; !slices.Equal(ids, want) {
		t.Errorf("servicios = %v, want %v", ids, want)
	}
	in := map[string]string{}
	for _, d := range snap.Discovered {
		in[d.Key()] = d.InFile
	}
	if in["found:vm/timer/restic-backup.timer"] != "restic" || in["found:vm/unit/nginx.service"] != "nginx" || in["found:vm/unit/otra.service"] != "" {
		t.Errorf("InFile = %v", in)
	}
	shown := map[string]bool{"found:vm/unit/otra.service": true}
	if n := pending(snap.Discovered, shown); n != 0 {
		t.Errorf("pending = %d: lo del archivo no queda en la bandeja", n)
	}
	rows := foundRows(snap.Discovered, shown)
	for _, r := range rows[0].Rows {
		if r.Name == "restic-backup.timer" && (!r.Shown || r.Href != servicePath("restic")) {
			t.Errorf("fila del timer = %+v", r)
		}
	}
}

func (f *fakeAgent) Journal(_ context.Context, units []string, n int, after string) (journal.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.journal == nil {
		return journal.Page{}, errors.New("sin journal")
	}
	return f.journal(units, n, after)
}

func (f *fakeAgent) Stacks(context.Context) ([]agent.StackInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stacks == nil {
		return nil, errors.New("fakeAgent sin carpeta de stacks")
	}
	return f.stacks, nil
}

// Un stack de la carpeta sin contenedores está bajado: sus servicios salen
// sin contenedores, con los labels del compose y lo del archivo, y
// detenidos. Uno con contenedores (aunque estén parados) no.
func TestPollerStackBajado(t *testing.T) {
	vm := &fakeAgent{
		cs: []agent.Container{composeContainer("jellyfin", "media", "jellyfin", "exited", "")},
		stacks: []agent.StackInfo{
			{Project: "media", Services: []agent.StackService{{Name: "jellyfin"}}},
			{Project: "ia-stack", Services: []agent.StackService{
				{Name: "open-webui", Labels: map[string]string{"homepage.group": "IA", "homepage.name": "Open WebUI"}},
				{Name: "ollama"},
			}},
			{Project: "roto", Err: "docker compose config falló: yaml: line 3: did not find expected key"},
		},
	}
	file := map[string]catalog.FileService{"ia-stack/open-webui": {Checks: []catalog.Check{{Kind: catalog.CheckHTTP, Target: "http://open-webui:8080"}}}}
	p := newPoller(map[string]agentClient{"vm": vm}, file, slog.New(slog.DiscardHandler))
	p.poll(context.Background())
	snap := p.Snapshot()
	byID := map[string]catalog.Service{}
	for _, s := range snap.Services {
		byID[s.ID] = s
	}
	if s := byID["media/jellyfin"]; s.StackDown || len(s.Containers) != 1 {
		t.Errorf("media tiene un contenedor (parado): no está bajado: %+v", s)
	}
	w, ok := byID["ia-stack/open-webui"]
	if !ok || !w.StackDown || w.Containers != nil || w.Group != "IA" || w.Name != "Open WebUI" || w.Host != "vm" || w.Project != "ia-stack" || len(w.Checks) != 1 {
		t.Fatalf("open-webui bajado = %+v", w)
	}
	if _, ok := byID["ia-stack/ollama"]; !ok {
		t.Error("falta ollama, el otro servicio del stack bajado")
	}
	if got := snapStatus(w.ID, snap); got.State != status.Stopped || got.Reason() != "stack bajado" {
		t.Errorf("estado = %+v", got)
	}
	// Uno cuyo compose no se puede leer no desaparece: queda como una
	// tarjeta con el nombre del stack y el motivo.
	roto, ok := byID["roto/roto"]
	if !ok || !roto.StackDown || roto.StackErr == "" || roto.Project != "roto" {
		t.Fatalf("stack con el compose roto = %+v", roto)
	}
	if got := snapStatus(roto.ID, snap); got.State != status.Stopped || got.Reason() != "stack bajado, con el compose roto" {
		t.Errorf("estado del roto = %+v", got)
	}

	// Se levanta: aparecen los contenedores y deja de estar bajado.
	vm.set(append(vm.cs, composeContainer("open-webui", "ia-stack", "open-webui", "running", "")), nil)
	p.poll(context.Background())
	for _, s := range p.Snapshot().Services {
		if s.Project == "ia-stack" && s.ID == "ia-stack/open-webui" && s.StackDown {
			t.Error("con contenedores ya no está bajado")
		}
	}
}

// TestPollerArranque: al arrancar, un agent que todavía no respondió nunca
// no cuenta como caído durante el margen de arranque, se le pregunta de
// nuevo enseguida y, pasado el margen, sí cae.
func TestPollerArranque(t *testing.T) {
	vm := &fakeAgent{err: errors.New("connection refused")}
	p := newPoller(map[string]agentClient{"vm": vm}, nil, slog.New(slog.DiscardHandler))
	t0 := time.Unix(1_800_000_000, 0)
	p.now = func() time.Time { return t0 }
	p.desde = t0

	p.poll(context.Background())
	if h := p.Snapshot().Hosts; len(h) != 1 || h[0].Err != "" {
		t.Errorf("al arrancar, sin respuesta todavía no es error: %+v", h)
	}
	if !p.esperandoArranque() {
		t.Error("tiene que reintentar pronto mientras espera al agent")
	}

	// Pasado el margen, el que nunca respondió cae y no se reintenta antes.
	p.now = func() time.Time { return t0.Add(p.arranque) }
	p.poll(context.Background())
	if h := p.Snapshot().Hosts; h[0].Err == "" {
		t.Errorf("pasado el margen tenía que caer: %+v", h)
	}
	if p.esperandoArranque() {
		t.Error("pasado el margen no se reintenta antes del intervalo")
	}

	// Run reintenta pronto: el agent que aparece a los pocos segundos
	// queda arriba sin esperar el intervalo entero.
	vm2 := &fakeAgent{err: errors.New("connection refused")}
	p2 := newPoller(map[string]agentClient{"vm": vm2}, nil, slog.New(slog.DiscardHandler))
	p2.interval, p2.reintento = time.Hour, 10*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p2.Run(ctx)
	time.Sleep(30 * time.Millisecond)
	vm2.set(nil, nil)
	deadline := time.Now().Add(2 * time.Second)
	for !p2.Snapshot().HostOK("vm") {
		if time.Now().After(deadline) {
			t.Fatal("el agent que apareció al arrancar no quedó arriba antes del intervalo")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// slowAgent tarda en contestar hasta que se cierra gate.
type slowAgent struct {
	fakeAgent
	gate chan struct{}
}

func (s *slowAgent) Containers(ctx context.Context) ([]agent.Container, error) {
	<-s.gate
	return nil, errors.New("timeout")
}

// TestSnapshotNoEspera: un host apagado no deja las páginas esperando.
func TestSnapshotNoEspera(t *testing.T) {
	slow := &slowAgent{gate: make(chan struct{})}
	p := newPoller(map[string]agentClient{"vm": &fakeAgent{}, "apagado": slow}, nil, slog.New(slog.DiscardHandler))
	polled := make(chan struct{})
	go func() { p.poll(context.Background()); close(polled) }()
	got := make(chan struct{})
	go func() {
		time.Sleep(50 * time.Millisecond) // la vuelta ya está esperando al lento
		p.Snapshot()
		close(got)
	}()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Error("Snapshot espera al agent que no contesta")
	}
	close(slow.gate)
	<-polled
}
