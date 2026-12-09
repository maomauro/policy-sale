package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	ordersdomain "github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
)

// Acciones del operador sobre una orden en REFUND_REQUIRED (Contratos de API, sección 4).
const (
	ActionRetryIssue   = "retry-issue"
	ActionMarkReversal = "mark-reversal"
)

// ErrInvalidAction: la acción pedida no existe.
var ErrInvalidAction = errors.New("operations: acción desconocida")

// InvalidStateError: la orden no está en un estado que admita la acción.
type InvalidStateError struct{ Status ordersdomain.Status }

func (e *InvalidStateError) Error() string {
	return fmt.Sprintf("operations: la orden está en %s y la acción solo aplica desde REFUND_REQUIRED", e.Status)
}

// Cursor marca dónde sigue la lista: la orden más antigua de la página anterior.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// Encode devuelve el cursor como texto opaco para el cliente.
func (c Cursor) Encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID))
}

// DecodeCursor es la inversa de Encode. Un texto que no es un cursor da error.
func DecodeCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, errors.New("cursor inválido")
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok || id == "" {
		return Cursor{}, errors.New("cursor inválido")
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Cursor{}, errors.New("cursor inválido")
	}
	return Cursor{CreatedAt: t, ID: id}, nil
}

// ListFilter es lo que filtra GET /orders. Los campos vacíos no filtran. La placa y el
// documento llegan ya como huella: el dato en claro no baja a la capa de datos.
type ListFilter struct {
	Status       string
	PlateHash    string
	DocumentHash string
	CreatedFrom  *time.Time // inclusivo
	CreatedTo    *time.Time // exclusivo
	After        *Cursor
	Limit        int
}

// OrderSummary es una fila de la lista. Amount es nil si la orden aún no tiene cotización.
// Los datos del cliente y del vehículo (PlateMasked, VehicleType, VehicleYear, CityCode) y la línea de
// tiempo (Timeline: los estados por los que pasó, en orden) los llena solo List; Detail los lleva en
// OrderDetail. La placa sale siempre enmascarada y el documento no sale nunca (ADR-0007).
type OrderSummary struct {
	ID          string
	Status      string
	Amount      *string
	Currency    *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PlateMasked string
	VehicleType string
	VehicleYear int
	CityCode    string
	Timeline    []string
}

// Page es una página de la lista; Next es nil en la última. Total es cuántas órdenes cumplen los
// filtros en todas las páginas, sin contar el cursor ni el límite.
type Page struct {
	Items []OrderSummary
	Next  *Cursor
	Total int
}

// Event es una entrada de la línea de tiempo (ORDER_EVENTS). ThirdPartyResponse es lo que
// respondió el tercero en ese paso (JSON tal como se guardó), o nil si el evento no tuvo.
type Event struct {
	Type               string
	FromStatus         *string
	ToStatus           *string
	ThirdPartyResponse json.RawMessage
	CorrelationID      string
	CreatedAt          time.Time
}

// ActionEntry es una acción de operador ya aplicada (OPS_ACTIONS).
type ActionEntry struct {
	Action    string
	Reason    string
	Operator  string
	CreatedAt time.Time
}

// OrderDetail es el detalle de una orden. Solo lleva datos personales enmascarados.
type OrderDetail struct {
	OrderSummary
	PlateMasked   string
	VehicleYear   int
	VehicleType   string
	CityCode      string
	PolicyNumber  *string
	CorrelationID string
	Version       int
	Events        []Event
	Actions       []ActionEntry
}

// Reader es la lectura de órdenes para la consola.
type Reader interface {
	List(ctx context.Context, f ListFilter) (Page, error)
	// Detail devuelve ordersapp.ErrNotFound si la orden no existe.
	Detail(ctx context.Context, id string) (OrderDetail, error)
}

// Console reúne lo que el operador puede hacer sobre las órdenes.
type Console struct {
	reader Reader
	orders ordersapp.Repository
}

// NewConsole crea el servicio.
func NewConsole(reader Reader, orders ordersapp.Repository) *Console {
	return &Console{reader: reader, orders: orders}
}

// List devuelve una página de órdenes.
func (c *Console) List(ctx context.Context, f ListFilter) (Page, error) { return c.reader.List(ctx, f) }

// Detail devuelve el detalle de una orden.
func (c *Console) Detail(ctx context.Context, id string) (OrderDetail, error) {
	return c.reader.Detail(ctx, id)
}

// Act aplica una acción del operador. Solo vale desde REFUND_REQUIRED: retry-issue lleva la orden
// a ISSUING y encola de nuevo la emisión; mark-reversal la lleva a REFUNDED. La acción se guarda
// en la misma transacción que el cambio de estado.
func (c *Console) Act(ctx context.Context, orderID, operatorID, action, reason, correlationID string) (ordersdomain.Order, error) {
	var change ordersapp.Change
	switch action {
	case ActionRetryIssue:
		change = ordersapp.Change{To: ordersdomain.StatusIssuing, Outbox: ordersapp.IssuePolicyMessage(orderID)}
	case ActionMarkReversal:
		change = ordersapp.Change{To: ordersdomain.StatusRefunded}
	default:
		return ordersdomain.Order{}, ErrInvalidAction
	}
	order, err := c.orders.Get(ctx, orderID)
	if err != nil {
		return ordersdomain.Order{}, err
	}
	if order.Status != ordersdomain.StatusRefundRequired {
		return ordersdomain.Order{}, &InvalidStateError{Status: order.Status}
	}
	change.CorrelationID = correlationID
	change.OpsAction = &ordersapp.OpsActionRecord{OperatorID: operatorID, Action: action, Reason: reason}
	return c.orders.Transition(ctx, order, change)
}
