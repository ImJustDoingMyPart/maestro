package helper

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// Ningún preset lleva el token en los argumentos, y lo que escriben lo lee
// solo su dueño.
func TestPresetsSinElTokenALaVista(t *testing.T) {
	const token = "tok-0123456789abcdef0123456789abcdef"
	o := Options{URL: "http://hub", Token: token}
	for _, agent := range Presets {
		dir := t.TempDir()
		r, err := prepare(agent, dir, o, "arreglá web")
		if err != nil {
			t.Fatal(agent, err)
		}
		if strings.Contains(strings.Join(r.args, " "), token) || r.args[0] != agent {
			t.Errorf("%s: %q", agent, r.args)
		}
		if err := checkPrivate(dir, t); err != nil {
			t.Fatal(err)
		}
	}
	if args := codexArgs("u"); !slices.Contains(args, "shell_tool") || !slices.Contains(args, "read-only") {
		t.Errorf("codex: %q", args)
	}
	if !slices.Equal(Installed([]string{"x"}), []string{Custom}) {
		t.Error("con comando propio solo está ese")
	}
}

func checkPrivate(dir string, t *testing.T) error {
	entries, err := os.ReadDir(dir)
	for _, e := range entries {
		path := dir + "/" + e.Name()
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s lo lee cualquiera: %v", path, info.Mode())
		}
		if info.IsDir() {
			if err := checkPrivate(path, t); err != nil {
				return err
			}
		}
	}
	return err
}

// systemd expande $ y % en ExecStart, y lee barras y comillas en el
// EnvironmentFile.
func TestArchivosDelServicio(t *testing.T) {
	unit := unitFile("/e", "/bin/maestro", []string{"-url", "http://h", "--", "sh", "-c", `echo "$MAESTRO_MCP_TOKEN" 100%`})
	if !strings.Contains(unit, `"echo \"$$MAESTRO_MCP_TOKEN\" 100%%"`) {
		t.Errorf("unidad:\n%s", unit)
	}
	if env := envFile(`a\b"c`, "/bin"); env != "MAESTRO_MCP_TOKEN=\"a\\\\b\\\"c\"\nPATH=\"/bin\"\n" {
		t.Errorf("env: %q", env)
	}
}
