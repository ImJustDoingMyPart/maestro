package hub

import (
	"cmp"
	"context"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// La campanita: arriba lo que está mal ahora (alarmas, servicios caídos y
// propuestas que piden algo) y, debajo, lo que pasó. Las caídas no se copian a
// otra tabla: salen del estado y de sus eventos. El interruptor de avisos de un
// servicio es solo para Telegram; acá están todas, salvo las de uno oculto sin
// avisos.

const (
	notifLimit  = 50                  // cuántas se muestran en "Anteriores"
	notifScan   = 200                 // cuántos cambios de estado se miran para llenarlas
	notifMaxAge = 30 * 24 * time.Hour // hasta dónde se mira
)

// notifStore es lo que la campanita lee de la base. Lo cumple *store.Store;
// las preferencias falsas de los tests no: entonces no hay historial.
type notifStore interface {
	StateChanges(ctx context.Context, since time.Time, limit int) ([]store.StateEvent, error)
	ClosedAlarms(ctx context.Context, since time.Time, limit int) ([]store.Alarm, error)
	NotificationsSeen(ctx context.Context) (time.Time, error)
	SetNotificationsSeen(ctx context.Context, at time.Time) error
}

// apiNotification es una fila de la lista. Level es un estado de la
// interfaz (down, degraded, up, stopped): da el color con las mismas clases
// que el resto.
type apiNotification struct {
	ID     string `json:"id"`
	Level  State  `json:"level"`
	Icon   string `json:"icon"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
	At     string `json:"at"`
	Unread bool   `json:"unread"`
	at     time.Time
}

type apiNotifications struct {
	Now    int64             `json:"now"`    // ms Unix: hasta acá marca leído esta respuesta
	Unread int               `json:"unread"` // las no leídas, activas o no
	Level  State             `json:"level"`  // la peor activa; vacío si no hay
	Active []apiNotification `json:"active"`
	Items  []apiNotification `json:"items"`
}

func alarmIcon(kind string) string {
	switch kind {
	case kindTemp:
		return "thermostat"
	case kindMem:
		return "memory_alt"
	case kindAgent:
		return "cloud_off"
	}
	return "hard_drive" // espacio, temperatura y salud de un disco
}

func alarmState(level string) State {
	if level == levelCrit {
		return StateDown
	}
	return StateDegraded
}

func alarmNotification(a store.Alarm) apiNotification {
	n := apiNotification{
		ID: "a" + strconv.FormatInt(a.ID, 10), Level: alarmState(a.Level), Icon: alarmIcon(a.Kind),
		Title: a.Title, Detail: a.Detail, Href: alarmHref(a.Host), at: a.Changed,
	}
	// Con duración y ya cerrada: se resolvió. Los sectores malos nuevos se
	// guardan cerrados, pero no se resolvieron: conservan su color.
	if !a.Closed.IsZero() && a.Kind != kindSectors {
		n.Level = StateUp
		n.Title += ": resuelta"
	}
	n.At = rfc3339(n.at)
	return n
}

func eventNotification(svc catalog.Service, e store.StateEvent) apiNotification {
	n := apiNotification{
		ID: "s" + strconv.FormatInt(e.ID, 10), Icon: sourceIcon(svc.Source), Href: servicePath(svc.ID),
		Title: alertName(svc) + " " + alertVerb(status.State(e.To), e.Reason), at: e.At, At: rfc3339(e.At),
	}
	switch status.State(e.To) {
	case status.Down:
		n.Level, n.Detail = StateDown, clipReason(e.Reason)
	case status.Up:
		n.Level = StateUp
	case status.Degraded:
		n.Level, n.Detail = StateDegraded, clipReason(e.Reason)
	case status.Stopped:
		n.Level, n.Detail = StateStopped, clipReason(e.Reason)
	default:
		n.Level = StateUnknown
	}
	return n
}

// notifications arma lo que muestra la campanita. La primera vez no hay
// marca de leído: se pone ahora, para no estrenarla con todo el pasado sin
// leer.
func (s *server) notifications(ctx context.Context, now time.Time) apiNotifications {
	out := apiNotifications{Now: now.UnixMilli(), Active: []apiNotification{}, Items: []apiNotification{}}
	var seen time.Time
	if s.notif != nil {
		var err error
		if seen, err = s.notif.NotificationsSeen(ctx); err != nil {
			s.logger.Error("reading seen notifications", "err", err)
			seen = now
		} else if seen.IsZero() {
			seen = now
			if err := s.notif.SetNotificationsSeen(ctx, now); err != nil {
				s.logger.Error("marking notifications as seen", "err", err)
			}
		}
	}
	if s.alarms != nil {
		for _, a := range s.alarms.Active() {
			n := alarmNotification(a.Alarm)
			n.Unread = a.Changed.After(seen)
			if a.LastKnown {
				n.Detail += i18n.T(" · last known data", " · último dato conocido")
			}
			if a.Off {
				// Una PC apagada no tiene nada que atender: se lista en gris
				// y no pinta la campanita.
				n.Level = StateStopped
				out.Active = append(out.Active, n)
				continue
			}
			out.Active = append(out.Active, n)
			if out.Level == "" || (out.Level == StateDegraded && n.Level == StateDown) {
				out.Level = n.Level
			}
		}
	}
	var events []store.StateEvent
	if s.notif != nil {
		var err error
		if events, err = s.notif.StateChanges(ctx, now.Add(-notifMaxAge), notifScan); err != nil {
			s.logger.Error("reading state changes", "err", err)
		}
	}
	downs, shown := s.downNow(ctx, events)
	for _, n := range downs {
		n.Unread = n.at.After(seen)
		out.Active = append(out.Active, n)
		out.Level = StateDown
	}
	waiting, answered := s.proposalNotifications(ctx, now.Add(-notifMaxAge))
	for _, n := range waiting {
		n.Unread = n.at.After(seen)
		out.Active = append(out.Active, n)
		if out.Level == "" || (out.Level == StateDegraded && n.Level == StateDown) {
			out.Level = n.Level
		}
	}
	if s.notif != nil {
		out.Items = s.notifHistory(ctx, now, answered, events, shown)
		for i := range out.Items {
			out.Items[i].Unread = out.Items[i].at.After(seen)
		}
	}
	for _, list := range [][]apiNotification{out.Active, out.Items} {
		for _, n := range list {
			if n.Unread {
				out.Unread++
			}
		}
	}
	return out
}

// notifServices son los servicios cuyas caídas se muestran en la campanita.
func (s *server) notifServices(ctx context.Context) (map[string]catalog.Service, uiPrefs) {
	p := s.loadPrefs(ctx)
	out := map[string]catalog.Service{}
	if s.poller == nil {
		return out, p
	}
	for _, svc := range applyNames(withShown(s.poller.Snapshot(), p.Shown), p.Names) {
		if _, hidden := p.Hidden[serviceKey(svc.ID)]; !hidden || alertOn(svc, p.Alerts) {
			out[svc.ID] = svc
		}
	}
	return out, p
}

// downNow son los servicios caídos ahora, los más nuevos primero, y los
// eventos que cuentan el comienzo de cada caída, para no repetirlos abajo.
func (s *server) downNow(ctx context.Context, events []store.StateEvent) ([]apiNotification, map[int64]bool) {
	services, _ := s.notifServices(ctx)
	shown := map[int64]bool{}
	since := map[string]store.StateEvent{}
	for _, e := range events { // del más nuevo al más viejo
		if _, ok := since[e.Service]; !ok {
			since[e.Service] = e
		}
	}
	var out []apiNotification
	for id, svc := range services {
		if s.mon == nil || s.mon.Status(id).State != status.Down {
			continue
		}
		e, ok := since[id]
		if !ok || status.State(e.To) != status.Down {
			e = store.StateEvent{To: string(status.Down), Reason: s.mon.Status(id).Reason()}
		}
		n := eventNotification(svc, e)
		n.ID = "d" + id
		if e.At.IsZero() {
			n.At = ""
		}
		shown[e.ID] = e.ID != 0
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b apiNotification) int {
		return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.ID, b.ID))
	})
	return out, shown
}

func (s *server) notifHistory(ctx context.Context, now time.Time, answered []apiNotification, events []store.StateEvent, active map[int64]bool) []apiNotification {
	since := now.Add(-notifMaxAge)
	items := append([]apiNotification{}, answered...)
	alarms, err := s.notif.ClosedAlarms(ctx, since, notifLimit)
	if err != nil {
		s.logger.Error("reading closed alarms", "err", err)
	}
	for _, a := range alarms {
		items = append(items, alarmNotification(a))
	}
	if len(events) > 0 {
		services, p := s.notifServices(ctx)
		for _, e := range events {
			// Un servicio que ya no existe no tiene a dónde llevar.
			if svc, ok := services[e.Service]; ok && !active[e.ID] && !(onDemandOn(svc, p.OnDemand) && routineSwitch(e)) {
				items = append(items, eventNotification(svc, e))
			}
		}
	}
	slices.SortStableFunc(items, func(a, b apiNotification) int {
		return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.ID, b.ID))
	})
	return items[:min(len(items), notifLimit)]
}

// notificationsAPI atiende GET /api/notifications.
func (s *server) notificationsAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.notifications(r.Context(), time.Now()))
}

// notificationsSeen atiende POST /notifications/seen: marca como leído
// hasta "at" (el "now" de la respuesta que se está mirando, así lo que
// llegó después sigue sin leer).
func (s *server) notificationsSeen(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	at, err := strconv.ParseInt(r.PostFormValue("at"), 10, 64)
	if err != nil || at <= 0 {
		http.Error(w, fmt.Sprintf(i18n.T("invalid at: %q", "at inválido: %q"), r.PostFormValue("at")), http.StatusBadRequest)
		return
	}
	if s.notif != nil {
		t := time.UnixMilli(at)
		if now := time.Now(); t.After(now) {
			t = now
		}
		if err := s.notif.SetNotificationsSeen(r.Context(), t); err != nil {
			s.logger.Error("marking notifications as seen", "err", err)
			http.Error(w, i18n.T("could not save", "no se pudo guardar"), http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
