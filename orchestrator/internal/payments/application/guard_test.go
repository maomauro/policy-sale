package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

type fakeGateway struct {
	err   error
	calls int
	hook  func()
}

func (g *fakeGateway) CreatePayment(context.Context, Request) (Payment, error) {
	g.calls++
	if g.hook != nil {
		g.hook()
	}
	return Payment{ProviderPaymentID: "pay-1"}, g.err
}

func newBreaker(now *time.Time) *resilience.Breaker {
	return resilience.NewBreaker(resilience.BreakerConfig{
		FailureThreshold: 5, OpenFor: 30 * time.Second, SuccessThreshold: 2,
		Now: func() time.Time { return *now },
	})
}

func TestRC06_RC20_ElBreakerDeLaPasarelaSeAbreTrasCincoFallosYDejaDeLlamar(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	inner := &fakeGateway{err: ErrUnavailable}
	guarded := Guard(inner, newBreaker(&now))

	// Cuentan los 5xx y también los resultados desconocidos.
	for i, e := range []error{ErrUnavailable, ErrUnknownOutcome, ErrUnavailable, ErrUnknownOutcome, ErrUnavailable} {
		inner.err = e
		if _, err := guarded.CreatePayment(context.Background(), Request{}); !errors.Is(err, e) || errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("llamada %d: %v", i+1, err)
		}
	}
	_, err := guarded.CreatePayment(context.Background(), Request{})
	if !errors.Is(err, ErrCircuitOpen) || errors.Is(err, ErrUnknownOutcome) || inner.calls != 5 {
		t.Fatalf("con el breaker abierto no se llama y no es un resultado desconocido: err=%v llamadas=%d", err, inner.calls)
	}

	now = now.Add(30 * time.Second)
	inner.err = nil
	for i := 0; i < 2; i++ {
		if _, err := guarded.CreatePayment(context.Background(), Request{}); err != nil {
			t.Fatalf("prueba %d: %v", i+1, err)
		}
	}
}

func TestGuard_ElRechazoDeLaPasarelaNoAbreElBreaker(t *testing.T) {
	now := time.Now()
	inner := &fakeGateway{err: ErrRejected}
	guarded := Guard(inner, newBreaker(&now))
	for i := 0; i < 10; i++ {
		if _, err := guarded.CreatePayment(context.Background(), Request{}); !errors.Is(err, ErrRejected) {
			t.Fatalf("llamada %d: %v", i+1, err)
		}
	}
	if inner.calls != 10 {
		t.Fatalf("llamadas = %d", inner.calls)
	}
}

func TestGuard_UnTopeAgotadoNoCuentaComoFalla(t *testing.T) {
	now := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	inner := &fakeGateway{err: context.Canceled, hook: cancel}
	guarded := Guard(inner, newBreaker(&now))
	for i := 0; i < 10; i++ {
		_, _ = guarded.CreatePayment(ctx, Request{})
	}
	if inner.calls != 10 {
		t.Fatalf("la cancelación no debe abrir el breaker: llamadas = %d", inner.calls)
	}
}

type fakeLookup struct {
	err   error
	calls int
}

func (l *fakeLookup) GetPayment(context.Context, string, string) (Payment, error) {
	l.calls++
	return Payment{ProviderPaymentID: "pay-1"}, l.err
}

func TestGuardLookup_ComparteElBreakerConLaCreacionDePagos(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	breaker := newBreaker(&now)
	gateway := &fakeGateway{err: ErrUnavailable}
	lookup := &fakeLookup{}
	guardedGateway, guardedLookup := Guard(gateway, breaker), GuardLookup(lookup, breaker)

	// Cinco fallos al crear pagos abren el breaker también para las consultas: es la misma pasarela.
	for i := 0; i < 5; i++ {
		_, _ = guardedGateway.CreatePayment(context.Background(), Request{})
	}
	if _, err := guardedLookup.GetPayment(context.Background(), "o-1", "c"); !errors.Is(err, ErrCircuitOpen) || lookup.calls != 0 {
		t.Fatalf("con el breaker abierto no se consulta: err=%v llamadas=%d", err, lookup.calls)
	}
}

func TestGuardLookup_UnPagoInexistenteNoAbreElBreakerPeroUnaCaidaSi(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	lookup := &fakeLookup{err: ErrPaymentNotFound}
	guarded := GuardLookup(lookup, newBreaker(&now))
	for i := 0; i < 6; i++ {
		if _, err := guarded.GetPayment(context.Background(), "o-1", "c"); !errors.Is(err, ErrPaymentNotFound) {
			t.Fatalf("consulta %d: %v", i+1, err)
		}
	}
	lookup.err = ErrUnavailable
	for i := 0; i < 5; i++ {
		_, _ = guarded.GetPayment(context.Background(), "o-1", "c")
	}
	if _, err := guarded.GetPayment(context.Background(), "o-1", "c"); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("tras cinco caídas debía abrirse: %v", err)
	}
}
