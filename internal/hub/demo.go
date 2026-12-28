package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/httpserver"
	"github.com/ImJustDoingMyPart/maestro/internal/icons"
	"github.com/ImJustDoingMyPart/maestro/internal/proposal"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
	"github.com/ImJustDoingMyPart/maestro/web"
)

// demoGroups son servicios inventados para mirar la estética sin agents.
// Es una función para que salgan en el idioma elegido.
func demoGroups() []group {
	return []group{
		{Name: i18n.T("Files", "Archivos"), Services: []serviceCard{
			{Name: "Immich", Description: i18n.T("Photos · 5 services", "Fotos · 5 servicios"), Icon: "deployed_code", URL: "https://fotos.example.org",
				State: StateDegraded, Reason: i18n.T("redis restarted (exit 137)", "redis reiniciado (exit 137)"), Members: []memberRow{
					{Name: "database", State: StateUp},
					{Name: "immich-folder-album-creator", State: StateUp},
					{Name: "immich-machine-learning", State: StateUp},
					{Name: "immich-server", State: StateUp},
					{Name: "redis", State: StateDegraded, Reason: i18n.T("redis restarted (exit 137)", "redis reiniciado (exit 137)")},
				}},
			{Name: "Paperless", Description: i18n.T("Documents · 4 services", "Documentos · 4 servicios"), Icon: "description", URL: "https://docs.example.org",
				State: StateDown, Members: []memberRow{
					{Name: "broker", State: StateUp},
					{Name: "database", State: StateDown, Reason: i18n.T("database restarting (exit 1)", "database reiniciándose (exit 1)")},
					{Name: "tika", State: StateDown, Reason: i18n.T("tika stopped (exit 137)", "tika detenido (exit 137)")},
					{Name: "webserver", State: StateDown, Reason: i18n.T("check http failing: timeout (10s)", "check http falla: timeout (10s)")},
				}},
			{Name: "Syncthing", Description: i18n.T("Folder sync", "Sincronización de carpetas"), Icon: "sync", URL: "https://sync.example.org", State: StateUp},
		}},
		{Name: "Media", Services: []serviceCard{
			{Name: "Jellyfin", Description: i18n.T("Movies and shows", "Películas y series"), Icon: "movie", URL: "https://jellyfin.example.org", State: StateUp},
			{Name: "Sonarr", Description: i18n.T("Shows", "Series"), Icon: "live_tv", URL: "https://sonarr.example.org", State: StateUp},
			{Name: "Radarr", Description: i18n.T("Movies", "Películas"), Icon: "theaters", URL: "https://radarr.example.org", State: StateDown, Reason: i18n.T("radarr could not start: port is already allocated", "radarr no pudo arrancar: port is already allocated")},
			{Name: "qBittorrent", Description: i18n.T("Downloads", "Descargas"), Icon: "download", URL: "https://qbit.example.org", State: StateUp},
			{Name: "Frigate", Description: i18n.T("Security camera, shuts down without the camera", "Cámara de seguridad, se apaga sin la cámara"), Icon: "videocam",
				State: StateStopped, Members: []memberRow{
					{Name: "camera-watch", State: StateUp},
					{Name: "frigate", State: StateStopped, Reason: i18n.T("frigate is off", "frigate apagado"), OnDemand: true},
					{Name: "mosquitto", State: StateStopped, Reason: i18n.T("mosquitto is off", "mosquitto apagado"), OnDemand: true},
				}},
		}},
		{Name: i18n.T("Network", "Red"), Services: []serviceCard{
			{Name: "AdGuard Home", Description: i18n.T("DNS and ad blocking", "DNS y bloqueo de publicidad"), Icon: "shield", URL: "https://adguard.example.org", State: StateUp},
			{Name: "Caddy", Description: i18n.T("Reverse proxy and certificates", "Proxy inverso y certificados"), Icon: "swap_horiz", State: StateUp},
			{Name: "NetBird", Description: "VPN", Icon: "vpn_lock", State: StateUp},
			{Name: "Router", Description: i18n.T("External, HTTP check only", "Externo, solo check HTTP"), Icon: "router", URL: "http://192.168.0.1", State: StateDown, Reason: i18n.T("check http failing: timeout (10s)", "check http falla: timeout (10s)")},
		}},
		{Name: i18n.T("System", "Sistema"), Services: []serviceCard{
			{Name: "Forgejo", Description: i18n.T("Repos for stacks and notes", "Repos de stacks y notas"), Icon: "code", URL: "https://git.example.org", State: StateUp},
			{Name: "Restic", Description: i18n.T("Backups, push check", "Backups, check push"), Icon: "backup", State: StateUp},
			{Name: "Homepage", Description: i18n.T("Current home page", "Portada actual"), Icon: "home", URL: "https://home.example.org", State: StateUp},
		}},
	}
}

// demoLive es demoGroups con claves (la portada las usa para
// seguir cada tarjeta) y un estado que cambia cada 15 segundos: en cada
// vuelta una tarjeta distinta se cae o se recupera, y en Immich un
// servicio distinto se degrada. Sirve para mirar las animaciones de
// cambio de estado sin agents.
func demoLive(now time.Time) []group {
	n := int(now.Unix() / 15)
	groups := demoGroups()
	var all []*serviceCard
	for i := range groups {
		groups[i].Services = slices.Clone(groups[i].Services)
		for j := range groups[i].Services {
			c := &groups[i].Services[j]
			c.Key = "demo:" + c.Name
			c.Members = slices.Clone(c.Members)
			for k := range c.Members {
				m := &c.Members[k]
				m.Key = c.Key + "/" + m.Name
				if c.State != StateDegraded {
					continue
				}
				m.State, m.Reason = StateUp, ""
				if k == n%len(c.Members) {
					m.State, m.Reason = StateDegraded, m.Name+i18n.T(" restarted (exit 137)", " reiniciado (exit 137)")
					c.State, c.Reason = StateDegraded, m.Reason
				}
			}
			if r := stackReason(c.Members); r != "" {
				c.Reason = r
			}
			all = append(all, c)
		}
	}
	c := all[n%len(all)]
	if c.State == StateUp {
		c.State, c.Reason = StateDown, i18n.T("not responding (simulated)", "no responde (simulado)")
	} else if len(c.Members) == 0 {
		c.State, c.Reason = StateUp, ""
	}
	for _, c := range all {
		demoUso(c)
	}
	return groups
}

// demoUso inventa el host, el uso y las horas de una tarjeta del demo, a
// partir de su nombre para que no cambien entre vueltas: arriba las 24
// horas salvo la última, que es el estado de ahora.
func demoUso(c *serviceCard) {
	c.Host = "debian-vm"
	switch c.Name {
	case "Router":
		c.Host = ""
	case "AdGuard Home":
		c.Host = "adguard"
	}
	c.Hours = make([]float64, horasPortada)
	for i := range c.Hours {
		c.Hours[i] = horaArriba
	}
	c.Hours[horasPortada-1] = valorHora(status.State(c.State))
	if c.Host == "" || c.State == StateDown || c.State == StateUnknown {
		return
	}
	h := 0
	for _, r := range c.Name {
		h = h*31 + int(r)
	}
	h = max(h, -h)
	cpu, mem := float64(h%250)/10, float64((h%2000+40)<<20)
	c.CPU, c.Mem = &cpu, &mem
}

// demoFound son descubiertos inventados para mirar la bandeja.
func demoFound() []Discovered {
	return []Discovered{
		{Host: "adguard", Kind: "unit", Name: "AdGuardHome.service", Label: "AdGuardHome.service", State: StateUp, Detail: "AdGuard Home: Network-level blocker", InFile: "adguard"},
		{Host: "adguard", Kind: "unit", Name: "systemd-resolved.service", Label: "systemd-resolved.service", State: StateUp, Detail: "Network Name Resolution"},
		{Host: "pve", Kind: "lxc", Name: "102", Label: "dns", State: StateUp, Detail: i18n.T("LXC 102 · 1.0 GB of RAM · 1 core", "LXC 102 · 1,0 GB de RAM · 1 núcleo")},
		{Host: "pve", Kind: "vm", Name: "100", Label: "Debian-Server", State: StateUp, Detail: i18n.T("VM 100 · 12 GB of RAM · 8 cores", "VM 100 · 12 GB de RAM · 8 núcleos")},
		{Host: "vm", Kind: "timer", Name: "restic-backup.timer", Label: "restic-backup.timer", State: StateDown, Reason: i18n.T("last run failed (exit 1)", "última corrida falló (exit 1)"), Detail: i18n.T("ran 3 hours ago · next run in 2 days", "corrió hace 3 horas · próxima en 2 días")},
		{Host: "vm", Kind: "unit", Name: "netbird.service", Label: "netbird.service", State: StateUp, Detail: "NetBird"},
	}
}

// newDemoHandler arma las rutas del modo --demo: la aplicación con
// servicios falsos en la portada, Descubiertos con datos inventados,
// Hardware vacío y el muestrario. Sin login ni agents.
func newDemoHandler(logger *slog.Logger, ic *icons.Resolver) (http.Handler, error) {
	p, err := parsePages(web.Templates, "app")
	if err != nil {
		return nil, err
	}
	// page es server.page sin server: el shell o el JSON de la página.
	page := func(w http.ResponseWriter, r *http.Request, data pageData) {
		data.Demo = true
		w.Header().Add("Vary", "Accept")
		if wantsJSON(r) {
			writeJSON(w, http.StatusOK, data)
			return
		}
		p.renderCode(w, logger, http.StatusOK, "app", pageData{Title: data.Title, Demo: true, Lang: string(i18n.Get())})
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler()))
	mux.Handle("GET /icons/", http.StripPrefix("/icons", ic))
	mux.HandleFunc("GET /favicon.ico", noFavicon)
	// Sin base: el idioma elegido dura lo que dure el demo.
	mux.HandleFunc("POST /language", (&server{logger: logger}).setLanguage)

	// "GET /{$}" solo coincide con "/" exacto; sin {$}, "/" atrapa todo.
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		page(w, r, pageData{Title: i18n.T("Services", "Servicios")})
	})
	mux.HandleFunc("GET /api/portada", func(w http.ResponseWriter, r *http.Request) {
		groups := demoLive(time.Now())
		decorateGroups(ic, groups, nil)
		demoOnCard(groups)
		writeJSON(w, http.StatusOK, portadaJSON(pageData{
			Demo: true, Live: true, Groups: groups, Summary: summarize(groups),
			FoundPending: len(demoFound()) - 1, Updated: time.Now(),
		}))
	})
	mux.HandleFunc("GET /api/notifications", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, muestraNotifs())
	})
	mux.HandleFunc("GET /discovered", func(w http.ResponseWriter, r *http.Request) {
		demo := demoFound()
		found := foundRows(demo, map[string]bool{demo[4].Key(): true})
		decorateFound(ic, found, nil)
		page(w, r, pageData{Title: i18n.T("Discovered", "Descubiertos"), Found: found})
	})
	mux.HandleFunc("GET /muestrario", func(w http.ResponseWriter, r *http.Request) {
		page(w, r, pageData{Title: i18n.T("Gallery", "Muestrario")})
	})
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, r *http.Request) {
		page(w, r, pageData{Title: i18n.T("Settings", "Ajustes"), MCP: true})
	})
	mux.HandleFunc("GET /proposals", func(w http.ResponseWriter, r *http.Request) {
		d := demoProposal(time.Now())
		page(w, r, pageData{Title: i18n.T("Proposals", "Propuestas"), Proposals: []proposalRow{d.proposalRow}, MCP: true})
	})
	mux.HandleFunc("GET /proposals/{id}", func(w http.ResponseWriter, r *http.Request) {
		d := demoProposal(time.Now())
		page(w, r, pageData{Title: i18n.T("Proposal", "Propuesta"), Proposal: &d})
	})
	mux.HandleFunc("GET /hardware", func(w http.ResponseWriter, r *http.Request) {
		page(w, r, pageData{Title: "Hardware"})
	})
	return mux, nil
}

// staticHandler sirve web/static. Con no-cache el navegador guarda los
// archivos pero pregunta si cambiaron (responde 304 si no): mientras se
// desarrolla, un cambio en la interfaz se ve sin forzar la recarga. Para
// poder responder 304 hace falta un ETag: los archivos embebidos no tienen
// fecha, y sin él el navegador bajaba todo de nuevo en cada página (la
// fuente de íconos, 464 KB, llegaba tarde y se leían los nombres).
func staticHandler() http.Handler {
	files := http.FileServerFS(web.Static)
	var etags sync.Map // ruta → ETag, calculado la primera vez que se pide
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if tag, ok := staticETag(&etags, r.URL.Path); ok {
			w.Header().Set("ETag", tag)
		}
		files.ServeHTTP(w, r)
	})
}

// staticETag devuelve el ETag de un archivo de web/static: los primeros
// 16 caracteres del sha256 de su contenido, entre comillas. No hay ETag
// para lo que no es un archivo (un directorio, una ruta que no existe).
func staticETag(cache *sync.Map, name string) (string, bool) {
	if v, ok := cache.Load(name); ok {
		return v.(string), true
	}
	b, err := fs.ReadFile(web.Static, strings.TrimPrefix(name, "/"))
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(b)
	tag := `"` + hex.EncodeToString(sum[:8]) + `"`
	cache.Store(name, tag)
	return tag, true
}

// ServeDemo sirve el modo --demo en addr hasta que se cancele ctx.
func ServeDemo(ctx context.Context, addr string, logger *slog.Logger) error {
	// El demo no tiene base: los logos van a la caché del usuario.
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	ic := icons.New(filepath.Join(dir, "maestro", "icons"), logger)
	go ic.Run(ctx)
	h, err := newDemoHandler(logger, ic)
	if err != nil {
		return err
	}
	return httpserver.Run(ctx, addr, h, logger)
}

// demoOnCard pone la propuesta inventada en la tarjeta de Radarr.
func demoOnCard(groups []group) {
	row := demoProposal(time.Now()).proposalRow
	for _, g := range groups {
		for i := range g.Services {
			if g.Services[i].Name == row.Service {
				g.Services[i].Proposal = &row
			}
		}
	}
}

// demoProposal es una propuesta inventada: Radarr, que en el demo está caído
// porque su puerto ya lo usa otro.
func demoProposal(now time.Time) proposalDetail {
	at := now.Add(-20 * time.Minute)
	row := proposalRowOf(store.Proposal{
		ID: 1, Host: "debian-vm", Project: "media", Service: "media/radarr", Kind: store.ProposalChange,
		State: store.ProposalPending, Created: at, Changed: at,
	}, map[string]string{"media/radarr": "Radarr"})
	return proposalDetail{
		proposalRow: row, StackHref: "/", ServiceHref: "",
		Reason: i18n.T("Radarr cannot start because port 8080 of the host already belongs to qBittorrent. Its own port, 7878, is free.",
			"Radarr no arranca porque el puerto 8080 del host ya es de qBittorrent. El suyo, el 7878, está libre."),
		Evidence: "Bind for 0.0.0.0:8080 failed: port is already allocated",
		Diff:     "@@ -14,5 +14,5 @@\n     environment:\n       API_KEY: " + redact.Mark() + "\n     ports:\n-      - \"8080:7878\"\n+      - \"7878:7878\"",
		Command:  "docker compose up -d",
		Services: []string{"radarr"}, Ask: askBox{Also: []string{}},
		Risks:   []proposalRisk{{Text: riskText(proposal.Risk{Kind: proposal.RiskPort, Service: "radarr"}), Value: "7878:7878"}},
		Expires: rfc3339(at.Add(proposalTTL)),
	}
}
