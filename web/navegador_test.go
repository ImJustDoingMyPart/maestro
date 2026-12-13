package web

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// navegadores son los nombres de Chromium que se buscan en el PATH si no
// está MAESTRO_NAVEGADOR.
var navegadores = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "brave", "brave-browser", "brave-origin"}

// TestNavegador recorre la interfaz en un Chromium de verdad con
// e2e/navegador.mjs: un hub real con un servicio externo y un usuario, y
// uno en modo demo. Se saltea con -short, sin Node, sin playwright-core o
// sin un Chromium (MAESTRO_NAVEGADOR o uno de navegadores en el PATH).
func TestNavegador(t *testing.T) {
	if testing.Short() {
		t.Skip("abre un navegador")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("sin Node")
	}
	if _, err := os.Stat("node_modules/playwright-core/package.json"); err != nil {
		t.Skip("falta playwright-core (go generate ./web lo instala)")
	}
	nav := os.Getenv("MAESTRO_NAVEGADOR")
	for _, n := range navegadores {
		if nav != "" {
			break
		}
		nav, _ = exec.LookPath(n)
	}
	if nav == "" {
		t.Skip("sin Chromium: MAESTRO_NAVEGADOR=/ruta/al/navegador")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "maestro")
	if out, err := exec.Command("go", "build", "-o", bin, "../cmd/maestro").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cfg := filepath.Join(dir, "maestro.yaml")
	db := filepath.Join(dir, "maestro.db")
	const usuario, clave = "prueba", "clave-de-prueba-123"
	hub, demo := libre(t), libre(t)
	// El servicio externo es un check TCP al mismo hub: siempre arriba.
	yaml := "language: es\nservices:\n  web:\n    name: Web de prueba\n    group: Red\n    check:\n      tcp: " + hub + "\n      interval: 5s\ngroups: [Red]\n"
	if err := os.WriteFile(cfg, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	passwd := exec.Command(bin, "passwd", "-db", db, "-user", usuario)
	passwd.Stdin = strings.NewReader(clave + "\n")
	if out, err := passwd.CombinedOutput(); err != nil {
		t.Fatalf("passwd: %v\n%s", err, out)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	arrancar := func(args ...string) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	}
	arrancar("serve", "-dev", "-listen", hub, "-config", cfg, "-db", db)
	arrancar("serve", "-demo", "-listen", demo)
	for _, a := range []string{hub, demo} {
		esperar(t, "http://"+a+"/login")
	}

	cmd := exec.Command("node", "e2e/navegador.mjs")
	cmd.Env = append(os.Environ(), "NAVEGADOR="+nav, "HUB=http://"+hub, "DEMO=http://"+demo, "USUARIO="+usuario, "CLAVE="+clave)
	out, err := cmd.CombinedOutput()
	if err != nil {
		for l := range strings.Lines(string(out)) {
			t.Error(strings.TrimSpace(l))
		}
		t.Fatalf("navegador.mjs: %v", err)
	}
}

// libre devuelve una dirección 127.0.0.1:puerto libre.
func libre(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// esperar espera a que url responda, hasta 10 segundos.
func esperar(t *testing.T, url string) {
	for hasta := time.Now().Add(10 * time.Second); time.Now().Before(hasta); time.Sleep(100 * time.Millisecond) {
		if r, err := http.Get(url); err == nil {
			r.Body.Close()
			return
		}
	}
	t.Fatalf("%s no respondió", url)
}
