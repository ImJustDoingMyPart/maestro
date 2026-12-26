package hub

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// "Puede estar apagado": un servicio que algo o alguien prende y apaga (un
// servidor de juegos, un modelo que usa la placa a pedido). Apagado a propósito es Detenido, no Caído;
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
// estar apagado; con 0, tiene que estar siempre prendido. Con la clave de un
// stack vale para los servicios de su tarjeta, menos los que fija el archivo:
// uno sacado del stack tiene su propio menú.
func (s *server) setOnDemand(w http.ResponseWriter, r *http.Request) {
	key, ok := s.prefKey(w, r)
	if !ok {
		return
	}
	snap := s.poller.Snapshot()
	var targets []catalog.Service
	kind, rest, _ := strings.Cut(key, ":")
	switch kind {
	case "stack":
		host, project, _ := strings.Cut(rest, "/")
		separate := s.loadPrefs(r.Context()).Separate
		for _, svc := range snap.Services {
			if v, ok := separate[serviceKey(svc.ID)]; ok && !svc.SeparateFromFile {
				svc.Separate = v
			}
			if svc.Source == catalog.SourceCompose && svc.Host == host && svc.Project == project && !svc.Separate {
				targets = append(targets, svc)
			}
		}
	case "service":
		if svc, ok := findService(snap, rest); ok && (svc.Source == catalog.SourceCompose || svc.Source == catalog.SourceContainer) {
			targets = append(targets, svc)
		}
	}
	if len(targets) == 0 {
		http.Error(w, i18n.T("that service does not exist", "no existe ese servicio"), http.StatusNotFound)
		return
	}
	targets = slices.DeleteFunc(targets, func(svc catalog.Service) bool { return svc.OnDemandFromFile })
	if len(targets) == 0 {
		http.Error(w, i18n.T("on_demand is set in maestro.yaml", "on_demand viene de maestro.yaml"), http.StatusConflict)
		return
	}
	on, now := r.PostFormValue("on") == "1", time.Now()
	for _, svc := range targets {
		if err := s.prefs.SetOnDemand(r.Context(), serviceKey(svc.ID), on, now); err != nil {
			s.logger.Error("saving on demand", "key", key, "err", err)
			http.Error(w, i18n.T("could not save", "no se pudo guardar"), http.StatusInternalServerError)
			return
		}
	}
	s.mon.ReloadOnDemand()
	s.gridOrHome(w, r)
}
