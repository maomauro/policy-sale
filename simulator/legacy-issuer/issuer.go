// Package legacyissuer simula el emisor legado de pólizas.
package legacyissuer

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
	"github.com/maomauro/policy-sale/simulator/internal/httpx"
)

// Handler atiende /legacy-issuer/policies. Las pólizas viven en memoria.
type Handler struct {
	chaos *chaos.Store

	mu       sync.Mutex
	policies map[string]string // externalRef -> número de póliza
}

// New crea el emisor legado simulado.
func New(store *chaos.Store) *Handler {
	return &Handler{chaos: store, policies: map[string]string{}}
}

type createRequest struct {
	ExternalRef string `json:"externalRef"`
}

type policyResponse struct {
	PolicyNumber string `json:"policyNumber"`
}

// Register publica las rutas del emisor.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /legacy-issuer/policies", h.create)
	mux.HandleFunc("GET /legacy-issuer/policies", h.get)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.Decode(w, r, &req); err != nil || req.ExternalRef == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "externalRef es obligatorio")
		return
	}

	cfg := h.chaos.Get().Issuer
	switch cfg.Mode {
	case chaos.ModeDown:
		drop(w)
	case chaos.ModeTechnicalError:
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "ISSUER_TECHNICAL_ERROR",
			"el emisor legado tuvo una falla técnica")
	case chaos.ModeBusinessError:
		httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, "ISSUER_BUSINESS_ERROR",
			"el emisor legado rechazó la solicitud")
	case chaos.ModeTimeoutButIssued:
		// Emite, pero tarda más que el tiempo de espera de quien llama.
		number, isNew := h.issue(req.ExternalRef)
		if err := chaos.Sleep(r.Context(), msDuration(cfg.TimeoutMs)); err != nil {
			return
		}
		status := http.StatusOK
		if isNew {
			status = http.StatusCreated
		}
		httpx.WriteJSON(w, status, policyResponse{PolicyNumber: number})
	default:
		number, isNew := h.issue(req.ExternalRef)
		status := http.StatusOK
		if isNew {
			status = http.StatusCreated
		}
		httpx.WriteJSON(w, status, policyResponse{PolicyNumber: number})
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if h.chaos.Get().Issuer.Mode == chaos.ModeDown {
		drop(w)
		return
	}
	ref := r.URL.Query().Get("externalRef")
	if ref == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "externalRef es obligatorio")
		return
	}
	h.mu.Lock()
	number, ok := h.policies[ref]
	h.mu.Unlock()
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "POLICY_NOT_FOUND", "no hay póliza para esa externalRef")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, policyResponse{PolicyNumber: number})
}

// issue emite la póliza una sola vez por externalRef; las repeticiones devuelven la misma.
func (h *Handler) issue(ref string) (number string, isNew bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n, ok := h.policies[ref]; ok {
		return n, false
	}
	n := strings.ToUpper(httpx.StableID("pol-", ref))
	h.policies[ref] = n
	return n, true
}

// drop corta la conexión sin responder, como un servidor caído.
func drop(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			_ = conn.Close()
			return
		}
	}
	w.WriteHeader(http.StatusServiceUnavailable)
}

func msDuration(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }
