package hub

import (
	"context"
	"errors"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
	"github.com/ImJustDoingMyPart/maestro/internal/telegram"
)

// Avisos a Telegram (etapa 8). Avisa lo mismo que Uptime Kuma: cuando un
// servicio pasa a Caído y cuando sale de Caído. Degradado (una falla, un
// reinicio) no avisa: haría ruido. Sin datos (Unknown) no es un cambio de
// estado, así que un agent que no responde tampoco avisa por sus servicios.
//
// Quién avisa: el alert de maestro.yaml; si no lo declara, el interruptor
// de la interfaz ("Avisar por Telegram" en el menú de la tarjeta); si
// tampoco, maestro.alert o el valor por defecto (con checks, o una unidad
// de systemd o un invitado de Proxmox).

// worthAlert dice si un cambio de estado se avisa: la entrada a Caído y la
// salida de Caído.
func worthAlert(from, to status.State) bool {
	return (to == status.Down) != (from == status.Down)
}

// alertOn dice si un servicio avisa, con lo puesto desde la interfaz (ui,
// por clave de servicio).
func alertOn(svc catalog.Service, ui map[string]bool) bool {
	if svc.AlertFromFile {
		return svc.Alert
	}
	if v, ok := ui[serviceKey(svc.ID)]; ok {
		return v
	}
	return svc.Alert
}

// alertName es cómo se nombra un servicio en el aviso: su nombre y, si es
// parte de un stack con otro nombre, el proyecto ("immich-server (immich)").
func alertName(svc catalog.Service) string {
	if svc.Source == catalog.SourceCompose && svc.Project != "" && !strings.EqualFold(svc.Name, svc.Project) {
		return svc.Name + " (" + svc.Project + ")"
	}
	return svc.Name
}

// maxReason es el largo máximo del motivo en un aviso, en caracteres: un
// error de un check puede traer un cuerpo HTML entero.
const maxReason = 300

// alertText arma el aviso en el HTML de Telegram, con la forma de la
// plantilla que tenía Uptime Kuma:
//
//	🔴 <b>Immich</b> dejó de responder
//	🕗 14:32 · 💬 check http: timeout
//	🔗 Ver en Maestro
//
// link es la página del servicio en Maestro; vacío si no hay public_url.
func alertText(name string, e store.StateEvent, loc *time.Location, link string) string {
	var b strings.Builder
	n := "<b>" + telegram.Escape(name) + "</b>"
	reason := e.Reason
	to := status.State(e.To)
	verb := alertVerb(to, reason)
	switch to {
	case status.Down:
		fmt.Fprintf(&b, "🔴 %s %s", n, verb)
	case status.Up:
		fmt.Fprintf(&b, "✅ %s %s", n, verb)
		reason = "" // "arriba" o "volvió a responder" no dicen nada más
	case status.Degraded:
		fmt.Fprintf(&b, "🟡 %s %s", n, verb)
	case status.Stopped:
		fmt.Fprintf(&b, "⏸️ %s %s", n, verb)
	default:
		fmt.Fprintf(&b, "❔ %s: %s", n, telegram.Escape(e.To))
	}
	alertFooter(&b, e.At.In(loc), reason, link)
	return b.String()
}

// alertVerb es lo que le pasó al servicio, para ir después de su nombre:
// lo usan el aviso y la campanita.
func alertVerb(to status.State, reason string) string {
	switch to {
	case status.Down:
		switch {
		case strings.HasPrefix(reason, "push: avisó una falla"), strings.HasPrefix(reason, "push: reported a failure"):
			return i18n.T("failed", "falló") // el script corrió y dijo que salió mal
		case strings.HasPrefix(reason, "check "), strings.HasPrefix(reason, "push:"):
			return i18n.T("stopped responding", "dejó de responder")
		}
		return i18n.T("went down", "se cayó")
	case status.Up:
		return i18n.T("is working again", "volvió a funcionar")
	case status.Degraded:
		return i18n.T("is back, with problems", "volvió, con problemas")
	case status.Stopped:
		return i18n.T("was stopped", "quedó detenido")
	}
	return i18n.T("changed state", "cambió de estado")
}

// clipReason corta un motivo a maxReason caracteres.
func clipReason(reason string) string {
	if utf8.RuneCountInString(reason) > maxReason {
		return string([]rune(reason)[:maxReason-1]) + "…"
	}
	return reason
}

// alertFooter escribe la hora, el motivo y el link de un aviso.
func alertFooter(b *strings.Builder, at time.Time, reason, link string) {
	fmt.Fprintf(b, "\n🕗 %s", at.Format("15:04"))
	if reason != "" {
		fmt.Fprintf(b, " · 💬 %s", telegram.Escape(clipReason(reason)))
	}
	if link != "" {
		fmt.Fprintf(b, i18n.T("\n🔗 <a href=\"%s\">Open in Maestro</a>", "\n🔗 <a href=\"%s\">Ver en Maestro</a>"), telegram.Escape(link))
	} else {
		b.WriteString("\n<i>Maestro</i>")
	}
}

// alarmText arma el aviso de una alarma crítica o de su resolución.
func alarmText(a store.Alarm, resolved bool, loc *time.Location, link string) string {
	var b strings.Builder
	title := "<b>" + telegram.Escape(a.Title) + "</b>"
	at, detail := a.Changed, a.Detail
	if resolved {
		fmt.Fprintf(&b, "✅ %s: resuelta", title)
		detail = ""
	} else {
		fmt.Fprintf(&b, "🔴 %s", title)
	}
	alertFooter(&b, at.In(loc), detail, link)
	return b.String()
}

// testText es el mensaje de "maestro telegram-test".
func testText() string {
	return i18n.T("⚠️ <b>Test</b> from Maestro. If this shows in bold, the formatting works.",
		"⚠️ <b>Prueba</b> desde Maestro. Si esto se ve en negrita, el formato quedó bien.")
}

// sender manda un mensaje a un chat. Lo cumple *telegram.Client.
type sender interface {
	Send(ctx context.Context, chat, text string) error
}

// alertPrefs es lo que el que avisa lee de la base. Lo cumple *store.Store.
type alertPrefs interface {
	Alerts(ctx context.Context) (map[string]bool, error)
	Names(ctx context.Context) (map[string]string, error)
}

// alertNote es un cambio de estado que puede avisarse, con el servicio tal
// como era en ese momento.
type alertNote struct {
	svc catalog.Service
	ev  store.StateEvent
	// text es el aviso ya armado de una alarma, que no depende de los
	// interruptores de ningún servicio; vacío en un cambio de estado.
	text string
	// proposal es una propuesta que espera, con su link: usa el interruptor
	// y el nombre del servicio, como un cambio de estado.
	proposal *store.Proposal
	link     string
}

// alertQueue es cuántos cambios pueden esperar a salir. Uno que no entra
// se pierde (y se registra): el monitor nunca espera a Telegram.
const alertQueue = 128

// retryWaits son las esperas entre intentos cuando Telegram o la red
// fallan: casi una hora en total. Después el aviso se da por perdido.
var retryWaits = []time.Duration{10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 10 * time.Minute, 30 * time.Minute}

// alerter manda los avisos. Notify encola; Run los manda de a uno, en
// orden, con reintentos.
type alerter struct {
	send      sender
	chats     []string
	publicURL string // sin "/" al final; vacío: sin link
	prefs     alertPrefs
	loc       *time.Location
	logger    *slog.Logger
	queue     chan alertNote
	// wait espera d o hasta que se cancele ctx (false). Los tests la
	// cambian para no esperar de verdad.
	wait func(ctx context.Context, d time.Duration) bool
}

func newAlerter(send sender, chats []string, publicURL string, prefs alertPrefs, loc *time.Location, logger *slog.Logger) *alerter {
	return &alerter{
		send: send, chats: chats, publicURL: strings.TrimRight(publicURL, "/"),
		prefs: prefs, loc: loc, logger: logger,
		queue: make(chan alertNote, alertQueue),
		wait:  sleepCtx,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// Notify recibe un cambio de estado del monitor. No bloquea: lo llama el
// monitor con su lock tomado.
func (a *alerter) Notify(svc catalog.Service, ev store.StateEvent) {
	if !worthAlert(status.State(ev.From), status.State(ev.To)) {
		return
	}
	select {
	case a.queue <- alertNote{svc: svc, ev: ev}:
	default:
		a.logger.Error("alert lost: the queue is full", "service", svc.ID, "to", ev.To)
	}
}

// NotifyAlarm recibe una alarma crítica o su resolución. No bloquea, como
// Notify. El ID del servicio del aviso es la clave de la alarma: solo se usa
// en los logs.
func (a *alerter) NotifyAlarm(al store.Alarm, resolved bool) {
	link := ""
	if a.publicURL != "" {
		link = a.publicURL + alarmHref(al.Host)
	}
	note := alertNote{svc: catalog.Service{ID: al.Key}, ev: store.StateEvent{To: "alarma"}, text: alarmText(al, resolved, a.loc, link)}
	select {
	case a.queue <- note:
	default:
		a.logger.Error("alert lost: the queue is full", "alarm", al.Key)
	}
}

// NotifyProposal avisa que hay una propuesta esperando. No lleva el motivo ni
// la evidencia: los escribió un agente de IA, y se leen en la página, con el
// cambio al lado. No bloquea, como Notify.
func (a *alerter) NotifyProposal(p store.Proposal, svc catalog.Service) {
	link := ""
	if a.publicURL != "" {
		link = a.publicURL + proposalPath(p.ID)
	}
	note := alertNote{svc: svc, ev: store.StateEvent{To: "propuesta"}, proposal: &p, link: link}
	select {
	case a.queue <- note:
	default:
		a.logger.Error("alert lost: the queue is full", "proposal", p.ID)
	}
}

// proposalText arma ese aviso.
func proposalText(name string, p store.Proposal, loc *time.Location, link string) string {
	var b strings.Builder
	fmt.Fprintf(&b, i18n.T("🤖 <b>%s</b>: proposed fix waiting for your approval", "🤖 <b>%s</b>: hay un arreglo propuesto que espera tu aprobación"), telegram.Escape(name))
	alertFooter(&b, p.Created.In(loc), proposalKindLabel(p.Kind), link)
	return b.String()
}

// outboxStore guarda los avisos que esperan salir, para que sobrevivan a
// un reinicio del hub. Lo cumple *store.Store; sin él (tests), los avisos
// esperan solo en memoria.
type outboxStore interface {
	AddOutbox(ctx context.Context, it store.OutboxItem) (int64, error)
	Outbox(ctx context.Context) ([]store.OutboxItem, error)
	DeleteOutbox(ctx context.Context, id int64) error
}

// outboxMaxAge es cuánto puede esperar un aviso guardado. Uno más viejo,
// encontrado al arrancar, ya no se manda: avisaría tarde algo que
// probablemente ya cambió.
const outboxMaxAge = 6 * time.Hour

// Run manda los avisos encolados hasta que se cancele ctx. Con la base,
// cada aviso armado se guarda antes de mandarse y se borra al salir: los
// manda otra goroutine, en orden, y al arrancar sigue con los que
// quedaron de antes del reinicio.
func (a *alerter) Run(ctx context.Context) {
	ob, _ := a.prefs.(outboxStore)
	if ob == nil {
		for {
			select {
			case <-ctx.Done():
				return
			case n := <-a.queue:
				a.deliver(ctx, n)
			}
		}
	}
	wake := make(chan struct{}, 1)
	go a.sendOutbox(ctx, ob, wake)
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-a.queue:
			text, ok := a.compose(ctx, n)
			if !ok {
				continue
			}
			for i := range a.chats {
				if _, err := ob.AddOutbox(ctx, store.OutboxItem{Created: time.Now(), Chat: i, Service: n.svc.ID, Text: text}); err != nil {
					// Sin la base, se manda igual desde acá.
					a.logger.Error("saving the alert", "service", n.svc.ID, "err", err)
					a.sendOne(ctx, a.chats[i], n.svc.ID, n.ev.To, text)
				}
			}
			select {
			case wake <- struct{}{}:
			default: // ya está avisada
			}
		}
	}
}

// sendOutbox manda lo guardado, del más viejo al más nuevo, y espera a
// que haya más.
func (a *alerter) sendOutbox(ctx context.Context, ob outboxStore, wake <-chan struct{}) {
	for {
		items, err := ob.Outbox(ctx)
		if err != nil && ctx.Err() == nil {
			a.logger.Error("reading saved alerts", "err", err)
		}
		for _, it := range items {
			if ctx.Err() != nil {
				return
			}
			switch {
			case time.Since(it.Created) > outboxMaxAge:
				a.logger.Warn("saved alert is too old: not sending it", "service", it.Service, "from", it.Created)
			case it.Chat < 0 || it.Chat >= len(a.chats):
				a.logger.Warn("saved alert for a chat that is no longer in maestro.yaml", "service", it.Service)
			default:
				a.sendOne(ctx, a.chats[it.Chat], it.Service, "", it.Text)
				if ctx.Err() != nil {
					return // a medio mandar: queda guardado para el próximo arranque
				}
			}
			if err := ob.DeleteOutbox(ctx, it.ID); err != nil {
				a.logger.Error("deleting a sent alert", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		}
	}
}

// compose decide si el cambio avisa (con lo de la interfaz de ahora) y
// arma el texto.
func (a *alerter) compose(ctx context.Context, n alertNote) (string, bool) {
	if n.text != "" {
		return n.text, true
	}
	key := serviceKey(n.svc.ID)
	ui, err := a.prefs.Alerts(ctx)
	if err != nil {
		a.logger.Error("reading alerts set from the interface", "err", err)
	}
	if !alertOn(n.svc, ui) {
		return "", false
	}
	if !n.svc.NameFromFile {
		if names, err := a.prefs.Names(ctx); err != nil {
			a.logger.Error("reading names", "err", err)
		} else if name := names[key]; name != "" {
			n.svc.Name = name
		}
	}
	if n.proposal != nil {
		return proposalText(alertName(n.svc), *n.proposal, a.loc, n.link), true
	}
	link := ""
	if a.publicURL != "" {
		link = a.publicURL + servicePath(n.svc.ID)
	}
	return alertText(alertName(n.svc), n.ev, a.loc, link), true
}

// deliver arma el aviso y lo manda a cada chat, sin guardarlo.
func (a *alerter) deliver(ctx context.Context, n alertNote) {
	text, ok := a.compose(ctx, n)
	if !ok {
		return
	}
	for _, chat := range a.chats {
		a.sendOne(ctx, chat, n.svc.ID, n.ev.To, text)
	}
}

// sendOne manda un aviso a un chat con reintentos y deja el resultado en
// el log (sin el chat: es parte de la configuración secreta).
func (a *alerter) sendOne(ctx context.Context, chat, service, to, text string) {
	if err := a.sendRetrying(ctx, chat, text); err != nil {
		a.logger.Error("Telegram alert lost", "service", service, "to", to, "err", err)
		return
	}
	a.logger.Info("Telegram alert", "service", service, "to", to)
}

// sendRetrying manda text a chat y reintenta lo que puede pasar solo (la
// red, Telegram caído, demasiados mensajes) con las esperas de retryWaits.
func (a *alerter) sendRetrying(ctx context.Context, chat, text string) error {
	for i := 0; ; i++ {
		err := a.send.Send(ctx, chat, text)
		if err == nil {
			return nil
		}
		retry, after := telegram.Retryable(err)
		if !retry || i == len(retryWaits) {
			return err
		}
		d := max(retryWaits[i], after)
		a.logger.Warn("Telegram did not take the alert; retrying", "in", d, "err", err)
		if !a.wait(ctx, d) {
			return ctx.Err()
		}
	}
}

// TelegramTest manda un mensaje de prueba a cada chat de maestro.yaml
// ("maestro telegram-test"). Dice a qué chat llegó (por número de orden:
// los chats son secretos) y devuelve los errores juntos.
func TelegramTest(ctx context.Context, configPath string, out io.Writer) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	i18n.Set(i18n.Lang(cfg.Language))
	if cfg.Telegram == nil {
		return errors.New(i18n.T("maestro.yaml has no telegram: section", "maestro.yaml no tiene telegram:"))
	}
	c := telegram.New(cfg.Telegram.Token, cfg.Telegram.API)
	var errs []error
	for i, chat := range cfg.Telegram.Chats() {
		if err := c.Send(ctx, chat, testText()); err != nil {
			errs = append(errs, fmt.Errorf("chat %d: %w", i+1, err))
			continue
		}
		fmt.Fprintf(out, i18n.T("chat %d: sent\n", "chat %d: mandado\n"), i+1)
	}
	return errors.Join(errs...)
}

// setAlert atiende POST /alert: con alert=1 prende los avisos de "key" y
// con 0 los apaga. La clave es la de un servicio ("service:…", "found:…")
// o la de un stack ("stack:<host>/<proyecto>"), que cambia todos sus
// servicios salvo los que fija el archivo. Si el archivo fija el servicio
// (o todos los del stack), 409.
func (s *server) setAlert(w http.ResponseWriter, r *http.Request) {
	key, ok := s.prefKey(w, r)
	if !ok {
		return
	}
	v := r.PostFormValue("alert") == "1"
	snap := s.poller.Snapshot()
	var targets []catalog.Service
	kind, rest, _ := strings.Cut(key, ":")
	switch kind {
	case "stack":
		host, project, _ := strings.Cut(rest, "/")
		for _, svc := range snap.Services {
			if svc.Source == catalog.SourceCompose && svc.Host == host && svc.Project == project {
				targets = append(targets, svc)
			}
		}
	case "service":
		if svc, found := findService(snap, rest); found {
			targets = append(targets, svc)
		}
	case "found":
		for _, svc := range withShown(snap, s.loadPrefs(r.Context()).Shown) {
			if svc.ID == key {
				targets = append(targets, svc)
			}
		}
	}
	if len(targets) == 0 {
		http.Error(w, i18n.T("that service does not exist", "no existe ese servicio"), http.StatusNotFound)
		return
	}
	changed := 0
	now := time.Now()
	for _, svc := range targets {
		if svc.AlertFromFile {
			continue
		}
		if err := s.prefs.SetAlert(r.Context(), serviceKey(svc.ID), &v, now); err != nil {
			s.logger.Error("avisos", "key", key, "err", err)
			http.Error(w, i18n.T("could not save", "no se pudo guardar"), http.StatusInternalServerError)
			return
		}
		changed++
	}
	if changed == 0 {
		http.Error(w, i18n.T("alert is set in maestro.yaml", "alert viene de maestro.yaml"), http.StatusConflict)
		return
	}
	s.gridOrHome(w, r)
}
