package hub

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/proposal"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// Las páginas de las propuestas: /proposals (todas, o las de un stack) y
// /proposals/<id>. Quedan aunque se saque mcp_token: el historial sigue ahí y
// una que estaba esperando se puede responder.

// proposalsLimit es cuántas muestra la lista.
const proposalsLimit = 100

// proposalRow es una propuesta en una lista o en el aviso del servicio.
type proposalRow struct {
	ID      int64  `json:"id"`
	Href    string `json:"href"`
	Service string `json:"service"` // nombre
	Stack   string `json:"stack"`   // "<host> · <proyecto>"
	Host    string `json:"host"`
	Project string `json:"project"`
	Kind    string `json:"kind"` // en palabras
	State   string `json:"state"`
	Label   string `json:"label"` // el estado en palabras
	Level   State  `json:"level"` // el color del punto
	Open    bool   `json:"open"`
	Created string `json:"created"`
	Changed string `json:"changed"`
	Detail  string `json:"detail"`
}

// proposalRisk es un aviso con su texto.
type proposalRisk struct {
	Text  string `json:"text"`
	Value string `json:"value"`
}

// proposalDetail es la página de una propuesta.
type proposalDetail struct {
	proposalRow
	ServiceHref string         `json:"serviceHref"`
	StackHref   string         `json:"stackHref"`
	Reason      string         `json:"reason"`
	Evidence    string         `json:"evidence"`
	Unverified  []string       `json:"unverified"` // líneas de la evidencia que no están en los informes
	Services    []string       `json:"services"`   // los del compose que cambian
	Diff        string         `json:"diff"`
	Command     string         `json:"command"` // lo que se corre al aprobar
	Risks       []proposalRisk `json:"risks"`
	Warnings    []string       `json:"warnings"`
	Run         string         `json:"run"` // stream del último comando, si el hub lo tiene
	Output      string         `json:"output"`
	Commit      string         `json:"commit"`
	Expires     string         `json:"expires"`
	CanRevert   bool           `json:"canRevert"`
	Ask         askBox         `json:"ask"` // "Pedir otro arreglo", si el servicio sigue mal
}

func proposalPath(id int64) string { return "/proposals/" + strconv.FormatInt(id, 10) }

func proposalKindLabel(kind string) string {
	switch kind {
	case store.ProposalUp:
		return i18n.T("run up", "correr up")
	case store.ProposalRestart:
		return i18n.T("run restart", "correr restart")
	}
	return i18n.T("change in the compose file", "cambio en el compose")
}

func proposalStateLabel(s store.ProposalState) string {
	switch s {
	case store.ProposalPending:
		return i18n.T("Waiting for approval", "Espera aprobación")
	case store.ProposalApplying:
		return i18n.T("Applying", "Aplicando")
	case store.ProposalVerifying:
		return i18n.T("Checking the service", "Comprobando el servicio")
	case store.ProposalReverting:
		return i18n.T("Undoing", "Volviendo atrás")
	case store.ProposalResolved:
		return i18n.T("Resolved", "Resuelta")
	case store.ProposalUnrecovered:
		return i18n.T("Service did not recover", "El servicio no se recuperó")
	case store.ProposalReverted:
		return i18n.T("Undone", "Revertida")
	case store.ProposalRejected:
		return i18n.T("Rejected", "Rechazada")
	case store.ProposalExpired:
		return i18n.T("Expired", "Vencida")
	case store.ProposalFailed:
		return i18n.T("Failed", "Falló")
	}
	return string(s)
}

func proposalLevel(s store.ProposalState) State {
	switch s {
	case store.ProposalPending:
		return StateDegraded
	case store.ProposalResolved:
		return StateUp
	case store.ProposalUnrecovered, store.ProposalFailed:
		return StateDown
	case store.ProposalApplying, store.ProposalVerifying, store.ProposalReverting:
		return StateUnknown
	}
	return StateStopped
}

func riskText(r proposal.Risk) string {
	var t string
	switch r.Kind {
	case proposal.RiskPrivileged:
		t = i18n.T("Privileged container: it is root on the host", "Contenedor privilegiado: es root en el host")
	case proposal.RiskSocket:
		t = i18n.T("Access to the Docker socket: it is root on the host", "Acceso al socket de Docker: es root en el host")
	case proposal.RiskNamespace:
		t = i18n.T("Shares a namespace of the host or of another container", "Comparte un espacio del host o de otro contenedor")
	case proposal.RiskCapability:
		t = i18n.T("More permissions or devices", "Más permisos o dispositivos")
	case proposal.RiskMount:
		t = i18n.T("Mounts a path of the host", "Monta una ruta del host")
	case proposal.RiskPort:
		t = i18n.T("Publishes a port", "Publica un puerto")
	case proposal.RiskImage:
		t = i18n.T("Different image", "Imagen distinta")
	case proposal.RiskBuild:
		t = i18n.T("Builds an image on the host", "Construye una imagen en el host")
	case proposal.RiskRoot:
		t = i18n.T("Runs as root inside the container", "Corre como root adentro del contenedor")
	case proposal.RiskLoosened:
		switch {
		case r.Value == "user":
			t = i18n.T("Removes a protection (without user, most images run as root)", "Saca una protección (sin user, casi todas las imágenes corren como root)")
		case r.Value == "healthcheck" || strings.HasPrefix(r.Value, "maestro.check."):
			t = i18n.T("Removes a check: a failure would no longer be noticed", "Saca una comprobación: una falla ya no se notaría")
		default:
			t = i18n.T("Removes a protection", "Saca una protección")
		}
	case proposal.RiskRun:
		t = i18n.T("Runs a command when starting or stopping", "Corre un comando al arrancar o al parar")
	case proposal.RiskSecret:
		t = i18n.T("Uses a secret in a new place", "Usa un secreto en un lugar nuevo")
	case proposal.RiskService:
		t = i18n.T("New service", "Servicio nuevo")
	case proposal.RiskExternal:
		t = i18n.T("Uses a volume or a network from outside the stack", "Usa un volumen o una red de afuera del stack")
	case proposal.RiskEnvFile:
		t = i18n.T("Receives all the variables of a file, secrets included", "Recibe todas las variables de un archivo, con sus secretos")
	case proposal.RiskCommand:
		t = i18n.T("Changes what the container runs", "Cambia lo que corre el contenedor")
	case proposal.RiskCheck:
		t = i18n.T("Changes how Maestro checks or watches it", "Cambia cómo Maestro lo comprueba o lo vigila")
	case proposal.RiskOther:
		t = i18n.T("Another change to look at", "Otro cambio para mirar")
	case proposal.RiskRemoved:
		t = i18n.T("Removes a service", "Saca un servicio")
	default:
		t = r.Kind
	}
	if r.Service != "" {
		t = r.Service + ": " + t
	}
	return t
}

// serviceNames da el nombre de cada servicio por ID, para las listas.
func (s *server) serviceNames(ctx context.Context) map[string]string {
	out := map[string]string{}
	for _, svc := range applyNames(s.poller.Snapshot().Services, s.names(ctx)) {
		out[svc.ID] = svc.Name
	}
	return out
}

func proposalRowOf(p store.Proposal, names map[string]string) proposalRow {
	name := names[p.Service]
	if name == "" {
		name = p.Service
	}
	return proposalRow{
		ID: p.ID, Href: proposalPath(p.ID), Service: name, Stack: p.Host + " · " + p.Project, Host: p.Host, Project: p.Project,
		Kind: proposalKindLabel(p.Kind), State: string(p.State), Label: proposalStateLabel(p.State), Level: proposalLevel(p.State),
		Open: p.State.Open(), Created: rfc3339(p.Created), Changed: rfc3339(p.Changed), Detail: p.Detail,
	}
}

func (s *server) proposalDetail(ctx context.Context, p store.Proposal) proposalDetail {
	d := proposalDetail{
		proposalRow: proposalRowOf(p, s.serviceNames(ctx)),
		StackHref:   stackPath(p.Host, p.Project),
		Reason:      p.Reason, Evidence: p.Evidence, Unverified: p.Unverified, Services: p.Services, Diff: p.Diff, Warnings: p.Warnings,
		Output: p.Output, Commit: p.Commit, CanRevert: revertible(p),
		Command: "docker compose up -d",
	}
	if p.Kind == store.ProposalRestart {
		d.Command = "docker compose restart"
	}
	if _, ok := findService(s.poller.Snapshot(), p.Service); ok {
		d.ServiceHref = servicePath(p.Service)
	}
	d.Ask = s.askBoxFor(ctx, p.Host, p.Project, "service:"+p.Service, append([]string{p.Service}, p.Watch...))
	d.Ask.Also = append(d.Ask.Also, p.Watch...)
	if p.State == store.ProposalPending {
		d.Expires = rfc3339(p.Created.Add(proposalTTL))
	}
	for _, r := range p.Risks {
		d.Risks = append(d.Risks, proposalRisk{Text: riskText(r), Value: r.Value})
	}
	if run := s.props.lastRun(p.ID); run != "" {
		d.Run = "/runs/" + run
	}
	return d
}

// proposalsPage atiende /proposals; con ?host= y ?project=, las de ese stack.
func (s *server) proposalsPage(w http.ResponseWriter, r *http.Request) {
	host, project := r.URL.Query().Get("host"), r.URL.Query().Get("project")
	if project != "" && !agent.ValidProject(project) {
		http.Error(w, i18n.T("invalid project", "proyecto inválido"), http.StatusBadRequest)
		return
	}
	ps, err := s.props.store.Proposals(r.Context(), host, project, proposalsLimit)
	if err != nil {
		s.logger.Error("reading proposals", "err", err)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	// Por fecha del último cambio, que es la que se lee en cada fila.
	slices.SortStableFunc(ps, func(a, b store.Proposal) int { return b.Changed.Compare(a.Changed) })
	names := s.serviceNames(r.Context())
	rows := []proposalRow{}
	for _, p := range ps {
		rows = append(rows, proposalRowOf(p, names))
	}
	s.page(w, r, http.StatusOK, pageData{Title: i18n.T("Proposals", "Propuestas"), Proposals: rows, MCP: s.mcpToken != ""})
}

// findProposal lee la de la ruta y contesta el error si no está.
func (s *server) proposalID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusNotFound, i18n.T("no such proposal", "propuesta inexistente"), "")
	}
	return id, err == nil
}

// proposalPage atiende /proposals/{id}. Con ?shell (el refresco mientras se
// aplica) no mira si el archivo cambió.
func (s *server) proposalPage(w http.ResponseWriter, r *http.Request) {
	title := i18n.T("Proposal", "Propuesta")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var p store.Proposal
	if err == nil {
		p, err = s.props.store.Proposal(r.Context(), id)
	}
	if err != nil {
		s.page(w, r, http.StatusNotFound, pageData{Title: title})
		return
	}
	if wantsJSON(r) && !r.URL.Query().Has("shell") {
		ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
		p = s.props.refresh(ctx, p)
		cancel()
	}
	d := s.proposalDetail(r.Context(), p)
	s.page(w, r, http.StatusOK, pageData{Title: title, Proposal: &d})
}

// rejectProposal atiende POST /proposals/{id}/reject, con el motivo en
// "reason" si la persona lo escribió.
func (s *server) rejectProposal(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		jsonError(w, http.StatusBadRequest, i18n.T("invalid form", "formulario inválido"), "")
		return
	}
	s.proposalAction(func(ctx context.Context, id int64) error {
		return s.props.Reject(ctx, id, r.PostFormValue("reason"))
	})(w, r)
}

// proposalAction arma el handler de aprobar, rechazar y volver atrás.
func (s *server) proposalAction(do func(context.Context, int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := s.proposalID(w, r)
		if !ok {
			return
		}
		var ref *errRefused
		switch err := do(r.Context(), id); {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.As(err, &ref):
			jsonError(w, http.StatusConflict, capitalize(ref.msg), ref.output)
		case errors.Is(err, store.ErrNotFound):
			jsonError(w, http.StatusNotFound, i18n.T("no such proposal", "propuesta inexistente"), "")
		default:
			s.logger.Error("proposal", "id", id, "err", err)
			jsonError(w, http.StatusInternalServerError, i18n.T("internal error", "error interno"), "")
		}
	}
}

// standingSpan es hasta cuándo un arreglo que no sirvió sigue pidiendo
// atención. Más tarde, una caída del mismo servicio ya es otro problema.
const standingSpan = proposalTTL

// standing son las propuestas que todavía le piden algo a la persona, como
// mucho una por stack: las abiertas, y las que se aplicaron sin arreglar el
// servicio mientras siga mal. La portada, la página del servicio y los avisos
// usan esta misma lista, así dicen siempre lo mismo.
func (s *server) standing(ctx context.Context) []store.Proposal {
	if s.props == nil {
		return nil
	}
	out, err := s.props.store.OpenProposals(ctx)
	if err != nil {
		s.logger.Error("reading open proposals", "err", err)
	}
	closed, err := s.props.store.ClosedProposals(ctx, time.Now().Add(-standingSpan), proposalsLimit)
	if err != nil {
		s.logger.Error("reading closed proposals", "err", err)
	}
	seen := map[string]bool{}
	for _, p := range out {
		seen[p.Host+"/"+p.Project] = true
	}
	for _, p := range closed { // de la más nueva a la más vieja
		key := p.Host + "/" + p.Project
		// Una rechazada o vencida no cambió nada: no tapa a la anterior.
		if seen[key] || p.State == store.ProposalRejected || p.State == store.ProposalExpired {
			continue
		}
		seen[key] = true
		if (p.State == store.ProposalUnrecovered || p.State == store.ProposalFailed) && s.stillBad(p) {
			out = append(out, p)
		}
	}
	return out
}

// stillBad dice si sigue mal alguno de los servicios que la propuesta tenía
// que dejar bien. Uno apagado a propósito no cuenta.
func (s *server) stillBad(p store.Proposal) bool {
	snap := s.poller.Snapshot()
	return slices.ContainsFunc(append([]string{p.Service}, p.Watch...), func(id string) bool {
		if _, ok := findService(snap, id); !ok {
			return false
		}
		st := State(s.mon.Status(id).State)
		return st != StateUp && st != StateStopped
	})
}

// proposalsOnCards pone en cada tarjeta de la portada la propuesta que pide
// algo: va en la que tiene el servicio que se quiere arreglar.
func (s *server) proposalsOnCards(ctx context.Context, groups []group) {
	ps := s.standing(ctx)
	if len(ps) == 0 {
		return
	}
	names := s.serviceNames(ctx)
	for _, g := range groups {
		for i := range g.Services {
			c := &g.Services[i]
			if j := slices.IndexFunc(ps, func(p store.Proposal) bool { return slices.Contains(c.ids, p.Service) }); j >= 0 {
				row := proposalRowOf(ps[j], names)
				c.Proposal = &row
			}
		}
	}
}

// addProposals pone en la cabecera de un servicio o de un stack la propuesta
// que pide algo y, si hubo otras, el link al historial.
func (s *server) addProposals(ctx context.Context, d *serviceDetail, host, project string) {
	if s.props == nil || host == "" || project == "" {
		return
	}
	ps, err := s.props.store.Proposals(ctx, host, project, 2)
	if err != nil {
		s.logger.Error("reading proposals", "err", err)
		return
	}
	if len(ps) == 0 {
		return
	}
	standing := s.standing(ctx)
	if i := slices.IndexFunc(standing, func(p store.Proposal) bool { return p.Host == host && p.Project == project }); i >= 0 {
		row := proposalRowOf(standing[i], s.serviceNames(ctx))
		d.Proposal = &row
		if len(ps) == 1 {
			return
		}
	}
	d.ProposalsHref = "/proposals?" + url.Values{"host": {host}, "project": {project}}.Encode()
}

func composeOf(svc catalog.Service) (host, project string) {
	if svc.Source != catalog.SourceCompose {
		return "", ""
	}
	return svc.Host, svc.Project
}

// proposalNotifications son las que piden algo (activas: esperan respuesta, o
// se aplicaron y el servicio sigue mal) y las que terminaron de aplicarse
// (historial). Las rechazadas y las vencidas no van:
// una la cerró la persona y la otra ya no pide nada.
func (s *server) proposalNotifications(ctx context.Context, since time.Time) (active, items []apiNotification) {
	if s.props == nil {
		return nil, nil
	}
	standing := s.standing(ctx)
	closed, err := s.props.store.ClosedProposals(ctx, since, notifLimit)
	if err != nil {
		s.logger.Error("reading closed proposals", "err", err)
	}
	if len(standing)+len(closed) == 0 {
		return nil, nil
	}
	names := s.serviceNames(ctx)
	note := func(p store.Proposal) apiNotification {
		row := proposalRowOf(p, names)
		return apiNotification{
			ID: "p" + strconv.FormatInt(p.ID, 10), Level: row.Level, Icon: "smart_toy",
			Title:  row.Project + i18n.T(": proposed fix", ": arreglo propuesto"),
			Detail: row.Label + " · " + row.Kind, Href: row.Href, At: row.Changed, at: p.Changed,
		}
	}
	shown := map[int64]bool{}
	for _, p := range standing {
		if p.State == store.ProposalPending || !p.State.Open() {
			active = append(active, note(p))
			shown[p.ID] = true
		}
	}
	for _, p := range closed {
		if shown[p.ID] {
			continue
		}
		switch p.State {
		case store.ProposalResolved, store.ProposalUnrecovered, store.ProposalReverted, store.ProposalFailed:
			items = append(items, note(p))
		}
	}
	return active, items
}
