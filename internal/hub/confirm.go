package hub

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/auth"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

// confirmed deja pasar solo si la contraseña se escribió hace poco: guardar
// un compose o correr una acción equivale a ser root en el host, y una
// cookie robada no tiene que alcanzar. Si no, contesta 428 (Precondition
// Required): la interfaz pide la contraseña, la manda a /confirm y repite.
func (s *server) confirmed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sessions.Confirmed(r.Context()) {
			jsonError(w, http.StatusPreconditionRequired, i18n.T("Confirm your password to continue.", "Confirmá tu contraseña para seguir."), "")
			return
		}
		next(w, r)
	}
}

// confirm atiende POST /confirm: la contraseña de nuevo, con el mismo
// límite de intentos por IP que el login.
func (s *server) confirm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		jsonError(w, http.StatusBadRequest, i18n.T("invalid form", "formulario inválido"), "")
		return
	}
	ip := s.proxies.clientIP(r)
	if ok, wait := s.logins.Reserve(ip); !ok {
		w.Header().Set("Retry-After", fmt.Sprint(int(wait/time.Second)+1))
		jsonError(w, http.StatusTooManyRequests, tooManyAttempts(wait), "")
		return
	}
	switch err := s.sessions.Confirm(r, r.PostFormValue("password")); {
	case errors.Is(err, auth.ErrBadCredentials):
		s.logger.Warn("failed password confirmation", "ip", ip)
		jsonError(w, http.StatusUnauthorized, i18n.T("Wrong password.", "Contraseña incorrecta."), "")
	case err != nil:
		s.logins.Release(ip)
		s.logger.Error("confirming the password", "err", err)
		jsonError(w, http.StatusInternalServerError, i18n.T("internal error", "error interno"), "")
	default:
		s.logins.Reset(ip)
		w.WriteHeader(http.StatusNoContent)
	}
}

// tooManyAttempts es el aviso de una IP frenada.
func tooManyAttempts(wait time.Duration) string {
	mins := int(wait/time.Minute) + 1
	unit := i18n.T("minutes", "minutos")
	if mins == 1 {
		unit = i18n.T("minute", "minuto")
	}
	return fmt.Sprintf(i18n.T("Too many failed attempts. Try again in %d %s.", "Demasiados intentos fallidos. Probá de nuevo en %d %s."), mins, unit)
}
