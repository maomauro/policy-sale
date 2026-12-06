// Package application define lo que el dominio de órdenes necesita del exterior
// (puertos). Los adaptadores (por ejemplo, PostgreSQL) los implementan.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
)

var (
	// ErrNotFound: no existe la orden pedida.
	ErrNotFound = errors.New("orders: orden no encontrada")
	// ErrIdempotencyKeyReused: la misma clave llegó con un cuerpo distinto.
	ErrIdempotencyKeyReused = errors.New("orders: la clave de idempotencia ya se usó con otra solicitud")
	// ErrConflict: la orden cambió mientras se procesaba (bloqueo optimista por version).
	ErrConflict = errors.New("orders: la orden cambió mientras se procesaba")
)

// NewOrder son los datos con los que se crea una orden. La placa y el documento
// llegan en claro y el repositorio los protege antes de guardarlos.
type NewOrder struct {
	Plate         string
	Document      string
	VehicleYear   int
	VehicleType   string
	CityCode      string
	CorrelationID string
}

// OutboxMessage es el mensaje que debe quedar encolado junto con el cambio de
// estado (ADR-0001): se guarda en la misma transacción para que no se pierda.
type OutboxMessage struct {
	Type    string // por ejemplo ISSUE_POLICY
	Payload []byte // JSON
}

// QuoteRecord es la cotización que se guarda al pasar a QUOTED.
type QuoteRecord struct {
	ProviderQuoteID string
	Premium         string // decimal en texto
	Currency        string
	ValidUntil      time.Time
}

// PaymentRecord es el pago que se guarda al pasar a PAYMENT_PENDING.
type PaymentRecord struct {
	ProviderPaymentID string
	Amount            string // decimal en texto
	Currency          string
}

// Change describe un cambio de estado de la orden.
type Change struct {
	To domain.Status
	// CorrelationID es obligatorio: se guarda en el evento de auditoría.
	CorrelationID string
	// PolicyNumber es obligatorio al pasar a ISSUED y se ignora en los demás casos.
	PolicyNumber string
	// ThirdPartyResponse, si no está vacío, es JSON y se guarda en el evento.
	ThirdPartyResponse []byte
	// Outbox, si no es nil, se encola en la misma transacción que el cambio.
	Outbox *OutboxMessage
	// Quote, si no es nil, se guarda en la misma transacción; solo con To = QUOTED.
	Quote *QuoteRecord
	// Payment, si no es nil, se guarda en la misma transacción; solo con To = PAYMENT_PENDING.
	Payment *PaymentRecord
}

// ErrInvalidChange: el cambio pedido está incompleto (sin correlationId, sin
// número de póliza al emitir, mensaje de outbox sin tipo o sin JSON, o cotización o
// pago en un estado que no les corresponde).
var ErrInvalidChange = errors.New("orders: cambio de estado incompleto")

// Repository es el puerto de persistencia de las órdenes.
type Repository interface {
	// CreateWithKey guarda, en una sola transacción, la clave de idempotencia y la
	// orden CREATED. Si la clave ya existe con el mismo requestHash, devuelve la
	// orden existente y created=false; con otro requestHash, ErrIdempotencyKeyReused.
	CreateWithKey(ctx context.Context, in NewOrder, key, requestHash string) (order domain.Order, created bool, err error)

	// Get devuelve la orden, o ErrNotFound.
	Get(ctx context.Context, id string) (domain.Order, error)

	// Transition aplica el cambio y, en la misma transacción, registra el evento
	// STATE_CHANGE y encola el mensaje de outbox si lo hay. Falla con
	// ErrInvalidChange si el cambio está incompleto, con domain.ErrInvalidTransition
	// si el estado no está permitido y con ErrConflict si otro proceso modificó la
	// orden antes. ErrConflict también se devuelve si la orden ya no existe.
	Transition(ctx context.Context, current domain.Order, change Change) (domain.Order, error)
}
