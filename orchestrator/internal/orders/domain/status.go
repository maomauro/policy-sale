// Package domain contiene las reglas de negocio de la orden de póliza: sus
// estados y las transiciones permitidas. No conoce la base ni a los terceros.
package domain

// Status es el estado de una orden.
type Status string

// Estados de la orden (arc42, glosario).
const (
	StatusCreated        Status = "CREATED"
	StatusQuoted         Status = "QUOTED"
	StatusPaymentPending Status = "PAYMENT_PENDING"
	StatusPaid           Status = "PAID"
	StatusIssuing        Status = "ISSUING"
	StatusIssued         Status = "ISSUED"
	StatusFailed         Status = "FAILED"
	StatusRefundRequired Status = "REFUND_REQUIRED"
	StatusRefunded       Status = "REFUNDED"
)

// allowed enumera, por estado de origen, los estados a los que puede pasar:
//   - CREATED y QUOTED avanzan o fallan (cotización fallida o vencida).
//   - PAYMENT_PENDING termina en PAID o FAILED según el webhook o la reconciliación.
//   - PAID pasa a ISSUING; ISSUING termina en ISSUED o pasa a REFUND_REQUIRED si la emisión se agota (ADR-0003, ADR-0005).
//   - FAILED pasa a REFUND_REQUIRED si después llega un pago aprobado (ADR-0011, regla 5).
//   - REFUND_REQUIRED vuelve a ISSUING (retry-issue) o pasa a REFUNDED (mark-reversal).
//   - ISSUED y REFUNDED son finales.
var allowed = map[Status][]Status{
	StatusCreated:        {StatusQuoted, StatusFailed},
	StatusQuoted:         {StatusPaymentPending, StatusFailed},
	StatusPaymentPending: {StatusPaid, StatusFailed},
	StatusPaid:           {StatusIssuing},
	StatusIssuing:        {StatusIssued, StatusRefundRequired},
	StatusFailed:         {StatusRefundRequired},
	StatusRefundRequired: {StatusIssuing, StatusRefunded},
}

// Valid indica si s es uno de los nueve estados conocidos.
func (s Status) Valid() bool {
	switch s {
	case StatusCreated, StatusQuoted, StatusPaymentPending, StatusPaid, StatusIssuing,
		StatusIssued, StatusFailed, StatusRefundRequired, StatusRefunded:
		return true
	}
	return false
}

// CanTransitionTo indica si la orden puede pasar de s a to.
func (s Status) CanTransitionTo(to Status) bool {
	for _, next := range allowed[s] {
		if next == to {
			return true
		}
	}
	return false
}
