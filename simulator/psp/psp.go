// Package psp simula la pasarela de pagos y sus webhooks.
package psp

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
	"github.com/maomauro/policy-sale/simulator/internal/httpx"
)

// amountFormat admite solo decimales en texto con hasta dos decimales.
var amountFormat = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

// StatusPending es el estado de un pago recién creado.
const StatusPending = "PENDING"

type payment struct {
	paymentID string
	orderID   string
	status    string
}

// Handler atiende /psp/payments. Los pagos viven en memoria.
type Handler struct {
	chaos    *chaos.Store
	notifier *Notifier

	mu       sync.Mutex
	payments map[string]*payment // orderId -> pago
}

// New crea la pasarela simulada.
func New(store *chaos.Store, n *Notifier) *Handler {
	return &Handler{chaos: store, notifier: n, payments: map[string]*payment{}}
}

type createRequest struct {
	OrderID  string `json:"orderId"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type paymentResponse struct {
	PaymentID string `json:"paymentId"`
	OrderID   string `json:"orderId"`
	Status    string `json:"status"`
}

// Register publica las rutas de la pasarela.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /psp/payments", h.create)
	mux.HandleFunc("GET /psp/payments", h.get)
}

// create trata el orderId como clave de idempotencia: la misma referencia
// devuelve el mismo pago y no dispara un segundo webhook.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	amount, err := strconv.ParseFloat(req.Amount, 64)
	if req.OrderID == "" || req.Currency == "" || !amountFormat.MatchString(req.Amount) || err != nil || amount <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST",
			"orderId y currency son obligatorios y amount debe ser un decimal en texto, mayor que cero y con hasta dos decimales")
		return
	}

	cfg := h.chaos.Get().PSP
	h.mu.Lock()
	p, exists := h.payments[req.OrderID]
	if !exists {
		p = &payment{
			paymentID: httpx.StableID("pay-", req.OrderID),
			orderID:   req.OrderID,
			status:    StatusPending,
		}
		h.payments[req.OrderID] = p
	}
	resp := paymentResponse{PaymentID: p.paymentID, OrderID: p.orderID, Status: p.status}
	h.mu.Unlock()

	if !exists {
		corr := httpx.CorrelationID(r)
		if cfg.WebhookBeforeResponse {
			// El webhook llega antes de que el orquestador reciba el 202.
			h.settleAndNotify(context.WithoutCancel(r.Context()), req.OrderID, cfg, corr)
		} else {
			delay := time.Duration(cfg.WebhookDelayMs) * time.Millisecond
			time.AfterFunc(delay, func() {
				h.settleAndNotify(context.Background(), req.OrderID, cfg, corr)
			})
		}
	}
	httpx.WriteJSON(w, http.StatusAccepted, resp)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	orderID := r.URL.Query().Get("orderId")
	if orderID == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "orderId es obligatorio")
		return
	}
	h.mu.Lock()
	p, ok := h.payments[orderID]
	var resp paymentResponse
	if ok {
		resp = paymentResponse{PaymentID: p.paymentID, OrderID: p.orderID, Status: p.status}
	}
	h.mu.Unlock()
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "PAYMENT_NOT_FOUND", "no hay pago para ese orderId")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// settleAndNotify decide el pago y envía su webhook; con duplicateRate lo envía dos veces
// con el mismo eventId.
func (h *Handler) settleAndNotify(ctx context.Context, orderID string, cfg chaos.PSP, corr string) {
	h.mu.Lock()
	p := h.payments[orderID]
	p.status = cfg.Outcome
	ev := Event{
		EventID:    httpx.RandomHex(8),
		PaymentID:  p.paymentID,
		OrderID:    p.orderID,
		Status:     cfg.Outcome,
		OccurredAt: time.Now().UTC().Format(time.RFC3339),
	}
	h.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if chaos.Hit(cfg.InvalidRate) {
		// Un solo intento, sin duplicado: el pago ya quedó decidido aquí y el orquestador lo
		// recupera con la reconciliación.
		if err := h.notifier.SendInvalid(ctx, ev, corr); err != nil {
			h.notifier.Log.Warn("webhook con formato inválido rechazado por el orquestador (esperado)",
				"orderId", orderID, "eventId", ev.EventID, "correlationId", corr, "error", err)
			return
		}
		h.notifier.Log.Info("webhook con formato inválido entregado",
			"orderId", orderID, "eventId", ev.EventID, "correlationId", corr)
		return
	}
	times := 1
	if chaos.Hit(cfg.DuplicateRate) {
		times = 2
	}
	for range times {
		if err := h.notifier.Send(ctx, ev, corr); err != nil {
			h.notifier.Log.Error("no se pudo entregar el webhook",
				"orderId", orderID, "eventId", ev.EventID, "correlationId", corr, "error", err)
			continue
		}
		h.notifier.Log.Info("webhook entregado",
			"orderId", orderID, "eventId", ev.EventID, "status", ev.Status, "correlationId", corr)
	}
}
