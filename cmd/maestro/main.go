// Command maestro es el panel de Maestro Monitor. Un solo binario con dos
// modos: "serve" (el hub web) y "agent" (uno por host, lee Docker y el sistema).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/auth"
	"github.com/ImJustDoingMyPart/maestro/internal/collect"
	"github.com/ImJustDoingMyPart/maestro/internal/docker"
	"github.com/ImJustDoingMyPart/maestro/internal/helper"
	"github.com/ImJustDoingMyPart/maestro/internal/httpserver"
	"github.com/ImJustDoingMyPart/maestro/internal/hub"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/journal"
	"github.com/ImJustDoingMyPart/maestro/internal/stacks"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
	"github.com/ImJustDoingMyPart/maestro/internal/systemd"
	"github.com/ImJustDoingMyPart/maestro/internal/telegram"
	"github.com/ImJustDoingMyPart/maestro/internal/vigia"
)

// version se inyecta al compilar:
//
//	go build -ldflags "-X main.version=v0.1.0" ./cmd/maestro
var version = ""

const usage = `usage: maestro <command> [options]

commands:
  serve          web hub (home page, login, checks, alerts)
  agent          agent for a host (Docker, /proc, systemd)
  helper         runs your AI agent when you press "Ask for a fix"
  passwd         creates the panel user or changes its password
  telegram-test  sends a test alert to the telegram: chats in maestro.yaml
  version        prints the version

"maestro <command> -h" shows the options of each command.
`

func main() {
	// El contexto se cancela con Ctrl+C o con SIGTERM (docker stop), y cada
	// servidor lo usa para apagarse ordenado.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "maestro:", err)
		}
		os.Exit(2)
	}
}

// run despacha el subcomando. Recibe argumentos y salidas en vez de leer los
// globales de os para poder probarlo.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("missing command")
	}

	switch cmd, rest := args[0], args[1:]; cmd {
	case "serve":
		return runServe(ctx, rest, stderr)
	case "agent":
		return runAgent(ctx, rest, stderr)
	case "helper":
		return runHelper(ctx, rest, stderr)
	case "passwd":
		return runPasswd(ctx, rest, os.Stdin, stderr)
	case "telegram-test":
		fs := flag.NewFlagSet("telegram-test", flag.ContinueOnError)
		fs.SetOutput(stderr)
		cfgPath := fs.String("config", "maestro.yaml", "configuration file")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		return hub.TelegramTest(ctx, *cfgPath, stdout)
	case "version":
		fmt.Fprintln(stdout, currentVersion())
		return nil
	case "-h", "-help", "--help", "help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command: %q", cmd)
	}
}

func runServe(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", "127.0.0.1:8090", "address the web listens on")
	cfgPath := fs.String("config", "maestro.yaml", "configuration file")
	dbPath := fs.String("db", "maestro.db", "SQLite database")
	dev := fs.Bool("dev", false, "cookie without Secure, to try it over HTTP locally")
	demo := fs.Bool("demo", false, "home page with fake services, no login and no agents")
	trusted := fs.String("trusted-proxy", "", "proxies whose X-Forwarded-For is trusted, comma separated: IPs, CIDR ranges or host names (behind Caddy in Docker: caddy)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(stderr, nil))
	if *demo {
		return hub.ServeDemo(ctx, *listen, logger)
	}
	return hub.Serve(ctx, hub.Options{Listen: *listen, ConfigPath: *cfgPath, DBPath: *dbPath, Dev: *dev, TrustedProxies: splitList(*trusted)}, logger)
}

// runHelper corre el ayudante, o lo instala como servicio.
func runHelper(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("helper", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "", "address of the hub, such as https://maestro.example.org")
	model := fs.String("model", "sonnet", "model for Claude Code (Codex and Antigravity use their own); empty for its default")
	lang := fs.String("language", "en", "language of its messages: en or es")
	install := fs.Bool("install", false, "install it as a systemd user service")
	uninstall := fs.Bool("uninstall", false, "remove that service")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *uninstall {
		return helper.Uninstall(stderr)
	}
	if *url == "" {
		return errors.New("-url is missing")
	}
	i18n.Set(i18n.Lang(*lang))
	o := helper.Options{URL: *url, Model: *model, Token: os.Getenv("MAESTRO_MCP_TOKEN"), Command: fs.Args()}
	if *install {
		keep := []string{"-url", *url, "-model", *model, "-language", *lang}
		if len(o.Command) > 0 {
			keep = append(append(keep, "--"), o.Command...)
		}
		return helper.Install(o, keep, stderr)
	}
	if o.Token == "" {
		return errors.New("MAESTRO_MCP_TOKEN is not set")
	}
	return helper.Run(ctx, o, slog.New(slog.NewTextHandler(stderr, nil)))
}

// runPasswd crea el usuario o le cambia la contraseña. La contraseña se pide
// por la terminal, sin eco; si stdin no es una terminal (un script, un
// docker exec sin -t) se lee la primera línea.
func runPasswd(ctx context.Context, args []string, stdin *os.File, stderr io.Writer) error {
	fs := flag.NewFlagSet("passwd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := fs.String("db", "maestro.db", "SQLite database")
	user := fs.String("user", "admin", "user")
	if err := fs.Parse(args); err != nil {
		return err
	}

	password, err := readPassword(stdin, stderr)
	if err != nil {
		return err
	}
	if len([]rune(password)) < auth.MinPasswordLen {
		return fmt.Errorf("passwd: %w", auth.ErrWeakPassword)
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.SetPassword(ctx, *user, hash, time.Now()); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "password for %q saved in %s; its open sessions were closed\n", *user, *dbPath)
	return nil
}

func readPassword(stdin *os.File, stderr io.Writer) (string, error) {
	fd := int(stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("passwd: reading the password from stdin: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	fmt.Fprint(stderr, "Password: ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(stderr, "Repeat it: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(stderr)
	if err != nil {
		return "", err
	}
	if string(first) != string(second) {
		return "", errors.New("passwd: the passwords do not match")
	}
	return string(first), nil
}

func runAgent(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", "127.0.0.1:9101", "address the agent listens on")
	tlsCert := fs.String("tls-cert", "", "certificate (PEM) to serve over HTTPS; the hub pins it with cert_sha256")
	tlsKey := fs.String("tls-key", "", "private key (PEM) of --tls-cert")
	stacksDir := fs.String("stacks-dir", "", "folder with the compose stacks; without it the agent does not edit or start stacks")
	gitAuthor := fs.String("git-author", stacks.DefaultAuthor, "author of the commits made when saving a stack file")
	useDocker := fs.Bool("docker", true, "read Docker (containers, logs, stacks); false on a host without Docker")
	useSystemd := fs.Bool("systemd", true, "read systemd units and timers over the system bus")
	proxmox := fs.Bool("proxmox", false, "read LXCs and VMs with pvesh (on the Proxmox host, as root)")
	smart := fs.Bool("smart", false, "read disk SMART data with smartctl (as root)")
	procDir := fs.String("proc", "/proc", "/proc folder")
	sysDir := fs.String("sys", "/sys", "/sys folder")
	hostFS := fs.String("hostfs", "", "where the host root is mounted when the agent runs in a container (e.g. /hostfs)")
	vigilar := fs.String("vigilar", "", "URL of a hub to watch from this machine (e.g. https://maestro.example/login): alerts over Telegram if it stops answering; needs MAESTRO_TELEGRAM_TOKEN and MAESTRO_TELEGRAM_CHAT")
	vigilarIP := fs.String("vigilar-ip", "", "ip:port to connect to for --vigilar instead of what DNS returns (if the domain resolves to something else on this machine)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if (*tlsCert == "") != (*tlsKey == "") {
		return errors.New("agent: --tls-cert and --tls-key go together")
	}

	// El token va por entorno y no por flag: los flags se ven en ps.
	token := os.Getenv("MAESTRO_AGENT_TOKEN")
	if token == "" {
		return errors.New("agent: MAESTRO_AGENT_TOKEN is missing (generate it with: openssl rand -hex 32)")
	}

	logger := slog.New(slog.NewTextHandler(stderr, nil))
	if *vigilar != "" {
		tgToken, chat := os.Getenv("MAESTRO_TELEGRAM_TOKEN"), os.Getenv("MAESTRO_TELEGRAM_CHAT")
		if tgToken == "" || chat == "" {
			return errors.New("agent: --vigilar needs MAESTRO_TELEGRAM_TOKEN and MAESTRO_TELEGRAM_CHAT")
		}
		tg := telegram.New(tgToken, "")
		send := func(ctx context.Context, text string) error { return tg.Send(ctx, chat, telegram.Escape(text)) }
		go vigia.New(*vigilar, *vigilarIP, send, logger).Run(ctx)
	} else if *vigilarIP != "" {
		return errors.New("agent: --vigilar-ip requires --vigilar")
	}
	opts := collect.Options{Proc: *procDir, Sys: *sysDir, HostFS: *hostFS, Proxmox: *proxmox, SMART: *smart, Logger: logger}

	// containers y stacksSrc son interfaces: quedan nil sin Docker o sin
	// --stacks-dir. Ojo con asignarles un puntero nil: una interfaz que
	// guarda un puntero nil no es nil, y el handler creería que hay.
	var (
		containers agent.ContainerSource
		stacksSrc  agent.StackSource
	)
	if *useDocker {
		dc, err := docker.New()
		if err != nil {
			return fmt.Errorf("agent: Docker client: %w", err)
		}
		defer dc.Close()
		// Los eventos "die" dan el exit code de un reinicio, que el
		// inspect ya no tiene cuando el contenedor volvió a arrancar.
		go dc.WatchExits(ctx, logger)
		containers, opts.Docker = dc, dc
		if *stacksDir != "" {
			m, err := stacks.New(stacks.Options{Root: *stacksDir, Author: *gitAuthor}, dc, logger)
			if err != nil {
				return fmt.Errorf("agent: %w", err)
			}
			stacksSrc = m
		}
	} else if *stacksDir != "" {
		return errors.New("agent: --stacks-dir needs Docker (remove --docker=false)")
	}
	if *useSystemd {
		r := systemd.New()
		defer r.Close()
		opts.Units = r
	}
	col := collect.New(opts)
	go col.Run(ctx)

	var hopts []agent.HandlerOption
	if *useSystemd {
		// El journal de las unidades: journalctl del PATH o, en un
		// contenedor, el del host en --hostfs.
		j := journal.New(*hostFS)
		if !j.Available() {
			logger.Warn("no journalctl: the unit journal will not be shown")
		}
		hopts = append(hopts, agent.WithJournal(j))
	}
	h, err := agent.NewHandler(containers, stacksSrc, col, token, logger, hopts...)
	if err != nil {
		return fmt.Errorf("agent: %w", err)
	}
	return httpserver.RunTLS(ctx, *listen, *tlsCert, *tlsKey, h, logger)
}

// currentVersion prefiere la versión de -ldflags; si no la hay (go run, go
// build sin flags), usa la revisión de git que Go guarda en el binario.
func currentVersion() string {
	if version != "" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	var rev, dirty string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "-dirty"
			}
		}
	}
	if rev == "" {
		return "dev"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	return "dev-" + rev + dirty
}

// splitList parte una lista separada por comas; vacía, nil.
func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.Split(s, ",")
}
