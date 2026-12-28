package hub

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/auth"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/proposal"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

const toyCompose = "services:\n  web:\n    image: nginx:1\n    environment:\n      DB_PASSWORD: clave-muy-secreta\n    ports:\n      - \"80:80\"\n"

// toyStacks es un stack de juguete en memoria: escribe de verdad y compara
// los hash, como el agent.
type toyStacks struct {
	mu      sync.Mutex
	content string
	env     string
	busy    bool
	actions []string
	exit    int
	line    string        // salida del comando
	gate    chan struct{} // si está, el comando espera
	check   error         // lo que contesta docker compose config
	writes  int
}

func (f *toyStacks) StackFiles(_ context.Context, host, project string) (agent.StackFiles, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if host != "vm" {
		return agent.StackFiles{}, errNoAgent
	}
	return agent.StackFiles{Project: project, Busy: f.busy, Files: []agent.StackFile{
		{Name: agent.FileCompose, Path: "/srv/web/compose.yml", Exists: true, Content: f.content, Hash: agent.ContentHash(f.content)},
		{Name: agent.FileEnv, Path: "/srv/web/.env", Exists: true, Content: f.env, Hash: agent.ContentHash(f.env)},
	}}, nil
}

func (f *toyStacks) CheckStackFile(_ context.Context, _, _, _, content string) (agent.CheckResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return agent.CheckResult{Diff: "@@ -1 +1 @@\n-" + strings.ReplaceAll(strings.TrimSuffix(f.content, "\n"), "\n", "\n-") + "\n+" + strings.ReplaceAll(strings.TrimSuffix(content, "\n"), "\n", "\n+")}, f.check
}

func (f *toyStacks) WriteStackFile(_ context.Context, _, _, _, content, hash string) (agent.WriteResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if agent.ContentHash(f.content) != hash {
		return agent.WriteResult{}, agent.ErrConflict
	}
	f.content = content
	f.writes++
	return agent.WriteResult{Hash: agent.ContentHash(content), Commit: "abc1234"}, nil
}

func (f *toyStacks) StackAction(_ context.Context, _, _, action string) (iter.Seq2[agent.ActionEvent, error], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, action)
	code, line, gate := f.exit, f.line, f.gate
	return func(yield func(agent.ActionEvent, error) bool) {
		if gate != nil {
			<-gate
		}
		if yield(agent.ActionEvent{TS: time.Now(), Stream: "stderr", Line: line}, nil) {
			yield(agent.ActionEvent{Exit: &code}, nil)
		}
	}, nil
}

func (f *toyStacks) get() (content string, actions []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.content, append([]string(nil), f.actions...)
}

// toySnap es una foto siempre recién tomada.
type toySnap struct{}

func (toySnap) Snapshot() Snapshot {
	return Snapshot{At: time.Now().Add(time.Second), Hosts: []HostStatus{{Name: "vm", OK: true}}, Services: []catalog.Service{
		{ID: "web/web", Source: catalog.SourceCompose, Name: "Web", Host: "vm", Project: "web"},
		{ID: "web/db", Source: catalog.SourceCompose, Name: "Base", Host: "vm", Project: "web"},
		{ID: "router", Source: catalog.SourceExternal, Name: "Router"},
	}}
}

// toyHealth responde la salud: bad son los que no se recuperan.
type toyHealth struct {
	mu  sync.Mutex
	bad map[string]string
}

func (h *toyHealth) set(id, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bad = map[string]string{id: reason}
}

func (h *toyHealth) Status(id string) status.Status {
	if ok, r := h.Recovered(id, time.Time{}); !ok {
		return status.Status{State: status.Down, Reasons: []string{r}}
	}
	return status.Status{State: status.Up}
}

func (h *toyHealth) Recovered(id string, _ time.Time) (bool, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.bad[id]
	return r == "", r
}

func (h *toyHealth) Recheck(string, time.Time) {}

type toy struct {
	*proposals
	files  *toyStacks
	health *toyHealth
	st     *store.Store
	path   string
}

func newToy(t *testing.T) *toy {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &toyStacks{content: toyCompose, env: "TOKEN=otro-secreto-largo\n", line: "Container web Started"}
	h := &toyHealth{}
	e := newProposals(ctx, st, f, toySnap{}, h, slog.New(slog.DiscardHandler))
	e.timeout, e.stable, e.every = 150*time.Millisecond, 20*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { cancel(); e.wg.Wait(); st.Close() })
	return &toy{proposals: e, files: f, health: h, st: st, path: path}
}

func change(old, new string) request {
	return request{Service: "web/web", Kind: store.ProposalChange, Reason: "la imagen no existe", Evidence: "manifest unknown", Edits: []proposal.Edit{{Old: old, New: new}}}
}

func (y *toy) propose(t *testing.T, req request) store.Proposal {
	t.Helper()
	p, err := y.Propose(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// settle espera a que la propuesta quede cerrada.
func (y *toy) settle(t *testing.T, id int64) store.Proposal {
	t.Helper()
	for range 400 {
		p, err := y.st.Proposal(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if !p.State.Open() {
			return p
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("la propuesta no terminó")
	return store.Proposal{}
}

func TestPropuestaResuelta(t *testing.T) {
	y := newToy(t)
	ctx := context.Background()
	told := 0
	y.notify = func(store.Proposal, catalog.Service) { told++ }
	p := y.propose(t, change("nginx:1", "nginx:2"))
	if c, a := y.files.get(); c != toyCompose || len(a) != 0 || told != 1 {
		t.Fatalf("proponer tocó algo o no avisó: %v %d", a, told)
	}
	if strings.Contains(p.Diff, "clave-muy-secreta") || !strings.Contains(p.Diff, "+    image: nginx:2") {
		t.Errorf("diff guardado:\n%s", p.Diff)
	}
	if err := y.Approve(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := y.Approve(ctx, p.ID); err == nil {
		t.Error("se pudo aprobar dos veces")
	}
	got := y.settle(t, p.ID)
	c, a := y.files.get()
	if got.State != store.ProposalResolved || c != strings.Replace(toyCompose, "nginx:1", "nginx:2", 1) || strings.Join(a, ",") != "up" {
		t.Errorf("quedó %s (%s), acciones %v\n%s", got.State, got.Detail, a, c)
	}
	if got.Commit != "abc1234" || !strings.Contains(got.Output, "Started") || len(got.Watch) != 2 {
		t.Errorf("propuesta: %+v", got)
	}
	if err := y.Revert(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if got := y.settle(t, p.ID); got.State != store.ProposalReverted || revertible(got) {
		t.Errorf("volver atrás: %s %s", got.State, got.Detail)
	}
	if c, a := y.files.get(); c != toyCompose || strings.Join(a, ",") != "up,up" {
		t.Errorf("después de volver atrás: %v\n%s", a, c)
	}
}

// Si el arreglo rompe a otro servicio del stack que estaba bien, no está
// resuelto; y la salida de la comprobación no muestra una URL con clave.
func TestPropuestaSinRecuperar(t *testing.T) {
	y := newToy(t)
	gate := make(chan struct{})
	y.files.gate = gate
	p := y.propose(t, change("nginx:1", "nginx:2"))
	if err := y.Approve(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	y.health.set("web/db", "http://root:clave-de-url@db/ no responde")
	close(gate)
	got := y.settle(t, p.ID)
	if got.State != store.ProposalUnrecovered || !strings.Contains(got.Detail, "web/db") || strings.Contains(got.Detail, "clave-de-url") || !revertible(got) {
		t.Errorf("%s: %q", got.State, got.Detail)
	}
}

func TestPropuestaFallaElComando(t *testing.T) {
	y := newToy(t)
	y.files.exit, y.files.line = 1, "error con otro-secreto-largo adentro"
	p := y.propose(t, change("nginx:1", "nginx:2"))
	if err := y.Approve(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	got := y.settle(t, p.ID)
	if got.State != store.ProposalFailed || !revertible(got) || !strings.Contains(got.Output, "error con") || strings.Contains(got.Output, "otro-secreto") {
		t.Errorf("%s written=%v %q", got.State, got.Written, got.Output)
	}
}

func TestPropuestaAccion(t *testing.T) {
	y := newToy(t)
	p := y.propose(t, request{Service: "web/web", Kind: store.ProposalRestart, Reason: "r", Evidence: "e"})
	if err := y.Approve(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	got := y.settle(t, p.ID)
	if _, a := y.files.get(); got.State != store.ProposalResolved || y.files.writes != 0 || strings.Join(a, ",") != "restart" || revertible(got) {
		t.Errorf("%s, acciones %v", got.State, a)
	}
}

// Lo que no se acepta, sin que quede guardado ni se corra nada.
func TestPropuestaRechazada(t *testing.T) {
	y := newToy(t)
	long := change("nginx:1", "nginx:2")
	long.Reason = strings.Repeat("a", maxReasonLen+1)
	blank := change("nginx:1", "nginx:2")
	blank.Evidence = " \n"
	ext := change("nginx:1", "nginx:2")
	ext.Service = "router"
	none := change("nginx:1", "nginx:2")
	none.Service = "no/existe"
	for name, req := range map[string]request{
		"motivo largo": long, "sin evidencia": blank, "externo": ext, "no existe": none,
		"censurada": change("DB_PASSWORD: [censurado]", "DB_PASSWORD: x"),
		"env_file":  change("    image: nginx:1", "    image: nginx:1\n    env_file: /etc/shadow"),
	} {
		var ref *errRefused
		if _, err := y.Propose(context.Background(), req); !errors.As(err, &ref) {
			t.Errorf("%s: %v", name, err)
		}
	}
	y.files.check = &agent.InvalidError{Output: "web: clave-muy-secreta y otro-secreto-largo no valen"}
	if _, err := y.Propose(context.Background(), change("nginx:1", "nginx:2")); err == nil || strings.Contains(err.Error(), "clave-muy") || strings.Contains(err.Error(), "otro-secreto") {
		t.Errorf("error de compose: %v", err)
	}
	if ps, _ := y.st.Proposals(context.Background(), "", "", 10); len(ps) != 0 {
		t.Errorf("quedaron %d guardadas", len(ps))
	}
}

func TestPropuestaUnaPorStackYVencidas(t *testing.T) {
	y := newToy(t)
	ctx := context.Background()
	first := y.propose(t, change("nginx:1", "nginx:2"))
	if _, err := y.Propose(ctx, change("nginx:1", "nginx:3")); err == nil {
		t.Error("dos abiertas en el mismo stack")
	}
	// Cambia el archivo: la primera ya no se puede aplicar.
	y.files.mu.Lock()
	y.files.content = strings.Replace(toyCompose, "80:80", "81:80", 1)
	y.files.mu.Unlock()
	if err := y.Approve(ctx, first.ID); err == nil {
		t.Error("se aprobó sobre otro archivo")
	}
	if p, _ := y.st.Proposal(ctx, first.ID); p.State != store.ProposalExpired || y.files.writes != 0 {
		t.Errorf("con el archivo cambiado: %s, %d escrituras", p.State, y.files.writes)
	}
	second := y.propose(t, change("nginx:1", "nginx:3"))
	y.now = func() time.Time { return time.Now().Add(proposalTTL + time.Minute) }
	y.expire(ctx)
	if p, _ := y.st.Proposal(ctx, second.ID); p.State != store.ProposalExpired {
		t.Errorf("pasado el plazo: %s", p.State)
	}
	y.now = time.Now
	third := y.propose(t, change("nginx:1", "nginx:4"))
	if err := y.Reject(ctx, third.ID, " usa otro\u200b puerto "); err != nil {
		t.Fatal(err)
	}
	if err := y.Approve(ctx, third.ID); err == nil {
		t.Error("se aprobó una rechazada")
	}
	if p, _ := y.st.Proposal(ctx, third.ID); p.Detail != "usa otro puerto" {
		t.Errorf("motivo del rechazo: %q", p.Detail)
	}
}

func TestPropuestaStackOcupado(t *testing.T) {
	y := newToy(t)
	p := y.propose(t, change("nginx:1", "nginx:2"))
	y.files.busy = true
	if err := y.Approve(context.Background(), p.ID); err == nil {
		t.Error("se aprobó con el stack ocupado")
	}
	if p, _ := y.st.Proposal(context.Background(), p.ID); p.State != store.ProposalPending {
		t.Errorf("tiene que seguir esperando: %s", p.State)
	}
}

func TestPropuestaVolverAtrasConElArchivoCambiado(t *testing.T) {
	y := newToy(t)
	p := y.propose(t, change("nginx:1", "nginx:2"))
	if err := y.Approve(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	y.settle(t, p.ID)
	y.files.mu.Lock()
	y.files.content += "# a mano\n"
	y.files.mu.Unlock()
	if err := y.Revert(context.Background(), p.ID); err == nil {
		t.Error("volvió atrás por encima de un cambio hecho a mano")
	}
}

// El hub se reinicia a mitad de camino.
func TestPropuestaSigueDespuesDeReiniciar(t *testing.T) {
	for _, c := range []struct {
		state   store.ProposalState
		written bool
		want    store.ProposalState
	}{
		{store.ProposalVerifying, true, store.ProposalResolved},
		{store.ProposalApplying, true, store.ProposalResolved},
		{store.ProposalApplying, false, store.ProposalResolved},
		{store.ProposalReverting, true, store.ProposalReverted},
	} {
		y := newToy(t)
		p := y.propose(t, change("nginx:1", "nginx:2"))
		if c.written {
			y.files.content = strings.Replace(toyCompose, "nginx:1", "nginx:2", 1)
		}
		p.Watch, p.Applied, p.Written = []string{"web/web"}, time.Now(), c.state == store.ProposalVerifying
		if _, ok := y.move(p, c.state); !ok {
			t.Fatal("no se pudo preparar")
		}
		y.resume(context.Background())
		if got := y.settle(t, p.ID); got.State != c.want || revertible(got) != (c.want == store.ProposalResolved) {
			t.Errorf("%s written=%v → %s, revertible %v", c.state, c.written, got.State, revertible(got))
		}
	}
}

// Lo que se cortó hace mucho, o con el archivo cambiado a mano, no se sigue.
func TestPropuestaNoSeRetoma(t *testing.T) {
	for name, prep := range map[string]func(*toy){
		"tarde":  func(y *toy) { y.now = func() time.Time { return time.Now().Add(resumeWindow + time.Minute) } },
		"a mano": func(y *toy) { y.files.content += "# a mano\n" },
	} {
		y := newToy(t)
		p := y.propose(t, change("nginx:1", "nginx:2"))
		if _, ok := y.move(p, store.ProposalApplying); !ok {
			t.Fatal("no se pudo preparar")
		}
		prep(y)
		y.resume(context.Background())
		if got := y.settle(t, p.ID); got.State != store.ProposalFailed || y.files.writes != 0 || len(y.files.actions) != 0 {
			t.Errorf("%s: %s, %v", name, got.State, y.files.actions)
		}
	}
}

// Un restart que se cortó no se repite ni se da por hecho.
func TestPropuestaRestartNoSeRepite(t *testing.T) {
	y := newToy(t)
	p := y.propose(t, request{Service: "web/web", Kind: store.ProposalRestart, Reason: "r", Evidence: "e"})
	p.Watch = []string{"web/web"}
	y.move(p, store.ProposalApplying)
	y.resume(context.Background())
	if got := y.settle(t, p.ID); got.State != store.ProposalFailed || len(y.files.actions) != 0 {
		t.Errorf("%s, %v", got.State, y.files.actions)
	}
}

// Con otro .env, lo que se correría no es lo que se validó.
func TestPropuestaVenceSiCambiaElEnv(t *testing.T) {
	y := newToy(t)
	p := y.propose(t, change("nginx:1", "nginx:2"))
	y.files.env += "OTRA=1\n"
	if err := y.Approve(context.Background(), p.ID); err == nil {
		t.Error("se aprobó con otro .env")
	}
	if got := y.settle(t, p.ID); got.State != store.ProposalExpired || y.files.writes != 0 {
		t.Errorf("%s, %d escrituras", got.State, y.files.writes)
	}
}

// Una lista de claves posibles en el cambio no sirve para que el error diga
// cuál es.
func TestPropuestaErrorDeComposeNoConfirmaUnaClave(t *testing.T) {
	y := newToy(t)
	y.files.check = &agent.InvalidError{Output: "invalid proto: adivinada"}
	_, err := y.Propose(context.Background(), change("nginx:1", "nginx:1 # adivinada otra"))
	if err == nil || strings.Contains(err.Error(), "adivinada") || !strings.Contains(err.Error(), "invalid proto") {
		t.Errorf("%v", err)
	}
}

// badStore falla al guardar un estado, las primeras n veces.
type badStore struct {
	proposalStore
	to store.ProposalState
	n  atomic.Int32
}

func (b *badStore) MoveProposal(ctx context.Context, p store.Proposal, from store.ProposalState) (bool, error) {
	if p.State == b.to && b.n.Add(-1) >= 0 {
		return false, errors.New("disk I/O error")
	}
	return b.proposalStore.MoveProposal(ctx, p, from)
}

// La base falla después del up: si alcanza con reintentar, sigue; si no, la
// retoma la vuelta de cada minuto. Nunca queda abierta sin nadie.
func TestPropuestaConLaBaseFallando(t *testing.T) {
	for n, ups := range map[int32]int{2: 1, moveRetries + 1: 2} {
		y := newToy(t)
		p := y.propose(t, change("nginx:1", "nginx:2"))
		bad := &badStore{proposalStore: y.store, to: store.ProposalVerifying}
		bad.n.Store(n)
		y.store = bad
		if err := y.Approve(context.Background(), p.ID); err != nil {
			t.Fatal(err)
		}
		y.wg.Wait()
		y.resume(context.Background())
		y.wg.Wait()
		if got := y.settle(t, p.ID); got.State != store.ProposalResolved || len(y.files.actions) != ups || y.files.writes != 1 {
			t.Errorf("%d fallas: %s, %v, %d escrituras", n, got.State, y.files.actions, y.files.writes)
		}
	}
}

// Mientras alguien la trabaja, la vuelta de cada minuto no la toca.
func TestPropuestaNoSeRetomaDosVeces(t *testing.T) {
	y := newToy(t)
	gate := make(chan struct{})
	y.files.gate = gate
	p := y.propose(t, change("nginx:1", "nginx:2"))
	if err := y.Approve(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	y.resume(context.Background())
	close(gate)
	if got := y.settle(t, p.ID); got.State != store.ProposalResolved || len(y.files.actions) != 1 {
		t.Errorf("%s, %v", got.State, y.files.actions)
	}
}

// selfSnap es toySnap con el hub adentro del stack.
type selfSnap struct{ toySnap }

func (selfSnap) Snapshot() Snapshot {
	s := toySnap{}.Snapshot()
	s.Services[1].Containers = []catalog.Container{{ID: "x", Name: "db", State: "running", Self: true}}
	return s
}

func TestPropuestaSobreMaestro(t *testing.T) {
	y := newToy(t)
	y.snap = selfSnap{}
	if _, err := y.Propose(context.Background(), change("nginx:1", "nginx:2")); err == nil || !strings.Contains(err.Error(), "propio Maestro") {
		t.Errorf("se aceptó: %v", err)
	}
}

func TestPropuestasLimite(t *testing.T) {
	y := newToy(t)
	for range proposalTries {
		_, _ = y.Propose(context.Background(), change("no está", "x"))
	}
	if _, err := y.Propose(context.Background(), change("nginx:1", "nginx:2")); err == nil || !strings.Contains(err.Error(), "demasiadas") {
		t.Errorf("sin límite de intentos: %v", err)
	}
}

const testMCPToken = "token-del-mcp-de-prueba-con-mas-de-32"

func mcpServer(t *testing.T, y *toy, token string) *httptest.Server {
	t.Helper()
	hash, _ := auth.HashPassword("una-contraseña-larga")
	if err := y.st.SetPassword(context.Background(), "admin", hash, time.Now()); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	h, err := newHandler(toySnap{}, nil, y.files, &fakeMonitor{snap: toySnap{}.Snapshot()}, y.st, auth.NewSessions(y.st, false, logger), testAPIToken, logger, withProposals(y.proposals, token, "Nunca cambies puertos."))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPToken(t *testing.T) {
	y := newToy(t)
	srv := mcpServer(t, y, testMCPToken)
	for token, want := range map[string]int{"": 401, "otro": 401, testAPIToken: 401} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want || res.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("token %q: %d", token, res.StatusCode)
		}
	}
	// Detrás de un proxy en la misma máquina, el Host es el de afuera.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Host = "maestro.example.org"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+testMCPToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if b := body(t, res); res.StatusCode != 200 || !strings.Contains(b, "propose_change") {
		t.Errorf("detrás de un proxy: %d %s", res.StatusCode, b)
	}
	// Con la sesión de la persona tampoco: cada credencial, a lo suyo.
	c := loggedIn(t, srv)
	if code := postCode(t, c, srv, "/mcp"); code != 401 {
		t.Errorf("con sesión y sin token: %d", code)
	}
	// Y el token del MCP no aprueba ni entra a ninguna página.
	p := y.propose(t, change("nginx:1", "nginx:2"))
	for _, path := range []string{"/approve", "/reject", "/revert"} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+proposalPath(p.ID)+path, nil)
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Authorization", "Bearer "+testMCPToken)
		res, err := (&http.Transport{}).RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got, _ := y.st.Proposal(context.Background(), p.ID); got.State != store.ProposalPending || res.StatusCode < 300 {
			t.Errorf("%s con el token del MCP: %d, %s", path, res.StatusCode, got.State)
		}
	}
	// Sin token en maestro.yaml la ruta no existe.
	off := mcpServer(t, newToy(t), "")
	if code := postCode(t, loggedIn(t, off), off, "/mcp"); code != 404 {
		t.Errorf("sin mcp_token: %d", code)
	}
}

func TestMCPHerramientas(t *testing.T) {
	y := newToy(t)
	srv := mcpServer(t, y, testMCPToken)
	ctx := context.Background()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "prueba", Version: "1"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{testMCPToken}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	call := func(name string, args any) (string, bool) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		if strings.Contains(text, "clave-muy-secreta") || strings.Contains(text, "otro-secreto") {
			t.Errorf("%s muestra un secreto:\n%s", name, text)
		}
		return text, res.IsError
	}

	if in := cs.InitializeResult().Instructions; !strings.Contains(in, "propose_change") || !strings.HasSuffix(in, "Nunca cambies puertos.") {
		t.Errorf("instrucciones: %s", in)
	}
	tools, err := cs.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 5 {
		t.Fatalf("herramientas: %v %v", tools, err)
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint == strings.HasPrefix(tool.Name, "propose") {
			t.Errorf("%s: anotaciones %+v", tool.Name, tool.Annotations)
		}
	}
	if text, bad := call("list_services", map[string]any{}); bad || !strings.Contains(text, `"web/web"`) || !strings.Contains(text, `"stack":"web"`) {
		t.Errorf("list_services: %s", text)
	}
	if text, bad := call("get_service_report", map[string]any{"service": "web/web"}); bad || !strings.Contains(text, "nginx:1") || !strings.Contains(text, "DB_PASSWORD: [censurado]") {
		t.Errorf("informe: %s", text)
	}
	if _, bad := call("get_service_report", map[string]any{"service": "nada"}); !bad {
		t.Error("informe de un servicio inexistente")
	}
	failed := newRun("vm", "web", "up", time.Now())
	failed.append(runLine{Line: "manifest unknown con otro-secreto-largo"})
	failed.finish(1, "", time.Now())
	y.runs.add(failed)
	old := y.propose(t, change("nginx:1", "nginx:9"))
	if err := y.Reject(ctx, old.ID, "esa versión no"); err != nil {
		t.Fatal(err)
	}
	rep, _ := call("get_service_report", map[string]any{"service": "web/web", "log_search": "otro-secreto-largo"})
	for _, want := range []string{"manifest unknown con [censurado]", "Rechazada", "esa versión no", "+    image: nginx:9"} {
		if !strings.Contains(rep, want) {
			t.Errorf("el informe no trae %q:\n%s", want, rep)
		}
	}
	edits := []map[string]string{{"old_text": "nginx:1", "new_text": "nginx:2"}}
	text, bad := call("propose_change", map[string]any{"service": "web/web", "reason": "r", "evidence": "image: nginx:1\nesto lo inventó", "edits": edits})
	var out mcpProposal
	if err := json.Unmarshal([]byte(text), &out); bad || err != nil || out.State != "pending" || out.ID == 0 {
		t.Fatalf("propose_change: %s", text)
	}
	if len(out.Unverified) != 1 || out.Unverified[0] != "esto lo inventó" {
		t.Errorf("evidencia sin encontrar: %q", out.Unverified)
	}
	if text, bad := call("propose_action", map[string]any{"service": "web/web", "action": "down", "reason": "r", "evidence": "e"}); !bad {
		t.Errorf("down no se propone: %s", text)
	}
	if text, bad := call("propose_action", map[string]any{"service": "web/db", "action": "up", "reason": "r", "evidence": "e"}); !bad {
		t.Errorf("segunda en el stack: %s", text)
	}
	if text, bad := call("get_proposal", map[string]any{"id": out.ID}); bad || !strings.Contains(text, `"pending"`) {
		t.Errorf("get_proposal: %s", text)
	}
	if text, _ := call("list_services", map[string]any{}); !strings.Contains(text, "open_proposal_id") {
		t.Errorf("list_services no dice que hay una abierta: %s", text)
	}
	if c, a := y.files.get(); c != toyCompose || len(a) != 0 {
		t.Error("el agente cambió algo sin aprobación")
	}
}

func TestPaginasDePropuestas(t *testing.T) {
	y := newToy(t)
	srv := mcpServer(t, y, testMCPToken)
	c := loggedIn(t, srv)
	if err := y.st.SetNotificationsSeen(context.Background(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	p := y.propose(t, change("nginx:1", "nginx:2"))
	path := proposalPath(p.ID)

	if _, b := getPage(t, c, srv.URL+"/proposals"); !strings.Contains(b, path) {
		t.Errorf("lista: %s", b)
	}
	if _, b := getPage(t, c, srv.URL+"/proposals?host=vm&project=otro"); strings.Contains(b, path) {
		t.Errorf("lista de otro stack: %s", b)
	}
	if _, b := getPage(t, c, srv.URL+path); !strings.Contains(b, "nginx:2") || !strings.Contains(b, "la imagen no existe") || strings.Contains(b, "clave-muy-secreta") {
		t.Errorf("propuesta: %s", b)
	}
	if res, _ := getPage(t, c, srv.URL+"/proposals/999"); res.StatusCode != 404 {
		t.Errorf("inexistente: %d", res.StatusCode)
	}
	if _, b := getPage(t, c, srv.URL+"/services/web/web"); !strings.Contains(b, path) {
		t.Errorf("la página del servicio no la muestra: %s", b)
	}
	res, err := c.Get(srv.URL + "/api/notifications")
	if err != nil {
		t.Fatal(err)
	}
	if b := body(t, res); !strings.Contains(b, path) || !strings.Contains(b, `"unread":1`) {
		t.Errorf("avisos: %s", b)
	}
	if code := postCode(t, c, srv, path+"/reject"); code != http.StatusNoContent {
		t.Errorf("rechazar: %d", code)
	}
	if code, m := postJSON(t, c, srv, path+"/approve", nil); code != http.StatusConflict || m["error"] == "" {
		t.Errorf("aprobar una rechazada: %d %v", code, m)
	}
}

// postCode manda un POST vacío y devuelve el código.
func postCode(t *testing.T, c *http.Client, srv *httptest.Server, path string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+path, nil)
	req.Header.Set("Origin", srv.URL)
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// Sin sesión no se decide nada; aprobar y volver atrás piden la contraseña si
// pasó el plazo, como la pestaña Compose, y rechazar no.
func TestPropuestaPideContraseña(t *testing.T) {
	y := newToy(t)
	srv := mcpServer(t, y, testMCPToken)
	c := loggedIn(t, srv)
	p := y.propose(t, change("nginx:1", "nginx:2"))
	path := proposalPath(p.ID)
	if code := postCode(t, client(t), srv, path+"/reject"); code < 300 {
		t.Errorf("rechazar sin sesión: %d", code)
	}
	expireConfirmations(t, y.path)
	for _, a := range []string{"/approve", "/revert"} {
		if code := postCode(t, c, srv, path+a); code != http.StatusPreconditionRequired {
			t.Errorf("%s sin confirmar: %d", a, code)
		}
	}
	if got, _ := y.st.Proposal(context.Background(), p.ID); got.State != store.ProposalPending {
		t.Errorf("quedó %s", got.State)
	}
	if code := postCode(t, c, srv, path+"/reject"); code != http.StatusNoContent {
		t.Errorf("rechazar: %d", code)
	}
}

func TestRecovered(t *testing.T) {
	st, _ := openStore(t)
	m, _ := newTestMonitor(t, st)
	var code atomic.Int32
	code.Store(200)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(int(code.Load())) }))
	defer web.Close()
	svc := catalog.Service{
		ID: "web/web", Source: catalog.SourceCompose, Host: "vm", Project: "web",
		Containers: []catalog.Container{{ID: "a", Name: "web", State: "running", Host: "vm"}},
		Checks:     []catalog.Check{{Kind: catalog.CheckHTTP, Target: web.URL, Interval: 20 * time.Millisecond}},
	}
	apply := func() {
		m.Update(Snapshot{At: time.Now(), Hosts: []HostStatus{{Name: "vm", OK: true}}, Services: []catalog.Service{svc}})
	}
	apply()
	future := time.Now().Add(time.Hour)
	if ok, reason := m.Recovered("web/web", future); ok || reason == "" {
		t.Errorf("sin un check posterior: %v %q", ok, reason)
	}
	since := time.Now()
	ok := false
	for range 200 {
		if ok, _ = m.Recovered("web/web", since); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !ok {
		t.Error("con el check bien no se da por recuperado")
	}
	// Un reinicio cuenta mientras es reciente; después, ya se estabilizó.
	m.mu.Lock()
	m.containers["a"].restartedAt = time.Now()
	m.mu.Unlock()
	if ok, _ := m.Recovered("web/web", since); ok {
		t.Error("recién reiniciado no está recuperado")
	}
	m.mu.Lock()
	m.containers["a"].restartedAt = time.Now().Add(-2 * verifyStable)
	m.mu.Unlock()
	if ok, reason := m.Recovered("web/web", time.Now().Add(-time.Hour)); !ok && !strings.Contains(reason, "check") {
		t.Errorf("un reinicio viejo sigue contando: %q", reason)
	}
	svc.Containers[0].State = "exited"
	apply()
	if ok, reason := m.Recovered("web/web", since); ok || reason == "" {
		t.Errorf("con el contenedor parado: %v %q", ok, reason)
	}
	if ok, _ := m.Recovered("no/existe", since); ok {
		t.Error("un servicio que no existe no está recuperado")
	}
}

// Un check de un día no deja la comprobación esperando: se apura cuando el
// contenedor ya arrancó, y no se repite si salió bien.
func TestRecheck(t *testing.T) {
	st, _ := openStore(t)
	m, _ := newTestMonitor(t, st)
	var hits atomic.Int32
	web := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer web.Close()
	svc := catalog.Service{
		ID: "web/web", Source: catalog.SourceCompose, Host: "vm", Project: "web",
		Containers: []catalog.Container{{ID: "a", Name: "web", State: "created", Host: "vm"}},
		Checks:     []catalog.Check{{Kind: catalog.CheckHTTP, Target: web.URL, Interval: 24 * time.Hour}},
	}
	update := func() {
		m.Update(Snapshot{At: time.Now(), Hosts: []HostStatus{{Name: "vm", OK: true}}, Services: []catalog.Service{svc}})
	}
	update()
	since := time.Now()
	m.Recheck("web/web", since)
	time.Sleep(50 * time.Millisecond)
	if n := hits.Load(); n != 0 {
		t.Errorf("corrió %d veces sin el contenedor arriba", n)
	}
	svc.Containers[0].State = "running"
	update()
	m.Recheck("web/web", since)
	ok := false
	for range 200 {
		if ok, _ = m.Recovered("web/web", since); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	m.Recheck("web/web", since)
	time.Sleep(50 * time.Millisecond)
	if n := hits.Load(); !ok || n != 1 {
		t.Errorf("recuperado %v con %d corridas", ok, n)
	}
}

// Un arreglo que no sirvió sigue pidiendo algo en la portada, en el servicio y
// en los avisos hasta que el servicio anda; uno rechazado después no lo tapa.
func TestPropuestaQueNoSirvioSigueALaVista(t *testing.T) {
	y := newToy(t)
	ctx := context.Background()
	y.health.set("web/web", "no arranca")
	p := y.propose(t, change("nginx:1", "nginx:2"))
	if err := y.Approve(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if got := y.settle(t, p.ID); got.State != store.ProposalUnrecovered {
		t.Fatalf("quedó %s", got.State)
	}
	if err := y.Reject(ctx, y.propose(t, change("nginx:2", "nginx:3")).ID, ""); err != nil {
		t.Fatal(err)
	}

	mon := &fakeMonitor{snap: toySnap{}.Snapshot(), st: map[string]status.State{"web/web": status.Down, "web/db": status.Up}}
	s := &server{props: y.proposals, poller: toySnap{}, mon: mon, prefs: y.st, logger: slog.New(slog.DiscardHandler)}
	look := func() (card *proposalRow, d serviceDetail, active, items []apiNotification) {
		groups := []group{{Services: []serviceCard{{ids: []string{"router"}}, {ids: []string{"web/db", "web/web"}}}}}
		s.proposalsOnCards(ctx, groups)
		if groups[0].Services[0].Proposal != nil {
			t.Error("la marca salió en otra tarjeta")
		}
		s.addProposals(ctx, &d, "vm", "web")
		active, items = s.proposalNotifications(ctx, time.Now().Add(-time.Hour))
		return groups[0].Services[1].Proposal, d, active, items
	}
	card, d, active, items := look()
	ask := func() string { return s.askFor(ctx, "vm", "web", []string{"web/db", "web/web", "web/web"}) }
	if a := ask(); a != "" {
		t.Errorf("con el MCP apagado: %s", a)
	}
	s.mcpToken = testMCPToken
	if a := ask(); !strings.Contains(a, "arreglar web/web (host vm)") || !strings.Contains(a, "Rechacé la propuesta #2.") {
		t.Errorf("pedido: %s", a)
	}
	open := y.propose(t, change("nginx:2", "nginx:4"))
	if a := ask(); a != "" {
		t.Errorf("con una abierta: %s", a)
	}
	if err := y.Reject(ctx, open.ID, "esa no"); err != nil {
		t.Fatal(err)
	}
	if a := ask(); !strings.Contains(a, "mi respuesta está en el informe") || strings.Contains(a, "esa no") {
		t.Errorf("pedido tras un rechazo con motivo: %s", a)
	}
	if card == nil || card.ID != p.ID || d.Proposal == nil || d.Proposal.ID != p.ID || len(active) != 1 || len(items) != 0 {
		t.Errorf("con el servicio caído: %v %v %v %v", card, d.Proposal, active, items)
	}
	mon.st["web/web"] = status.Up
	card, d, active, items = look()
	if a := ask(); a != "" {
		t.Errorf("con el servicio arriba: %s", a)
	}
	if card != nil || d.Proposal != nil || d.ProposalsHref == "" || len(active) != 0 || len(items) != 1 {
		t.Errorf("con el servicio arriba: %v %v %v %v", card, d.Proposal, active, items)
	}
}

// Un servicio caído está en las activas aunque no avise por Telegram, y no
// cuando vuelve; uno oculto sin avisos no está.
func TestCaidasEnLaCampanita(t *testing.T) {
	y := newToy(t)
	ctx := context.Background()
	mon := &fakeMonitor{snap: toySnap{}.Snapshot(), st: map[string]status.State{"web/web": status.Down, "web/db": status.Up, "router": status.Up}}
	s := &server{props: y.proposals, poller: toySnap{}, mon: mon, prefs: y.st, notif: y.st, logger: slog.New(slog.DiscardHandler)}
	n := s.notifications(ctx, time.Now())
	if len(n.Active) != 1 || n.Active[0].ID != "dweb/web" || n.Level != StateDown {
		t.Errorf("caído: %+v", n)
	}
	if err := y.st.Hide(ctx, serviceKey("web/web"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := s.notifications(ctx, time.Now()); len(n.Active) != 0 {
		t.Errorf("oculto: %+v", n.Active)
	}
}
