// Package application reúne lo que el orquestador necesita para pedir la emisión de
// la póliza al servicio de emisión (Contratos de API, sección 5): los puertos, el
// manejador del mensaje ISSUE_POLICY del outbox y el circuit breaker del emisor.
package application

import (
	"context"
	"log/slog"
	"time"
)

// Outcome es el resultado de pedir la emisión.
type Outcome string

// Resultados tipados del servicio de emisión (ADR-0002) más uno propio del orquestador.
const (
	// OutcomeIssued: Emitida. La póliza existe.
	OutcomeIssued Outcome = "ISSUED"
	// OutcomeBusinessError: ErrorDeNegocio. Es final: no se reintenta.
	OutcomeBusinessError Outcome = "BUSINESS_ERROR"
	// OutcomeTechnicalError: ErrorTécnico. Se reintenta.
	OutcomeTechnicalError Outcome = "TECHNICAL_ERROR"
	// OutcomeUnknown: ResultadoDesconocido. No se sabe si se emitió; se reintenta con la
	// misma referencia y el servicio de emisión consulta antes de emitir.
	OutcomeUnknown Outcome = "UNKNOWN"
	// OutcomeCircuitOpen: el circuit breaker del emisor está abierto y no se hizo la llamada.
	OutcomeCircuitOpen Outcome = "CIRCUIT_OPEN"
)

// Request es lo que se envía al servicio de emisión. Lleva la placa y el documento en
// claro: nunca se escribe en un log ni se guarda (ADR-0007).
type Request struct {
	// ExternalRef es el orderId (Contratos de API, sección 5).
	ExternalRef   string
	Plate         string
	Document      string
	VehicleYear   int
	VehicleType   string
	CityCode      string
	Premium       string // decimal en texto
	Currency      string
	CorrelationID string
}

// LogValue evita que un log por descuido escriba la placa o el documento (RC-10).
func (r Request) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("externalRef", r.ExternalRef),
		slog.String("correlationId", r.CorrelationID),
	)
}

// String evita lo mismo con fmt.
func (r Request) String() string { return "Request{externalRef=" + r.ExternalRef + "}" }

// Result es la respuesta del servicio de emisión.
type Result struct {
	Outcome Outcome
	// PolicyNumber, con OutcomeIssued.
	PolicyNumber string
	// Code y Message, con OutcomeBusinessError: el código del error y su mensaje.
	Code    string
	Message string
	// Cause, con OutcomeTechnicalError y OutcomeUnknown: qué falló, sin datos personales.
	Cause string
	// RetryAfter, con OutcomeCircuitOpen: cuánto conviene esperar.
	RetryAfter time.Duration
}

// Issuer pide la emisión de una póliza al servicio de emisión.
type Issuer interface {
	Issue(ctx context.Context, req Request) Result
}

// Action es lo que debe hacerse con un mensaje ISSUE_POLICY según el estado de la orden.
type Action string

const (
	// ActionIssue: hay que pedir la emisión.
	ActionIssue Action = "ISSUE"
	// ActionAlreadyIssued: la orden ya está emitida; el mensaje solo se da por hecho.
	ActionAlreadyIssued Action = "ALREADY_ISSUED"
	// ActionSkip: la orden no se puede emitir (estado final o sin datos); el mensaje va a la DLQ.
	ActionSkip Action = "SKIP"
	// ActionUnprocessable: la orden está pagada pero su placa o su documento no se pueden
	// descifrar. Repetir no lo arregla: el mensaje va a la DLQ y, como el pago ya se cobró,
	// la orden queda en REFUND_REQUIRED.
	ActionUnprocessable Action = "UNPROCESSABLE"
)

// Prepared es lo que el orquestador sabe de una orden antes de pedir su emisión.
type Prepared struct {
	Action Action
	// Request, con ActionIssue.
	Request Request
	// PolicyNumber, con ActionAlreadyIssued.
	PolicyNumber string
	// Reason, con ActionSkip y ActionUnprocessable.
	Reason string
}

// Completion cierra una emisión lograda: la orden queda ISSUED y el mensaje DONE, en una sola transacción.
type Completion struct {
	MessageID    string
	OrderID      string
	PolicyNumber string
	// Response es JSON sin datos personales, para la línea de tiempo de la orden.
	Response []byte
}

// Burial cierra una emisión fallida de forma definitiva: la orden pasa a REFUND_REQUIRED
// (ADR-0003) y el mensaje a la DLQ, en una sola transacción.
type Burial struct {
	MessageID string
	// Attempts es el número de intento con el que se reclamó el mensaje: solo se entierra
	// si sigue en curso con ese reclamo, para que un relay rezagado no pise el de otro.
	Attempts int
	OrderID  string
	Reason   string
	// Response es JSON sin datos personales, para la línea de tiempo de la orden.
	Response []byte
}

// Orders es lo que el caso de uso necesita de las órdenes y del outbox.
type Orders interface {
	// PrepareIssue lee la orden con su placa y su documento ya descifrados y, si está en
	// PAID, la pasa a ISSUING (si ya está en ISSUING, la deja así).
	PrepareIssue(ctx context.Context, orderID string) (Prepared, error)
	// CompleteIssue cierra una emisión lograda.
	CompleteIssue(ctx context.Context, c Completion) error
	// BuryIssue cierra una emisión fallida de forma definitiva.
	BuryIssue(ctx context.Context, b Burial) error
}
