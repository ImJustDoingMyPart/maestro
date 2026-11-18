package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func notifStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAlarmas(t *testing.T) {
	s, ctx := notifStore(t), context.Background()
	t0 := time.UnixMilli(1_800_000_000_000)
	id, err := s.AddAlarm(ctx, Alarm{Key: "temp/pve", Host: "pve", Kind: "temp", Level: "warn", Title: "T", Detail: "81", Opened: t0, Changed: t0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddAlarm(ctx, Alarm{Key: "temp/pve", Host: "pve", Kind: "temp", Level: "warn", Opened: t0, Changed: t0}); err == nil {
		t.Error("dos alarmas abiertas con la misma clave")
	}
	if err := s.RaiseAlarm(ctx, id, "crit", "91", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	open, err := s.OpenAlarms(ctx)
	if err != nil || len(open) != 1 || open[0].Level != "crit" || open[0].Detail != "91" || !open[0].Closed.IsZero() {
		t.Fatalf("abiertas: %+v, %v", open, err)
	}
	if err := s.CloseAlarm(ctx, id, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if open, _ := s.OpenAlarms(ctx); len(open) != 0 {
		t.Errorf("sigue abierta: %+v", open)
	}
	// Cerrada, la clave se puede volver a abrir.
	if _, err := s.AddAlarm(ctx, Alarm{Key: "temp/pve", Host: "pve", Kind: "temp", Level: "warn", Opened: t0, Changed: t0}); err != nil {
		t.Error(err)
	}
	closed, err := s.ClosedAlarms(ctx, t0, 10)
	if err != nil || len(closed) != 1 || !closed[0].Closed.Equal(t0.Add(time.Hour)) {
		t.Fatalf("cerradas: %+v, %v", closed, err)
	}
	if err := s.DeleteClosedAlarms(ctx, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if closed, _ := s.ClosedAlarms(ctx, t0, 10); len(closed) != 0 {
		t.Errorf("no se borró: %+v", closed)
	}
	if open, _ := s.OpenAlarms(ctx); len(open) != 1 {
		t.Errorf("borrar las cerradas tocó una abierta: %+v", open)
	}
}

func TestContadoresDeAlarmas(t *testing.T) {
	s, ctx := notifStore(t), context.Background()
	for _, v := range []int64{3, 5} {
		if err := s.SetAlarmCounter(ctx, "pve/X/pending", v); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.AlarmCounters(ctx)
	if err != nil || got["pve/X/pending"] != 5 {
		t.Errorf("%v, %v", got, err)
	}
}

func TestCambiosDeCaido(t *testing.T) {
	s, ctx := notifStore(t), context.Background()
	t0 := time.UnixMilli(1_800_000_000_000)
	for i, e := range [][2]string{{"", "up"}, {"up", "degraded"}, {"degraded", "down"}, {"down", "down"}, {"down", "up"}} {
		if _, err := s.AddStateEvent(ctx, StateEvent{Service: "a", At: t0.Add(time.Duration(i) * time.Minute), From: e[0], To: e[1], Reason: "r"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.StateChanges(ctx, t0, 10)
	if err != nil || len(got) != 2 || got[0].To != "up" || got[1].To != "down" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestNotificacionesLeidas(t *testing.T) {
	s, ctx := notifStore(t), context.Background()
	if at, err := s.NotificationsSeen(ctx); err != nil || !at.IsZero() {
		t.Fatalf("%v, %v", at, err)
	}
	t0 := time.UnixMilli(1_800_000_000_000)
	for _, at := range []time.Time{t0, t0.Add(-time.Hour)} { // la segunda no retrocede
		if err := s.SetNotificationsSeen(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	if at, err := s.NotificationsSeen(ctx); err != nil || !at.Equal(t0) {
		t.Errorf("%v, %v", at, err)
	}
}
