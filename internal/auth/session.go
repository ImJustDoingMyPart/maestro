package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// CookieName es el nombre de la cookie de sesión.
const CookieName = "maestro_session"

const (
	// SessionTTL es cuánto dura una sesión como mucho.
	SessionTTL = 30 * 24 * time.Hour
	// SessionIdle es cuánto dura sin usarse.
	SessionIdle = 7 * 24 * time.Hour
	// ConfirmTTL es cuánto vale haber escrito la contraseña para lo que la
	// pide de nuevo (RequireConfirmed).
	ConfirmTTL = 15 * time.Minute
	// touchEvery es cada cuánto se anota el uso de una sesión: anotarlo en
	// cada pedido sería una escritura a disco por pedido.
	touchEvery = time.Hour
)

// maxHashing es cuántas contraseñas se verifican a la vez: cada argon2id
// ocupa 64 MiB, y sin tope unos cientos de logins juntos agotan la memoria.
const maxHashing = 2

// ErrBadCredentials sale de Login si el usuario no existe o la contraseña no
// coincide. No distingue los dos casos a propósito.
var ErrBadCredentials = i18n.NewError("wrong username or password", "usuario o contraseña incorrectos")

// dummyHash se verifica cuando el usuario no existe, para que esa respuesta
// tarde lo mismo que la de una contraseña incorrecta y el tiempo no diga qué
// usuarios hay.
//
// Se calcula la primera vez que hace falta (sync.OnceValue, el LazyLock de
// Rust): al arrancar le costaba 64 MiB a cualquier comando.
var dummyHash = sync.OnceValue(func() string {
	h, err := HashPassword("contraseña-que-nadie-usa")
	if err != nil {
		panic(err)
	}
	return h
})

// Sessions maneja login, logout y la cookie.
type Sessions struct {
	store  *store.Store
	secure bool // cookie Secure: false solo en --dev, sin HTTPS
	logger *slog.Logger
	now    func() time.Time
	// hashing es un semáforo: mandar ocupa un lugar y recibir lo libera.
	hashing chan struct{}
}

// NewSessions crea el manejador. secure debe ser true salvo en desarrollo
// local por HTTP.
func NewSessions(st *store.Store, secure bool, logger *slog.Logger) *Sessions {
	return &Sessions{store: st, secure: secure, logger: logger, now: time.Now, hashing: make(chan struct{}, maxHashing)}
}

// verify es VerifyPassword con el tope de maxHashing a la vez. El que
// espera deja de esperar si se cancela ctx (el cliente se fue).
func (s *Sessions) verify(ctx context.Context, password, hash string) (bool, error) {
	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	defer func() { <-s.hashing }()
	return VerifyPassword(password, hash)
}

// hash es HashPassword con el mismo tope.
func (s *Sessions) hash(ctx context.Context, password string) (string, error) {
	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-s.hashing }()
	return HashPassword(password)
}

// Login verifica las credenciales y, si están bien, crea la sesión y pone la
// cookie en w.
func (s *Sessions) Login(ctx context.Context, w http.ResponseWriter, username, password string) error {
	u, err := s.store.UserByName(ctx, username)
	hash := u.PasswordHash
	if errors.Is(err, store.ErrNotFound) {
		hash = dummyHash()
	} else if err != nil {
		return err
	}

	ok, err := s.verify(ctx, password, hash)
	if err != nil {
		return err
	}
	if !ok || u.ID == 0 {
		return ErrBadCredentials
	}

	token, tokenHash, err := newToken()
	if err != nil {
		return err
	}
	now := s.now()
	if err := s.store.CreateSession(ctx, tokenHash, u.ID, now, now.Add(SessionTTL)); err != nil {
		return err
	}
	// Barrer las vencidas al entrar alcanza: los logins son pocos.
	if _, err := s.store.DeleteExpiredSessions(ctx, now, now.Add(-SessionIdle)); err != nil {
		s.logger.Warn("deleting expired sessions", "err", err)
	}

	http.SetCookie(w, s.cookie(token, int(SessionTTL.Seconds())))
	return nil
}

// MinPasswordLen es el largo mínimo de una contraseña.
const MinPasswordLen = 12

// Errores de Setup.
var (
	ErrSetupDone    = i18n.NewError("there is already a user: sign in with it", "ya hay un usuario: entrá con él")
	ErrWeakPassword = i18n.NewError(
		fmt.Sprintf("the password needs at least %d characters", MinPasswordLen),
		fmt.Sprintf("la contraseña tiene que tener al menos %d caracteres", MinPasswordLen))
	ErrBadUsername = i18n.NewError("the username cannot be empty, contain spaces or exceed 64 characters", "el usuario no puede estar vacío, tener espacios ni pasar de 64 caracteres")
)

// Setup crea el primer usuario y entra con él. Solo funciona mientras no
// haya ningún usuario: después devuelve ErrSetupDone.
func (s *Sessions) Setup(ctx context.Context, w http.ResponseWriter, username, password string) error {
	if username == "" || len(username) > 64 || strings.ContainsFunc(username, unicode.IsSpace) {
		return ErrBadUsername
	}
	if utf8.RuneCountInString(password) < MinPasswordLen {
		return ErrWeakPassword
	}
	// Barato antes del hash (argon2id tarda): si ya hay usuario, ni se
	// calcula. CreateFirstUser lo vuelve a mirar de forma atómica.
	if has, err := s.store.HasUsers(ctx); err != nil {
		return err
	} else if has {
		return ErrSetupDone
	}
	hash, err := s.hash(ctx, password)
	if err != nil {
		return err
	}
	if err := s.store.CreateFirstUser(ctx, username, hash, s.now()); errors.Is(err, store.ErrUsersExist) {
		return ErrSetupDone
	} else if err != nil {
		return err
	}
	return s.Login(ctx, w, username, password)
}

// NeedsSetup dice si todavía no hay ningún usuario.
func (s *Sessions) NeedsSetup(ctx context.Context) (bool, error) {
	has, err := s.store.HasUsers(ctx)
	return !has, err
}

// Logout borra la sesión de la petición y la cookie.
func (s *Sessions) Logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := s.store.DeleteSession(r.Context(), hashToken(c.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, s.cookie("", -1))
	return nil
}

type sessionKey struct{}

// UserFrom devuelve el usuario que RequireLogin puso en el contexto.
func UserFrom(ctx context.Context) (store.User, bool) {
	ses, ok := ctx.Value(sessionKey{}).(store.Session)
	return ses.User, ok
}

// Confirmed dice si la contraseña se escribió hace menos de ConfirmTTL. ctx
// es el de un pedido que pasó por RequireLogin.
func (s *Sessions) Confirmed(ctx context.Context) bool {
	ses, ok := ctx.Value(sessionKey{}).(store.Session)
	return ok && s.now().Sub(ses.ConfirmedAt) < ConfirmTTL
}

// Confirm verifica de nuevo la contraseña del usuario de la sesión y la
// deja confirmada. Devuelve ErrBadCredentials si no coincide.
func (s *Sessions) Confirm(r *http.Request, password string) error {
	ses, ok := r.Context().Value(sessionKey{}).(store.Session)
	c, err := r.Cookie(CookieName)
	if !ok || err != nil {
		return ErrBadCredentials
	}
	if ok, err := s.verify(r.Context(), password, ses.PasswordHash); err != nil {
		return err
	} else if !ok {
		return ErrBadCredentials
	}
	return s.store.ConfirmSession(r.Context(), hashToken(c.Value), s.now())
}

// RequireLogin deja pasar solo peticiones con una sesión vigente. Al resto
// las manda a /login con un redirect (la aplicación, que pide con fetch, ve
// que terminó en /login y va ahí).
func (s *Sessions) RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ses, err := s.fromRequest(r)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				s.logger.Error("reading session", "err", err)
				http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, ses)))
	})
}

// LoggedIn dice si la petición trae una sesión vigente.
func (s *Sessions) LoggedIn(r *http.Request) bool {
	_, err := s.fromRequest(r)
	return err == nil
}

func (s *Sessions) fromRequest(r *http.Request) (store.Session, error) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return store.Session{}, store.ErrNotFound
	}
	now, hash := s.now(), hashToken(c.Value)
	ses, err := s.store.Session(r.Context(), hash, now, now.Add(-SessionIdle))
	if err == nil && now.Sub(ses.LastSeen) >= touchEvery {
		if err := s.store.TouchSession(r.Context(), hash, now); err != nil {
			s.logger.Warn("saving the session's last use", "err", err)
		}
	}
	return ses, err
}

func (s *Sessions) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true, // JavaScript no la puede leer
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// newToken genera 32 bytes aleatorios: el token va en la cookie y su hash
// en la base.
func newToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
