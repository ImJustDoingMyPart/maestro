package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Pasar de una pantalla a otra no recarga: lo hace src/app/lib/ruta.svelte.ts
// (ir), que además pregunta antes de perder cambios sin guardar. Asignar
// location.href o llamar a location.assign o history.pushState desde otro
// lado recarga la aplicación o la deja con la URL equivocada. Las únicas
// excepciones son el módulo mismo y api.ts, que manda al login (otra
// plantilla) cuando la sesión venció.
var navegaPorFuera = regexp.MustCompile(`location\.href\s*=[^=]|location\.(assign|replace)\(|history\.(pushState|replaceState)\(`)

func TestNavegacionPorLaRuta(t *testing.T) {
	permitidos := map[string]bool{
		filepath.Join("src", "app", "lib", "ruta.svelte.ts"): true,
		filepath.Join("src", "app", "lib", "api.ts"):         true,
	}
	err := filepath.WalkDir(filepath.Join("src", "app"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || permitidos[p] {
			return err
		}
		if !strings.HasSuffix(p, ".ts") && !strings.HasSuffix(p, ".svelte") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, linea := range strings.Split(string(b), "\n") {
			if m := navegaPorFuera.FindString(linea); m != "" {
				t.Errorf("%s:%d: %q: ir a otra pantalla va por ir() o cambiarURL() de lib/ruta.svelte.ts", p, i+1, strings.TrimSpace(m))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
