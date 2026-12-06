package vigia

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStep(t *testing.T) {
	var sent []string
	up := true
	v := &Vigia{URL: "https://hub", Every: time.Minute, Fails: 3,
		Check: func(context.Context) error {
			if up {
				return nil
			}
			return errors.New("connection refused")
		},
		Send: func(_ context.Context, s string) error { sent = append(sent, s); return nil },
	}
	ctx := context.Background()
	t0 := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC)
	min := func(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }

	v.Step(ctx, min(0))
	up = false
	v.Step(ctx, min(1))
	v.Step(ctx, min(2))
	if len(sent) != 0 {
		t.Fatalf("avisó con dos fallas: %q", sent)
	}
	v.Step(ctx, min(3))
	if len(sent) != 1 || !strings.Contains(sent[0], "no responde desde hace 3 minutos") || !strings.Contains(sent[0], "connection refused") {
		t.Fatalf("aviso de caída = %q", sent)
	}
	v.Step(ctx, min(4)) // sigue caído: no repite
	if len(sent) != 1 {
		t.Fatalf("repitió el aviso: %q", sent)
	}
	up = true
	v.Step(ctx, min(10))
	if len(sent) != 2 || !strings.Contains(sent[1], "volvió") || !strings.Contains(sent[1], "9 minutos") {
		t.Fatalf("aviso de vuelta = %q", sent)
	}
	// Una falla suelta no avisa nada.
	up = false
	v.Step(ctx, min(11))
	up = true
	v.Step(ctx, min(12))
	if len(sent) != 2 {
		t.Fatalf("avisó por una falla suelta: %q", sent)
	}
}

// TestCheck: el 502 de Caddy cuenta como caído, y dial conecta a otra
// dirección que la del nombre.
func TestCheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	v := New("http://hub.invalid/login", addr, nil, nil)
	if err := v.Check(context.Background()); err != nil {
		t.Fatalf("con dial: %v", err)
	}
	status = http.StatusBadGateway
	if err := v.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("502 = %v", err)
	}
}
