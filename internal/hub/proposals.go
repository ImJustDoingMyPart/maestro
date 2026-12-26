package hub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/proposal"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// Propuestas: un agente de IA manda por el MCP un cambio en un compose, o un
// up o un restart, y acá se valida, se guarda, y cuando una persona lo
// aprueba se aplica por el mismo camino que la pestaña Compose. Después se
// espera a que el servicio esté sano y, si no, se ofrece volver atrás.
//
// El agente nunca aplica nada: proponer y aprobar entran por rutas distintas,
// con credenciales distintas (el token del MCP y la sesión de la persona).

const (
	// proposalTTL es cuánto espera una propuesta. Tres días alcanzan para un
	// fin de semana afuera; más vieja, el diagnóstico ya no vale.
	proposalTTL = 72 * time.Hour
	// proposalKeep es cuánto se guardan las terminadas.
	proposalKeep = 90 * 24 * time.Hour
	// maxProposals es cuántas pueden esperar a la vez, entre todos los stacks.
	maxProposals = 20
	// proposalTries y proposalWindow acotan los intentos de proponer, buenos o
	// no. Cada uno corre docker compose config en el host, y los errores que
	// vuelven censurados no tienen que servir para probar claves de a miles.
	proposalTries  = 30
	proposalWindow = time.Hour

	maxReasonLen   = 2000 // caracteres del motivo
	maxEvidenceLen = 4000 // y de la evidencia

	// verifyTimeout es cuánto se espera a que el servicio se recupere, desde
	// que terminó el comando: un arranque lento más las tres fallas seguidas
	// de un check por minuto (los que corren menos seguido se apuran, ver
	// Recheck). verifyStable es cuánto tiene que estar bien sin cortes: un
	// contenedor que se cae al rato de arrancar no cuenta como recuperado.
	verifyTimeout = 5 * time.Minute
	verifyStable  = 45 * time.Second
	verifyEvery   = 5 * time.Second

	// resumeWindow es hasta cuándo se retoma sola una aprobada que quedó a
	// medias. Más tarde ya no es lo que la persona esperaba que pasara.
	resumeWindow = actionTimeout

	// moveRetries y moveWait: 100, 200 y 400 ms.
	moveRetries = 3
	moveWait    = 100 * time.Millisecond

	maxRejectLen = 500 // caracteres del motivo al rechazar

	// outputTail es cuántas líneas de la salida se guardan.
	outputTail = 40
)

// proposalStore es lo que las propuestas usan de la base. Lo cumple
// *store.Store.
type proposalStore interface {
	AddProposal(ctx context.Context, p store.Proposal) (int64, error)
	MoveProposal(ctx context.Context, p store.Proposal, from store.ProposalState) (bool, error)
	Proposal(ctx context.Context, id int64) (store.Proposal, error)
	OpenProposals(ctx context.Context) ([]store.Proposal, error)
	Proposals(ctx context.Context, host, project string, limit int) ([]store.Proposal, error)
	ClosedProposals(ctx context.Context, since time.Time, limit int) ([]store.Proposal, error)
	DeleteClosedProposals(ctx context.Context, before time.Time) error
}

// recoverer dice si un servicio quedó bien. Lo cumple *Monitor.
type recoverer interface {
	Status(id string) status.Status
	Recovered(id string, since time.Time) (ok bool, reason string)
	Recheck(id string, since time.Time)
}

// proposals maneja las propuestas de punta a punta.
type proposals struct {
	store  proposalStore
	stacks stackClient
	snap   snapshotter
	mon    recoverer
	runs   *runStore
	logger *slog.Logger
	// notify avisa por Telegram que hay una esperando; nil si no hay a quién.
	notify func(p store.Proposal, svc catalog.Service)
	// missing dice qué líneas de la evidencia no están en los informes del
	// stack; nil no las busca.
	missing func(ctx context.Context, svc catalog.Service, evidence string) []string

	now     func() time.Time
	timeout time.Duration // verifyTimeout, verifyStable y verifyEvery, más cortos en los tests
	stable  time.Duration
	every   time.Duration
	tries   *failLimiter

	ctx context.Context // el del hub: aplicar no depende del pedido que aprueba
	wg  sync.WaitGroup

	mu    sync.Mutex
	runOf map[int64]string // propuesta → su último comando, para seguir la salida
	busy  map[int64]bool   // las que tienen una goroutine trabajando
	// proposing deja validar una por vez: cada validación corre un comando.
	proposing sync.Mutex
}

func newProposals(ctx context.Context, st proposalStore, stacks stackClient, snap snapshotter, mon recoverer, logger *slog.Logger) *proposals {
	return &proposals{
		store: st, stacks: stacks, snap: snap, mon: mon, runs: newRunStore(), logger: logger,
		now: time.Now, timeout: verifyTimeout, stable: verifyStable, every: verifyEvery,
		tries: newFailLimiter(proposalTries, proposalWindow),
		ctx:   ctx, runOf: map[int64]string{}, busy: map[int64]bool{},
	}
}

// Run retoma, al arrancar y cada minuto, lo que quedó a medias (el hub se
// apagó, o la base falló justo al guardar el paso siguiente), y vence las que
// esperaron demasiado.
func (e *proposals) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		e.resume(ctx)
		e.expire(ctx)
		if err := e.store.DeleteClosedProposals(ctx, e.now().Add(-proposalKeep)); err != nil && ctx.Err() == nil {
			e.logger.Error("deleting old proposals", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// claim aparta una propuesta para trabajarla; false si ya hay quien.
func (e *proposals) claim(id int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.busy[id] {
		return false
	}
	e.busy[id] = true
	return true
}

func (e *proposals) release(id int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.busy, id)
}

// resume sigue las aprobadas en las que nadie está trabajando.
func (e *proposals) resume(ctx context.Context) {
	open, err := e.store.OpenProposals(ctx)
	if err != nil {
		if ctx.Err() == nil {
			e.logger.Error("reading open proposals", "err", err)
		}
		return
	}
	for _, p := range open {
		if p.State == store.ProposalPending || !e.claim(p.ID) {
			continue
		}
		// Otra vez, ya apartada: pudo haber avanzado desde la lista.
		p, err := e.store.Proposal(ctx, p.ID)
		step := e.stepFor(p.State)
		if err != nil || step == nil {
			e.release(p.ID)
			continue
		}
		e.logger.Info("resuming a proposal", "id", p.ID, "state", p.State)
		e.goRun(p, step)
	}
}

func (e *proposals) stepFor(s store.ProposalState) func(store.Proposal) {
	switch s {
	case store.ProposalVerifying:
		return e.verify
	case store.ProposalApplying:
		return e.resumeApply
	case store.ProposalReverting:
		return e.resumeRevert
	}
	return nil
}

// resumeApply retoma una que se estaba aplicando. Escribir y up se pueden
// repetir sin cambiar el resultado, así que se rehacen los dos. De un restart no
// se sabe si llegó a correr: ni se repite ni se da por hecho.
func (e *proposals) resumeApply(p store.Proposal) {
	if !e.waitIdle(&p) {
		return
	}
	if p.Kind != store.ProposalRestart {
		e.apply(p)
		return
	}
	p.Detail = i18n.T("the hub stopped before knowing whether the restart ran: check the stack", "el hub se apagó sin saber si el restart llegó a correr: revisá el stack")
	e.finish(p, store.ProposalFailed)
}

func (e *proposals) resumeRevert(p store.Proposal) {
	if e.waitIdle(&p) {
		e.revert(p)
	}
}

// waitIdle espera a que el agent conteste y no tenga nada corriendo en el
// stack: el comando de antes sigue aunque el hub se haya ido. Si se pasa el
// plazo, la deja fallida, diciendo si el archivo quedó cambiado.
func (e *proposals) waitIdle(p *store.Proposal) bool {
	t := time.NewTicker(e.every)
	defer t.Stop()
	for {
		ctx, cancel := context.WithTimeout(e.ctx, reportTimeout)
		c, err := e.readCompose(ctx, p.Host, p.Project)
		cancel()
		late := e.now().Sub(p.Changed) > resumeWindow
		if err == nil && p.Kind == store.ProposalChange {
			p.Written = c.file.Hash == p.ResultHash
			// Lo cambiaron a mano en el medio: no se sigue por encima.
			late = late || (!p.Written && c.file.Hash != p.BaseHash)
		}
		if err == nil && !c.busy && !late {
			return true
		}
		if late {
			p.Detail = i18n.T("it was interrupted halfway: check the stack", "se cortó en el medio: revisá el stack")
			e.finish(*p, store.ProposalFailed)
			return false
		}
		select {
		case <-e.ctx.Done():
			return false
		case <-t.C:
		}
	}
}

// expire vence las pendientes viejas.
func (e *proposals) expire(ctx context.Context) {
	open, err := e.store.OpenProposals(ctx)
	if err != nil {
		if ctx.Err() == nil {
			e.logger.Error("reading open proposals", "err", err)
		}
		return
	}
	for _, p := range open {
		if p.State == store.ProposalPending && e.now().Sub(p.Created) > proposalTTL {
			p.Detail = i18n.T("nobody answered it in time", "nadie la respondió a tiempo")
			e.finish(p, store.ProposalExpired)
		}
	}
}

// goRun corre un paso de una propuesta ya apartada (claim) en su goroutine, y
// al terminar la suelta. Un pánico deja la propuesta fallida,
// no el hub caído ni la propuesta abierta para siempre.
func (e *proposals) goRun(p store.Proposal, step func(store.Proposal)) {
	e.wg.Go(func() {
		defer e.release(p.ID)
		defer func() {
			if v := recover(); v != nil {
				e.logger.Error("panic in a proposal", "proposal", p.ID, "panic", v, "stack", string(debug.Stack()))
				if cur, err := e.store.Proposal(context.WithoutCancel(e.ctx), p.ID); err == nil && cur.State.Open() {
					cur.Detail = i18n.T("hub internal error", "error interno del hub")
					e.finish(cur, store.ProposalFailed)
				}
			}
		}()
		step(p)
	})
}

// move cambia el estado de p desde el que tiene. Escribe aunque el hub se
// esté apagando: es lo que después se retoma. Si la base falla prueba unas
// veces más, y si no hay caso queda como estaba y la retoma resume.
func (e *proposals) move(p store.Proposal, to store.ProposalState) (store.Proposal, bool) {
	from := p.State
	p.State, p.Changed = to, e.now()
	save := func() (bool, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(e.ctx), storeTimeout)
		defer cancel()
		return e.store.MoveProposal(ctx, p, from)
	}
	ok, err := save()
	for i := 0; err != nil && i < moveRetries; i++ {
		e.logger.Warn("saving a proposal", "proposal", p.ID, "to", to, "err", err)
		time.Sleep(moveWait << i)
		ok, err = save()
	}
	if err != nil {
		e.logger.Error("saving a proposal", "proposal", p.ID, "to", to, "err", err)
		return p, false
	}
	if ok {
		e.logger.Info("proposal", "id", p.ID, "stack", p.Host+"/"+p.Project, "from", from, "to", to, "detail", p.Detail)
	}
	return p, ok
}

func (e *proposals) finish(p store.Proposal, to store.ProposalState) { e.move(p, to) }

// errRefused es una propuesta o una decisión que no se acepta, con el
// mensaje para quien la mandó.
type errRefused struct {
	msg    string
	output string
}

func (e *errRefused) Error() string {
	if e.output != "" {
		return e.msg + "\n" + e.output
	}
	return e.msg
}

func refuse(en, es string, args ...any) error {
	return &errRefused{msg: fmt.Sprintf(i18n.T(en, es), args...)}
}

// request es lo que manda el agente.
type request struct {
	Service  string
	Kind     string
	Reason   string
	Evidence string
	Edits    []proposal.Edit
}

// Propose valida y guarda una propuesta. Los errores van al agente: ya
// salen censurados.
func (e *proposals) Propose(ctx context.Context, req request) (store.Proposal, error) {
	var zero store.Proposal
	if ok, wait := e.tries.Reserve("mcp"); !ok {
		return zero, refuse("too many proposals: try again in %d minutes", "demasiadas propuestas: probá de nuevo en %d minutos", int(wait/time.Minute)+1)
	}
	req.Reason, req.Evidence = proposal.Clean(req.Reason), proposal.Clean(req.Evidence)
	switch {
	case req.Reason == "" || req.Evidence == "":
		return zero, refuse("reason and evidence are required: the person decides with them", "hacen falta el motivo y la evidencia: la persona decide con ellos")
	case len([]rune(req.Reason)) > maxReasonLen:
		return zero, refuse("reason is too long: at most %d characters", "el motivo es demasiado largo: como mucho %d caracteres", maxReasonLen)
	case len([]rune(req.Evidence)) > maxEvidenceLen:
		return zero, refuse("evidence is too long: at most %d characters", "la evidencia es demasiado larga: como mucho %d caracteres", maxEvidenceLen)
	}
	svc, ok := findService(e.snap.Snapshot(), req.Service)
	if !ok {
		return zero, refuse("no such service: use an id from list_services", "servicio inexistente: usá un id de list_services")
	}
	if svc.Source != catalog.SourceCompose || svc.Project == "" || svc.Host == "" {
		return zero, refuse("this service does not come from a compose stack: there is nothing to propose on it", "este servicio no sale de un stack de compose: no hay qué proponerle")
	}

	if ownStack(e.snap.Snapshot(), svc.Host, svc.Project) {
		return zero, refuse("this stack is Maestro itself: applying a change would stop the one applying it. Explain the fix to the person instead", "este stack es el propio Maestro: aplicar un cambio frenaría al que lo aplica. Explicale el arreglo a la persona")
	}

	e.proposing.Lock()
	defer e.proposing.Unlock()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	c, err := e.readCompose(ctx, svc.Host, svc.Project)
	if err != nil {
		return zero, e.agentError(c, err, "reading the stack", svc.Host, svc.Project)
	}
	if err := e.makeRoom(ctx, svc.Host, svc.Project, c); err != nil {
		return zero, err
	}

	p := store.Proposal{
		Host: svc.Host, Project: svc.Project, Service: svc.ID, Kind: req.Kind, State: store.ProposalPending,
		Reason: req.Reason, Evidence: req.Evidence, BaseHash: c.file.Hash, EnvHash: c.envHash, Created: e.now(),
	}
	if req.Kind == store.ProposalChange {
		ops, after, err := proposal.Locate(c.file.Content, c.shown, req.Edits)
		if err != nil {
			return zero, &errRefused{msg: err.Error()}
		}
		if err := proposal.Precheck(c.file.Content, after); err != nil {
			return zero, &errRefused{msg: c.red.Text(err.Error())}
		}
		res, err := e.stacks.CheckStackFile(ctx, svc.Host, svc.Project, agent.FileCompose, after)
		if inv := (*agent.InvalidError)(nil); errors.As(err, &inv) {
			return zero, &errRefused{
				msg:    i18n.T("docker compose config rejected the resulting file. What may come from a variable or from the edits is hidden:", "docker compose config rechazó el archivo resultante. Va tapado lo que puede venir de una variable o de los reemplazos:"),
				output: composeWords(inv.Output, c.shown),
			}
		}
		if err != nil {
			return zero, e.agentError(c, err, "validating a proposal", svc.Host, svc.Project)
		}
		p.Ops, p.ResultHash = ops, agent.ContentHash(after)
		p.Services = proposal.Changed(c.file.Content, after)
		p.Diff = proposal.MaskDiff(res.Diff, c.file.Content, c.shown)
		for _, r := range proposal.Risks(c.file.Content, after, c.red.Secret) {
			r.Value = c.red.Text(r.Value)
			p.Risks = append(p.Risks, r)
		}
		for _, w := range res.Warnings {
			p.Warnings = append(p.Warnings, c.red.Text(w))
		}
	}

	if e.missing != nil {
		p.Unverified = e.missing(ctx, svc, p.Evidence)
	}

	id, err := e.store.AddProposal(ctx, p)
	if errors.Is(err, store.ErrProposalOpen) {
		return zero, refuse("this stack already has an open proposal", "este stack ya tiene una propuesta abierta")
	}
	if err != nil {
		e.logger.Error("saving a proposal", "err", err)
		return zero, refuse("could not save the proposal (see the hub log)", "no se pudo guardar la propuesta (ver el log del hub)")
	}
	p.ID, p.Changed = id, p.Created
	e.logger.Info("proposal received", "id", id, "stack", p.Host+"/"+p.Project, "service", p.Service, "kind", p.Kind)
	if e.notify != nil {
		e.notify(p, svc)
	}
	return p, nil
}

// ownStack dice si en un stack corre el hub o el agent de su host.
func ownStack(snap Snapshot, host, project string) bool {
	return slices.ContainsFunc(snap.Services, func(svc catalog.Service) bool {
		return svc.Source == catalog.SourceCompose && svc.Host == host && svc.Project == project &&
			slices.ContainsFunc(svc.Containers, func(c catalog.Container) bool { return c.Self })
	})
}

// makeRoom dice si el stack puede recibir una propuesta. Una pendiente que
// se hizo para otra versión del archivo ya no se puede aplicar: se vence y
// deja su lugar.
func (e *proposals) makeRoom(ctx context.Context, host, project string, c *composeRead) error {
	open, err := e.store.OpenProposals(ctx)
	if err != nil {
		e.logger.Error("reading open proposals", "err", err)
		return refuse("could not read the proposals (see the hub log)", "no se pudieron leer las propuestas (ver el log del hub)")
	}
	pending := 0
	for _, p := range open {
		if p.State == store.ProposalPending {
			pending++
		}
		if p.Host != host || p.Project != project {
			continue
		}
		if why := c.changedSince(p); p.State == store.ProposalPending && why != "" {
			p.Detail = why
			if _, ok := e.move(p, store.ProposalExpired); ok {
				pending--
				continue
			}
		}
		return refuse("this stack already has an open proposal (%d): wait for the person to answer it", "este stack ya tiene una propuesta abierta (%d): esperá a que la persona la responda", p.ID)
	}
	if pending >= maxProposals {
		return refuse("there are already %d proposals waiting", "ya hay %d propuestas esperando", pending)
	}
	return nil
}

func fileChanged() string {
	return i18n.T("the compose file changed after it was proposed", "el compose cambió después de la propuesta")
}

// composeRead es el compose de un stack con su versión censurada.
type composeRead struct {
	file    agent.StackFile
	envHash string // vacío si no hay .env
	shown   string
	busy    bool
	red     redact.Redactor // ya conoce los secretos del .env
}

// changedSince dice qué cambió desde que se hizo la propuesta; vacío si nada.
// El .env cuenta: con otros valores, lo que se corre no es lo que se validó.
func (c *composeRead) changedSince(p store.Proposal) string {
	switch {
	case c.file.Hash != p.BaseHash:
		return fileChanged()
	case c.envHash != p.EnvHash:
		return i18n.T("the .env changed after it was proposed", "el .env cambió después de la propuesta")
	}
	return ""
}

func (e *proposals) readCompose(ctx context.Context, host, project string) (*composeRead, error) {
	c := &composeRead{}
	files, err := e.stacks.StackFiles(ctx, host, project)
	if err != nil {
		return c, err
	}
	c.busy = files.Busy
	for _, f := range files.Files {
		if f.Name == agent.FileEnv {
			c.red.Env(f.Content)
			c.envHash = f.Hash
		}
	}
	for _, f := range files.Files {
		if f.Name == agent.FileCompose {
			c.file, c.shown = f, c.red.Compose(f.Content)
		}
	}
	return c, nil
}

// agentError traduce un error del agent del host para el agente de IA y para
// la página, censurado.
func (e *proposals) agentError(c *composeRead, err error, what, host, project string) error {
	var inv *agent.InvalidError
	switch {
	case errors.As(err, &inv):
		return &errRefused{
			msg:    i18n.T("docker compose config rejected the resulting file:", "docker compose config rechazó el archivo resultante:"),
			output: c.red.Text(inv.Output),
		}
	case errors.Is(err, agent.ErrBusy):
		return refuse("another operation is running on this stack", "hay otra operación corriendo en este stack")
	case errors.Is(err, agent.ErrStackNotFound), errors.Is(err, errNoAgent), errors.Is(err, agent.ErrOutsideRoot):
		return refuse("the host agent cannot reach the files of this stack", "el agent del host no llega a los archivos de este stack")
	}
	e.logger.Warn("proposal: "+what, "host", host, "project", project, "err", err)
	return refuse("could not talk to the host agent (see the hub log)", "no se pudo hablar con el agent del host (ver el log del hub)")
}

// Reject la descarta. why es opcional: lo lee el agente la próxima vez.
func (e *proposals) Reject(ctx context.Context, id int64, why string) error {
	why = proposal.Clean(why)
	if len([]rune(why)) > maxRejectLen {
		return refuse("the reason is too long: at most %d characters", "el motivo es demasiado largo: como mucho %d caracteres", maxRejectLen)
	}
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return err
	}
	if p.State != store.ProposalPending {
		return notPending()
	}
	p.Detail = why
	if _, ok := e.move(p, store.ProposalRejected); !ok {
		return notPending()
	}
	return nil
}

func notPending() error {
	return refuse("this proposal is no longer waiting: reload the page", "esta propuesta ya no está esperando: recargá la página")
}

// Approve la aplica. Vuelve apenas arranca; lo que sigue se ve en la página.
func (e *proposals) Approve(ctx context.Context, id int64) error {
	e.expire(ctx)
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return err
	}
	if p.State != store.ProposalPending {
		return notPending()
	}
	c, err := e.readCompose(ctx, p.Host, p.Project)
	if err != nil {
		return e.agentError(c, err, "reading the stack", p.Host, p.Project)
	}
	if why := c.changedSince(p); why != "" {
		p.Detail = why
		e.finish(p, store.ProposalExpired)
		return refuse("The compose file or the .env changed after this was proposed, so it was not applied.", "El compose o el .env cambió después de esta propuesta, así que no se aplicó.")
	}
	if c.busy {
		return e.agentError(c, agent.ErrBusy, "", "", "")
	}
	if !e.claim(p.ID) {
		return notPending()
	}
	p.Watch = e.watch(p)
	p, ok := e.move(p, store.ProposalApplying)
	if !ok {
		e.release(p.ID)
		return notPending()
	}
	e.goRun(p, e.apply)
	return nil
}

// reasonTimeout es cuánto se espera al agent para censurar un motivo.
const reasonTimeout = 5 * time.Second

// watch son los servicios que tienen que quedar bien: el de la propuesta y
// los del mismo stack que hoy lo están, para notar si el arreglo rompe otro.
func (e *proposals) watch(p store.Proposal) []string {
	out := []string{p.Service}
	for _, svc := range e.snap.Snapshot().Services {
		if svc.Source == catalog.SourceCompose && svc.Host == p.Host && svc.Project == p.Project &&
			svc.ID != p.Service && e.mon.Status(svc.ID).State == status.Up {
			out = append(out, svc.ID)
		}
	}
	return out
}

func (e *proposals) apply(p store.Proposal) {
	action := p.Kind
	if p.Kind == store.ProposalChange {
		action = store.ProposalUp
		c, err := e.readCompose(e.ctx, p.Host, p.Project)
		if err == nil {
			err = e.write(&p, c, p.BaseHash, p.ResultHash, proposal.Apply)
		}
		if errors.Is(err, agent.ErrConflict) {
			p.Detail = fileChanged()
			e.finish(p, store.ProposalExpired)
			return
		}
		if err != nil {
			e.fail(p, e.agentError(c, err, "applying a proposal", p.Host, p.Project))
			return
		}
		// Se anota ya, con el commit. Si no se pudo, no frena: lo escrito se
		// reconoce por el hash.
		p.Written = true
		p, _ = e.move(p, store.ProposalApplying)
	}
	if !e.runAction(&p, action) {
		return
	}
	p.Applied = e.now()
	p, ok := e.move(p, store.ProposalVerifying)
	if ok {
		e.verify(p)
	}
}

// write pasa el compose de la versión from a la to con change, por el mismo
// camino que la pestaña Compose: valida, escribe y commitea.
func (e *proposals) write(p *store.Proposal, c *composeRead, from, to string, change func(string, []proposal.Op) (string, error)) error {
	if c.file.Hash == to {
		return nil // ya estaba escrito: se retomó después de un corte
	}
	if c.file.Hash != from {
		return agent.ErrConflict
	}
	content, err := change(c.file.Content, p.Ops)
	if err != nil {
		return err
	}
	if agent.ContentHash(content) != to {
		return errors.New("the result does not match the approved one")
	}
	res, err := e.stacks.WriteStackFile(e.ctx, p.Host, p.Project, agent.FileCompose, content, from)
	if err != nil {
		return err
	}
	p.Commit = res.Commit
	return nil
}

// runAction corre el comando y espera a que termine. Si falla, deja la
// propuesta fallida y devuelve false.
func (e *proposals) runAction(p *store.Proposal, action string) bool {
	c, err := e.readCompose(e.ctx, p.Host, p.Project) // para censurar la salida
	if err == nil {
		var r *run
		if r, err = launchAction(e.stacks, e.runs, e.logger, p.Host, p.Project, action); err == nil {
			e.mu.Lock()
			e.runOf[p.ID] = r.ID
			e.mu.Unlock()
			tail, werr := r.wait(e.ctx, outputTail)
			if werr != nil {
				return false // el hub se apaga: al volver, resume la sigue
			}
			for i, l := range tail {
				tail[i] = c.red.Text(l)
			}
			p.Output = strings.Join(tail, "\n")
			text, ok := r.summary()
			if !ok {
				p.Detail = c.red.Text(text)
				e.finish(*p, store.ProposalFailed)
			}
			return ok
		}
	}
	e.fail(*p, e.agentError(c, err, "running "+action, p.Host, p.Project))
	return false
}

func (e *proposals) fail(p store.Proposal, err error) {
	if e.ctx.Err() != nil {
		return // el hub se apaga: resume la sigue
	}
	var ref *errRefused
	if errors.As(err, &ref) {
		p.Detail = ref.msg
		if ref.output != "" {
			p.Output = ref.output
		}
	} else {
		p.Detail = err.Error()
	}
	e.finish(p, store.ProposalFailed)
}

// verify espera a que todos los servicios de Watch estén bien durante stable
// seguido, con datos de después del comando.
func (e *proposals) verify(p store.Proposal) {
	start := e.now()
	var goodSince time.Time
	t := time.NewTicker(e.every)
	defer t.Stop()
	for {
		for _, id := range p.Watch {
			e.mon.Recheck(id, p.Applied)
		}
		reasons := e.unhealthy(p)
		now := e.now()
		switch {
		case len(reasons) > 0:
			goodSince = time.Time{}
		case goodSince.IsZero():
			goodSince = now
		case now.Sub(goodSince) >= e.stable:
			p.Detail = ""
			e.finish(p, store.ProposalResolved)
			return
		}
		if now.Sub(start) > e.timeout && len(reasons) > 0 {
			p.Detail = e.redactReason(p.Host, p.Project, strings.Join(reasons, "; "))
			e.finish(p, store.ProposalUnrecovered)
			return
		}
		select {
		case <-e.ctx.Done():
			return // queda comprobando: resume la sigue
		case <-t.C:
		}
	}
}

// unhealthy dice qué falta para darla por recuperada; vacío si nada.
func (e *proposals) unhealthy(p store.Proposal) (reasons []string) {
	snap := e.snap.Snapshot()
	if !snap.At.After(p.Applied) || !snap.HostOK(p.Host) {
		return []string{i18n.T("no data from the host since the change", "sin datos del host desde el cambio")}
	}
	for _, id := range p.Watch {
		if _, ok := findService(snap, id); !ok && id != p.Service {
			continue // el cambio lo sacó del compose: estaba en el diff
		}
		if id != p.Service && e.mon.Status(id).State == status.Stopped {
			continue // puede estar apagado y lo apagaron mientras tanto
		}
		ok, reason := e.mon.Recovered(id, p.Applied)
		if !ok {
			reasons = append(reasons, id+": "+oneLine(reason))
		}
	}
	return reasons
}

// redactReason censura un motivo con lo que se sabe de su stack: el error de
// Docker o de un check puede repetir un valor del .env.
func (e *proposals) redactReason(host, project, reason string) string {
	ctx, cancel := context.WithTimeout(e.ctx, reasonTimeout)
	defer cancel()
	c, err := e.readCompose(ctx, host, project)
	if err != nil {
		// Sin sus archivos solo se reconoce un secreto por la forma.
		return hideQuoted(c.red.Text(reason), false)
	}
	return c.red.Text(reason)
}

// revertible dice si se puede volver al archivo de antes.
func revertible(p store.Proposal) bool { return p.Written && !p.State.Open() }

// Revert vuelve al compose de antes y lo levanta. Recupera el archivo, no los
// datos.
func (e *proposals) Revert(ctx context.Context, id int64) error {
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return err
	}
	if !revertible(p) {
		return refuse("there is nothing to undo in this proposal", "esta propuesta no tiene nada que deshacer")
	}
	c, err := e.readCompose(ctx, p.Host, p.Project)
	if err != nil {
		return e.agentError(c, err, "reading the stack", p.Host, p.Project)
	}
	if c.file.Hash != p.ResultHash {
		return refuse("The compose file changed again after this proposal: undo it by hand from the Compose tab.", "El compose volvió a cambiar después de esta propuesta: deshacelo a mano desde la pestaña Compose.")
	}
	if c.busy {
		return e.agentError(c, agent.ErrBusy, "", "", "")
	}
	if !e.claim(p.ID) {
		return refuse("this proposal is still being worked on: reload the page", "todavía se está trabajando en esta propuesta: recargá la página")
	}
	p.Detail, p.Output = "", ""
	p, ok := e.move(p, store.ProposalReverting)
	if !ok {
		e.release(p.ID)
		return refuse("this stack already has an open proposal", "este stack ya tiene una propuesta abierta")
	}
	e.goRun(p, e.revert)
	return nil
}

func (e *proposals) revert(p store.Proposal) {
	c, err := e.readCompose(e.ctx, p.Host, p.Project)
	if err == nil {
		err = e.write(&p, c, p.ResultHash, p.BaseHash, proposal.Revert)
	}
	if err != nil {
		e.fail(p, e.agentError(c, err, "undoing a proposal", p.Host, p.Project))
		return
	}
	p.Written = false
	p, _ = e.move(p, store.ProposalReverting)
	if e.runAction(&p, store.ProposalUp) {
		e.finish(p, store.ProposalReverted)
	}
}

// refresh vence una pendiente si su archivo cambió, para que la página no
// ofrezca aprobar algo que ya no se puede aplicar.
func (e *proposals) refresh(ctx context.Context, p store.Proposal) store.Proposal {
	if p.State != store.ProposalPending {
		return p
	}
	c, err := e.readCompose(ctx, p.Host, p.Project)
	if err != nil || c.file.Hash == p.BaseHash {
		return p // sin el agent no se sabe: se mira otra vez al aprobar
	}
	p.Detail = fileChanged()
	if next, ok := e.move(p, store.ProposalExpired); ok {
		return next
	}
	return p
}

// lastRun es el último comando de una propuesta, si el hub todavía lo tiene.
func (e *proposals) lastRun(id int64) string {
	e.mu.Lock()
	run := e.runOf[id]
	e.mu.Unlock()
	if _, ok := e.runs.get(run); !ok {
		return ""
	}
	return run
}

// openFor es la abierta de un stack; nil si no hay.
func (e *proposals) openFor(ctx context.Context, host, project string) *store.Proposal {
	open, err := e.store.OpenProposals(ctx)
	if err != nil {
		e.logger.Error("reading open proposals", "err", err)
		return nil
	}
	i := slices.IndexFunc(open, func(p store.Proposal) bool { return p.Host == host && p.Project == project })
	if i < 0 {
		return nil
	}
	return &open[i]
}
