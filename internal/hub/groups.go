package hub

import (
	"context"
	"errors"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// loadPrefs lee la configuración de la interfaz. Si la base falla en una
// parte, esa parte queda vacía (se muestra lo de los labels) y se registra.
func (s *server) loadPrefs(ctx context.Context) uiPrefs {
	p := uiPrefs{FileStacks: s.layout.Stacks, FileGroups: s.layout.Groups}
	var err error
	if p.Hidden, err = s.prefs.Hidden(ctx); err != nil {
		s.logger.Error("reading hidden items", "err", err)
	}
	if p.Names, err = s.prefs.Names(ctx); err != nil {
		s.logger.Error("reading names", "err", err)
	}
	if p.Groups, err = s.prefs.CardGroups(ctx); err != nil {
		s.logger.Error("reading card groups", "err", err)
	}
	if p.GroupOrder, err = s.prefs.Groups(ctx); err != nil {
		s.logger.Error("reading groups", "err", err)
	}
	if p.CardOrder, err = s.prefs.CardOrder(ctx); err != nil {
		s.logger.Error("reading order", "err", err)
	}
	if p.Separate, err = s.prefs.Separated(ctx); err != nil {
		s.logger.Error("reading separated services", "err", err)
	}
	if p.Alerts, err = s.prefs.Alerts(ctx); err != nil {
		s.logger.Error("reading alerts", "err", err)
	}
	if p.OnDemand, err = s.prefs.OnDemand(ctx); err != nil {
		s.logger.Error("reading on demand services", "err", err)
	}
	if p.Shown, err = s.prefs.Shown(ctx); err != nil {
		s.logger.Error("reading shown items", "err", err)
	}
	return p
}

// currentGroups arma la portada como la ve ahora la persona.
func (s *server) currentGroups(ctx context.Context) []group {
	p := s.loadPrefs(ctx)
	snap := s.poller.Snapshot()
	groups, _ := buildGroups(applyNames(withShown(snap, p.Shown), p.Names), s.mon.Status, p)
	return groups
}

// groupName lee y valida un nombre de grupo del formulario.
func groupName(w http.ResponseWriter, r *http.Request, field string) (string, bool) {
	name := strings.TrimSpace(r.PostFormValue(field))
	switch {
	case name == "":
		http.Error(w, i18n.T("the group name is missing", "falta el nombre del grupo"), http.StatusBadRequest)
		return "", false
	case utf8.RuneCountInString(name) > 40:
		http.Error(w, i18n.T("the group name can be up to 40 characters", "el nombre del grupo puede tener hasta 40 caracteres"), http.StatusBadRequest)
		return "", false
	case config.IsOtherGroup(name):
		http.Error(w, i18n.T(`"Other" is the group for cards without a group`, `"Otros" es el grupo de las tarjetas sin grupo`), http.StatusBadRequest)
		return "", false
	}
	return name, true
}

// parseSmallForm lee un formulario chico (hasta 4 KiB).
func parseSmallForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T("invalid form", "formulario inválido"), http.StatusBadRequest)
		return false
	}
	return true
}

// gridOrHome responde a un cambio de la portada: vuelve a ella (la
// aplicación no sigue la redirección: cuenta como que salió bien y pide
// los datos de nuevo).
func (s *server) gridOrHome(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// addGroup atiende POST /groups: crea un grupo vacío al final.
func (s *server) addGroup(w http.ResponseWriter, r *http.Request) {
	if !parseSmallForm(w, r) {
		return
	}
	name, ok := groupName(w, r, "name")
	if !ok {
		return
	}
	// El orden que se ve pasa a la base antes de agregarlo: si no, el
	// grupo nuevo, el único con posición, quedaría primero.
	var current []string
	for _, g := range s.currentGroups(r.Context()) {
		if g.Name == name {
			http.Error(w, i18n.T("there is already a group with that name", "ya hay un grupo con ese nombre"), http.StatusConflict)
			return
		}
		if !g.Otros {
			current = append(current, g.Name)
		}
	}
	if len(current) > 0 {
		if err := s.prefs.SetGroupOrder(r.Context(), current); err != nil {
			s.logger.Error("creating group", "name", name, "err", err)
			http.Error(w, i18n.T("could not create the group", "no se pudo crear el grupo"), http.StatusInternalServerError)
			return
		}
	}
	if err := s.prefs.AddGroup(r.Context(), name); errors.Is(err, store.ErrExists) {
		http.Error(w, i18n.T("there is already a group with that name", "ya hay un grupo con ese nombre"), http.StatusConflict)
		return
	} else if err != nil {
		s.logger.Error("creating group", "name", name, "err", err)
		http.Error(w, i18n.T("could not create the group", "no se pudo crear el grupo"), http.StatusInternalServerError)
		return
	}
	s.gridOrHome(w, r)
}

// findGroup busca un grupo de la portada actual por nombre.
func findGroup(groups []group, name string) (group, bool) {
	for _, g := range groups {
		if g.Name == name {
			return g, true
		}
	}
	return group{}, false
}

// editableGroup busca el grupo "name" del formulario y responde el error si
// no se puede renombrar ni borrar. Devuelve las claves de sus tarjetas.
func (s *server) editableGroup(w http.ResponseWriter, r *http.Request) (name string, keys []string, ok bool) {
	name = strings.TrimSpace(r.PostFormValue("name"))
	g, found := findGroup(s.currentGroups(r.Context()), name)
	switch {
	case !found:
		http.Error(w, i18n.T("that group does not exist", "no existe ese grupo"), http.StatusNotFound)
		return "", nil, false
	case g.Otros:
		http.Error(w, i18n.T(`"Other" cannot be renamed or deleted`, `"Otros" no se renombra ni se borra`), http.StatusConflict)
		return "", nil, false
	case g.Locked:
		http.Error(w, i18n.T("the group is set in maestro.yaml", "el grupo viene de maestro.yaml"), http.StatusConflict)
		return "", nil, false
	}
	for _, c := range g.Services {
		keys = append(keys, c.Key)
	}
	return name, keys, true
}

// renameGroup atiende POST /groups/rename: name → to. Si to ya existe, los
// grupos se juntan.
func (s *server) renameGroup(w http.ResponseWriter, r *http.Request) {
	if !parseSmallForm(w, r) {
		return
	}
	to, ok := groupName(w, r, "to")
	if !ok {
		return
	}
	from, keys, ok := s.editableGroup(w, r)
	if !ok {
		return
	}
	if from != to {
		if err := s.prefs.RenameGroup(r.Context(), from, to, keys, time.Now()); err != nil {
			s.logger.Error("renaming group", "from", from, "to", to, "err", err)
			http.Error(w, i18n.T("could not rename the group", "no se pudo renombrar el grupo"), http.StatusInternalServerError)
			return
		}
	}
	s.gridOrHome(w, r)
}

// deleteGroup atiende POST /groups/delete: sus tarjetas van a "Otros".
func (s *server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if !parseSmallForm(w, r) {
		return
	}
	name, keys, ok := s.editableGroup(w, r)
	if !ok {
		return
	}
	if err := s.prefs.DeleteGroup(r.Context(), name, keys, time.Now()); err != nil {
		s.logger.Error("deleting group", "name", name, "err", err)
		http.Error(w, i18n.T("could not delete the group", "no se pudo borrar el grupo"), http.StatusInternalServerError)
		return
	}
	s.gridOrHome(w, r)
}

// findCard busca una tarjeta visible por clave.
func findCard(groups []group, key string) (serviceCard, bool) {
	for _, g := range groups {
		for _, c := range g.Services {
			if c.Key == key {
				return c, true
			}
		}
	}
	return serviceCard{}, false
}

// moveCard atiende POST /groups/move: manda la tarjeta "key" al grupo
// "group" (vacío es "Otros"). Con original=1 vuelve al grupo de los labels.
func (s *server) moveCard(w http.ResponseWriter, r *http.Request) {
	key, ok := s.prefKey(w, r)
	if !ok {
		return
	}
	if c, found := findCard(s.currentGroups(r.Context()), key); found && c.GroupLocked {
		http.Error(w, i18n.T("the group is set in maestro.yaml", "el grupo viene de maestro.yaml"), http.StatusConflict)
		return
	}
	var err error
	if r.PostFormValue("original") == "1" {
		err = s.prefs.ResetCardGroup(r.Context(), key)
	} else {
		grp := strings.TrimSpace(r.PostFormValue("group"))
		if grp != "" && !config.IsOtherGroup(grp) {
			var ok bool
			if grp, ok = groupName(w, r, "group"); !ok {
				return
			}
		} else {
			grp = ""
		}
		err = s.prefs.SetCardGroup(r.Context(), key, grp, time.Now())
	}
	if err != nil {
		s.logger.Error("moving card", "key", key, "err", err)
		http.Error(w, i18n.T("could not move the card", "no se pudo mover la tarjeta"), http.StatusInternalServerError)
		return
	}
	s.gridOrHome(w, r)
}

// maxLayoutKeys acota cuántas tarjetas o grupos trae un pedido de orden.
const maxLayoutKeys = 500

// orderCards atiende POST /layout/cards: las tarjetas "key" quedan en ese
// orden en el grupo "group" ("Otros" o vacío es sin grupo). Las que venían
// de otro grupo (se arrastraron de uno a otro) cambian de grupo, salvo que
// el suyo venga del archivo: entonces no se guarda nada y responde 409.
// Lo llama la portada con fetch; responde 204.
func (s *server) orderCards(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T("invalid form", "formulario inválido"), http.StatusBadRequest)
		return
	}
	keys := r.PostForm["key"]
	if len(keys) == 0 || len(keys) > maxLayoutKeys {
		http.Error(w, i18n.T("cards are missing", "faltan tarjetas"), http.StatusBadRequest)
		return
	}
	target := strings.TrimSpace(r.PostFormValue("group"))
	if config.IsOtherGroup(target) {
		target = ""
	}
	groups := s.currentGroups(r.Context())
	var moved []string
	for _, key := range keys {
		c, found := findCard(groups, key)
		if !found {
			continue // desapareció mientras se arrastraba: se ordena igual
		}
		if c.Group == target {
			continue
		}
		if c.GroupLocked {
			http.Error(w, c.Name+i18n.T(": the group is set in maestro.yaml", ": el grupo viene de maestro.yaml"), http.StatusConflict)
			return
		}
		moved = append(moved, key)
	}
	now := time.Now()
	for _, key := range moved {
		if err := s.prefs.SetCardGroup(r.Context(), key, target, now); err != nil {
			s.logger.Error("moving card", "key", key, "err", err)
			http.Error(w, i18n.T("could not move the card", "no se pudo mover la tarjeta"), http.StatusInternalServerError)
			return
		}
	}
	if err := s.prefs.SetCardOrder(r.Context(), keys); err != nil {
		s.logger.Error("ordering cards", "err", err)
		http.Error(w, i18n.T("could not save the order", "no se pudo guardar el orden"), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// orderGroups atiende POST /layout/groups: los grupos "name" quedan en ese
// orden. "Otros" va siempre al final y no se guarda. Responde 204.
func (s *server) orderGroups(w http.ResponseWriter, r *http.Request) {
	if len(s.layout.Groups) > 0 {
		http.Error(w, i18n.T("the group order is set in maestro.yaml", "el orden de los grupos viene de maestro.yaml"), http.StatusConflict)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T("invalid form", "formulario inválido"), http.StatusBadRequest)
		return
	}
	var names []string
	for _, n := range r.PostForm["name"] {
		if n = strings.TrimSpace(n); n != "" && !config.IsOtherGroup(n) && utf8.RuneCountInString(n) <= 80 {
			names = append(names, n)
		}
	}
	if len(names) == 0 || len(names) > maxLayoutKeys {
		http.Error(w, i18n.T("groups are missing", "faltan grupos"), http.StatusBadRequest)
		return
	}
	if err := s.prefs.SetGroupOrder(r.Context(), names); err != nil {
		s.logger.Error("ordering groups", "err", err)
		http.Error(w, i18n.T("could not save the order", "no se pudo guardar el orden"), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// separate atiende POST /separate: con separate=1 saca el servicio "key"
// de la tarjeta de su stack; con 0, lo devuelve. Si separate viene del
// archivo, 409.
func (s *server) separate(w http.ResponseWriter, r *http.Request) {
	key, ok := s.prefKey(w, r)
	if !ok {
		return
	}
	id, isService := strings.CutPrefix(key, "service:")
	if !isService {
		http.Error(w, i18n.T("only a service can be taken out of its stack", "solo un servicio sale de su stack"), http.StatusBadRequest)
		return
	}
	svc, found := findService(s.poller.Snapshot(), id)
	if !found {
		http.Error(w, i18n.T("that service does not exist", "no existe ese servicio"), http.StatusNotFound)
		return
	}
	if svc.Source != catalog.SourceCompose {
		http.Error(w, i18n.T("it is not a compose service", "no es un servicio de compose"), http.StatusBadRequest)
		return
	}
	if svc.SeparateFromFile {
		http.Error(w, i18n.T("separate is set in maestro.yaml", "separate viene de maestro.yaml"), http.StatusConflict)
		return
	}
	v := r.PostFormValue("separate") == "1"
	if err := s.prefs.SetSeparate(r.Context(), key, &v, time.Now()); err != nil {
		s.logger.Error("taking a service out of its stack", "key", key, "err", err)
		http.Error(w, i18n.T("could not save", "no se pudo guardar"), http.StatusInternalServerError)
		return
	}
	s.gridOrHome(w, r)
}
