package hub

import (
	"bytes"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/icons"
)

// State es el semáforo de un servicio en la portada.
type State string

// Los valores son los de status.State: se convierten con State(st.State).
const (
	StateUp       State = "up"
	StateDegraded State = "degraded"
	StateDown     State = "down"
	StateUnknown  State = "unknown"
	StateStopped  State = "stopped"
)

// Label es el texto que acompaña al color, para no depender solo de él.
func (s State) Label() string {
	switch s {
	case StateUp:
		return i18n.T("Up", "Arriba")
	case StateDegraded:
		return i18n.T("Degraded", "Degradado")
	case StateDown:
		return i18n.T("Down", "Caído")
	case StateStopped:
		return i18n.T("Stopped", "Detenido")
	default:
		return i18n.T("No data", "Sin datos")
	}
}

// serviceCard es lo que la portada necesita de un servicio. Cuando exista
// internal/catalog, se arma a partir de catalog.Service.
type serviceCard struct {
	// UpHref es la acción "up" del stack si está bajado (docker compose
	// down): la tarjeta muestra Levantar en vez de Abrir. Vacío si no.
	UpHref      string `json:"upHref"`
	Href        string `json:"href"` // página del servicio; vacío en el demo
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"` // nombre de un ícono de Material Symbols, si no hay logo
	// Logo es el de la aplicación (internal/icons); nil usa Icon.
	Logo *icons.Ref `json:"logo"`
	icon iconHint   // de dónde sale Logo
	// IconSet es el ícono elegido desde la interfaz ("" si no hay);
	// IconLocked: el ícono viene de maestro.yaml y no se cambia desde acá.
	IconSet    string `json:"iconSet"`
	IconLocked bool   `json:"iconLocked"`
	URL        string `json:"url"`
	State      State  `json:"state"`
	Reason     string `json:"reason"` // motivo principal del estado; vacío si está arriba
	Group      string `json:"group"`  // "" va a "Otros"
	// Key es la clave para ocultarla ("service:<id>" o "stack:<host>/<proyecto>");
	// vacía en el demo, que no oculta nada.
	Key string `json:"key"`
	// Members son los servicios de una tarjeta de stack; vacío en la de un
	// servicio.
	Members     []memberRow `json:"members"`
	StackHref   string      `json:"stackHref"`   // pestaña Compose del stack (o del proyecto de un servicio suelto)
	MetricsHref string      `json:"metricsHref"` // pestaña Métricas; vacío si no es un contenedor
	// NameLocked y GroupLocked: el nombre o el grupo vienen de
	// maestro.yaml y la interfaz no los cambia.
	NameLocked  bool `json:"nameLocked"`
	GroupLocked bool `json:"groupLocked"`
	// Separated: un servicio de compose sacado de la tarjeta de su stack
	// (se puede devolver). SeparateLocked: eso viene del archivo.
	Separated      bool `json:"separated"`
	SeparateLocked bool `json:"separateLocked"`
	// EditHref: un externo creado desde la interfaz se edita ahí.
	EditHref string `json:"editHref"`
	// Found: viene de la bandeja de Descubiertos; "Ocultar" lo devuelve ahí.
	Found bool `json:"found"`
	// HiddenLocked: maestro.yaml dice hidden: false; no se oculta desde acá.
	HiddenLocked bool `json:"hiddenLocked"`
	// Alert: avisa por Telegram (en un stack, alguno de sus servicios).
	// AlertLocked: lo fija maestro.yaml (en un stack, para todos).
	Alert       bool `json:"alert"`
	AlertLocked bool `json:"alertLocked"`
	// CanBeOff: es un contenedor, así que se puede marcar OnDemand ("Puede
	// estar apagado"; en un stack, todos los suyos). OnDemandLocked: lo fija
	// maestro.yaml.
	CanBeOff       bool `json:"canBeOff"`
	OnDemand       bool `json:"onDemand"`
	OnDemandLocked bool `json:"onDemandLocked"`
	// Host es el host del servicio o del stack; vacío si no tiene (un
	// externo).
	Host string `json:"host"`
	// CPU (porcentaje de un núcleo, como docker stats) y Mem (bytes) son la
	// suma de sus contenedores en la última muestra; nil si ninguno se
	// midió. Hours es una barra por cada una de las últimas 24 horas
	// (usoPortada).
	CPU   *float64  `json:"cpu"`
	Mem   *float64  `json:"mem"`
	Hours []float64 `json:"hours"`
	// Proposal es la propuesta de un agente que pide algo; nil si no hay.
	Proposal *proposalRow `json:"proposal"`
	// ids son los servicios de la tarjeta (uno, o los del stack) y
	// containers, sus contenedores.
	ids        []string
	containers []catalog.Container
}

type group struct {
	Name     string        `json:"name"`
	Services []serviceCard `json:"services"`
	Otros    bool          `json:"otros"`  // las tarjetas sin grupo: no se renombra, borra ni mueve
	Locked   bool          `json:"locked"` // alguna tarjeta tiene el grupo del archivo: no se renombra ni borra
	Empty    bool          `json:"empty"`  // creado desde la interfaz, sin tarjetas: solo se ve en el modo edición
	// OrderLocked: maestro.yaml fija el orden de los grupos (groups:).
	OrderLocked bool `json:"orderLocked"`
}

type summary struct {
	Up       int `json:"up"`
	Degraded int `json:"degraded"`
	Down     int `json:"down"`
	Unknown  int `json:"unknown"`
	Stopped  int `json:"stopped"`
}

func summarize(groups []group) summary {
	var s summary
	for _, g := range groups {
		for _, svc := range g.Services {
			switch svc.State {
			case StateUp:
				s.Up++
			case StateDegraded:
				s.Degraded++
			case StateDown:
				s.Down++
			case StateStopped:
				s.Stopped++
			default:
				s.Unknown++
			}
		}
	}
	return s
}

// pageData son los datos de una página: el JSON que pide la aplicación y,
// en el login, lo que recibe la plantilla.
type pageData struct {
	Title string `json:"title"`
	Demo  bool   `json:"demo"`
	Live  bool   `json:"live"` // la grilla se refresca sola (no en el demo)

	Svc   *serviceDetail `json:"svc"`   // página de un servicio; nil si no existe
	Ext   *externalForm  `json:"ext"`   // alta o edición de un servicio externo
	Stack *stackPage     `json:"stack"` // pestaña Compose de un stack

	Groups       []group         `json:"groups"`
	Summary      summary         `json:"summary"`
	HiddenCount  int             `json:"hiddenCount"`  // cuántas tarjetas están ocultas
	FoundPending int             `json:"foundPending"` // cuántos descubiertos quedan en la bandeja
	Found        []foundHost     `json:"found"`        // página de Descubiertos, por host
	FoundFailing int             `json:"foundFailing"` // descubiertos caídos que no están en la portada
	Hardware     []hostHardware  `json:"hardware"`     // página de Hardware
	HWHost       string          `json:"hwHost"`       // el host que se muestra en Hardware
	Charts       []chartSpec     `json:"charts"`       // pestaña Métricas de un servicio
	Tab          string          `json:"tab"`          // pestaña de la página del servicio: "" (Actividad) o "metrics"
	Proposal     *proposalDetail `json:"proposal"`     // página de una propuesta; nil si no existe
	Proposals    []proposalRow   `json:"proposals"`    // página de propuestas
	MCP          bool            `json:"mcp"`          // maestro.yaml tiene mcp_token
	Agent        *agentSettings  `json:"agent,omitempty"`
	Export       string          `json:"export"` // página de exportar: el YAML
	Hidden       []hiddenRow     `json:"hidden"` // página de ocultos
	HostProblems []HostStatus    `json:"hostProblems"`
	Updated      time.Time       `json:"updated"` // hora de la última vuelta del poller; cero si no hubo

	// Para las plantillas: el idioma y si lo fija maestro.yaml.
	Lang       string `json:"-"`
	LangLocked bool   `json:"-"`

	// Login
	Error    string `json:"error"`
	Username string `json:"username"`
	Setup    bool   `json:"setup"` // no hay usuarios: el formulario crea el primero
}

// pages tiene una plantilla compilada por página: app.html (el shell de la
// aplicación) y login.html. Cada una define su "layout".
type pages map[string]*template.Template

func parsePages(tfs fs.FS, names ...string) (pages, error) {
	p := make(pages, len(names))
	for _, name := range names {
		t, err := template.New(name).ParseFS(tfs, name+".html")
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", name, err)
		}
		p[name] = t
	}
	return p, nil
}

// page responde una página de la aplicación (web/src/app). La misma URL
// sirve las dos cosas: con Accept: application/json, data en JSON (lo que
// pide el router de la aplicación al navegar); si no, el shell, que monta
// la aplicación y vuelve a pedir la URL como JSON. code va en las dos.
func (s *server) page(w http.ResponseWriter, r *http.Request, code int, data pageData) {
	w.Header().Add("Vary", "Accept")
	if wantsJSON(r) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, code, data)
		return
	}
	s.pages.renderCode(w, s.logger, code, "app", pageData{Title: data.Title, Demo: data.Demo, Lang: string(i18n.Get()), LangLocked: s.langFile != ""})
}

// wantsJSON dice si el pedido es del router de la aplicación.
func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

// render ejecuta primero en un buffer: si la plantilla falla a la mitad, el
// cliente recibe un 500 limpio en vez de media página.
func (p pages) render(w http.ResponseWriter, logger *slog.Logger, name string, data pageData) {
	p.renderCode(w, logger, http.StatusOK, name, data)
}

// renderCode es render con un código de estado distinto de 200.
func (p pages) renderCode(w http.ResponseWriter, logger *slog.Logger, code int, name string, data pageData) {
	t, ok := p[name]
	if !ok {
		logger.Error("no such page", "page", name)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		logger.Error("render", "page", name, "err", err)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = buf.WriteTo(w)
}
