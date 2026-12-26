package agent

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Con errores de verdad: el puerto cerrado y un token que no es dicen que
// la máquina está; un pedido que nadie contesta, no.
func TestMachineUp(t *testing.T) {
	token := strings.Repeat("t", MinTokenLen)
	h, err := NewHandler(nil, nil, nil, token, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	_, err = NewClient(srv.URL, "otro", "").Containers(t.Context())
	if err == nil || !MachineUp(err) {
		t.Errorf("token inválido: %v", err)
	}
	srv.Close()
	_, err = NewClient(srv.URL, token, "").Containers(t.Context())
	if err == nil || !MachineUp(err) {
		t.Errorf("puerto cerrado: %v", err)
	}

	tls := httptest.NewTLSServer(h)
	defer tls.Close()
	_, err = NewClient(tls.URL, token, strings.Repeat("ab", 32)).Containers(t.Context())
	if err == nil || !MachineUp(err) {
		t.Errorf("otro certificado: %v", err)
	}

	gate := make(chan struct{})
	mute := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-gate }))
	defer mute.Close()
	defer close(gate)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err = NewClient(mute.URL, token, "").Containers(ctx); err == nil || MachineUp(err) {
		t.Errorf("sin respuesta: %v", err)
	}
}
