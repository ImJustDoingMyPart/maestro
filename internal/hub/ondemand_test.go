package hub

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/checks"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// Frigate, que se prende y se apaga con la cámara: apagado no es caída ni
// avisa, las fallas de su check mientras no está no se acumulan ni se guardan
// (tampoco con el agent sin responder), y al prenderse tiene un rato para
// contestar. Si después no contesta, cae.
func TestMonitorPuedeEstarApagado(t *testing.T) {
	st, _ := openStore(t)
	m, _ := newTestMonitor(t, st)
	now := time.Now()
	m.now = func() time.Time { return now }
	var told []store.StateEvent
	m.notify = func(_ catalog.Service, e store.StateEvent) { told = append(told, e) }

	hostOK := true
	c := catalog.Container{ID: "a", Name: "frigate", State: "running", Host: "vm", StartedAt: now.Add(-time.Hour), RestartPolicy: "unless-stopped"}
	poll := func() status.State {
		m.Update(Snapshot{At: now, Hosts: []HostStatus{{Name: "vm", OK: hostOK}}, Services: []catalog.Service{{
			ID: "frigate/frigate", Source: catalog.SourceCompose, Host: "vm", Project: "frigate", Containers: []catalog.Container{c},
			Checks: []catalog.Check{{Kind: catalog.CheckHTTP, Target: "http://127.0.0.1:1", Interval: time.Hour}}}}})
		return m.Status("frigate/frigate").State
	}
	check := func(ok bool) status.State {
		m.onResult(checks.Result{Key: checks.Key{Service: "frigate/frigate", Kind: catalog.CheckHTTP}, At: now, OK: ok, Detail: "no resuelve frigate"})
		return m.Status("frigate/frigate").State
	}
	want := func(que string, got, want status.State) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %s, quería %s", que, got, want)
		}
	}

	if err := st.SetOnDemand(context.Background(), "service:frigate/frigate", true, now); err != nil {
		t.Fatal(err)
	}
	poll()
	want("andando", check(true), status.Up)
	want("falla antes de saber que se apagó", check(false), status.Up)

	c.State, c.ExitCode = "exited", 143
	want("apagado", poll(), status.Stopped)
	before, err := st.LatestCheckResults(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		want("falla apagado", check(false), status.Stopped)
	}
	hostOK = false
	want("apagado, sin agent", poll(), status.Unknown)
	want("falla sin agent", check(false), status.Unknown)
	hostOK = true
	want("volvió el agent", poll(), status.Stopped)
	if after, _ := st.LatestCheckResults(context.Background(), 100); len(after) != len(before) {
		t.Errorf("se guardaron %d resultados con el servicio apagado", len(after)-len(before))
	}

	c.State, c.StartedAt = "running", now
	want("prendido", poll(), status.Up)
	check(false)
	want("arrancando", poll(), status.Up)
	for _, e := range told {
		if worthAlert(status.State(e.From), status.State(e.To)) {
			t.Errorf("avisó: %+v", e)
		}
		if e.From != "" && !routineSwitch(e) {
			t.Errorf("a la campanita: %+v", e)
		}
	}

	now = now.Add(3 * time.Minute)
	for range 3 {
		check(false)
	}
	want("prendido y sin contestar", poll(), status.Down)

	// Sacar la opción vuelve a lo de siempre, sin esperar otra vuelta.
	c.State = "exited"
	want("apagado otra vez", poll(), status.Stopped)
	if err := st.SetOnDemand(context.Background(), "service:frigate/frigate", false, now); err != nil {
		t.Fatal(err)
	}
	m.ReloadOnDemand()
	want("sin la opción", m.Status("frigate/frigate").State, status.Down)
}

// El motivo de un stack cuenta los servicios mal cuando son más de uno.
func TestStackReason(t *testing.T) {
	row := func(ss ...State) (out []memberRow) {
		for _, s := range ss {
			out = append(out, memberRow{State: s})
		}
		return out
	}
	for want, in := range map[string][]memberRow{
		"":                               row(StateDown, StateUp, StateStopped),
		"2 de 3 servicios caídos":        row(StateDown, StateDown, StateUp),
		"2 de 3 servicios con problemas": row(StateDown, StateDegraded, StateUp),
		"3 de 4 servicios detenidos":     row(StateStopped, StateStopped, StateStopped, StateUp),
	} {
		if got := stackReason(in); got != want {
			t.Errorf("%v: %q, quería %q", in, got, want)
		}
	}
}

// El interruptor de la interfaz, para un servicio y para un stack entero: lo
// que fija el archivo no se toca, ni lo que se sacó del stack.
func TestInterruptorPuedeEstarApagado(t *testing.T) {
	cfg, err := config.Parse([]byte("hosts:\n  vm: { agent: http://vm:9101, token: t }\n"+
		"services:\n  frigate/mosquitto: { on_demand: false }\n"), func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	srv, c := hubWith(t, cfg, []agent.Container{
		composeContainer("frigate", "frigate", "frigate", "running", ""),
		composeContainer("mosquitto", "frigate", "mosquitto", "running", ""),
		composeContainer("watch", "frigate", "watch", "running", ""),
	})
	for _, tt := range []struct {
		key  string
		want int
	}{
		{"service:frigate/frigate", http.StatusSeeOther},
		{"service:frigate/mosquitto", http.StatusConflict},
		{"stack:vm/no-existe", http.StatusNotFound},
		{"service:no/existe", http.StatusNotFound},
	} {
		res := postForm(t, c, srv.URL+"/on-demand", url.Values{"key": {tt.key}, "on": {"1"}}, srv.URL)
		res.Body.Close()
		if res.StatusCode != tt.want {
			t.Errorf("%s = %d, quería %d", tt.key, res.StatusCode, tt.want)
		}
	}
	_, m, _, ok := findAPICard(portadaData(t, c, srv), "service:frigate/frigate")
	if !ok || m == nil || !m.OnDemand || m.OnDemandLocked {
		t.Errorf("en la portada: %+v", m)
	}
	if _, m, _, _ := findAPICard(portadaData(t, c, srv), "service:frigate/mosquitto"); m == nil || m.OnDemand || !m.OnDemandLocked {
		t.Errorf("fijado por el archivo: %+v", m)
	}

	set := func(key, on string) {
		t.Helper()
		res := postForm(t, c, srv.URL+"/on-demand", url.Values{"key": {key}, "on": {on}}, srv.URL)
		res.Body.Close()
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s = %d", key, res.StatusCode)
		}
	}
	check := func(que, key string, want bool) {
		t.Helper()
		card, m, _, ok := findAPICard(portadaData(t, c, srv), key)
		got := card.OnDemand
		if m != nil {
			got = m.OnDemand
		}
		if !ok || got != want {
			t.Errorf("%s: %s = %v, quería %v", que, key, got, want)
		}
	}
	const stack = "stack:vm/frigate"
	check("falta watch", stack, false)
	set(stack, "1")
	check("todo el stack", stack, true)
	check("todo el stack", "service:frigate/watch", true)
	check("todo el stack", "service:frigate/mosquitto", false)
	// La excepción se desmarca sola.
	set("service:frigate/watch", "0")
	check("menos uno", stack, false)
	check("menos uno", "service:frigate/frigate", true)
	set(stack, "1")
	set(stack, "0")
	check("de vuelta", "service:frigate/frigate", false)

	res := postForm(t, c, srv.URL+"/separate", url.Values{"key": {"service:frigate/watch"}, "separate": {"1"}}, srv.URL)
	res.Body.Close()
	set(stack, "1")
	check("sacado del stack", "service:frigate/watch", false)
}
