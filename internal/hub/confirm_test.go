package hub

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/auth"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// TestConfirmarContraseña: con una sesión vieja, guardar y las acciones
// piden la contraseña; leer y validar, no.
func TestConfirmarContraseña(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash, _ := auth.HashPassword("una-contraseña-larga")
	if err := st.SetPassword(ctx, "admin", hash, time.Now()); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	fs := &fakeStacks{diff: "+x"}
	snap := stackSnap()
	h, err := newHandler(fixedSnapshot(snap), nil, fs, &fakeMonitor{snap: snap}, st, auth.NewSessions(st, false, logger), testAPIToken, logger)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := loggedIn(t, srv)

	save := func() int {
		code, _ := postJSON(t, c, srv, "/stacks/vm/media/files/compose", map[string]string{"content": "nuevo", "hash": "sha256:1"})
		return code
	}
	confirm := func(password string) int {
		res := postForm(t, c, srv.URL+"/confirm", url.Values{"password": {password}}, srv.URL)
		res.Body.Close()
		return res.StatusCode
	}
	if code := save(); code != http.StatusOK {
		t.Fatalf("recién entrado, guardar = %d", code)
	}

	expireConfirmations(t, path)
	fs.written = ""
	if code := save(); code != http.StatusPreconditionRequired || fs.written != "" {
		t.Errorf("sin confirmar, guardar = %d (escribió %q), quería 428", code, fs.written)
	}
	if code, _ := postJSON(t, c, srv, "/stacks/vm/media/actions/up", nil); code != http.StatusPreconditionRequired {
		t.Errorf("sin confirmar, up = %d, quería 428", code)
	}
	if code, _ := postJSON(t, c, srv, "/stacks/vm/media/files/compose/check", map[string]string{"content": "x"}); code != http.StatusOK {
		t.Errorf("validar no escribe nada: = %d, quería 200", code)
	}
	if code := confirm("mala"); code != http.StatusUnauthorized {
		t.Errorf("confirmar con otra contraseña = %d, quería 401", code)
	}
	if code := save(); code != http.StatusPreconditionRequired {
		t.Errorf("después de una confirmación mala, guardar = %d", code)
	}
	if code := confirm("una-contraseña-larga"); code != http.StatusNoContent {
		t.Errorf("confirmar = %d, quería 204", code)
	}
	if code := save(); code != http.StatusOK {
		t.Errorf("confirmado, guardar = %d", code)
	}

	// Las confirmaciones malas cuentan para el límite de la IP.
	for range loginMaxFails {
		confirm("mala")
	}
	if code := confirm("una-contraseña-larga"); code != http.StatusTooManyRequests {
		t.Errorf("pasado el límite, confirmar = %d, quería 429", code)
	}
	// Sin sesión no hay nada que confirmar.
	res := postForm(t, client(t), srv.URL+"/confirm", url.Values{"password": {"una-contraseña-larga"}}, srv.URL)
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Errorf("confirmar sin sesión = %d, quería 303", res.StatusCode)
	}
}

// expireConfirmations vence las confirmaciones escribiendo en la base.
func expireConfirmations(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE sessions SET confirmed_at = ?`, time.Now().Add(-auth.ConfirmTTL).Unix()); err != nil {
		t.Fatal(err)
	}
}
