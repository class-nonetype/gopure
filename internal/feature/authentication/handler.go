package authentication

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/class-nonetype/gopure/internal/httpx"
)

const (
	sessionCookie     = "session"
	minPasswordLength = 8
	maxPasswordLength = 128
	maxEmailLength    = 254
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,30}$`)

type Handler struct {
	service      *Service
	secureCookie bool // en producción la cookie solo viaja por https
}

func NewHandler(service *Service, secureCookie bool) *Handler {
	return &Handler{service: service, secureCookie: secureCookie}
}

func (h *Handler) SignUp(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	email := normalizeEmail(req.Email)

	// juntamos todos los errores para devolverlos de una, no de a uno
	errs := map[string]string{}
	if !usernamePattern.MatchString(username) {
		errs["username"] = "must be 3 to 30 characters: lowercase letters, numbers or underscores"
	}
	if !isEmail(email) {
		errs["email"] = "must be a valid email address"
	}
	// contamos caracteres y no bytes, porque una ñ o un emoji ocupan más de un byte
	if n := utf8.RuneCountInString(req.Password); n < minPasswordLength || n > maxPasswordLength {
		errs["password"] = fmt.Sprintf("must be between %d and %d characters", minPasswordLength, maxPasswordLength)
	}
	if len(errs) > 0 {
		return httpx.Invalid(errs)
	}

	user, err := h.service.SignUp(r.Context(), username, email, req.Password)
	switch {
	case errors.Is(err, ErrEmailTaken):
		return httpx.Conflict(map[string]string{"email": "is already taken"})
	case errors.Is(err, ErrUsernameTaken):
		return httpx.Conflict(map[string]string{"username": "is already taken"})
	case err != nil:
		return err
	}

	// iniciamos sesión de una, así el front no tiene que hacer otra petición
	return h.startSession(w, r, user, http.StatusCreated)
}

func (h *Handler) SignIn(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}

	user, err := h.service.SignIn(r.Context(), normalizeEmail(req.Email), req.Password)
	// mismo mensaje si el email no existe o si la clave está mala, para no dar pistas
	if errors.Is(err, ErrInvalidCredentials) {
		return httpx.Unauthorized("invalid email or password")
	}
	if err != nil {
		return err
	}

	return h.startSession(w, r, user, http.StatusOK)
}

func (h *Handler) SignOut(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := h.service.SignOut(r.Context(), cookie.Value); err != nil {
			return err
		}
	}
	h.setCookie(w, "", time.Unix(0, 0)) // una cookie vencida = borrarla
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Me devuelve el usuario que dejó RequireUser en el context
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) error {
	user, ok := UserFrom(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	return httpx.WriteJSON(w, http.StatusOK, user)
}

// RequireUser protege una ruta: revisa la cookie, busca la sesión
// y deja el usuario en el context para el handler que sigue
func (h *Handler) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			httpx.WriteError(w, r, httpx.Unauthorized("authentication required"))
			return
		}

		user, err := h.service.Authenticate(r.Context(), cookie.Value)
		if errors.Is(err, ErrInvalidSession) {
			// la cookie está pero la sesión ya no: la borramos para que el navegador deje de mandarla
			h.setCookie(w, "", time.Unix(0, 0))
			httpx.WriteError(w, r, httpx.Unauthorized("session expired"))
			return
		}
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	})
}

type userKey struct{}

func UserFrom(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userKey{}).(User)
	return user, ok
}

// startSession crea la sesión, manda la cookie y responde con el usuario
func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, user User, status int) error {
	token, expiresAt, err := h.service.CreateSession(r.Context(), user.ID)
	if err != nil {
		return err
	}
	h.setCookie(w, token, expiresAt)
	return httpx.WriteJSON(w, status, user)
}

// HttpOnly: javascript no puede leerla, así un script inyectado no se roba la sesión.
// SameSite Lax: otros sitios no la mandan en un POST
func (h *Handler) setCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// lo de addr.Address == s es para rechazar cosas como "Juan <juan@mail.com>"
func isEmail(s string) bool {
	if len(s) > maxEmailLength {
		return false
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s
}
