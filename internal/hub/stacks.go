package hub

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"iter"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
)

// stackClient es lo que el hub necesita para los stacks. Lo cumple *Poller,
// que tiene un cliente por agent; los tests pasan uno falso.
type stackClient interface {
	StackFiles(ctx context.Context, host, project string) (agent.StackFiles, error)
	CheckStackFile(ctx context.Context, host, project, name, content string) (agent.CheckResult, error)
	WriteStackFile(ctx context.Context, host, project, name, content, hash string) (agent.WriteResult, error)
	StackAction(ctx context.Context, host, project, action string) (iter.Seq2[agent.ActionEvent, error], error)
}

// actionTimeout acota cuánto el hub sigue leyendo una acción. El agent
// corta a los 30 minutos; esto es un poco más.
const actionTimeout = 35 * time.Minute

// stackPage es lo que muestra la pestaña Compose.
type stackPage struct {
	Host     string          `json:"host"`
	Project  string          `json:"project"`
	Base     string          `json:"base"` // "/stacks/<host>/<proyecto>"
	Dir      string          `json:"dir"`
	Compose  agent.StackFile `json:"compose"`
	Env      agent.StackFile `json:"env"`
	Busy     bool            `json:"busy"`
	Services []serviceLink   `json:"services"` // los servicios del stack que se conocen
	Run      string          `json:"run"`      // URL del stream de la última acción, si es reciente
	RunName  string          `json:"runName"`  // y qué acción es
	Err      string          `json:"err"`      // por qué no se pudo leer el stack
}

type serviceLink struct {
	Name string `json:"name"`
	Href string `json:"href"`
}

// stackPath es la URL de la pestaña Compose de un stack.
func stackPath(host, project string) string {
	return "/stacks/" + url.PathEscape(host) + "/" + url.PathEscape(project)
}

// stackMembers son los servicios conocidos de un stack, con sus nombres de
// la interfaz.
func (s *server) stackMembers(r *http.Request, host, project string) []catalog.Service {
	var out []catalog.Service
	for _, svc := range s.poller.Snapshot().Services {
		if svc.Source == catalog.SourceCompose && svc.Host == host && svc.Project == project {
			out = append(out, svc)
		}
	}
	return applyNames(out, s.names(r.Context()))
}

// stackPage atiende /stacks/{host}/{project}: la pestaña Compose del stack
// entero. Si el stack es un solo servicio, o el link nombra uno (?svc=, los
// links de antes), la página es la de ese servicio.
func (s *server) stackPage(w http.ResponseWriter, r *http.Request) {
	host, project := r.PathValue("host"), r.PathValue("project")
	if !agent.ValidProject(project) {
		http.Error(w, i18n.T("invalid project", "proyecto inválido"), http.StatusBadRequest)
		return
	}
	members := s.stackMembers(r, host, project)
	want := r.URL.Query().Get("svc")
	for _, m := range members {
		if m.ID == want || len(members) == 1 {
			http.Redirect(w, r, composePath(m.ID), http.StatusFound)
			return
		}
	}
	d := s.stackDetail(r, host, project, members)
	sp, code := s.readStack(r, host, project, members)
	s.page(w, r, code, pageData{Title: d.Name + " · Compose", Svc: &d, Stack: &sp, Tab: "compose"})
}

// stackDetail es la cabecera de la página de un stack: su identidad es la
// de su tarjeta en la portada (nombre, logo y el peor estado).
func (s *server) stackDetail(r *http.Request, host, project string, members []catalog.Service) serviceDetail {
	// Sin servicios conocidos (un stack que nunca se levantó) no hay tarjeta:
	// queda el nombre del proyecto, sin estado.
	c := serviceCard{
		Name: project, Icon: sourceIcon(catalog.SourceCompose), Key: stackKey(host, project),
		State: StateUnknown, icon: iconHint{hints: []string{project}},
	}
	if len(members) > 0 {
		c = stackCard(host, project, members, s.mon.Status)
	}
	if n := s.names(r.Context())[c.Key]; n != "" {
		c.Name = n
	}
	if fs := s.layout.Stacks[host+"/"+project]; fs.Name != "" {
		c.Name = fs.Name
	}
	d := serviceDetail{
		ID: c.Key, Name: c.Name, Description: c.Description, Icon: c.Icon, URL: c.URL, State: c.State,
		Source: "compose · " + project, Host: host, StackURL: stackPath(host, project),
	}
	d.Logo, d.Icon = logoFor(s.icons, c.icon.withOverride(s.chosenIcons(r.Context())[c.Key], c.IconLocked), c.Icon)
	if c.Reason != "" {
		d.Reasons = []string{c.Reason}
	}
	for _, m := range c.Members {
		d.Members = append(d.Members, memberChip{Name: m.Name, Href: m.Href, State: m.State})
	}
	s.addProposals(r.Context(), &d, host, project)
	var ids []string
	for _, m := range members {
		ids = append(ids, m.ID)
	}
	d.Ask = s.askBoxFor(r.Context(), host, project, "stack:"+host+"/"+project, ids)
	return d
}

// readStack arma lo que muestra la pestaña Compose y el código de la
// respuesta. Con ?shell (el refresco de la cabecera) no lee los archivos:
// no hace falta molestar al agent cada 15 segundos.
func (s *server) readStack(r *http.Request, host, project string, members []catalog.Service) (stackPage, int) {
	sp := stackPage{Host: host, Project: project, Base: stackPath(host, project)}
	for _, svc := range members {
		sp.Services = append(sp.Services, serviceLink{Name: svc.Name, Href: servicePath(svc.ID)})
	}
	if r.URL.Query().Has("shell") {
		return sp, http.StatusOK
	}
	if run, ok := s.runs.latest(host, project); ok {
		sp.Run, sp.RunName = "/runs/"+run.ID, run.Action
	}

	code := http.StatusOK
	files, err := s.stacks.StackFiles(r.Context(), host, project)
	switch {
	case err == nil:
		sp.Dir, sp.Busy = files.Dir, files.Busy
		for _, f := range files.Files {
			switch f.Name {
			case agent.FileCompose:
				sp.Compose = f
			case agent.FileEnv:
				sp.Env = f
			}
		}
	case errors.Is(err, errNoAgent):
		code, sp.Err = http.StatusNotFound, i18n.T("There is no agent configured for host ", "No hay un agent configurado para el host ")+host+"."
	case errors.Is(err, agent.ErrStackNotFound):
		code, sp.Err = http.StatusNotFound, i18n.T("The agent cannot find stack ", "El agent no encuentra el stack ")+project+i18n.T(": no containers in that project and no folder with a compose.yml.", ": ni contenedores con ese proyecto ni una carpeta con un compose.yml.")
	default:
		s.logger.Warn("reading stack", "host", host, "project", project, "err", err)
		code, sp.Err = http.StatusBadGateway, i18n.T("Could not read the stack: ", "No se pudo leer el stack: ")+err.Error()
	}
	return sp, code
}

// fileRequest es el cuerpo JSON de validar y guardar.
type fileRequest struct {
	Content string `json:"content"`
	Hash    string `json:"hash"`
}

// readFileRequest valida la ruta y lee el cuerpo. Escribe el error si algo
// no sirve.
func readFileRequest(w http.ResponseWriter, r *http.Request) (host, project, name string, req fileRequest, ok bool) {
	host, project, name = r.PathValue("host"), r.PathValue("project"), r.PathValue("name")
	if !agent.ValidProject(project) || (name != agent.FileCompose && name != agent.FileEnv) {
		jsonError(w, http.StatusNotFound, i18n.T("no such file", "archivo inexistente"), "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, i18n.T("invalid body", "cuerpo inválido"), "")
		return
	}
	return host, project, name, req, true
}

func (s *server) checkStackFile(w http.ResponseWriter, r *http.Request) {
	host, project, name, req, ok := readFileRequest(w, r)
	if !ok {
		return
	}
	res, err := s.stacks.CheckStackFile(r.Context(), host, project, name, req.Content)
	if err != nil {
		s.stackError(w, err, host, project)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) saveStackFile(w http.ResponseWriter, r *http.Request) {
	host, project, name, req, ok := readFileRequest(w, r)
	if !ok {
		return
	}
	res, err := s.stacks.WriteStackFile(r.Context(), host, project, name, req.Content, req.Hash)
	if err != nil {
		s.stackError(w, err, host, project)
		return
	}
	s.logger.Info("stack file saved", "host", host, "project", project, "file", name, "commit", res.Commit)
	writeJSON(w, http.StatusOK, res)
}

// stackError contesta un error del agent en JSON, con el mensaje que ve el
// usuario.
func (s *server) stackError(w http.ResponseWriter, err error, host, project string) {
	var inv *agent.InvalidError
	switch {
	case errors.As(err, &inv):
		jsonError(w, http.StatusUnprocessableEntity, i18n.T("docker compose config rejected the file: it was not saved.", "docker compose config rechazó el archivo: no se guardó."), inv.Output)
	case errors.Is(err, agent.ErrConflict):
		jsonError(w, http.StatusConflict, i18n.T("The file changed on the server since you opened the page. Reload to see the new version (your edits will be lost, so copy them first).", "El archivo cambió en el servidor desde que abriste la página. Recargala para ver la versión nueva (lo que editaste se pierde: copialo antes)."), "")
	case errors.Is(err, agent.ErrBusy):
		jsonError(w, http.StatusConflict, i18n.T("Another operation is running on this stack. Wait for it to finish.", "Hay otra operación corriendo en este stack. Esperá a que termine."), "")
	case errors.Is(err, errNoAgent), errors.Is(err, agent.ErrStackNotFound), errors.Is(err, agent.ErrBadFile):
		jsonError(w, http.StatusNotFound, err.Error(), "")
	default:
		s.logger.Warn("stack", "host", host, "project", project, "err", err)
		jsonError(w, http.StatusBadGateway, i18n.T("Error talking to the agent: ", "Error hablando con el agent: ")+err.Error(), "")
	}
}

// startAction arranca una acción de compose. El hub lee su salida hasta el
// final por su cuenta y contesta enseguida con la URL del stream, que el
// navegador abre con EventSource.
func (s *server) startAction(w http.ResponseWriter, r *http.Request) {
	host, project, action := r.PathValue("host"), r.PathValue("project"), r.PathValue("action")
	if !agent.ValidProject(project) || !agent.ValidAction(action) {
		jsonError(w, http.StatusNotFound, i18n.T("no such action", "acción inexistente"), "")
		return
	}
	run, err := launchAction(s.stacks, s.runs, s.logger, host, project, action)
	if err != nil {
		s.stackError(w, err, host, project)
		return
	}
	writeJSON(w, http.StatusOK, runStarted{Run: "/runs/" + run.ID})
}

// launchAction arranca una acción y la deja leyéndose sola hasta el final. La
// usan los botones de la pestaña Compose y las propuestas aprobadas.
func launchAction(stacks stackClient, runs *runStore, logger *slog.Logger, host, project, action string) (*run, error) {
	// Ni el pedido ni su contexto viven lo que dura la acción.
	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	events, err := stacks.StackAction(ctx, host, project, action)
	if err != nil {
		cancel()
		return nil, err
	}
	run := newRun(host, project, action, time.Now())
	runs.add(run)
	logger.Info("stack action", "host", host, "project", project, "action", action, "run", run.ID)

	go func() {
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				logger.Error("panic while reading an action", "panic", p)
				run.finish(-1, i18n.T("hub internal error", "error interno del hub"), time.Now())
			}
		}()
		for ev, err := range events {
			if err != nil {
				run.finish(-1, i18n.T("the connection to the agent dropped; the command may still be running (see the agent log)", "se cortó la conexión con el agent; el comando puede haber seguido (ver el log del agent)"), time.Now())
				return
			}
			if ev.Exit != nil {
				run.finish(*ev.Exit, ev.Error, time.Now())
				return
			}
			run.append(runLine{TS: ev.TS, Stream: ev.Stream, Line: ev.Line})
		}
	}()
	return run, nil
}

// streamRun atiende GET /runs/{id}: la salida de una acción como
// Server-Sent Events, desde el principio. El id de cada evento es su número
// de renglón: al reconectar, el navegador manda Last-Event-ID y sigue desde
// el siguiente. Al terminar manda "end" con {text, ok}.
func (s *server) streamRun(w http.ResponseWriter, r *http.Request) {
	run, ok := s.runs.get(r.PathValue("id"))
	if !ok {
		http.Error(w, i18n.T("that action does not exist or was already removed", "esa acción no existe o ya se borró"), http.StatusNotFound)
		return
	}
	next := 0
	if id, err := strconv.Atoi(r.Header.Get("Last-Event-ID")); err == nil && id > 0 {
		next = id
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	sse := &sseWriter{w: w, rc: http.NewResponseController(w)}
	sse.raw("retry: 3000\n\n")

	ticker := time.NewTicker(keepalive)
	defer ticker.Stop()
	for {
		lines, done, wake := run.since(next)
		for _, l := range lines {
			next++
			data, _ := json.Marshal(l)
			sse.raw("id: " + strconv.Itoa(next) + "\ndata: " + string(data) + "\n\n")
		}
		if done {
			text, ok := run.summary()
			data, _ := json.Marshal(runEnd{Text: text, OK: ok})
			sse.raw("event: end\ndata: " + string(data) + "\n\n")
			_ = sse.flush()
			return
		}
		if sse.flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-wake:
		case <-ticker.C:
			sse.comment("keepalive")
		}
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, code int, msg, output string) {
	writeJSON(w, code, agent.ErrorBody{Error: msg, Output: output})
}
