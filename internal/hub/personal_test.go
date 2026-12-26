package hub

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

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
