package hub

import (
	"context"
	"errors"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/auth"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
	"github.com/ImJustDoingMyPart/maestro/internal/httpserver"
	"github.com/ImJustDoingMyPart/maestro/internal/icons"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
	"github.com/ImJustDoingMyPart/maestro/internal/telegram"
	"github.com/ImJustDoingMyPart/maestro/web"
)

// Options configura "maestro serve".
type Options struct {
	Listen     string
	ConfigPath string
	DBPath     string
	// Dev desactiva el atributo Secure de la cookie, para probar por HTTP
	// sin Caddy. Nunca en producción.
	Dev bool
	// TrustedProxies son los proxies de los que se cree el
	// X-Forwarded-For (IP, CIDR o nombre de host, como "caddy"). Vacío: la
	// IP del cliente es la de la conexión.
	TrustedProxies []string
}

// Serve corre el hub hasta que se cancele ctx.
func Serve(ctx context.Context, opts Options, logger *slog.Logger) error {
	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		return err
	}
	px, err := parseProxies(opts.TrustedProxies)
	if err != nil {
		return err
	}
	if len(opts.TrustedProxies) == 0 {
		logger.Info("no --trusted-proxy: the login limit counts the connection IP, not X-Forwarded-For")
	}
	st, err := store.Open(ctx, opts.DBPath)
	if err != nil {
		return fmt.Errorf("database %s: %w", opts.DBPath, err)
	}
	defer st.Close()

	if has, err := st.HasUsers(ctx); err != nil {
		return err
	} else if !has {
		logger.Warn("no users yet: the first person to open the web creates one (or: maestro passwd --db " + opts.DBPath + ")")
	}
	if opts.Dev {
		logger.Warn("--dev mode: the session cookie is sent without Secure; use it only locally")
	}

	// Antes de todo lo que escribe textos (el monitor, las alarmas).
	if err := startLanguage(ctx, cfg.Language, st); err != nil {
		return fmt.Errorf("language: %w", err)
	}

	mon, err := NewMonitor(ctx, st, logger)
	if err != nil {
		return fmt.Errorf("monitor: %w", err)
	}
	go mon.Run(ctx)
	alarms, err := newAlarmEngine(ctx, st, logger)
	if err != nil {
		return fmt.Errorf("alarmas: %w", err)
	}
	var notifyProposal func(store.Proposal, catalog.Service)
	if t := cfg.Telegram; t != nil {
		// La hora de los avisos va en la zona del proceso: TZ en el
		// compose (el contenedor corre en UTC si no).
		al := newAlerter(telegram.New(t.Token, t.API), t.Chats(), cfg.PublicURL, st, time.Local, logger)
		mon.notify = al.Notify
		alarms.notify = al.NotifyAlarm
		notifyProposal = al.NotifyProposal
		go al.Run(ctx)
		logger.Info("Telegram alerts enabled", "chats", len(t.Chats()), "zone", time.Local.String())
	} else {
		logger.Info("no telegram in maestro.yaml: outages are not alerted")
	}

	rec := newRecorder(st, logger)
	go rec.Run(ctx)
	defer rec.Close() // corre antes que st.Close: los defer van del último al primero

	poller := NewPoller(cfg, logger)
	poller.onPoll = func(snap Snapshot) {
		mon.Update(snap)
		rec.Record(snap)
		alarms.Observe(snap)
	}
	if ui, err := externalServices(ctx, st); err != nil {
		return fmt.Errorf("external services: %w", err)
	} else if len(ui) > 0 {
		poller.SetUIServices(ui)
	}
	if shown, err := st.Shown(ctx); err != nil {
		return fmt.Errorf("shown discovered items: %w", err)
	} else if len(shown) > 0 {
		poller.SetShown(shown)
	}
	go poller.Run(ctx)

	// Los logos se guardan al lado de la base (en el server, ./data, que
	// respalda Restic: no hace falta bajarlos de nuevo al restaurar).
	ic := icons.New(filepath.Join(filepath.Dir(opts.DBPath), "icons"), logger)
	go ic.Run(ctx)

	props := newProposals(ctx, st, poller, poller, mon, logger)
	if notifyProposal != nil {
		props.notify = notifyProposal
	}
	go props.Run(ctx)
	if cfg.MCPToken != "" {
		logger.Info("MCP server enabled at /mcp")
	}

	h, err := newHandler(poller, poller, poller, mon, st, auth.NewSessions(st, !opts.Dev, logger), cfg.APIToken, logger, withIcons(ic), withAlarms(alarms), withTrustedProxies(px), withLanguage(cfg.Language), withProposals(props, cfg.MCPToken, cfg.MCPInstructions))
	if err != nil {
		return err
	}
	return httpserver.Run(ctx, opts.Listen, h, logger)
}

// snapshotter es lo que los handlers necesitan del poller.
type snapshotter interface {
	Snapshot() Snapshot
}

// prefStore guarda la configuración que se hace desde la interfaz. Lo
// cumple *store.Store.
type prefStore interface {
	Hidden(ctx context.Context) (map[string]time.Time, error)
	Hide(ctx context.Context, key string, at time.Time) error
	Unhide(ctx context.Context, key string) error
	Names(ctx context.Context) (map[string]string, error)
	SetName(ctx context.Context, key, name string, at time.Time) error
	Groups(ctx context.Context) ([]string, error)
	AddGroup(ctx context.Context, name string) error
	CardGroups(ctx context.Context) (map[string]string, error)
	SetCardGroup(ctx context.Context, key, group string, at time.Time) error
	ResetCardGroup(ctx context.Context, key string) error
	RenameGroup(ctx context.Context, from, to string, keys []string, at time.Time) error
	DeleteGroup(ctx context.Context, name string, keys []string, at time.Time) error
	SetGroupOrder(ctx context.Context, names []string) error
	CardOrder(ctx context.Context) (map[string]int, error)
	SetCardOrder(ctx context.Context, keys []string) error
	Separated(ctx context.Context) (map[string]bool, error)
	SetSeparate(ctx context.Context, key string, separate *bool, at time.Time) error
	Alerts(ctx context.Context) (map[string]bool, error)
	SetAlert(ctx context.Context, key string, alert *bool, at time.Time) error
	OnDemand(ctx context.Context) (map[string]bool, error)
	SetOnDemand(ctx context.Context, key string, v bool, at time.Time) error
	Externals(ctx context.Context) ([]store.External, error)
	External(ctx context.Context, id string) (store.External, error)
	CreateExternal(ctx context.Context, e store.External, name, group string, at time.Time) error
	UpdateExternal(ctx context.Context, e store.External, name, group string, at time.Time) error
	DeleteExternal(ctx context.Context, id string) error
	Shown(ctx context.Context) (map[string]bool, error)
	Show(ctx context.Context, key string, at time.Time) error
	Unshow(ctx context.Context, key string) error
}

// monitorView es lo que los handlers necesitan del monitor. Lo cumple
// *Monitor; los tests pasan uno falso.
type monitorView interface {
	Status(id string) status.Status
	Checks(id string) []CheckView
	History(ctx context.Context, id string, since time.Time) ([]store.CheckResult, []store.StateEvent, error)
	Events(ctx context.Context, id string, since time.Time) ([]store.StateEvent, error)
	RecentEvents(ctx context.Context, since time.Time) ([]store.StateEvent, error)
	Subscribe(id string) (<-chan store.StateEvent, func())
	Push(token string, down bool, msg string) bool
	ReloadOnDemand()
}

type server struct {
	poller   snapshotter
	logs     logOpener
	stacks   stackClient
	mon      monitorView
	prefs    prefStore
	runs     *runStore
	sessions *auth.Sessions
	apiToken string          // vacío: la API solo con sesión
	ui       uiServiceSetter // nil si el poller no recibe externos (tests con foto fija)
	shown    shownSetter     // ídem, para lo descubierto que se muestra
	metrics  metricsStore    // nil si la base no guarda métricas (tests con prefs falsas)
	fileKeys map[string]bool // claves de services: en el archivo
	layout   fileLayout      // stacks: y groups: del archivo
	pages    pages
	icons    *icons.Resolver // nil: sin logos (tests)
	logins   *failLimiter    // intentos fallidos de login por IP
	proxies  proxies         // de quién se cree el X-Forwarded-For
	alarms   *alarmEngine    // nil: sin alarmas (tests)
	props    *proposals      // nil: sin propuestas (tests)
	mcpToken string          // vacío: /mcp no existe
	mcpOwn   string          // indicaciones propias para el agente; vacío si no hay
	helpers  *helperDesk     // pedidos para "maestro helper"
	notif    notifStore      // nil si la base no guarda notificaciones (tests con prefs falsas)
	langs    langStore       // nil si la base no guarda el idioma (tests con prefs falsas)
	langFile string          // language: del archivo; "" si se elige en la interfaz
	logger   *slog.Logger
}

// Límite de logins fallidos por IP: después de loginMaxFails dentro de
// loginWindow, la IP espera a que el más viejo salga de la ventana.
const (
	loginMaxFails = 10
	loginWindow   = 15 * time.Minute
)

// handlerOption agrega a newHandler lo que los tests no necesitan.
type handlerOption func(*server)

// withIcons sirve /icons/ y pone los logos de los servicios.
func withIcons(r *icons.Resolver) handlerOption {
	return func(s *server) { s.icons = r }
}

// withTrustedProxies dice de quién se cree el X-Forwarded-For.
func withTrustedProxies(p proxies) handlerOption {
	return func(s *server) { s.proxies = p }
}

// withAlarms le da a la campanita las alarmas activas.
func withAlarms(e *alarmEngine) handlerOption {
	return func(s *server) { s.alarms = e }
}

// withLanguage dice qué idioma fija el archivo ("" si ninguno).
func withLanguage(lang string) handlerOption {
	return func(s *server) { s.langFile = lang }
}

func newHandler(poller snapshotter, logs logOpener, stacks stackClient, mon monitorView, prefs prefStore, sessions *auth.Sessions, apiToken string, logger *slog.Logger, opts ...handlerOption) (http.Handler, error) {
	p, err := parsePages(web.Templates, "app", "login")
	if err != nil {
		return nil, err
	}
	s := &server{poller: poller, logs: logs, stacks: stacks, mon: mon, prefs: prefs, runs: newRunStore(), sessions: sessions, apiToken: apiToken, pages: p, logins: newFailLimiter(loginMaxFails, loginWindow), logger: logger}
	for _, o := range opts {
		o(s)
	}
	if u, ok := poller.(uiServiceSetter); ok {
		s.ui = u
	}
	if u, ok := poller.(shownSetter); ok {
		s.shown = u
	}
	if m, ok := prefs.(metricsStore); ok {
		s.metrics = m
	}
	if l, ok := prefs.(langStore); ok {
		s.langs = l
	}
	if n, ok := prefs.(notifStore); ok {
		s.notif = n
	}
	if f, ok := poller.(interface{ FileKeys() map[string]bool }); ok {
		s.fileKeys = f.FileKeys()
	}
	if f, ok := poller.(interface{ FileLayout() fileLayout }); ok {
		s.layout = f.FileLayout()
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler()))
	mux.HandleFunc("GET /favicon.ico", noFavicon)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /setup", s.setup)
	mux.HandleFunc("POST /logout", s.logout)
	// Push: lo llaman scripts, sin sesión. El token es la credencial.
	mux.HandleFunc("GET /push/{token}", s.push)
	mux.HandleFunc("POST /push/{token}", s.push)
	// API: sesión o token de la API. Fuera de RequireLogin, que
	// redirigiría al login en vez de responder 401.
	mux.HandleFunc("GET /api/services/{rest...}", s.serviceReport)

	// MCP: lo usa un agente de IA con su propio token, sin sesión. No comparte
	// ninguna ruta con lo que aprueba y aplica, que pide sesión y contraseña.
	if s.props != nil && s.mcpToken != "" {
		mux.Handle("/mcp", s.mcpHandler())
		// El ayudante, que corre el agente cuando alguien toca "Pedir arreglo".
		mux.HandleFunc("GET /helper/next", s.helperAuth(s.helperNext))
		mux.HandleFunc("POST /helper/done", s.helperAuth(s.helperDone))
	}

	private := http.NewServeMux()
	// Portada nueva (Svelte, rama de prueba) y la de antes, para comparar.
	private.HandleFunc("GET /{$}", s.portadaPage)
	private.HandleFunc("GET /api/portada", s.portadaAPI)
	private.HandleFunc("GET /api/notifications", s.notificationsAPI)
	private.HandleFunc("POST /notifications/seen", s.notificationsSeen)
	private.HandleFunc("GET /hardware", s.hardwarePage)
	private.HandleFunc("POST /hardware/order", s.hwOrder)
	private.HandleFunc("POST /hardware/hidden", s.hwHidden)
	private.HandleFunc("POST /hardware/hosts", s.hwHosts)
	if s.icons != nil {
		private.Handle("GET /icons/", http.StripPrefix("/icons", s.icons))
	}
	private.HandleFunc("GET /icons/search", s.searchIcons)
	private.HandleFunc("POST /icons/set", s.setIcon)
	private.HandleFunc("GET /data/metrics", s.metricsHandler)
	private.HandleFunc("GET /hidden", s.hiddenPage)
	private.HandleFunc("GET /muestrario", s.muestrarioPage)
	private.HandleFunc("GET /settings", s.settingsPage)
	private.HandleFunc("POST /hidden", s.hide)
	private.HandleFunc("POST /hidden/show", s.unhide)
	private.HandleFunc("POST /names", s.rename)
	private.HandleFunc("POST /language", s.setLanguage)
	private.HandleFunc("POST /groups", s.addGroup)
	private.HandleFunc("POST /groups/rename", s.renameGroup)
	private.HandleFunc("POST /groups/delete", s.deleteGroup)
	private.HandleFunc("POST /groups/move", s.moveCard)
	private.HandleFunc("POST /layout/cards", s.orderCards)
	private.HandleFunc("POST /layout/groups", s.orderGroups)
	private.HandleFunc("POST /separate", s.separate)
	private.HandleFunc("POST /alert", s.setAlert)
	private.HandleFunc("POST /on-demand", s.setOnDemand)
	private.HandleFunc("GET /export", s.exportPage)
	private.HandleFunc("GET /export.yaml", s.exportFile)
	private.HandleFunc("GET /discovered", s.discoveredPage)
	private.HandleFunc("POST /discovered/show", s.showFound)
	private.HandleFunc("POST /discovered/unshow", s.unshowFound)
	private.HandleFunc("GET /externals/new", s.newExternalPage)
	private.HandleFunc("POST /externals", s.createExternal)
	private.HandleFunc("GET /externals/{id}", s.editExternalPage)
	private.HandleFunc("POST /externals/{id}", s.updateExternal)
	private.HandleFunc("POST /externals/{id}/delete", s.deleteExternal)
	// El ID de un servicio de compose lleva "/" ("media-stack/jellyfin"),
	// así que va al final de la ruta con {id...}, que toma el resto. Por
	// eso la acción va antes del ID (/logs/<id>) y no después: con
	// /services/<id>/logs, "a/logs" sería ambiguo.
	private.HandleFunc("GET /services/{id...}", s.servicePage)
	private.HandleFunc("GET /logs/{id...}", s.streamLogs)
	private.HandleFunc("GET /metrics/{id...}", s.metricsPage)
	private.HandleFunc("GET /compose/{id...}", s.composePage)
	// Un stack se nombra por host y proyecto, no por servicio: después de
	// un down no le quedan contenedores ni servicios, y hay que poder
	// levantarlo de nuevo.
	private.HandleFunc("GET /stacks/{host}/{project}", s.stackPage)
	private.HandleFunc("POST /stacks/{host}/{project}/files/{name}/check", s.checkStackFile)
	private.HandleFunc("POST /stacks/{host}/{project}/files/{name}", s.confirmed(s.saveStackFile))
	private.HandleFunc("POST /stacks/{host}/{project}/actions/{action}", s.confirmed(s.startAction))
	private.HandleFunc("POST /confirm", s.confirm)
	if s.props != nil {
		private.HandleFunc("GET /proposals", s.proposalsPage)
		private.HandleFunc("GET /proposals/{id}", s.proposalPage)
		private.HandleFunc("POST /proposals/{id}/reject", s.rejectProposal)
		private.HandleFunc("POST /ask", s.ask)
		private.HandleFunc("POST /agent", s.setAgent)
		private.HandleFunc("POST /proposals/{id}/approve", s.confirmed(s.proposalAction(s.props.Approve)))
		private.HandleFunc("POST /proposals/{id}/revert", s.confirmed(s.proposalAction(s.props.Revert)))
	}
	private.HandleFunc("GET /runs/{id}", s.streamRun)
	mux.Handle("/", sessions.RequireLogin(private))

	// Rechaza POST (y demás métodos no seguros) que vengan de otro origen:
	// mira Sec-Fetch-Site y, si falta, compara Origin con Host. Es la
	// protección CSRF; la cookie SameSite=Lax es la segunda capa.
	csrf := http.NewCrossOriginProtection()
	return securityHeaders(csrf.Handler(mux)), nil
}

// contentSecurityPolicy: el JavaScript sale solo de /static (nada en
// línea, nada de eval), y los pedidos, las fuentes y los formularios van
// solo al hub. Los estilos en línea sí: los ponen Svelte (transiciones),
// CodeMirror, uPlot y la barra de uso. Las imágenes
// pueden venir de afuera porque un ícono puede ser una URL
// (homepage.icon: https://…).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' https: http:; font-src 'self'; connect-src 'self'; object-src 'none'; " +
	"base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// securityHeaders agrega los headers que no dependen de la página.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY") // nadie puede meter el panel en un iframe
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

// portadaPage es la portada hecha con Svelte: la página trae solo el
// lugar donde se monta; los datos llegan de /api/portada.
func (s *server) portadaPage(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, http.StatusOK, pageData{Title: i18n.T("Services", "Servicios"), Live: true})
}

// servicesData arma la grilla desde la última foto del poller.
func (s *server) servicesData(ctx context.Context) pageData {
	snap := s.poller.Snapshot()
	data := pageData{Live: true}

	p := s.loadPrefs(ctx)
	data.Groups, data.HiddenCount = buildGroups(applyNames(withShown(snap, p.Shown), p.Names), s.mon.Status, p)
	decorateGroups(s.icons, data.Groups, s.chosenIcons(ctx))
	s.proposalsOnCards(ctx, data.Groups)
	data.Summary = summarize(data.Groups)
	now := time.Now()
	events, err := s.mon.RecentEvents(ctx, now.Add(-horasPortada*time.Hour))
	if err != nil {
		s.logger.Error("reading state changes", "err", err)
	}
	usoPortada(data.Groups, snap.Systems, events, s.mon.Status, now)
	data.FoundPending = pending(snap.Discovered, p.Shown)
	data.FoundFailing = failingHidden(snap.Discovered, p.Shown)

	// Un host que todavía no se consultó (al arrancar) no es un problema,
	// ni lo es una PC de uso diario apagada.
	for _, h := range snap.Hosts {
		if !h.OK && h.Err != "" && !h.Personal {
			data.HostProblems = append(data.HostProblems, h)
		}
	}
	data.Updated = snap.At
	return data
}

// push atiende /push/{token}. Responde lo mismo exista o no el token: la
// ruta no tiene login y no tiene que servir para probar tokens. El que no
// existe queda en el log, para ver un script mal configurado.
//
// Entiende los parámetros de un push de Uptime Kuma en la URL: con
// status=down el script avisa que falló y msg es el motivo; cualquier otro
// status es que salió bien (ping y lo demás se ignoran). Así un script que
// le avisaba a Kuma pasa a Maestro cambiando solo la URL.
func (s *server) push(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !s.mon.Push(r.PathValue("token"), q.Get("status") == "down", q.Get("msg")) {
		s.logger.Warn("push with an unknown token", "remote", r.RemoteAddr,
			"forwarded_for", r.Header.Get("X-Forwarded-For"))
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, "ok\n")
}

func (s *server) loginPage(w http.ResponseWriter, r *http.Request) {
	if s.sessions.LoggedIn(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	setup, err := s.sessions.NeedsSetup(r.Context())
	if err != nil {
		s.logger.Error("checking for users", "err", err)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	if setup {
		s.pages.render(w, s.logger, "login", pageData{Lang: string(i18n.Get()), Title: i18n.T("Create user", "Crear usuario"), Setup: true})
		return
	}
	s.pages.render(w, s.logger, "login", pageData{Lang: string(i18n.Get()), Title: i18n.T("Sign in", "Entrar")})
}

// setup atiende POST /setup: crea el primer usuario y entra con él. Solo
// mientras no haya ninguno; después responde como un login viejo, con el
// formulario de entrar.
func (s *server) setup(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T("invalid form", "formulario inválido"), http.StatusBadRequest)
		return
	}
	username, password := r.PostFormValue("username"), r.PostFormValue("password")
	again := func(code int, msg string) {
		s.pages.renderCode(w, s.logger, code, "login", pageData{Lang: string(i18n.Get()),
			Title: i18n.T("Create user", "Crear usuario"), Setup: true, Error: msg, Username: username,
		})
	}
	if password != r.PostFormValue("password2") {
		again(http.StatusBadRequest, i18n.T("The passwords do not match.", "Las contraseñas no coinciden."))
		return
	}
	err := s.sessions.Setup(r.Context(), w, username, password)
	switch {
	case errors.Is(err, auth.ErrSetupDone):
		s.pages.renderCode(w, s.logger, http.StatusConflict, "login", pageData{Lang: string(i18n.Get()),
			Title: i18n.T("Sign in", "Entrar"), Error: i18n.T("There is already a user: sign in with it.", "Ya hay un usuario: entrá con él."),
		})
		return
	case errors.Is(err, auth.ErrWeakPassword), errors.Is(err, auth.ErrBadUsername):
		again(http.StatusBadRequest, capitalize(err.Error())+".")
		return
	case err != nil:
		s.logger.Error("creating the first user", "err", err)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	// Queda en el log con la IP, como los logins fallidos: es la creación
	// de la única cuenta del panel.
	s.logger.Warn("first user created from the web", "user", username, "remote", r.RemoteAddr,
		"forwarded_for", r.Header.Get("X-Forwarded-For"))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// capitalize pone en mayúscula la primera letra de un mensaje de error.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10) // un login no ocupa más de 4 KiB
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T("invalid form", "formulario inválido"), http.StatusBadRequest)
		return
	}
	username, password := r.PostFormValue("username"), r.PostFormValue("password")

	ip := s.proxies.clientIP(r)
	// El intento se anota antes de verificar: si se anotara después, muchos
	// pedidos a la vez pasarían todos el límite.
	if ok, wait := s.logins.Reserve(ip); !ok {
		s.logger.Warn("login blocked after failed attempts", "user", username, "ip", ip)
		w.Header().Set("Retry-After", fmt.Sprint(int(wait/time.Second)+1))
		s.pages.renderCode(w, s.logger, http.StatusTooManyRequests, "login", pageData{Lang: string(i18n.Get()),
			Title: i18n.T("Sign in", "Entrar"), Username: username,
			Error: tooManyAttempts(wait),
		})
		return
	}

	err := s.sessions.Login(r.Context(), w, username, password)
	if errors.Is(err, auth.ErrBadCredentials) {
		// Queda en el log con la IP (detrás de Caddy, la de Caddy más el
		// X-Forwarded-For), por si hace falta mirar intentos repetidos.
		s.logger.Warn("failed login", "user", username, "remote", r.RemoteAddr,
			"forwarded_for", r.Header.Get("X-Forwarded-For"))
		s.pages.renderCode(w, s.logger, http.StatusUnauthorized, "login", pageData{Lang: string(i18n.Get()),
			Title: i18n.T("Sign in", "Entrar"), Error: i18n.T("Wrong username or password.", "Usuario o contraseña incorrectos."), Username: username,
		})
		return
	}
	if err != nil {
		s.logins.Release(ip)
		s.logger.Error("login", "err", err)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	s.logins.Reset(ip)
	s.logger.Info("login", "user", username)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Logout(w, r); err != nil {
		s.logger.Error("logout", "err", err)
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// noFavicon contesta el /favicon.ico que el navegador pide por su cuenta. El
// ícono de las páginas es /static/favicon.svg; acá va un 204 en vez de un 404
// en la consola (o, sin sesión, una redirección al login).
func noFavicon(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "max-age=86400")
	w.WriteHeader(http.StatusNoContent)
}
