package hub

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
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

// take entrega el pedido más viejo.
func (d *helperDesk) take() *helper.Job {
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
	next.state, next.changed = jobWorking, d.now()
	return &helper.Job{ID: next.id, Text: next.text}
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
	for {
		if job := s.helpers.take(); job != nil {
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
	}
	return host, project, ids
}

// ask atiende POST /ask: manda el pedido al ayudante. El texto lo arma el hub;
// del navegador solo llega de qué se trata.
func (s *server) ask(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	host, project, ids := s.askTarget(r, r.PostFormValue("ref"))
	// El de una propuesta cuida también los otros servicios que miraba.
	if extra := r.PostForm["also"]; len(extra) > 0 {
		for _, id := range extra {
			if slices.ContainsFunc(s.poller.Snapshot().Services, func(svc catalog.Service) bool {
				return svc.ID == id && svc.Host == host && svc.Project == project
			}) {
				ids = append(ids, id)
			}
		}
	}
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
