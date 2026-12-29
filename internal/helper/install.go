package helper

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// unit es el nombre del servicio de usuario de systemd.
const unit = "maestro-helper.service"

// Install deja el ayudante como servicio de usuario de systemd, con el PATH de
// quien lo instala (ahí está claude) y el token en un archivo que solo él lee.
func Install(o Options, args []string, out io.Writer) error {
	if o.Token == "" {
		return errors.New("MAESTRO_MCP_TOKEN is not set")
	}
	if len(Installed(o.Command)) == 0 {
		return errors.New("claude, codex and agy are not in PATH: install one and sign in, or set another command after --")
	}
	if strings.ContainsAny(o.Token+os.Getenv("PATH"), "\r\n") {
		return errors.New("MAESTRO_MCP_TOKEN and PATH must be a single line")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	env := filepath.Join(config, "maestro", "helper.env")
	service := filepath.Join(config, "systemd", "user", unit)
	files := []struct {
		path, content string
		mode          os.FileMode
	}{
		{env, envFile(o.Token, os.Getenv("PATH")), 0o600},
		{service, unitFile(env, self, args), 0o644},
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, []byte(f.content), f.mode); err != nil {
			return err
		}
		if err := os.Chmod(f.path, f.mode); err != nil {
			return err
		}
	}
	if err := systemctl(out, "daemon-reload"); err != nil {
		return err
	}
	if err := systemctl(out, "enable", unit); err != nil {
		return err
	}
	if err := systemctl(out, "restart", unit); err != nil {
		return err
	}
	fmt.Fprintf(out, "installed %s\nto keep it running without an open session: loginctl enable-linger\n", service)
	return nil
}

// envFile entrecomilla los valores: systemd lee barras y comillas.
func envFile(token, path string) string {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")
	return `MAESTRO_MCP_TOKEN="` + q.Replace(token) + "\"\nPATH=\"" + q.Replace(path) + "\"\n"
}

// unitFile escribe el servicio. En ExecStart systemd expande % y $, así que van
// doblados: si no, "$MAESTRO_MCP_TOKEN" en un comando propio terminaría a la
// vista en ps.
func unitFile(env, self string, args []string) string {
	q := strings.NewReplacer("%", "%%", "$", "$$")
	exe := []string{strconv.Quote(q.Replace(self)), "helper"}
	for _, a := range args {
		exe = append(exe, strconv.Quote(q.Replace(a)))
	}
	return "[Unit]\nDescription=Maestro helper: runs the AI agent when you ask for a fix\n\n[Service]\nEnvironmentFile=" + env +
		"\nExecStart=" + strings.Join(exe, " ") + "\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n"
}

// Uninstall lo para y borra lo que escribió Install.
func Uninstall(out io.Writer) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	err = systemctl(out, "disable", "--now", unit)
	for _, p := range []string{filepath.Join(config, "systemd", "user", unit), filepath.Join(config, "maestro", "helper.env")} {
		if e := os.Remove(p); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}
	return errors.Join(err, systemctl(out, "daemon-reload"))
}

func systemctl(out io.Writer, args ...string) error {
	cmd := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl --user %s: %w", strings.Join(args, " "), err)
	}
	return nil
}
