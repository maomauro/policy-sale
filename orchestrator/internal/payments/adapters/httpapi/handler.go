// Package httpapi recibe los avisos (webhooks) de la pasarela de pagos.
package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

const (
	// SignatureHeader lleva el HMAC-SHA256, en hexadecimal, del cuerpo crudo.
	SignatureHeader = "X-Signature"

	maxBody  = 1 << 20
	maxField = 255
)

// Processor es lo que el handler necesita del orquestador de órdenes.
type Processor interface {
	ProcessPaymentEvent(ctx context.Context, ev paymentsapp.Event, correlationID string) (paymentsapp.EventResult, error)
}

// Handler atiende POST /webhooks/payments.
type Handler struct {
	processor Processor
	secrets   [][]byte
	log       *slog.Logger
}

// New crea el handler. current es el secreto vigente y previous, si no está vacío,
// el anterior: durante una rotación se aceptan los dos (Secretos y configuración).
func New(processor Processor, current, previous string, log *slog.Logger) *Handler {
	h := &Handler{processor: processor, log: log}
	if current != "" {
		h.secrets = append(h.secrets, []byte(current))
	}
	if previous != "" {
		h.secrets = append(h.secrets, []byte(previous))
	}
	return h
}

// Register añade la ruta al mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /webhooks/payments", h.receive)
}

// body es el cuerpo del aviso. Los campos desconocidos se ignoran: la pasarela es un
// tercero y puede agregar campos sin avisar.
type body struct {
	EventID    string `json:"eventId"`
	PaymentID  string `json:"paymentId"`
	OrderID    string `json:"orderId"`
	Status     string `json:"status"`
	OccurredAt string `json:"occurredAt"`
}

type response struct {
	Result string `json:"result"`
}

func (h *Handler) receive(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "no se pudo leer el cuerpo")
		return
	}
	// La firma se valida antes de leer el contenido: un aviso sin firma válida no se interpreta.
	if !h.validSignature(raw, r.Header.Get(SignatureHeader)) {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "INVALID_SIGNATURE", "la firma del aviso falta o no es válida")
		return
	}

	var b body
	if err := json.Unmarshal(raw, &b); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "el cuerpo no es un JSON válido")
		return
	}
	ev, detail := parse(b)
	if detail != "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", detail)
		return
	}

	corr := httpx.CorrelationID(r)
	result, err := h.processor.ProcessPaymentEvent(r.Context(), ev, corr)
	if err != nil {
		// 5xx para que la pasarela reintente: el aviso no quedó guardado.
		h.log.Error("no se pudo guardar el aviso de pago", "eventId", ev.EventID, "orderId", ev.OrderID, "error", err, "correlationId", corr)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno; reintenta el aviso")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response{Result: label(result)})
}

// label traduce el resultado interno a lo que se le responde a la pasarela.
func label(r paymentsapp.EventResult) string {
	switch r {
	case paymentsapp.EventPending:
		return "PENDING"
	case paymentsapp.EventDuplicate:
		return "DUPLICATE"
	}
	return "REGISTERED"
}

func (h *Handler) validSignature(raw []byte, header string) bool {
	given, err := hex.DecodeString(header)
	if err != nil || len(given) != sha256.Size {
		return false
	}
	ok := false
	for _, secret := range h.secrets {
		mac := hmac.New(sha256.New, secret)
		mac.Write(raw)
		// Se prueban todos los secretos sin cortar al primero que coincide.
		if hmac.Equal(mac.Sum(nil), given) {
			ok = true
		}
	}
	return ok
}

// parse valida el cuerpo y devuelve el aviso, o el primer problema. Los errores
// nunca repiten los valores recibidos.
func parse(b body) (paymentsapp.Event, string) {
	for name, v := range map[string]string{"eventId": b.EventID, "paymentId": b.PaymentID, "orderId": b.OrderID} {
		if v == "" || len(v) > maxField {
			return paymentsapp.Event{}, name + " es obligatorio y tiene hasta 255 caracteres"
		}
	}
	if b.Status != "APPROVED" && b.Status != "REJECTED" {
		return paymentsapp.Event{}, "status debe ser APPROVED o REJECTED"
	}
	at, err := time.Parse(time.RFC3339, b.OccurredAt)
	if err != nil {
		return paymentsapp.Event{}, "occurredAt debe ser una fecha RFC 3339"
	}
	return paymentsapp.Event{
		EventID: b.EventID, PaymentID: b.PaymentID, OrderID: b.OrderID, Status: b.Status, OccurredAt: at,
	}, ""
}
