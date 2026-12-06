package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestExternos(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)

	router := External{ID: "router", Kind: "tcp", Target: "192.168.0.1:80", Interval: time.Minute}
	if err := s.CreateExternal(ctx, router, "Router", "Red", now); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateExternal(ctx, router, "Otro", "", now); !errors.Is(err, ErrExists) {
		t.Errorf("ID repetido: %v", err)
	}
	web := External{ID: "web", URL: "https://web.example.org", Description: "Sitio", Kind: "http",
		Target: "https://web.example.org/salud", Expect: 204, NoRedirects: true, Timeout: 5 * time.Second}
	if err := s.CreateExternal(ctx, web, "Web", "", now); err != nil {
		t.Fatal(err)
	}
	got, err := s.Externals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []External{router, web}) {
		t.Errorf("externos = %+v", got)
	}
	names, _ := s.Names(ctx)
	groups, _ := s.CardGroups(ctx)
	if names["service:router"] != "Router" || groups["service:router"] != "Red" || names["service:web"] != "Web" {
		t.Errorf("nombres %v, grupos %v", names, groups)
	}
	if _, ok := groups["service:web"]; ok {
		t.Error("sin grupo no tiene que guardar fila")
	}

	router.Target = "192.168.0.1:443"
	if err := s.UpdateExternal(ctx, router, "Router casa", "", now); err != nil {
		t.Fatal(err)
	}
	if e, err := s.External(ctx, "router"); err != nil || e.Target != "192.168.0.1:443" {
		t.Errorf("después de editar: %+v %v", e, err)
	}
	groups, _ = s.CardGroups(ctx)
	if _, ok := groups["service:router"]; ok {
		t.Error("grupo vacío al editar no lo sacó")
	}
	if err := s.UpdateExternal(ctx, External{ID: "nada", Kind: "tcp"}, "x", "", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("editar uno que no existe: %v", err)
	}

	if err := s.Hide(ctx, "service:router", now); err != nil {
		t.Fatal(err)
	}
	// Su historia: un resultado de check, un cambio de estado y el aviso.
	if err := s.AddCheckResult(ctx, CheckResult{Service: "router", Kind: "tcp", At: now, OK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddStateEvent(ctx, StateEvent{Service: "router", At: now, To: "up"}); err != nil {
		t.Fatal(err)
	}
	on := true
	if err := s.SetAlert(ctx, "service:router", &on, now); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteExternal(ctx, "router"); err != nil {
		t.Fatal(err)
	}
	names, _ = s.Names(ctx)
	hidden, _ := s.Hidden(ctx)
	if _, err := s.External(ctx, "router"); !errors.Is(err, ErrNotFound) {
		t.Errorf("borrado sigue: %v", err)
	}
	if _, ok := names["service:router"]; ok {
		t.Error("borrar no limpió el nombre")
	}
	if _, ok := hidden["service:router"]; ok {
		t.Error("borrar no limpió el oculto")
	}
	for _, tabla := range []string{"check_results", "state_events"} {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+tabla+" WHERE service = 'router'").Scan(&n); err != nil || n != 0 {
			t.Errorf("borrar dejó %d filas en %s (%v)", n, tabla, err)
		}
	}
	if alerts, _ := s.Alerts(ctx); len(alerts) != 0 {
		t.Errorf("borrar dejó el aviso: %v", alerts)
	}
}
