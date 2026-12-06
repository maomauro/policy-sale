package domain

// PaymentResult es el resultado del pago que informa la pasarela en un webhook.
type PaymentResult string

// Resultados que puede informar la pasarela (Contratos de API, sección 3).
const (
	PaymentApproved PaymentResult = "APPROVED"
	PaymentRejected PaymentResult = "REJECTED"
)

// Valid indica si r es uno de los dos resultados conocidos.
func (r PaymentResult) Valid() bool { return r == PaymentApproved || r == PaymentRejected }

// EventOutcome es lo que pasó con un aviso de pago.
type EventOutcome string

// Resultados posibles de un aviso de pago sobre una orden.
const (
	// OutcomeApplied: el aviso cambió el estado de la orden.
	OutcomeApplied EventOutcome = "APPLIED"
	// OutcomePending: la orden aún no llegó a PAYMENT_PENDING; el aviso espera.
	OutcomePending EventOutcome = "PENDING"
	// OutcomeIgnored: la orden ya no necesita el aviso; se registra sin cambiar nada.
	OutcomeIgnored EventOutcome = "IGNORED"
)

// Reaction es la respuesta de la orden a un aviso de pago: qué pasó con el aviso y,
// si cambió el estado, a cuál.
type Reaction struct {
	Outcome EventOutcome
	// To es el nuevo estado; vacío salvo que Outcome sea OutcomeApplied.
	To Status
}

// ReactToPayment decide qué hace una orden en el estado current ante un aviso de pago.
//
//   - PAYMENT_PENDING pasa a PAID si el pago fue aprobado y a FAILED si fue rechazado.
//   - CREATED y QUOTED guardan el aviso como pendiente: llegó antes de tiempo
//     (ADR-0011) y se reaplica cuando la orden llegue a PAYMENT_PENDING.
//   - FAILED con un pago aprobado pasa a REFUND_REQUIRED: hay que devolver el dinero.
//   - En cualquier otro caso (PAID, ISSUING y los estados finales) el aviso se
//     registra y no cambia nada.
func ReactToPayment(current Status, result PaymentResult) Reaction {
	switch current {
	case StatusPaymentPending:
		if result == PaymentApproved {
			return Reaction{Outcome: OutcomeApplied, To: StatusPaid}
		}
		return Reaction{Outcome: OutcomeApplied, To: StatusFailed}
	case StatusCreated, StatusQuoted:
		return Reaction{Outcome: OutcomePending}
	case StatusFailed:
		if result == PaymentApproved {
			return Reaction{Outcome: OutcomeApplied, To: StatusRefundRequired}
		}
	}
	return Reaction{Outcome: OutcomeIgnored}
}
