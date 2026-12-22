package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestHuella: con la huella del certificado se habla con el agent; con otra
// o sin ninguna, no, y el token no llega a salir.
func TestHuella(t *testing.T) {
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"containers":[]}`))
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	good := hex.EncodeToString(sum[:])

	if _, err := NewClient(srv.URL, testToken, good).Containers(context.Background()); err != nil {
		t.Errorf("con la huella buena: %v", err)
	}
	requests = 0
	if _, err := NewClient(srv.URL, testToken, strings.Repeat("0", 64)).Containers(context.Background()); err == nil || !strings.Contains(err.Error(), "cert_sha256") {
		t.Errorf("con otra huella = %v", err)
	}
	if _, err := NewClient(srv.URL, testToken, "").Containers(context.Background()); err == nil {
		t.Error("sin huella, un certificado autofirmado no se acepta")
	}
	if requests != 0 {
		t.Errorf("llegaron %d pedidos con un certificado que no es", requests)
	}
}

func TestParseFingerprint(t *testing.T) {
	colons := strings.TrimSuffix(strings.Repeat("AB:", 32), ":")
	if b, err := ParseFingerprint(colons); err != nil || len(b) != 32 {
		t.Errorf("con dos puntos: %v", err)
	}
	for _, bad := range []string{"", "abcd", strings.Repeat("z", 64)} {
		if _, err := ParseFingerprint(bad); err == nil {
			t.Errorf("%q se aceptó", bad)
		}
	}
}
