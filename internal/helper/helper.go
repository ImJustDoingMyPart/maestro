// Package helper es "maestro helper": corre en la máquina donde está el agente
// de IA, espera los pedidos de "Pedir arreglo" y lo ejecuta una vez por cada
// uno. Se conecta él al hub, así que no abre ningún puerto.
package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

const (
	// jobTimeout es cuánto puede tardar el agente con un pedido.
	jobTimeout = 10 * time.Minute
	// pollTimeout tiene que pasar de lo que el hub retiene un pedido vacío.
	pollTimeout = 40 * time.Second
	retryWait   = 10 * time.Second
	maxAnswer   = 4000 // caracteres
)

// Options es cómo llegar al hub y qué correr.
type Options struct {
	URL   string // dirección del hub
	Token string // el mcp_token
	// Model es el de Claude Code cuando no hay Command.
	Model string
	// Command reemplaza a Claude Code: recibe el pedido por stdin, y la
	// dirección del MCP y su token en MAESTRO_MCP_URL y MAESTRO_MCP_TOKEN.
	Command []string
}

// Job es un pedido que entrega el hub.
type Job struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// Result es cómo terminó.
type Result struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	Answer string `json:"answer"` // lo último que dijo el agente, o el error
}

// Run atiende pedidos hasta que se cancele ctx, de a uno.
func Run(ctx context.Context, o Options, logger *slog.Logger) error {
	o.URL = strings.TrimRight(o.URL, "/")
	client := &http.Client{Timeout: pollTimeout}
	logger.Info("waiting for requests", "hub", o.URL)
	down := false
	for ctx.Err() == nil {
		job, err := next(ctx, client, o)
		if err != nil {
			if ctx.Err() == nil && !down {
				logger.Warn("cannot reach the hub, retrying", "err", err)
			}
			down = true
			select {
			case <-ctx.Done():
			case <-time.After(retryWait):
			}
			continue
		}
		down = false
		if job == nil {
			continue
		}
		logger.Info("request received", "id", job.ID)
		res := Result{ID: job.ID}
		answer, err := runAgent(ctx, o, job.Text)
		res.OK, res.Answer = err == nil, tail(answer)
		if err != nil {
			logger.Error("the agent failed", "id", job.ID, "err", err)
			res.Answer = tail(strings.TrimSpace(err.Error() + "\n" + answer))
		} else {
			logger.Info("request done", "id", job.ID)
		}
		if err := done(context.WithoutCancel(ctx), client, o, res); err != nil {
			logger.Error("reporting the result", "id", job.ID, "err", err)
		}
	}
	return nil
}

func request(ctx context.Context, client *http.Client, o Options, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, o.URL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+o.Token)
	return client.Do(req)
}

// next espera un pedido; nil sin error si no llegó ninguno.
func next(ctx context.Context, client *http.Client, o Options) (*Job, error) {
	res, err := request(ctx, client, o, http.MethodGet, "/helper/next", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var j Job
		return &j, json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&j)
	}
	return nil, fmt.Errorf("the hub answered %s", res.Status)
}

func done(ctx context.Context, client *http.Client, o Options, r Result) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	res, err := request(ctx, client, o, http.MethodPost, "/helper/done", bytes.NewReader(b))
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("the hub answered %s", res.Status)
	}
	return nil
}

// claudeArgs deja a Claude Code solo con las herramientas de Maestro: sin
// terminal ni archivos, sin otros servidores MCP (los conectores de la cuenta
// incluidos) y sin las configuraciones, hooks y skills de quien lo corre. Lo
// que lee son logs que pudo escribir cualquiera.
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

// runAgent corre el agente con el pedido, en una carpeta vacía que se borra.
func runAgent(ctx context.Context, o Options, text string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "maestro-helper-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	args := o.Command
	if len(args) == 0 {
		// El token va en un archivo y no en los argumentos, que ve cualquiera
		// con ps.
		cfg, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"maestro": map[string]any{
			"type": "http", "url": o.URL + "/mcp", "headers": map[string]string{"Authorization": "Bearer " + o.Token},
		}}})
		if err != nil {
			return "", err
		}
		path := filepath.Join(dir, "mcp.json")
		if err := os.WriteFile(path, cfg, 0o600); err != nil {
			return "", err
		}
		args = claudeArgs(path, o.Model)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(text)
	cmd.Env = append(os.Environ(), "MAESTRO_MCP_URL="+o.URL+"/mcp", "MAESTRO_MCP_TOKEN="+o.Token)
	cmd.WaitDelay = 10 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	answer := strings.TrimSpace(stdout.String())
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		err = errors.New(i18n.T("the agent took too long", "el agente tardó demasiado"))
	case err != nil:
		answer = strings.TrimSpace(answer + "\n" + strings.TrimSpace(stderr.String()))
	}
	return answer, err
}

// tail deja el final de un texto largo, que es donde está la conclusión.
func tail(s string) string {
	if utf8.RuneCountInString(s) <= maxAnswer {
		return s
	}
	r := []rune(s)
	return "…" + string(r[len(r)-maxAnswer:])
}
