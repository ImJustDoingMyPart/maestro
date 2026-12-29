package hub

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/helper"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
)

// Los pedidos para "maestro helper". Viven en memoria: si el hub se reinicia
// se pierden, y la persona vuelve a tocar el botón.

const (
	helperPoll = 25 * time.Second // cuánto se retiene un pedido sin nada que dar
	helperSeen = time.Minute      // sin noticias por más, no está
	helperLost = 12 * time.Minute // un trabajo sin respuesta, con margen sobre el del ayudante
	helperKeep = time.Hour        // cuánto queda a la vista una respuesta
	helperMax  = 10               // pedidos en espera
)

const (
	jobQueued  = "queued"
	jobWorking = "working"
	jobDone    = "done"
	jobFailed  = "failed"
)

type helperJob struct {
	id       int64
	text     string
	state    string
	by       string // el ayudante que lo tomó
	answer   string
	proposal int64 // la última propuesta del stack al pedir
	changed  time.Time
}

// helperDesk es el mostrador entre el botón y el ayudante. Un trabajo por
// stack.
type helperDesk struct {
	mu     sync.Mutex
	now    func() time.Time
	seen   time.Time
	have   []string // lo que el ayudante dice que puede correr
	lastID int64
	jobs   map[string]*helperJob // "<host>/<proyecto>"
	wake   chan struct{}
}

func newHelperDesk() *helperDesk {
	return &helperDesk{now: time.Now, jobs: map[string]*helperJob{}, wake: make(chan struct{}, 1)}
}

// sweep vence y olvida; con el candado puesto.
func (d *helperDesk) sweep() {
	for k, j := range d.jobs {
		age := d.now().Sub(j.changed)
		switch {
		case j.state == jobWorking && age > helperLost, j.state == jobQueued && age > helperSeen && !d.online():
			j.state, j.answer, j.changed = jobFailed, i18n.T("the helper did not answer", "el ayudante no respondió"), d.now()
		case (j.state == jobDone || j.state == jobFailed) && age > helperKeep:
			delete(d.jobs, k)
		}
	}
}

// online dice si hay un ayudante atento: preguntó hace poco o está trabajando.
func (d *helperDesk) online() bool {
	if d.now().Sub(d.seen) < helperSeen {
		return true
	}
	for _, j := range d.jobs {
		if j.state == jobWorking && d.now().Sub(j.changed) <= helperLost {
			return true
		}
	}
	return false
}

// add encola un pedido; false si no hay ayudante, el stack ya tiene uno o hay
// demasiados.
func (d *helperDesk) add(key, text string, proposal int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep()
	waiting := 0
	for _, j := range d.jobs {
		if j.state == jobQueued {
			waiting++
		}
	}
	if j := d.jobs[key]; !d.online() || waiting >= helperMax || (j != nil && (j.state == jobQueued || j.state == jobWorking)) {
		return false
	}
	d.lastID++
	d.jobs[key] = &helperJob{id: d.lastID, text: text, state: jobQueued, proposal: proposal, changed: d.now()}
	select {
	case d.wake <- struct{}{}:
	default:
	}
	return true
}

// hello anota que un ayudante está atento. Atiende de a uno, así que si pide
// otro, lo que tenía tomado se perdió: se reinició o no le llegó.
func (d *helperDesk) hello(name string, have []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen, d.have = d.now(), have
	for _, j := range d.jobs {
		if j.state == jobWorking && j.by == name {
			j.state, j.answer, j.changed = jobFailed, i18n.T("the run was cut off", "la corrida se cortó"), d.now()
		}
	}
}

// agents es lo que el ayudante puede correr, y si hay uno atento.
func (d *helperDesk) agents() (have []string, online bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep()
	return slices.Clone(d.have), d.online()
}

// take entrega el pedido más viejo; agent es el elegido en Ajustes.
func (d *helperDesk) take(name, agent string) *helper.Job {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen = d.now()
	d.sweep()
	var next *helperJob
	for _, j := range d.jobs {
		if j.state == jobQueued && (next == nil || j.id < next.id) {
			next = j
		}
	}
	if next == nil {
		return nil
	}
	next.state, next.by, next.changed = jobWorking, name, d.now()
	if slices.Contains(d.have, helper.Custom) {
		agent = helper.Custom
	}
	return &helper.Job{ID: next.id, Text: next.text, Agent: agent}
}

func (d *helperDesk) finish(r helper.Result) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen = d.now()
	for _, j := range d.jobs {
		if j.id == r.ID && j.state == jobWorking {
			j.state, j.answer, j.changed = jobFailed, r.Answer, d.now()
			if r.OK {
				j.state = jobDone
			}
		}
	}
}

// helperView es lo que ve la interfaz sobre un stack.
type helperView struct {
	Online bool   `json:"online"`
	State  string `json:"state"`  // queued, working, done o failed; vacío sin pedido
	Answer string `json:"answer"` // lo que dijo el agente si no mandó propuesta
}

// view es el pedido del stack; latest es su última propuesta: si llegó una
// después de pedir, la respuesta del agente ya no hace falta.
func (d *helperDesk) view(key string, latest int64) helperView {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep()
	v := helperView{Online: d.online()}
	if j := d.jobs[key]; j != nil {
		switch {
		case j.state == jobQueued || j.state == jobWorking:
			v.State = j.state
		case latest <= j.proposal:
			v.State, v.Answer = j.state, j.answer
		}
	}
	return v
}

// helperAuth deja pasar solo con el mcp_token: el ayudante es parte del agente.
func (s *server) helperAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(token), []byte(s.mcpToken)) != 1 {
			if token != "" {
				s.logger.Warn("invalid MCP token", "ip", s.proxies.clientIP(r))
			}
			http.Error(w, i18n.T("the MCP token is required (Authorization: Bearer)", "hace falta el token del MCP (Authorization: Bearer)"), http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

// helperNext atiende GET /helper/next: espera un pedido y contesta 204 si no
// llega.
func (s *server) helperNext(w http.ResponseWriter, r *http.Request) {
	t := time.NewTimer(helperPoll)
	defer t.Stop()
	name := r.URL.Query().Get("helper")
	have := slices.DeleteFunc(r.URL.Query()["have"], func(a string) bool {
		return a != helper.Custom && !slices.Contains(helper.Presets, a)
	})
	s.helpers.hello(name, have)
	for r.Context().Err() == nil {
		if job := s.helpers.take(name, s.agent(r.Context())); job != nil {
			s.logger.Info("fix request taken by the helper", "id", job.ID)
			writeJSON(w, http.StatusOK, job)
			return
		}
		select {
		case <-s.helpers.wake:
		case <-t.C:
			w.WriteHeader(http.StatusNoContent)
			return
		case <-r.Context().Done():
			return
		}
	}
}

// helperDone atiende POST /helper/done.
func (s *server) helperDone(w http.ResponseWriter, r *http.Request) {
	var res helper.Result
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&res); err != nil {
		http.Error(w, i18n.T("invalid body", "cuerpo inválido"), http.StatusBadRequest)
		return
	}
	// El agente pudo repetir un secreto que reconstruyó, o el error traer el
	// token: se censura por la forma, como los logs.
	var red redact.Redactor
	res.Answer = strings.ReplaceAll(red.Text(res.Answer), s.mcpToken, redact.Mark())
	s.helpers.finish(res)
	w.WriteHeader(http.StatusNoContent)
}

// askTarget es de qué stack y qué servicios habla un botón "Pedir arreglo":
// el valor de ask_ref, que arma el hub.
func (s *server) askTarget(r *http.Request, ref string) (host, project string, ids []string) {
	kind, v, _ := strings.Cut(ref, ":")
	switch kind {
	case "service":
		if svc, ok := s.lookup(r.Context(), v); ok {
			host, project = composeOf(svc)
			ids = []string{svc.ID}
		}
	case "stack":
		host, project, _ = strings.Cut(v, "/")
		for _, m := range s.stackMembers(r, host, project) {
			ids = append(ids, m.ID)
		}
	case "proposal":
		// El de una propuesta cuida también los otros servicios que miraba.
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || s.props == nil {
			break
		}
		if p, err := s.props.store.Proposal(r.Context(), id); err == nil {
			host, project, ids = p.Host, p.Project, append([]string{p.Service}, p.Watch...)
		}
	}
	return host, project, ids
}

// agentStore guarda el agente elegido; la base lo cumple.
type agentStore interface {
	Agent(ctx context.Context) (string, error)
	SetAgent(ctx context.Context, agent string) error
}

// agent es el elegido en Ajustes; si no se eligió, o el elegido no está en la
// máquina del ayudante, el primero que sí.
func (s *server) agent(ctx context.Context) string {
	var v string
	if st, ok := s.prefs.(agentStore); ok {
		var err error
		if v, err = st.Agent(ctx); err != nil {
			s.logger.Error("reading the agent", "err", err)
		}
	}
	if v != "" {
		return v
	}
	if have, _ := s.helpers.agents(); len(have) > 0 {
		return have[0]
	}
	return helper.Claude
}

// agentSettings es la fila "Agente" de Ajustes.
type agentSettings struct {
	Online bool     `json:"online"`
	Chosen string   `json:"chosen"`
	Have   []string `json:"have"`
}

func (s *server) agentSettings(ctx context.Context) *agentSettings {
	if s.helpers == nil || s.mcpToken == "" {
		return nil
	}
	have, online := s.helpers.agents()
	if have == nil {
		have = []string{}
	}
	return &agentSettings{Online: online, Chosen: s.agent(ctx), Have: have}
}

// setAgent atiende POST /agent: solo un nombre de la lista.
func (s *server) setAgent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	v := r.PostFormValue("agent")
	st, ok := s.prefs.(agentStore)
	if !ok || !slices.Contains(helper.Presets, v) {
		jsonError(w, http.StatusBadRequest, i18n.T("unknown agent", "agente desconocido"), "")
		return
	}
	if err := st.SetAgent(r.Context(), v); err != nil {
		s.logger.Error("saving the agent", "err", err)
		jsonError(w, http.StatusInternalServerError, i18n.T("it could not be saved", "no se pudo guardar"), "")
		return
	}
	s.logger.Info("agent chosen", "agent", v)
	w.WriteHeader(http.StatusNoContent)
}

// ask atiende POST /ask: manda el pedido al ayudante. El texto lo arma el hub;
// del navegador solo llega de qué se trata.
func (s *server) ask(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	host, project, ids := s.askTarget(r, r.PostFormValue("ref"))
	text := s.askFor(r.Context(), host, project, ids)
	if text == "" {
		jsonError(w, http.StatusConflict, i18n.T("there is nothing to ask for any more: reload the page", "ya no hay nada que pedir: recargá la página"), "")
		return
	}
	// Lo que se copia lo lee la persona en su agente y puede contestarle; esto
	// va a una corrida sin nadie, y la respuesta se muestra como texto.
	text += "\n\n" + i18n.T(
		"Nobody can answer you while you work. If you send no proposal, explain why in at most six short sentences of plain text, without Markdown.",
		"Nadie puede contestarte mientras trabajás. Si no mandás una propuesta, explicá por qué en no más de seis oraciones cortas de texto plano, sin Markdown.")
	if !s.helpers.add(host+"/"+project, text, s.latestProposal(r.Context(), host, project)) {
		jsonError(w, http.StatusConflict, i18n.T("the helper is not connected or is already on it: reload the page", "el ayudante no está conectado o ya lo está viendo: recargá la página"), "")
		return
	}
	s.logger.Info("fix requested", "stack", host+"/"+project)
	w.WriteHeader(http.StatusNoContent)
}
