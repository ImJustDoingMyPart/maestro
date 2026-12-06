package web

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// El bundle commiteado tiene que salir de src/ tal como está: si alguien
// cambia src/ y se olvida de go generate, el binario llevaría el JS viejo.
// El test corre el mismo vite build de go generate, con la salida en un
// directorio temporal, y compara archivo por archivo (los mismos nombres,
// que llevan el hash de los chunks, y el mismo contenido). Sin Node o sin
// los paquetes de npm (npm ci los instala) el test se saltea.
func TestBundleAlDia(t *testing.T) {
	if testing.Short() {
		t.Skip("compila el bundle")
	}
	// go test guarda en caché el resultado y solo lo invalida si cambian
	// los archivos que abrió este proceso: los que lee Vite no cuentan.
	// Por eso se leen acá también, con la configuración y el lockfile.
	readSources(t)
	for _, f := range []string{"package.json", "package-lock.json", "vite.config.ts"} {
		if _, err := os.ReadFile(f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat("node_modules/.package-lock.json"); err != nil {
		t.Skip("faltan los paquetes de npm (go generate ./web los instala)")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("sin Node no se compila la interfaz")
	}

	const committed = "static/gen/app"
	out := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command("node", "node_modules/vite/bin/vite.js", "build", "--logLevel", "warn", "--emptyOutDir", "--outDir", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("vite build: %v\n%s", err, b)
	}

	names := func(dir string) []string {
		es, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range es {
			out = append(out, e.Name())
		}
		return out
	}
	built, have := names(out), names(committed)
	if !slices.Equal(built, have) {
		t.Fatalf("%s tiene %v y src/ da %v: correr go generate ./web", committed, have, built)
	}
	for _, n := range built {
		got, _ := os.ReadFile(filepath.Join(out, n))
		want, _ := os.ReadFile(filepath.Join(committed, n))
		if !bytes.Equal(got, want) {
			t.Errorf("%s/%s no está al día con src/: correr go generate ./web", committed, n)
		}
	}
}

// readSources lee todo src/ (con las subcarpetas): ver el comentario de
// TestBundleAlDia sobre la caché de go test.
func readSources(t *testing.T) {
	t.Helper()
	err := filepath.WalkDir("src", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		_, err = os.ReadFile(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Lo que las plantillas piden de static/ tiene que existir: un cambio en
// cómo Vite reparte el CSS (un archivo que pasa a llamarse distinto) deja
// la página sin estilos sin que nada más falle.
func TestPlantillasPidenLoQueHay(t *testing.T) {
	pedido := regexp.MustCompile(`(?:href|src)="/static/([^"]+)"`)
	plantillas, err := filepath.Glob("templates/*.html")
	if err != nil || len(plantillas) == 0 {
		t.Fatalf("sin plantillas: %v", err)
	}
	for _, p := range plantillas {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range pedido.FindAllStringSubmatch(string(src), -1) {
			if _, err := os.Stat(filepath.Join("static", m[1])); err != nil {
				t.Errorf("%s pide /static/%s, que no existe", p, m[1])
			}
		}
	}
}
