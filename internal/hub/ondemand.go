package hub

import (
	"net/http"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// "Puede estar apagado": un servicio que algo o alguien prende y apaga (una
// cámara que no siempre está). Apagado a propósito es Detenido, no Caído;
// status.Evaluate dice cómo se distinguen.

// onDemandOn dice si un servicio puede estar apagado, con lo puesto desde la
// interfaz (ui, por clave de servicio). Como alertOn: archivo > interfaz >
// label.
func onDemandOn(svc catalog.Service, ui map[string]bool) bool {
	if v, ok := ui[serviceKey(svc.ID)]; ok && !svc.OnDemandFromFile {
		return v
	}
	return svc.OnDemand
}

// routineSwitch dice si un cambio de estado es un servicio de esos que se
// apaga o se prende: pasa todos los días y no va a la campanita.
func routineSwitch(e store.StateEvent) bool {
	from, to := status.State(e.From), status.State(e.To)
	return (to == status.Stopped && from != status.Down) || (from == status.Stopped && to == status.Up)
}

// setOnDemand atiende POST /on-demand: con on=1, el servicio de "key" puede
// estar apagado; con 0, tiene que estar siempre prendido.
func (s *server) setOnDemand(w http.ResponseWriter, r *http.Request) {
	key, ok := s.prefKey(w, r)
	if !ok {
		return
	}
	id, isService := strings.CutPrefix(key, "service:")
	svc, found := findService(s.poller.Snapshot(), id)
	switch {
	case !isService || !found || (svc.Source != catalog.SourceCompose && svc.Source != catalog.SourceContainer):
		http.Error(w, i18n.T("that service does not exist", "no existe ese servicio"), http.StatusNotFound)
		return
	case svc.OnDemandFromFile:
		http.Error(w, i18n.T("on_demand is set in maestro.yaml", "on_demand viene de maestro.yaml"), http.StatusConflict)
		return
	}
	if err := s.prefs.SetOnDemand(r.Context(), key, r.PostFormValue("on") == "1", time.Now()); err != nil {
		s.logger.Error("saving on demand", "key", key, "err", err)
		http.Error(w, i18n.T("could not save", "no se pudo guardar"), http.StatusInternalServerError)
		return
	}
	s.mon.ReloadOnDemand()
	s.gridOrHome(w, r)
}
