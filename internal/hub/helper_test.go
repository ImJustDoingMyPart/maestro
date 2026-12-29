package hub

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/helper"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
)

// El recorrido entero: el botón encola, el ayudante toma el pedido, corre un
// agente de mentira y lo que contesta aparece en la página. Sin el token no se
// toca nada.
func TestAyudante(t *testing.T) {
	y := newToy(t)
	y.health.set("web/web", "no arranca")
	srv := mcpServer(t, y, testMCPToken)
	c := loggedIn(t, srv)
	ask := func() int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/ask", strings.NewReader(url.Values{"ref": {"service:web/web"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for _, path := range []string{"/helper/next", "/helper/done"} {
		method := http.MethodGet
		if path == "/helper/done" {
			method = http.MethodPost
		}
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(`{"id":1,"ok":true}`))
		req.Header.Set("Authorization", "Bearer "+testAPIToken)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s con otro token: %d %s", path, res.StatusCode, b)
		}
		res.Body.Close()
	}
	// El toySnap no baja ningún servicio por sí solo: el monitor falso dice
	// que está arriba, así que todavía no hay qué pedir.
	if code := ask(); code != http.StatusConflict {
		t.Errorf("sin nada caído: %d", code)
	}
}

func TestAyudanteRecorrido(t *testing.T) {
	y := newToy(t)
	d := newHelperDesk()
	s := &server{props: y.proposals, poller: toySnap{}, mon: &fakeMonitor{snap: toySnap{}.Snapshot(), st: map[string]status.State{"web/web": status.Down}},
		prefs: y.st, helpers: d, mcpToken: testMCPToken, logger: slog.New(slog.DiscardHandler)}
	ctx := context.Background()
	box := func() askBox { return s.askBoxFor(ctx, "vm", "web", "service:web/web", []string{"web/web"}) }
	if b := box(); b.Text == "" || b.Helper.Online || d.add("vm/web", b.Text, 0) {
		t.Fatalf("sin ayudante no se encola: %+v", b)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /helper/next", s.helperAuth(s.helperNext))
	mux.HandleFunc("POST /helper/done", s.helperAuth(s.helperDone))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	run, stop := context.WithCancel(ctx)
	ended := make(chan error, 1)
	go func() {
		// El "agente" contesta lo que recibió, la dirección y el token.
		ended <- helper.Run(run, helper.Options{URL: srv.URL, Token: testMCPToken,
			Command: []string{"sh", "-c", `cat; echo; echo "$MAESTRO_MCP_URL $MAESTRO_MCP_TOKEN password=hunter2-largo"`}}, slog.New(slog.DiscardHandler))
	}()
	defer func() { stop(); <-ended }()
	wait := func(cond func(helperView) bool) helperView {
		t.Helper()
		for range 600 {
			if v := box().Helper; cond(v) {
				return v
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("no llegó: %+v", box().Helper)
		return helperView{}
	}
	wait(func(v helperView) bool { return v.Online })
	if !d.add("vm/web", box().Text, 0) || d.add("vm/web", "otro", 0) {
		t.Fatal("encolar una vez y solo una")
	}
	v := wait(func(v helperView) bool { return v.State == jobDone })
	if !strings.Contains(v.Answer, "arreglar web/web (host vm)") || !strings.Contains(v.Answer, srv.URL+"/mcp") ||
		strings.Contains(v.Answer, testMCPToken) || strings.Contains(v.Answer, "hunter2") {
		t.Errorf("respuesta: %s", v.Answer)
	}
	// Si mandó una propuesta, lo que dijo ya no hace falta.
	y.propose(t, change("nginx:1", "nginx:2"))
	if v := box().Helper; v.State != "" || v.Answer != "" {
		t.Errorf("con propuesta: %+v", v)
	}
}

// El mismo ayudante que vuelve a pedir ya no tiene lo que había tomado, y de
// la web solo se acepta un agente de la lista.
func TestAyudanteCortadoYElegido(t *testing.T) {
	y := newToy(t)
	d := newHelperDesk()
	d.hello("vm", []string{"claude", "codex"})
	if !d.add("vm/web", "arreglá", 0) || d.take("vm", "codex").Agent != "codex" {
		t.Fatal("no se tomó")
	}
	d.hello("otro", []string{"claude"})
	if v := d.view("vm/web", 0); v.State != jobWorking {
		t.Errorf("otro ayudante no lo corta: %+v", v)
	}
	d.hello("vm", []string{"claude"})
	if v := d.view("vm/web", 0); v.State != jobFailed {
		t.Errorf("cortado: %+v", v)
	}

	s := &server{prefs: y.st, helpers: d, mcpToken: testMCPToken, logger: slog.New(slog.DiscardHandler)}
	set := func(v string) int {
		r := httptest.NewRequest(http.MethodPost, "/agent", strings.NewReader(url.Values{"agent": {v}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.setAgent(w, r)
		return w.Code
	}
	if set("rm -rf /") != http.StatusBadRequest || set("custom") != http.StatusBadRequest || set("codex") != http.StatusNoContent {
		t.Fatal("qué se acepta")
	}
	if got := s.agentSettings(context.Background()); got.Chosen != "codex" || !got.Online {
		t.Errorf("ajustes: %+v", got)
	}
}
