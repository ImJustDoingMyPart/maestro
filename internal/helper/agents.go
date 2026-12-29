package helper

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Los agentes que el ayudante sabe correr. La lista es cerrada: desde la web se
// elige uno por su nombre y nunca llega un comando. Cada uno queda con las
// herramientas de Maestro y sin terminal ni archivos, porque lo que lee son
// logs que pudo escribir cualquiera.
const (
	Claude = "claude"
	Codex  = "codex"
	Agy    = "agy"
	// Custom es el comando que se dio al instalar, en lugar de los anteriores.
	Custom = "custom"
)

// Presets son los que se pueden elegir en Ajustes, en el orden en que salen.
var Presets = []string{Claude, Codex, Agy}

// Installed dice qué puede correr este ayudante.
func Installed(command []string) []string {
	if len(command) > 0 {
		return []string{Custom}
	}
	return slices.DeleteFunc(slices.Clone(Presets), func(a string) bool {
		_, err := exec.LookPath(a)
		return err != nil
	})
}

// run es una corrida preparada: el comando, lo que entra por stdin y lo que se
// suma al entorno.
type run struct {
	args  []string
	stdin string
	env   []string
	dir   string
}

// prepare arma la corrida del agente en dir, una carpeta vacía y privada. El
// token nunca va en los argumentos, que ve cualquiera con ps.
func prepare(agent, dir string, o Options, text string) (run, error) {
	mcpURL := o.URL + "/mcp"
	bearer := map[string]string{"Authorization": "Bearer " + o.Token}
	r := run{dir: dir, stdin: text}
	switch agent {
	case Claude:
		path := filepath.Join(dir, "mcp.json")
		err := writeJSON(path, map[string]any{"mcpServers": map[string]any{"maestro": map[string]any{
			"type": "http", "url": mcpURL, "headers": bearer,
		}}})
		r.args = claudeArgs(path, o.Model)
		return r, err
	case Codex:
		r.args = codexArgs(mcpURL)
		return r, nil
	case Agy:
		// Agy no tiene banderas para esto: se le arma una carpeta de usuario
		// propia, con Maestro como único servidor y todo lo demás denegado. La
		// sesión la toma del llavero.
		work := filepath.Join(dir, "work")
		config := filepath.Join(dir, ".gemini", "config")
		cli := filepath.Join(dir, ".gemini", "antigravity-cli")
		for _, d := range []string{work, config, cli} {
			if err := os.MkdirAll(d, 0o700); err != nil {
				return r, err
			}
		}
		if err := writeJSON(filepath.Join(config, "mcp_config.json"), map[string]any{"mcpServers": map[string]any{"maestro": map[string]any{
			"serverUrl": mcpURL, "headers": bearer,
		}}}); err != nil {
			return r, err
		}
		err := writeJSON(filepath.Join(cli, "settings.json"), agySettings(work))
		r.dir, r.stdin, r.env = work, "", []string{"HOME=" + dir}
		r.args = []string{"agy", "-p", text, "--no-server", "--print-timeout", jobTimeout.String()}
		return r, err
	}
	r.args = o.Command
	return r, nil
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// claudeArgs deja a Claude Code sin herramientas propias, sin otros servidores
// MCP (los conectores de la cuenta incluidos) y sin las configuraciones, hooks
// y skills de quien lo corre.
func claudeArgs(mcpConfig, model string) []string {
	args := []string{
		"claude", "-p",
		"--tools", "",
		"--strict-mcp-config", "--mcp-config", mcpConfig,
		"--allowedTools", "mcp__maestro",
		"--setting-sources", "",
		"--disable-slash-commands",
		"--permission-mode", "default",
		"--no-session-persistence",
		"--output-format", "text",
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	return args
}

// codexArgs apaga lo que Codex trae para tocar la máquina o salir a la red, y
// deja lo que escriba en solo lectura.
func codexArgs(mcpURL string) []string {
	args := []string{"codex", "exec", "--ignore-user-config", "--ignore-rules", "--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only"}
	for _, f := range strings.Fields("shell_tool unified_exec apps plugins browser_use computer_use image_generation multi_agent view_image") {
		args = append(args, "--disable", f)
	}
	for _, c := range []string{
		`web_search="disabled"`,
		`mcp_servers.maestro.url="` + mcpURL + `"`,
		`mcp_servers.maestro.bearer_token_env_var="MAESTRO_MCP_TOKEN"`,
		`mcp_servers.maestro.default_tools_approval_mode="approve"`,
		`mcp_servers.maestro.required=true`,
	} {
		args = append(args, "-c", c)
	}
	return append(args, "-")
}

func agySettings(work string) map[string]any {
	return map[string]any{
		"toolPermission":    "request-review",
		"trustedWorkspaces": []string{work},
		"permissions": map[string]any{
			"allow": []string{"mcp(maestro/*)"},
			"deny":  []string{"command(*)", "read_file(*)", "write_file(*)", "read_url(*)", "execute_url(*)"},
		},
	}
}
