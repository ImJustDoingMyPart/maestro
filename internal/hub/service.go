package hub

import (
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"net/http"
	"net/url"
	"strings"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/icons"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
)

// serviceDetail es lo que muestra la página de un servicio.
type serviceDetail struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Icon        string         `json:"icon"`
	Logo        *icons.Ref     `json:"logo"`
	URL         string         `json:"url"`
	State       State          `json:"state"`
	Reasons     []string       `json:"reasons"` // motivos del estado; vacío si está arriba
	Source      string         `json:"source"`  // de dónde sale, en palabras
	Host        string         `json:"host"`
	HostGuest   bool           `json:"hostGuest"` // el host es una VM o LXC
	Containers  []containerRow `json:"containers"`
	StackURL    string         `json:"stackURL"` // pestaña Compose; vacío si no es de compose
	// Members son los servicios de un stack, cuando la página es la del
	// stack entero y no la de uno de ellos.
	Members    []memberChip `json:"members"`
	LogsURL    string       `json:"logsURL"`    // vacío si el servicio no tiene logs que mostrar
	NoLogs     string       `json:"noLogs"`     // por qué no hay logs, si LogsURL está vacío
	ReportURL  string       `json:"reportURL"`  // informe para IA
	PageURL    string       `json:"pageURL"`    // la página (pestaña Actividad); vacío en un stack
	MetricsURL string       `json:"metricsURL"` // pestaña Métricas; vacío si no tiene contenedores
	Checks     []checkPanel `json:"checks"`
	// Events son los cambios de estado recientes, para un servicio sin logs
	// (la línea de tiempo de los que tienen logs va por el visor).
	Events []eventRow `json:"events"`
	// Proposal es la propuesta abierta de su stack; nil si no hay.
	// ProposalsHref son las anteriores; vacío si no hubo.
	Proposal      *proposalRow `json:"proposal"`
	ProposalsHref string       `json:"proposalsHref"`
	// Ask es el pedido de arreglo para pegar en un agente; vacío si no hay
	// qué pedir (askFor).
	Ask string `json:"ask"`
}

type containerRow struct {
	Name     string `json:"name"`
	Image    string `json:"image"`
	State    string `json:"state"`
	Health   string `json:"health"`
	Restarts int    `json:"restarts"`
}

// memberChip es un servicio en la cabecera de la página de un stack.
type memberChip struct {
	Name  string `json:"name"`
	Href  string `json:"href"`
	State State  `json:"state"`
}

// fullDetail arma la cabecera y lo de la pestaña Actividad de un servicio.
// Es igual en las tres pestañas: el marco de la página no cambia entre ellas.
func (s *server) fullDetail(r *http.Request, svc catalog.Service) serviceDetail {
	d := detail(svc, s.mon.Status(svc.ID))
	_, _, d.HostGuest = guestOf(svc.Host, s.poller.Snapshot().Systems)
	d.Logo, d.Icon = logoFor(s.icons, serviceHint(svc).withOverride(s.chosenIcons(r.Context())[serviceKey(svc.ID)], svc.IconFromFile), d.Icon)
	d.Checks, d.Events = s.checkPanels(r, svc)
	if d.LogsURL != "" {
		d.Events = nil
	}
	host, project := composeOf(svc)
	s.addProposals(r.Context(), &d, host, project)
	d.Ask = s.askFor(r.Context(), host, project, []string{svc.ID})
	return d
}

func (s *server) servicePage(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.lookup(r.Context(), r.PathValue("id"))
	if !ok {
		s.page(w, r, http.StatusNotFound, pageData{
			Title: i18n.T("Not found", "No existe"),
		})
		return
	}
	d := s.fullDetail(r, svc)
	s.page(w, r, http.StatusOK, pageData{
		Title: svc.Name, Svc: &d,
	})
}

// metricsPage atiende /metrics/{id...}: la página del servicio con la
// pestaña Métricas.
func (s *server) metricsPage(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.lookup(r.Context(), r.PathValue("id"))
	if !ok || len(svc.Containers) == 0 {
		s.page(w, r, http.StatusNotFound, pageData{
			Title: i18n.T("Not found", "No existe"),
		})
		return
	}
	d := s.fullDetail(r, svc)
	s.page(w, r, http.StatusOK, pageData{
		Title: svc.Name, Svc: &d, Tab: "metrics", Charts: serviceCharts(svc),
	})
}

// composePage atiende /compose/{id...}: la página del servicio con la
// pestaña Compose, la de su stack.
func (s *server) composePage(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.lookup(r.Context(), r.PathValue("id"))
	if !ok || svc.Source != catalog.SourceCompose || svc.Project == "" || svc.Host == "" {
		s.page(w, r, http.StatusNotFound, pageData{
			Title: i18n.T("Not found", "No existe"),
		})
		return
	}
	d := s.fullDetail(r, svc)
	sp, code := s.readStack(r, svc.Host, svc.Project, s.stackMembers(r, svc.Host, svc.Project))
	s.page(w, r, code, pageData{
		Title: svc.Name + " · Compose", Svc: &d, Stack: &sp, Tab: "compose",
	})
}

func detail(svc catalog.Service, st status.Status) serviceDetail {
	d := serviceDetail{
		ID:          svc.ID,
		Name:        svc.Name,
		Description: describe(svc),
		Icon:        sourceIcon(svc.Source),
		URL:         svc.URL,
		State:       State(st.State),
		Reasons:     st.Reasons,
		Host:        svc.Host,
		ReportURL:   "/api/services/" + escapeID(svc.ID) + reportSuffix,
		PageURL:     servicePath(svc.ID),
	}
	switch svc.Source {
	case catalog.SourceCompose:
		d.Source = "compose · " + svc.Project
		d.StackURL = composePath(svc.ID)
	case catalog.SourceContainer:
		d.Source = i18n.T("standalone container", "contenedor suelto")
	case catalog.SourceSystemd:
		d.Source = "systemd · " + svc.Unit
		if svc.Unit != "" && svc.Host != "" {
			d.LogsURL = "/logs/" + escapeID(svc.ID) // el journal de la unidad
		} else {
			d.NoLogs = i18n.T("No unit or host: there is no journal to show. Its state changes are below.", "Sin unidad ni host: no hay journal que mostrar. Abajo, sus cambios de estado.")
		}
	case catalog.SourceGuest:
		_, kind, vmid, _ := parseFound(svc.ID)
		d.Source = foundKindLabel(kind) + " " + vmid
		d.NoLogs = i18n.T("A Proxmox LXC or VM has no logs here, only its state. Its state changes are below.", "Una LXC o VM de Proxmox no tiene logs acá: solo su estado. Abajo, sus cambios de estado.")
	case catalog.SourceExternal:
		d.Source = i18n.T("external", "externo")
		d.NoLogs = i18n.T("An external service has no logs, only checks. Its state changes are below.", "Un servicio externo no tiene logs: solo checks. Abajo, sus cambios de estado.")
	}
	for _, c := range svc.Containers {
		d.Containers = append(d.Containers, containerRow{
			Name: c.Name, Image: shortImage(c.Image), State: c.State, Health: c.Health, Restarts: c.Restarts,
		})
	}
	if len(svc.Containers) > 0 {
		d.LogsURL = "/logs/" + escapeID(svc.ID)
		d.MetricsURL = metricsPath(svc.ID)
	}
	if svc.Source == catalog.SourceCompose && len(svc.Containers) == 0 {
		d.NoLogs = i18n.T("The stack is down: there are no containers or logs. Its state changes are below.", "El stack está bajado: no hay contenedores ni logs. Abajo, sus cambios de estado.")
	}
	return d
}

// servicePath es la URL de la página de un servicio.
func servicePath(id string) string { return "/services/" + escapeID(id) }
func metricsPath(id string) string { return "/metrics/" + escapeID(id) }
func composePath(id string) string { return "/compose/" + escapeID(id) }

// escapeID escapa cada segmento del ID por separado: la "/" de un ID de
// compose queda como separador de la ruta y no como %2F, que algunos
// proxies rechazan o decodifican.
func escapeID(id string) string {
	parts := strings.Split(id, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}
