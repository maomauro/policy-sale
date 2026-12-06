package application

import (
	"context"
	"errors"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

// Guarded envuelve a un Quoter con su circuit breaker (ADR-0005). Mientras el breaker
// está abierto no llama al cotizador y responde ErrCircuitOpen.
//
// Cuentan como fallo los errores del cotizador (ErrUnavailable y cualquier otro). La
// cotización lograda y el rechazo (4xx) muestran que el cotizador contestó, así que
// cuentan como éxito.
type Guarded struct {
	inner   Quoter
	breaker *resilience.Breaker
}

var _ Quoter = (*Guarded)(nil)

// Guard crea el Quoter protegido.
func Guard(inner Quoter, breaker *resilience.Breaker) *Guarded {
	return &Guarded{inner: inner, breaker: breaker}
}

// Quote implementa Quoter.
func (g *Guarded) Quote(ctx context.Context, req Request) (Quote, error) {
	if _, err := g.breaker.Allow(); err != nil {
		return Quote{}, ErrCircuitOpen
	}

	counted := false
	defer func() {
		if !counted { // pánico o llamada cancelada: no se sabe nada del tercero
			g.breaker.Release()
		}
	}()
	quote, err := g.inner.Quote(ctx, req)
	switch {
	case err == nil || errors.Is(err, ErrRejected):
		g.breaker.Success()
		counted = true
	case ctx.Err() != nil:
		// Se agotó el tope o el cliente cortó: no dice nada del cotizador.
	default:
		g.breaker.Failure()
		counted = true
	}
	return quote, err
}
