package application

import (
	"context"

	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

var _ paymentsapp.EventProcessor = (*Service)(nil)

// ProcessPaymentEvent registra un aviso de pago de la pasarela y lo aplica a su
// orden. Los errores son solo de almacenamiento: quien llama responde 5xx para que
// la pasarela reintente. Nunca registra la placa ni el documento: el aviso no los trae.
func (s *Service) ProcessPaymentEvent(ctx context.Context, ev paymentsapp.Event, correlationID string) (paymentsapp.EventResult, error) {
	result, err := s.repo.RegisterPaymentEvent(ctx, ev, correlationID)
	if err != nil {
		return "", err
	}
	attrs := []any{
		"eventId", ev.EventID, "paymentId", ev.PaymentID, "orderId", ev.OrderID,
		"status", ev.Status, "result", string(result), "correlationId", correlationID,
	}
	if result == paymentsapp.EventUnknownOrder {
		// No hay orden donde guardarlo: queda en el log para revisión (Contratos de API, sección 3).
		s.log.Warn("aviso de pago para una orden inexistente", attrs...)
	} else {
		s.log.Info("aviso de pago procesado", attrs...)
	}
	return result, nil
}
