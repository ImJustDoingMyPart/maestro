package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"iter"
	"net/http"
	"regexp"
	"time"
)

// Nombres lógicos de los archivos de un stack que se pueden editar. Son
// lógicos porque el compose puede llamarse compose.yml, compose.yaml o
// docker-compose.yml: el agent sabe cuál es.
const (
	FileCompose = "compose"
	FileEnv     = "env"
)

// StackFile es un archivo de un stack con su contenido.
type StackFile struct {
	Name    string `json:"name"`    // FileCompose o FileEnv
	Path    string `json:"path"`    // ruta en el host
	Exists  bool   `json:"exists"`  // el .env puede no existir
	Content string `json:"content"` // vacío si no existe
	// Hash identifica el contenido leído ("sha256:<hex>"; vacío si no
	// existe). Una escritura lo tiene que mandar de vuelta: si el archivo
	// cambió en el medio, no coincide y la escritura se rechaza.
	Hash string `json:"hash"`
}

// ContentHash es el Hash de un contenido.
func ContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// StackFiles es el cuerpo de GET /v1/stacks/{project}/files.
type StackFiles struct {
	Project string      `json:"project"`
	Dir     string      `json:"dir"` // carpeta del proyecto
	Files   []StackFile `json:"files"`
	// Busy dice si hay una acción corriendo sobre el stack.
	Busy bool `json:"busy"`
}

// StackInfo es un stack de la carpeta de stacks, corra o no.
type StackInfo struct {
	Project  string         `json:"project"`
	Dir      string         `json:"dir"`
	Services []StackService `json:"services"`
	// Err dice por qué no se pudo leer el compose (no pasa docker compose
	// config); entonces Services está vacío.
	Err string `json:"error,omitempty"`
}

// StackService es un servicio del compose con sus labels (sin
// interpolar), para que un stack bajado conserve su nombre, grupo e ícono.
type StackService struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
}

// StacksResponse es el cuerpo de GET /v1/stacks.
type StacksResponse struct {
	Stacks []StackInfo `json:"stacks"`
}

// StackLister lista los stacks de la carpeta. Lo cumple *stacks.Manager;
// es aparte de StackSource para no obligar a los dobles de los tests.
type StackLister interface {
	List(ctx context.Context) ([]StackInfo, error)
}

// WriteRequest es el cuerpo de PUT /v1/stacks/{project}/files/{name} y de
// POST /v1/stacks/{project}/files/{name}/check.
type WriteRequest struct {
	Content string `json:"content"`
	Hash    string `json:"hash"` // el Hash que se leyó; no hace falta en /check
}

// CheckResult es la respuesta de /check: el diff contra lo que hay en el
// disco, sin escribir nada. Diff vacío: no hay cambios. Warnings son los
// avisos de `docker compose config` cuando el archivo pasa igual (una
// variable que no está definida y queda vacía, un atributo obsoleto): el
// archivo se puede guardar, pero quien edita tiene que verlos.
type CheckResult struct {
	Diff     string   `json:"diff"`
	Warnings []string `json:"warnings,omitempty"`
}

// WriteResult es la respuesta de una escritura.
type WriteResult struct {
	Hash string `json:"hash"` // el del contenido nuevo
	Diff string `json:"diff"` // vacío si el contenido era el mismo
	// Commit es el hash corto del commit; vacío si no se commiteó.
	Commit string `json:"commit,omitempty"`
	// Notice explica por qué no hubo commit, si no lo hubo y era de
	// esperar que lo hubiera (la carpeta no es un repo, el archivo está
	// ignorado, git falló).
	Notice string `json:"notice,omitempty"`
}

// Acciones de compose que acepta POST /v1/stacks/{project}/{action}.
const (
	ActionUp      = "up" // up -d
	ActionDown    = "down"
	ActionRestart = "restart"
	ActionPull    = "pull"
)

// ValidAction dice si a es una de las acciones aceptadas.
func ValidAction(a string) bool {
	switch a {
	case ActionUp, ActionDown, ActionRestart, ActionPull:
		return true
	}
	return false
}

// ActionEvent es un renglón del stream de una acción, en NDJSON. Mientras el
// comando corre llegan líneas (Stream y Line); el último evento lleva Exit,
// y Error si el comando ni siquiera pudo correr.
type ActionEvent struct {
	TS     time.Time `json:"ts"`
	Stream string    `json:"stream,omitempty"` // "stdout" o "stderr"
	Line   string    `json:"line,omitempty"`
	Exit   *int      `json:"exit,omitempty"`
	Error  string    `json:"error,omitempty"`
}

// StackSource maneja los stacks de compose del host. Lo implementa
// internal/stacks; los tests pasan uno falso.
type StackSource interface {
	Files(ctx context.Context, project string) (StackFiles, error)
	Check(ctx context.Context, project, name string, content []byte) (CheckResult, error)
	Write(ctx context.Context, project, name string, content []byte, hash string) (WriteResult, error)

	// Action arranca docker compose <action> sobre el proyecto. Los errores
	// de antes de arrancar (ErrStackNotFound, ErrBusy, ErrBadAction) salen
	// enseguida; la salida sale del iterador, que termina con el evento de
	// Exit. Cortar el range no corta el comando: sigue hasta el final, con
	// la salida al log del agent, porque un up a medias deja el stack roto.
	Action(ctx context.Context, project, action string) (iter.Seq[ActionEvent], error)
}

// Errores de StackSource que el handler traduce a un código HTTP.
var (
	ErrStackNotFound = i18n.NewError("the stack does not exist", "el stack no existe")                                           // 404
	ErrBadFile       = i18n.NewError("only the compose file and .env can be edited", "solo se editan el compose y el .env")      // 404
	ErrConflict      = i18n.NewError("the file changed since it was read", "el archivo cambió desde que se leyó")                // 409
	ErrBusy          = i18n.NewError("another operation is in progress on the stack", "hay otra operación en curso en el stack") // 409
	ErrOutsideRoot   = i18n.NewError("the file is outside --stacks-dir", "el archivo está fuera de --stacks-dir")                // 403
	ErrBadAction     = i18n.NewError("unknown action", "acción desconocida")                                                     // 404
)

// InvalidError es un archivo que no pasa `docker compose config`. Output es
// lo que dijo compose.
type InvalidError struct {
	Output string
}

func (e *InvalidError) Error() string {
	return i18n.T("docker compose config failed: ", "docker compose config falló: ") + e.Output
}

// ErrorBody es el cuerpo de un error del agent. Output solo viene con un
// 422 (archivo inválido).
type ErrorBody struct {
	Error  string `json:"error"`
	Output string `json:"output,omitempty"`
}

// projectRe es la regla de compose para nombres de proyecto: minúsculas,
// dígitos, "-" y "_", empezando por letra o dígito. Además deja afuera
// "/" y "..".
var projectRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ValidProject dice si p es un nombre de proyecto de compose válido.
func ValidProject(p string) bool { return len(p) <= 128 && projectRe.MatchString(p) }

// maxFileSize acota lo que se acepta para escribir: un compose de 1 MiB ya
// es raro.
const maxFileSize = 1 << 20

func stackRoutes(mux *http.ServeMux, st StackSource, logErr func(msg string, args ...any)) {
	if l, ok := st.(StackLister); ok {
		mux.HandleFunc("GET /v1/stacks", func(w http.ResponseWriter, r *http.Request) {
			list, err := l.List(r.Context())
			if err != nil {
				logErr("listing stacks", "err", err)
				writeJSON(w, http.StatusBadGateway, ErrorBody{Error: i18n.T("could not read the stacks folder", "no se pudo leer la carpeta de stacks")})
				return
			}
			if list == nil {
				list = []StackInfo{}
			}
			writeJSON(w, http.StatusOK, StacksResponse{Stacks: list})
		})
	}
	// project valida el nombre y escribe el 400 si no sirve.
	project := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		p := r.PathValue("project")
		if !ValidProject(p) {
			writeJSON(w, http.StatusBadRequest, ErrorBody{Error: i18n.T("invalid project name", "nombre de proyecto inválido")})
			return "", false
		}
		return p, true
	}
	readBody := func(w http.ResponseWriter, r *http.Request) (WriteRequest, bool) {
		var req WriteRequest
		r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+4<<10) // el JSON escapa un poco más
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, ErrorBody{Error: i18n.T("invalid body: ", "cuerpo inválido: ") + err.Error()})
			return req, false
		}
		if len(req.Content) > maxFileSize {
			writeJSON(w, http.StatusRequestEntityTooLarge, ErrorBody{Error: i18n.T("the file is larger than 1 MiB", "el archivo pasa de 1 MiB")})
			return req, false
		}
		return req, true
	}

	mux.HandleFunc("GET /v1/stacks/{project}/files", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		files, err := st.Files(r.Context(), p)
		if err != nil {
			stackError(w, err, logErr, "reading stack", p)
			return
		}
		writeJSON(w, http.StatusOK, files)
	})
	mux.HandleFunc("POST /v1/stacks/{project}/files/{name}/check", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		req, ok := readBody(w, r)
		if !ok {
			return
		}
		res, err := st.Check(r.Context(), p, r.PathValue("name"), []byte(req.Content))
		if err != nil {
			stackError(w, err, logErr, "validating file", p)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("PUT /v1/stacks/{project}/files/{name}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		req, ok := readBody(w, r)
		if !ok {
			return
		}
		res, err := st.Write(r.Context(), p, r.PathValue("name"), []byte(req.Content), req.Hash)
		if err != nil {
			stackError(w, err, logErr, "writing file", p)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/stacks/{project}/{action}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		action := r.PathValue("action")
		if !ValidAction(action) {
			stackError(w, ErrBadAction, logErr, "action", p)
			return
		}
		events, err := st.Action(r.Context(), p, action)
		if err != nil {
			stackError(w, err, logErr, action, p)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		rc := http.NewResponseController(w)
		enc := json.NewEncoder(w)
		// La salida de compose es poca: un Flush por evento.
		for ev := range events {
			if enc.Encode(ev) != nil || rc.Flush() != nil {
				return // el hub se fue; el comando sigue solo
			}
		}
	})
}

// stackError traduce un error de StackSource. Los conocidos dicen qué pasó;
// el resto queda en el log del agent y al hub le llega un mensaje genérico.
func stackError(w http.ResponseWriter, err error, logErr func(msg string, args ...any), what, project string) {
	var inv *InvalidError
	switch {
	case errors.As(err, &inv):
		writeJSON(w, http.StatusUnprocessableEntity, ErrorBody{Error: i18n.T("docker compose config failed", "docker compose config falló"), Output: inv.Output})
	case errors.Is(err, ErrStackNotFound), errors.Is(err, ErrBadFile), errors.Is(err, ErrBadAction):
		writeJSON(w, http.StatusNotFound, ErrorBody{Error: err.Error()})
	case errors.Is(err, ErrConflict), errors.Is(err, ErrBusy):
		writeJSON(w, http.StatusConflict, ErrorBody{Error: err.Error()})
	case errors.Is(err, ErrOutsideRoot):
		writeJSON(w, http.StatusForbidden, ErrorBody{Error: err.Error()})
	default:
		logErr(what, "project", project, "err", err)
		writeJSON(w, http.StatusInternalServerError, ErrorBody{Error: what + i18n.T(": internal error (see the agent log)", ": error interno (ver el log del agent)")})
	}
}
