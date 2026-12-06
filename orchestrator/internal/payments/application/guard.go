package application

import (
	"context"
	"errors"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

// Guarded envuelve a un Gateway con su circuit breaker (ADR-0005). Mientras el breaker
// está abierto no llama a la pasarela y responde ErrCircuitOpen.
//
// Cuentan como fallo el error 5xx, el resultado desconocido y cualquier otro error. El
// pago creado y el rechazo (4xx) muestran que la pasarela contestó, así que cuentan
// como éxito.
type Guarded struct {
	inner   Gateway
	breaker *resilience.Breaker
}

var _ Gateway = (*Guarded)(nil)

// Guard crea el Gateway protegido.
func Guard(inner Gateway, breaker *resilience.Breaker) *Guarded {
	return &Guarded{inner: inner, breaker: breaker}
}

// CreatePayment implementa Gateway.
func (g *Guarded) CreatePayment(ctx context.Context, req Request) (Payment, error) {
	if _, err := g.breaker.Allow(); err != nil {
		return Payment{}, ErrCircuitOpen
	}

	counted := false
	defer func() {
		if !counted { // pánico o llamada cancelada: no se sabe nada del tercero
			g.breaker.Release()
		}
	}()
	payment, err := g.inner.CreatePayment(ctx, req)
	switch {
	case err == nil || errors.Is(err, ErrRejected):
		g.breaker.Success()
		counted = true
	case ctx.Err() != nil:
		// Se agotó el tope o el cliente cortó: no dice nada de la pasarela.
	default:
		g.breaker.Failure()
		counted = true
	}
	return payment, err
}
