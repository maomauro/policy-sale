// Package httpapi expone el inicio de sesión del operador y el control de acceso por token.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/operations/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

const (
	maxBody        = 4 << 10
	maxUsernameLen = 100
	maxPasswordLen = 1024
)

// Authenticator es lo que el handler necesita del servicio de sesión.
type Authenticator interface {
	Login(ctx context.Context, username, password string) (application.Session, error)
	Authenticate(token string) (domain.Claims, error)
}

// Operator es el operador autenticado de una solicitud.
type Operator struct {
	ID        string
	Username  string
	ExpiresAt time.Time
}

type ctxKey struct{}

// OperatorFrom devuelve el operador que Require dejó en el contexto de la solicitud.
func OperatorFrom(ctx context.Context) (Operator, bool) {
	op, ok := ctx.Value(ctxKey{}).(Operator)
	return op, ok
}

// Handler atiende POST /auth/login y GET /auth/session.
type Handler struct {
	auth Authenticator
	log  *slog.Logger
}

// New crea el handler.
func New(auth Authenticator, log *slog.Logger) *Handler { return &Handler{auth: auth, log: log} }

// Register añade las rutas al mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /auth/login", h.login)
	mux.Handle("GET /auth/session", h.Require(http.HandlerFunc(h.session)))
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	Operator  string    `json:"operator"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var body loginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	// El mensaje del decodificador puede citar lo recibido (la contraseña): no se devuelve.
	if err := dec.Decode(&body); err != nil ||
		strings.TrimSpace(body.Username) == "" || body.Password == "" ||
		len(body.Username) > maxUsernameLen || len(body.Password) > maxPasswordLen {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST",
			"se esperan username y password, con un largo razonable")
		return
	}

	session, err := h.auth.Login(r.Context(), body.Username, body.Password)
	var tooMany *application.TooManyAttemptsError
	switch {
	case err == nil:
		h.log.Info("inicio de sesión", "operator", session.Operator, "correlationId", httpx.CorrelationID(r))
		httpx.WriteJSON(w, http.StatusOK, loginResponse{Token: session.Token, ExpiresAt: session.ExpiresAt, Operator: session.Operator})
	case errors.Is(err, application.ErrInvalidCredentials):
		h.log.Warn("inicio de sesión rechazado", "username", strings.TrimSpace(body.Username), "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "usuario o contraseña incorrectos")
	case errors.As(err, &tooMany):
		w.Header().Set("Retry-After", strconv.Itoa(int(tooMany.RetryAfter.Seconds())+1))
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS",
			"demasiados intentos fallidos; espera antes de reintentar")
	default:
		h.log.Error("no se pudo iniciar la sesión", "error", err, "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno")
	}
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	op, _ := OperatorFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"operator": op.Username, "expiresAt": op.ExpiresAt})
}

// Require exige un token de sesión válido en la cabecera Authorization (Bearer) y deja al
// operador en el contexto. El operador sale del token firmado, nunca de una cabecera que
// envíe el cliente (ADR-0008).
func (h *Handler) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			unauthorized(w, r)
			return
		}
		claims, err := h.auth.Authenticate(token)
		if err != nil {
			unauthorized(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, Operator{ID: claims.OperatorID, Username: claims.Username, ExpiresAt: claims.ExpiresAt})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.WriteProblem(w, r, http.StatusUnauthorized, "INVALID_SESSION", "falta la sesión del operador, o venció o no es válida")
}
