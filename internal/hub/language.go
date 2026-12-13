package hub

import (
	"context"
	"net/http"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

// El idioma del hub: maestro.yaml (language:) gana; si no lo dice, el
// elegido desde la interfaz, guardado en la base; si no, inglés.

// langStore guarda el idioma elegido. Lo cumple *store.Store.
type langStore interface {
	Language(ctx context.Context) (string, error)
	SetLanguage(ctx context.Context, lang string) error
}

// startLanguage pone el idioma del proceso al arrancar.
func startLanguage(ctx context.Context, fromFile string, st langStore) error {
	lang := fromFile
	if lang == "" {
		var err error
		if lang, err = st.Language(ctx); err != nil {
			return err
		}
	}
	if lang == "" {
		lang = string(i18n.Default)
	}
	i18n.Set(i18n.Lang(lang))
	return nil
}

// setLanguage atiende POST /language con lang=en|es.
func (s *server) setLanguage(w http.ResponseWriter, r *http.Request) {
	lang := r.PostFormValue("lang")
	switch {
	case !i18n.Valid(lang):
		http.Error(w, i18n.T("unknown language", "idioma desconocido"), http.StatusBadRequest)
		return
	case s.langFile != "":
		http.Error(w, i18n.T("the language is set in maestro.yaml", "el idioma viene de maestro.yaml"), http.StatusConflict)
		return
	}
	if s.langs != nil {
		if err := s.langs.SetLanguage(r.Context(), lang); err != nil {
			s.logger.Error("saving the language", "err", err)
			http.Error(w, i18n.T("could not save", "no se pudo guardar"), http.StatusInternalServerError)
			return
		}
	}
	i18n.Set(i18n.Lang(lang))
	w.WriteHeader(http.StatusNoContent)
}
