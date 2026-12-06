package application

import (
	"context"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

// Guarded envuelve a un Issuer con su circuit breaker (ADR-0005). Mientras el breaker
// está abierto no llama al servicio de emisión y responde OutcomeCircuitOpen.
//
// Para el breaker cuentan como fallo el ErrorTécnico y el ResultadoDesconocido; la
// Emitida y el ErrorDeNegocio muestran que el servicio contestó, así que cuentan como éxito.
type Guarded struct {
	inner   Issuer
	breaker *resilience.Breaker
}

var _ Issuer = (*Guarded)(nil)

// Guard crea el Issuer protegido.
func Guard(inner Issuer, breaker *resilience.Breaker) *Guarded {
	return &Guarded{inner: inner, breaker: breaker}
}

// Issue implementa Issuer.
func (g *Guarded) Issue(ctx context.Context, req Request) Result {
	wait, err := g.breaker.Allow()
	if err != nil {
		return Result{Outcome: OutcomeCircuitOpen, RetryAfter: wait}
	}

	counted := false
	defer func() {
		if !counted { // pánico o apagado: no se sabe nada del tercero
			g.breaker.Release()
		}
	}()
	res := g.inner.Issue(ctx, req)
	switch {
	case ctx.Err() != nil:
		// Se canceló la llamada: el resultado no dice nada del tercero.
	case res.Outcome == OutcomeIssued || res.Outcome == OutcomeBusinessError:
		g.breaker.Success()
		counted = true
	default:
		g.breaker.Failure()
		counted = true
	}
	return res
}
