// Package application define lo que el orquestador necesita de la pasarela de pagos (puerto).
package application

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrRejected: la pasarela rechazó la solicitud (4xx).
	ErrRejected = errors.New("payments: la pasarela rechazó la solicitud")
	// ErrUnavailable: la pasarela respondió con un error 5xx; no creó el pago.
	ErrUnavailable = errors.New("payments: la pasarela no está disponible")
	// ErrUnknownOutcome: no se sabe si la pasarela creó el pago (se cortó la
	// conexión o la respuesta es ilegible). La reconciliación lo consulta por orderId.
	ErrUnknownOutcome = errors.New("payments: no se sabe si la pasarela creó el pago")
	// ErrCircuitOpen: el circuit breaker de la pasarela está abierto y no se hizo la
	// llamada, así que se sabe que no se creó ningún pago.
	ErrCircuitOpen = fmt.Errorf("payments: circuit breaker de la pasarela abierto: %w", ErrUnavailable)
)

// ErrPaymentNotFound: la pasarela no tiene un pago con esa referencia (404).
var ErrPaymentNotFound = errors.New("payments: la pasarela no tiene un pago con esa referencia")

// Request crea un pago. OrderID es la referencia: el mismo OrderID devuelve el
// mismo pago, así que repetir la llamada es seguro (ADR-0011).
type Request struct {
	OrderID       string
	Amount        string // decimal en texto, por ejemplo "1200000.00"
	Currency      string
	CorrelationID string
}

// Payment es el pago creado.
type Payment struct {
	ProviderPaymentID string
	Status            string
	// Raw es la respuesta tal como llegó (JSON), para guardarla en el evento.
	Raw []byte
}

// Gateway crea pagos en la pasarela.
type Gateway interface {
	CreatePayment(ctx context.Context, req Request) (Payment, error)
}

// Event es el aviso (webhook) con el que la pasarela informa el resultado de un pago.
// El orquestador lo liga a su orden por OrderID, la referencia que envió al crear el
// pago (ADR-0011), y lo deduplica por EventID.
type Event struct {
	EventID    string
	PaymentID  string
	OrderID    string
	Status     string // APPROVED o REJECTED
	OccurredAt time.Time
}

// EventResult es lo que pasó con un aviso al procesarlo.
type EventResult string

// Resultados de procesar un aviso de pago. Todos se responden con 200: la pasarela
// solo debe reintentar cuando el orquestador no pudo guardar el aviso.
const (
	// EventApplied: el aviso cambió el estado de la orden.
	EventApplied EventResult = "APPLIED"
	// EventPending: llegó antes de tiempo; se guardó y se reaplica después.
	EventPending EventResult = "PENDING"
	// EventIgnored: se registró sin cambiar la orden (ya no la necesitaba).
	EventIgnored EventResult = "IGNORED"
	// EventPaymentMismatch: el paymentId no es el del pago guardado de la orden; se
	// registró como ignorado y no cambió nada.
	EventPaymentMismatch EventResult = "PAYMENT_MISMATCH"
	// EventDuplicate: el mismo eventId ya se había procesado.
	EventDuplicate EventResult = "DUPLICATE"
	// EventUnknownOrder: no existe la orden; no hay dónde guardarlo y queda en el log.
	EventUnknownOrder EventResult = "UNKNOWN_ORDER"
)

// EventProcessor procesa los avisos de pago.
type EventProcessor interface {
	ProcessPaymentEvent(ctx context.Context, ev Event, correlationID string) (EventResult, error)
}

// Lookup consulta a la pasarela el estado de un pago por la referencia (orderId). Lo usa la
// reconciliación (ADR-0005, ADR-0011). Es una consulta: no crea ni cambia nada.
type Lookup interface {
	// GetPayment devuelve el pago de la orden con su estado actual en la pasarela (PENDING,
	// APPROVED o REJECTED). Sin pago, ErrPaymentNotFound; con la pasarela caída, ErrUnavailable;
	// con una respuesta ilegible o un corte, ErrUnknownOutcome; con el breaker abierto, ErrCircuitOpen.
	GetPayment(ctx context.Context, orderID, correlationID string) (Payment, error)
}
