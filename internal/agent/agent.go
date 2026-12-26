package agent

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"iter"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/journal"
)

// Container es un contenedor tal como viaja del agent al hub.
type Container struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Image    string `json:"image"`
	State    string `json:"state"`  // "running", "exited", …
	Health   string `json:"health"` // "healthy", "unhealthy", "starting" o ""
	Restarts int    `json:"restarts"`
	// ExitCode es el de la última vez que terminó; StartedAt, la última vez
	// que arrancó (cero si nunca). Con los dos el hub ve un reinicio y su
	// causa.
	ExitCode  int       `json:"exit_code"`
	StartedAt time.Time `json:"started_at,omitzero"`
	// LastExitCode y LastExitAt son la última vez que el agent vio terminar
	// al contenedor (evento "die" de Docker); nil si no lo vio. A
	// diferencia de ExitCode, sobreviven a que el contenedor vuelva a
	// arrancar.
	LastExitCode *int      `json:"last_exit_code,omitempty"`
	LastExitAt   time.Time `json:"last_exit_at,omitzero"`
	// LastExitRequested es si esa salida la pidió alguien (un evento
	// "kill" antes del "die": docker stop, un restart, el apagado del
	// daemon) y no fue una caída.
	LastExitRequested bool `json:"last_exit_requested,omitempty"`
	// Error es por qué Docker no lo pudo arrancar (un puerto ocupado, un
	// montaje que no existe), y OOMKilled, que lo mató por falta de memoria.
	// Vacíos mientras corre.
	Error     string `json:"error,omitempty"`
	OOMKilled bool   `json:"oom_killed,omitempty"`
	// RestartPolicy es la política de reinicio ("no", "always",
	// "unless-stopped", "on-failure"); vacía si el agent es viejo.
	RestartPolicy string `json:"restart_policy,omitempty"`
	// Self es si el que contesta corre en este contenedor.
	Self   bool              `json:"self,omitempty"`
	Labels map[string]string `json:"labels"`
}

// ContainersResponse es el cuerpo de GET /v1/containers. Va envuelto en un
// objeto, no como lista suelta, para poder sumar campos sin romper al hub.
type ContainersResponse struct {
	Containers []Container `json:"containers"`
}

// ContainerSource da los contenedores del host. Lo implementa
// internal/docker; los tests pasan uno falso.
type ContainerSource interface {
	Containers(ctx context.Context) ([]Container, error)

	// Logs abre los logs de un contenedor. El error de apertura sale
	// enseguida (ErrContainerNotFound si no existe); las líneas, y un error
	// de lectura si lo hay, salen del iterador. Quien lo recibe tiene que
	// recorrerlo: al terminar el range, o al cortarlo, se cierra la lectura.
	// Cancelar ctx también la corta.
	Logs(ctx context.Context, id string, opts LogOptions) (iter.Seq2[LogLine, error], error)
}

// MinTokenLen es el largo mínimo del token. Con `openssl rand -hex 32` sale
// de 64.
const MinTokenLen = 32

// ErrWeakToken sale de NewHandler si el token es más corto que MinTokenLen.
var ErrWeakToken = errors.New("the agent token needs at least 32 characters (openssl rand -hex 32)")

// requestTimeout acota cuánto puede tardar Docker en contestar una petición.
const requestTimeout = 15 * time.Second

// NewHandler arma las rutas del agent. Todas exigen el token. src puede ser
// nil (un host sin Docker): /v1/containers da una lista vacía y los logs,
// 501. stacks puede ser nil (el agent corre sin --stacks-dir): las rutas de
// stacks contestan 501. sys puede ser nil (tests): /v1/system contesta 501.
func NewHandler(src ContainerSource, stacks StackSource, sys SystemSource, token string, logger *slog.Logger, opts ...HandlerOption) (http.Handler, error) {
	if len(token) < MinTokenLen {
		return nil, ErrWeakToken
	}
	var o handlerOptions
	for _, f := range opts {
		f(&o)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/journal", handleJournal(o.journal, logger.Error))
	mux.HandleFunc("GET /v1/containers", func(w http.ResponseWriter, r *http.Request) {
		if src == nil {
			writeJSON(w, http.StatusOK, ContainersResponse{Containers: []Container{}})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()

		cs, err := src.Containers(ctx)
		if err != nil {
			logger.Error("listing containers", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": i18n.T("could not read Docker", "no se pudo leer Docker")})
			return
		}
		if cs == nil {
			cs = []Container{} // "[]" y no "null" en el JSON
		}
		writeJSON(w, http.StatusOK, ContainersResponse{Containers: cs})
	})
	if src != nil {
		mux.HandleFunc("GET /v1/containers/{id}/logs", handleLogs(src, logger.Error))
	} else {
		mux.HandleFunc("GET /v1/containers/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotImplemented, ErrorBody{Error: i18n.T("the agent runs without Docker", "el agent corre sin Docker")})
		})
	}
	if sys != nil {
		mux.HandleFunc("GET /v1/system", handleSystem(sys))
	} else {
		mux.HandleFunc("GET /v1/system", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotImplemented, ErrorBody{Error: i18n.T("the agent has no collector", "el agent no tiene colector")})
		})
	}
	if stacks != nil {
		stackRoutes(mux, stacks, logger.Error)
	} else {
		mux.HandleFunc("/v1/stacks/", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotImplemented, ErrorBody{Error: i18n.T("the agent runs without --stacks-dir: it does not edit stacks", "el agent corre sin --stacks-dir: no edita stacks")})
		})
	}

	return requireToken(token, followLanguage(mux)), nil
}

// JournalSource lee el journal de systemd. Lo cumple *journal.Reader.
type JournalSource interface {
	Available() bool
	Read(ctx context.Context, units []string, n int, after string) (journal.Page, error)
}

// HandlerOption agrega a NewHandler lo que no todos los agents tienen.
type HandlerOption func(*handlerOptions)

type handlerOptions struct {
	journal JournalSource
}

// WithJournal sirve GET /v1/journal.
func WithJournal(j JournalSource) HandlerOption {
	return func(o *handlerOptions) { o.journal = j }
}

// handleJournal atiende GET /v1/journal?unit=a&unit=b&n=200&after=<cursor>:
// las líneas del journal de esas unidades (ver journal.Reader.Read). Sin
// journalctl, 501.
func handleJournal(j JournalSource, logErr func(string, ...any)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if j == nil || !j.Available() {
			writeJSON(w, http.StatusNotImplemented, ErrorBody{Error: i18n.T("this agent cannot read the journal (journalctl was not found)", "este agent no puede leer el journal (no encontró journalctl)")})
			return
		}
		q := r.URL.Query()
		units := q["unit"]
		for _, u := range units {
			if !journal.ValidUnit(u) {
				writeJSON(w, http.StatusBadRequest, ErrorBody{Error: i18n.T("invalid unit", "unidad inválida")})
				return
			}
		}
		if len(units) == 0 || len(units) > 4 {
			writeJSON(w, http.StatusBadRequest, ErrorBody{Error: i18n.T("between 1 and 4 units are required", "hacen falta entre 1 y 4 unidades")})
			return
		}
		n, _ := strconv.Atoi(q.Get("n"))
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		p, err := j.Read(ctx, units, n, q.Get("after"))
		if err != nil {
			logErr("reading the journal", "units", units, "err", err)
			writeJSON(w, http.StatusBadGateway, ErrorBody{Error: err.Error()})
			return
		}
		if p.Entries == nil {
			p.Entries = []journal.Entry{}
		}
		writeJSON(w, http.StatusOK, p)
	}
}

// followLanguage pone el idioma del hub que pide: los errores que llegan a
// la pantalla y los avisos del vigía salen en el mismo que la interfaz. Va
// después del token, así solo el hub lo cambia.
func followLanguage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i18n.Set(i18n.Lang(r.Header.Get("Accept-Language")))
		next.ServeHTTP(w, r)
	})
}

// requireToken exige "Authorization: Bearer <token>".
//
// Compara los hashes y no los tokens: ConstantTimeCompare tarda lo mismo
// para dos cadenas del mismo largo, pero sale enseguida si los largos
// difieren, y eso diría el largo del token. Los hashes miden siempre 32 bytes.
func requireToken(token string, next http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		gotHash := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(gotHash[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": i18n.T("invalid token", "token inválido")})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v) // si el cliente se fue, no hay a quién avisarle
}
