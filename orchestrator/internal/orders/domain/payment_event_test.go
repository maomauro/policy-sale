package domain

import "testing"

func TestRC03_UnAvisoAdelantadoQuedaPendiente(t *testing.T) {
	for _, status := range []Status{StatusCreated, StatusQuoted} {
		for _, result := range []PaymentResult{PaymentApproved, PaymentRejected} {
			got := ReactToPayment(status, result)
			if got.Outcome != OutcomePending || got.To != "" {
				t.Errorf("%s con %s: %+v", status, result, got)
			}
		}
	}
}

func TestReactToPayment_EnPaymentPendingDecideElPago(t *testing.T) {
	if got := ReactToPayment(StatusPaymentPending, PaymentApproved); got != (Reaction{OutcomeApplied, StatusPaid}) {
		t.Errorf("aprobado: %+v", got)
	}
	if got := ReactToPayment(StatusPaymentPending, PaymentRejected); got != (Reaction{OutcomeApplied, StatusFailed}) {
		t.Errorf("rechazado: %+v", got)
	}
}

func TestRC14_UnPagoAprobadoSobreUnaOrdenFailedPideDevolucion(t *testing.T) {
	if got := ReactToPayment(StatusFailed, PaymentApproved); got != (Reaction{OutcomeApplied, StatusRefundRequired}) {
		t.Errorf("FAILED con pago aprobado: %+v", got)
	}
	// Un pago rechazado sobre una orden fallida no cambia nada.
	if got := ReactToPayment(StatusFailed, PaymentRejected); got.Outcome != OutcomeIgnored || got.To != "" {
		t.Errorf("FAILED con pago rechazado: %+v", got)
	}
}

func TestRC14_UnAvisoSobreUnEstadoQueYaNoLoNecesitaNoCambiaNada(t *testing.T) {
	for _, status := range []Status{StatusPaid, StatusIssuing, StatusIssued, StatusRefundRequired, StatusRefunded} {
		for _, result := range []PaymentResult{PaymentApproved, PaymentRejected} {
			got := ReactToPayment(status, result)
			if got.Outcome != OutcomeIgnored || got.To != "" {
				t.Errorf("%s con %s: %+v", status, result, got)
			}
		}
	}
}

func TestReactToPayment_TodoCambioDeEstadoEstaPermitido(t *testing.T) {
	for _, status := range []Status{StatusCreated, StatusQuoted, StatusPaymentPending, StatusPaid, StatusIssuing,
		StatusIssued, StatusFailed, StatusRefundRequired, StatusRefunded} {
		for _, result := range []PaymentResult{PaymentApproved, PaymentRejected} {
			got := ReactToPayment(status, result)
			if got.To != "" && !status.CanTransitionTo(got.To) {
				t.Errorf("%s con %s propone %s, que no está permitido", status, result, got.To)
			}
		}
	}
}
