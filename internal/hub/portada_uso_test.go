package hub

import (
	"slices"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

func TestHorasDe(t *testing.T) {
	hasta := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	hora := func(h int, min int) time.Time { // h horas después del comienzo
		return hasta.Add(-24*time.Hour + time.Duration(h)*time.Hour + time.Duration(min)*time.Minute)
	}
	todas := func(v float64) []float64 {
		out := make([]float64, 24)
		for i := range out {
			out[i] = v
		}
		return out
	}

	if got := horasDe(nil, status.Up, hasta); !slices.Equal(got, todas(1)) {
		t.Errorf("sin cambios y arriba: %v", got)
	}
	if got := horasDe(nil, status.Stopped, hasta); !slices.Equal(got, todas(-1)) {
		t.Errorf("sin cambios y detenido: %v", got)
	}
	// Arriba hasta la hora 20, caído 10 minutos, degradado de la 22 en
	// adelante.
	ev := []store.StateEvent{
		{At: hora(20, 10), From: "up", To: "down"},
		{At: hora(20, 20), From: "down", To: "up"},
		{At: hora(22, 30), From: "up", To: "degraded"},
	}
	want := todas(1)
	want[20], want[22], want[23] = 0, 0.5, 0.5
	if got := horasDe(ev, status.Degraded, hasta); !slices.Equal(got, want) {
		t.Errorf("con cambios:\n got %v\nwant %v", got, want)
	}
	// Detenido y después arriba en la misma hora: cuenta arriba.
	ev = []store.StateEvent{{At: hora(5, 30), From: "stopped", To: "up"}}
	want = todas(-1)
	for i := 5; i < 24; i++ {
		want[i] = 1
	}
	if got := horasDe(ev, status.Up, hasta); !slices.Equal(got, want) {
		t.Errorf("de detenido a arriba:\n got %v\nwant %v", got, want)
	}
}

func TestUsoPortada(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	svcs := []catalog.Service{
		{ID: "vm/immich/server", Name: "server", Source: catalog.SourceCompose, Host: "vm", Project: "immich", Group: "Medios",
			Containers: []catalog.Container{{Host: "vm", ID: "c1"}}},
		{ID: "vm/immich/db", Name: "db", Source: catalog.SourceCompose, Host: "vm", Project: "immich", Group: "Medios",
			Containers: []catalog.Container{{Host: "vm", ID: "c2"}}},
		{ID: "vm/caddy/caddy", Name: "caddy", Source: catalog.SourceCompose, Host: "vm", Project: "caddy", Group: "Red", Separate: true,
			Containers: []catalog.Container{{Host: "vm", ID: "c3"}}},
	}
	st := func(id string) status.Status {
		if id == "vm/immich/db" {
			return status.Status{State: status.Degraded}
		}
		return status.Status{State: status.Up}
	}
	groups, _ := buildGroups(svcs, st, uiPrefs{})
	systems := map[string]agent.System{"vm": {Containers: []agent.ContainerStats{
		{ID: "c1", CPU: 10, Mem: 100}, {ID: "c2", CPU: 2.5, Mem: 50},
	}}}
	events := []store.StateEvent{{Service: "vm/immich/db", At: now.Add(-30 * time.Minute), From: "up", To: "degraded"}}
	usoPortada(groups, systems, events, st, now)

	cards := map[string]serviceCard{}
	for _, g := range groups {
		for _, c := range g.Services {
			cards[c.Name] = c
		}
	}
	im, ca := cards["immich"], cards["caddy"]
	if im.Host != "vm" || im.CPU == nil || *im.CPU != 12.5 || *im.Mem != 150 {
		t.Errorf("stack immich: host %q cpu %v mem %v", im.Host, im.CPU, im.Mem)
	}
	if len(im.Hours) != 24 || im.Hours[22] != 1 || im.Hours[23] != 0.5 {
		t.Errorf("horas del stack (lo peor de sus servicios): %v", im.Hours)
	}
	if ca.Host != "vm" || ca.CPU != nil || ca.Mem != nil {
		t.Errorf("caddy sin muestra: host %q cpu %v mem %v", ca.Host, ca.CPU, ca.Mem)
	}
	if len(ca.Hours) != 24 || ca.Hours[0] != 1 {
		t.Errorf("horas de caddy: %v", ca.Hours)
	}
}
