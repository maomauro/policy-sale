package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	ordersdomain "github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

const (
	defaultLimit  = 20
	maxLimit      = 100
	maxReasonLen  = 500
	maxActionBody = 4 << 10
)

// OrderConsole es lo que el handler de la consola necesita del servicio.
type OrderConsole interface {
	List(ctx context.Context, f application.ListFilter) (application.Page, error)
	Detail(ctx context.Context, id string) (application.OrderDetail, error)
	Act(ctx context.Context, orderID, operatorID, action, reason, correlationID string) (ordersdomain.Order, error)
}

// Hasher calcula la huella de búsqueda de la placa y el documento.
type Hasher interface{ Hash(value string) string }

// ConsoleHandler atiende GET /orders, GET /orders/{id} y POST /orders/{id}/actions. Todas
// exigen la sesión del operador.
type ConsoleHandler struct {
	console OrderConsole
	hasher  Hasher
	require func(http.Handler) http.Handler
	log     *slog.Logger
}

// NewConsole crea el handler. require es el control de acceso por sesión (Handler.Require).
func NewConsole(console OrderConsole, hasher Hasher, require func(http.Handler) http.Handler, log *slog.Logger) *ConsoleHandler {
	return &ConsoleHandler{console: console, hasher: hasher, require: require, log: log}
}

// Register añade las rutas al mux.
func (h *ConsoleHandler) Register(mux *http.ServeMux) {
	mux.Handle("GET /orders", h.require(http.HandlerFunc(h.list)))
	mux.Handle("GET /orders/{id}", h.require(http.HandlerFunc(h.detail)))
	mux.Handle("POST /orders/{id}/actions", h.require(http.HandlerFunc(h.act)))
}

type summaryJSON struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Amount    *string   `json:"amount"`
	Currency  *string   `json:"currency"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toSummary(s application.OrderSummary) summaryJSON {
	return summaryJSON{ID: s.ID, Status: s.Status, Amount: s.Amount, Currency: s.Currency, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}

// listItemJSON es una fila de la lista: el resumen, los datos del cliente y del vehículo (la placa
// enmascarada; el documento no sale nunca, ADR-0007) y la línea de tiempo de estados.
type listItemJSON struct {
	summaryJSON
	PlateMasked string   `json:"plateMasked"`
	VehicleType string   `json:"vehicleType"`
	VehicleYear int      `json:"vehicleYear"`
	CityCode    string   `json:"cityCode"`
	Timeline    []string `json:"timeline"`
}

func toListItem(s application.OrderSummary) listItemJSON {
	timeline := s.Timeline
	if timeline == nil {
		timeline = []string{}
	}
	return listItemJSON{summaryJSON: toSummary(s), PlateMasked: s.PlateMasked, VehicleType: s.VehicleType,
		VehicleYear: s.VehicleYear, CityCode: s.CityCode, Timeline: timeline}
}

func (h *ConsoleHandler) list(w http.ResponseWriter, r *http.Request) {
	f, problem := h.parseFilter(r)
	if problem != "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", problem)
		return
	}
	page, err := h.console.List(r.Context(), f)
	if err != nil {
		h.log.Error("no se pudo listar las órdenes", "error", err, "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno")
		return
	}
	items := make([]listItemJSON, 0, len(page.Items))
	for _, s := range page.Items {
		items = append(items, toListItem(s))
	}
	var next *string
	if page.Next != nil {
		c := page.Next.Encode()
		next = &c
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "nextCursor": next, "total": page.Total})
}

// parseFilter lee y valida los parámetros de la lista. Devuelve el primer problema, o "".
// Nunca repite lo recibido: la placa y el documento son datos personales.
func (h *ConsoleHandler) parseFilter(r *http.Request) (application.ListFilter, string) {
	q := r.URL.Query()
	f := application.ListFilter{Limit: defaultLimit}

	if v := q.Get("status"); v != "" {
		if !ordersdomain.Status(v).Valid() {
			return f, "status no es un estado conocido"
		}
		f.Status = v
	}
	if v := q.Get("plate"); v != "" {
		n := crypto.Normalize(v)
		if n == "" || len(n) > 10 || !isUpperAlnum(n) {
			return f, "plate debe tener hasta 10 letras o dígitos"
		}
		f.PlateHash = h.hasher.Hash(n)
	}
	if v := q.Get("document"); v != "" {
		n := crypto.Normalize(v)
		if len(n) < 4 || len(n) > 20 || !isUpperAlnum(n) {
			return f, "document debe tener de 4 a 20 letras o dígitos"
		}
		f.DocumentHash = h.hasher.Hash(n)
	}
	for name, dst := range map[string]**time.Time{"createdFrom": &f.CreatedFrom, "createdTo": &f.CreatedTo} {
		if v := q.Get(name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return f, name + " debe ser una fecha y hora RFC 3339"
			}
			*dst = &t
		}
	}
	if f.CreatedFrom != nil && f.CreatedTo != nil && !f.CreatedFrom.Before(*f.CreatedTo) {
		return f, "createdFrom debe ser anterior a createdTo"
	}
	if v := q.Get("limit"); v != "" {
		n := 0
		for _, c := range v {
			if c < '0' || c > '9' || n > maxLimit {
				n = -1
				break
			}
			n = n*10 + int(c-'0')
		}
		if n < 1 || n > maxLimit {
			return f, "limit debe estar entre 1 y 100"
		}
		f.Limit = n
	}
	if v := q.Get("cursor"); v != "" {
		c, err := application.DecodeCursor(v)
		if err != nil {
			return f, "cursor no es válido"
		}
		f.After = &c
	}
	return f, ""
}

type eventJSON struct {
	Type               string          `json:"type"`
	FromStatus         *string         `json:"fromStatus"`
	ToStatus           *string         `json:"toStatus"`
	ThirdPartyResponse json.RawMessage `json:"thirdPartyResponse"`
	CorrelationID      string          `json:"correlationId"`
	CreatedAt          time.Time       `json:"createdAt"`
}

type actionJSON struct {
	Action    string    `json:"action"`
	Reason    string    `json:"reason"`
	Operator  string    `json:"operator"`
	CreatedAt time.Time `json:"createdAt"`
}

type detailJSON struct {
	summaryJSON
	PlateMasked   string       `json:"plateMasked"`
	VehicleYear   int          `json:"vehicleYear"`
	VehicleType   string       `json:"vehicleType"`
	CityCode      string       `json:"cityCode"`
	PolicyNumber  *string      `json:"policyNumber"`
	CorrelationID string       `json:"correlationId"`
	Version       int          `json:"version"`
	Events        []eventJSON  `json:"events"`
	Actions       []actionJSON `json:"actions"`
}

func (h *ConsoleHandler) detail(w http.ResponseWriter, r *http.Request) {
	d, err := h.console.Detail(r.Context(), r.PathValue("id"))
	switch {
	case err == nil:
	case errors.Is(err, ordersapp.ErrNotFound):
		httpx.WriteProblem(w, r, http.StatusNotFound, "ORDER_NOT_FOUND", "la orden no existe")
		return
	default:
		h.log.Error("no se pudo leer la orden", "error", err, "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno")
		return
	}
	out := detailJSON{
		summaryJSON: toSummary(d.OrderSummary), PlateMasked: d.PlateMasked, VehicleYear: d.VehicleYear,
		VehicleType: d.VehicleType, CityCode: d.CityCode, PolicyNumber: d.PolicyNumber,
		CorrelationID: d.CorrelationID, Version: d.Version,
		Events: make([]eventJSON, 0, len(d.Events)), Actions: make([]actionJSON, 0, len(d.Actions)),
	}
	for _, e := range d.Events {
		out.Events = append(out.Events, eventJSON(e))
	}
	for _, a := range d.Actions {
		out.Actions = append(out.Actions, actionJSON(a))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type actionRequest struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (h *ConsoleHandler) act(w http.ResponseWriter, r *http.Request) {
	var body actionRequest
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxActionBody))
	// encoding/json cambia en silencio los bytes que no son UTF-8 por U+FFFD (�): se rechaza el
	// cuerpo antes de que el motivo se guarde ya dañado (p. ej. un cliente que envía Windows-1252).
	if err != nil || !utf8.Valid(raw) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "el cuerpo debe ser JSON en UTF-8")
		return
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "el cuerpo no es un JSON válido con los campos esperados")
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	switch {
	case body.Action != application.ActionRetryIssue && body.Action != application.ActionMarkReversal:
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "action debe ser retry-issue o mark-reversal")
		return
	case body.Reason == "" || utf8.RuneCountInString(body.Reason) > maxReasonLen:
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "reason es obligatorio y tiene hasta 500 caracteres")
		return
	}

	op, ok := OperatorFrom(r.Context())
	if !ok { // no ocurre detrás de Require; por seguridad no se actúa sin operador
		unauthorized(w, r)
		return
	}
	order, err := h.console.Act(r.Context(), r.PathValue("id"), op.ID, body.Action, body.Reason, httpx.CorrelationID(r))
	var invalid *application.InvalidStateError
	switch {
	case err == nil:
		h.log.Info("acción del operador aplicada", "orderId", order.ID, "action", body.Action,
			"operator", op.Username, "correlationId", httpx.CorrelationID(r))
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"orderId": order.ID, "status": string(order.Status), "action": body.Action})
	case errors.Is(err, ordersapp.ErrNotFound):
		httpx.WriteProblem(w, r, http.StatusNotFound, "ORDER_NOT_FOUND", "la orden no existe")
	case errors.As(err, &invalid):
		httpx.WriteProblem(w, r, http.StatusConflict, "INVALID_ORDER_STATE",
			"la orden está en "+string(invalid.Status)+"; la acción solo aplica desde REFUND_REQUIRED")
	case errors.Is(err, ordersapp.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "ORDER_CHANGED", "la orden cambió mientras se procesaba; vuelve a consultarla")
	default:
		h.log.Error("no se pudo aplicar la acción", "error", err, "orderId", r.PathValue("id"), "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno")
	}
}

func isUpperAlnum(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
