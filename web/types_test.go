package web

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTipos corre svelte-check sobre la interfaz (tsconfig.json) y tsc
// sobre lo que corre en Node, vite.config.ts y los tests (tsconfig.node.json,
// con los tipos de Node, que el código del navegador no ve), y falla con
// cada error o aviso que encuentren. Como TestBundleAlDia, se saltea sin
// Node o sin los paquetes de npm, y lee los mismos archivos que ellos para
// que la caché de go test no esconda un error nuevo.
func TestTipos(t *testing.T) {
	if testing.Short() {
		t.Skip("corre svelte-check")
	}
	readSources(t)
	for _, f := range []string{"package-lock.json", "tsconfig.json", "tsconfig.node.json", "vite.config.ts"} {
		if _, err := os.ReadFile(f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat("node_modules/.package-lock.json"); err != nil {
		t.Skip("faltan los paquetes de npm (go generate ./web los instala)")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("sin Node no corre svelte-check")
	}

	cmd := exec.Command("node", "node_modules/svelte-check/bin/svelte-check",
		"--tsconfig", "./tsconfig.json", "--output", "machine", "--fail-on-warnings")
	out, err := cmd.CombinedOutput()
	// Con --output machine cada problema es una línea
	// "<hora> ERROR|WARNING "<archivo>" <línea>:<columna> "<mensaje>"".
	var problems []string
	for l := range strings.Lines(string(out)) {
		f := strings.Fields(l)
		if len(f) > 1 && (f[1] == "ERROR" || f[1] == "WARNING") {
			problems = append(problems, strings.TrimSpace(strings.SplitN(l, " ", 2)[1]))
		}
	}
	for _, p := range problems {
		t.Error(p)
	}
	if err != nil && len(problems) == 0 {
		t.Fatalf("svelte-check: %v\n%s", err, out)
	}

	// tsc escribe cada error como "archivo(línea,columna): error TS…".
	out, err = exec.Command("node", "node_modules/typescript/bin/tsc", "-p", "tsconfig.node.json", "--pretty", "false").CombinedOutput()
	if err != nil {
		for l := range strings.Lines(string(out)) {
			if strings.Contains(l, ": error TS") {
				t.Error(strings.TrimSpace(l))
			}
		}
		if !strings.Contains(string(out), ": error TS") {
			t.Fatalf("tsc: %v\n%s", err, out)
		}
	}
}

// etiquetaScript es la apertura de un <script> en un .svelte.
var etiquetaScript = regexp.MustCompile(`<script\b[^>]*>`)

// TestSinJS controla que la interfaz siga entera en TypeScript: con
// allowJs en false, un .js en src/ no se revisaría y Vite lo armaría igual.
func TestSinJS(t *testing.T) {
	err := filepath.WalkDir("src", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(p, ".js") || strings.HasSuffix(p, ".mjs") {
			t.Errorf("%s: la interfaz va en TypeScript (.ts o .svelte con lang=\"ts\")", p)
		}
		if strings.HasSuffix(p, ".svelte") {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range etiquetaScript.FindAll(b, -1) {
				if !bytes.Contains(m, []byte(`lang="ts"`)) {
					t.Errorf("%s: %s sin lang=\"ts\"", p, m)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
