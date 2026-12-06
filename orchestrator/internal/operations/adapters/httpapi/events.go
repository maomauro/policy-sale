package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	operationsapp "github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

// EventName es el tipo del evento SSE que avisa de un cambio de orden.
const EventName = "order.changed"

// retryHint es lo que el navegador espera antes de reconectarse si se corta el flujo.
const retryHint = 3 * time.Second

// Stream es de donde el handler toma los avisos (lo implementa operationsapp.Hub).
type Stream interface {
	Subscribe() (*operationsapp.Subscription, error)
}

// EventsHandler sirve el flujo en vivo de la consola (ADR-0010).
type EventsHandler struct {
	stream    Stream
	require   func(http.Handler) http.Handler
	heartbeat time.Duration
	log       *slog.Logger
}

// NewEvents crea el handler. heartbeat es cada cuánto se envía una línea de vida para que los
// proxies no corten una conexión sin tráfico; require es Handler.Require, que exige la sesión.
func NewEvents(stream Stream, require func(http.Handler) http.Handler, heartbeat time.Duration, log *slog.Logger) *EventsHandler {
	return &EventsHandler{stream: stream, require: require, heartbeat: heartbeat, log: log}
}

// Register añade GET /events al mux.
func (h *EventsHandler) Register(mux *http.ServeMux) {
	mux.Handle("GET /events", h.require(http.HandlerFunc(h.serve)))
}

// serve mantiene abierta la conexión hasta que la consola se va, el token vence o el hub la
// desconecta. La consola no envía nada por este canal.
func (h *EventsHandler) serve(w http.ResponseWriter, r *http.Request) {
	op, _ := OperatorFrom(r.Context())

	sub, err := h.stream.Subscribe()
	if err != nil {
		if errors.Is(err, operationsapp.ErrTooManyStreams) {
			w.Header().Set("Retry-After", "5")
			httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "TOO_MANY_STREAMS", "hay demasiadas consolas conectadas; reintenta en unos segundos")
			return
		}
		h.log.Error("no se pudo abrir el flujo", "error", err, "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno")
		return
	}
	defer sub.Close()

	// El servidor fija un plazo de escritura para las respuestas normales; el flujo es de larga
	// duración, así que se quita. Con un ResponseWriter que no lo soporta (pruebas) se ignora.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-cache")
	hd.Set("X-Accel-Buffering", "no") // nginx: no acumular la respuesta
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintf(w, "retry: %d\n\n", retryHint.Milliseconds()); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		return
	}

	// El flujo no sobrevive al token: al vencer, se cierra y la consola se reconecta con su
	// sesión; si ya venció, recibe 401 y vuelve al login (ADR-0008).
	expiry := time.NewTimer(time.Until(op.ExpiresAt))
	defer expiry.Stop()
	beat := time.NewTicker(h.heartbeat)
	defer beat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-expiry.C:
			return
		case <-beat.C:
			if _, err := fmt.Fprint(w, ": vivo\n\n"); err != nil {
				return
			}
		case change, ok := <-sub.C:
			if !ok {
				return // el hub nos desconectó
			}
			data, err := json.Marshal(change)
			if err != nil {
				h.log.Error("no se pudo serializar el aviso", "error", err)
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", EventName, data); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
