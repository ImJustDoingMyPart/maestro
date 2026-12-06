package web

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestNode corre los tests de la lógica pura de la interfaz (src/*.test.ts:
// los niveles de log, el buffer del visor, los problemas del compose) con
// el corredor de Node, que lee TypeScript sin compilar. Como TestTipos, se
// saltea sin Node.
func TestNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("sin Node no corren los tests de la interfaz")
	}
	readSources(t)
	files, err := filepath.Glob("src/*.test.ts")
	if err != nil || len(files) == 0 {
		t.Fatalf("no encontré los tests de src/: %v", err)
	}
	out, err := exec.Command("node", append([]string{"--test"}, files...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}
