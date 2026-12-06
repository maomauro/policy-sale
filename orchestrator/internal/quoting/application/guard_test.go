package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

type fakeQuoter struct {
	err   error
	calls int
	hook  func()
}

func (q *fakeQuoter) Quote(context.Context, Request) (Quote, error) {
	q.calls++
	if q.hook != nil {
		q.hook()
	}
	return Quote{ProviderQuoteID: "q-1"}, q.err
}

func newBreaker(now *time.Time) *resilience.Breaker {
	return resilience.NewBreaker(resilience.BreakerConfig{
		FailureThreshold: 5, OpenFor: 30 * time.Second, SuccessThreshold: 2,
		Now: func() time.Time { return *now },
	})
}

func TestRC06_RC20_ElBreakerDelCotizadorSeAbreTrasCincoFallosYDejaDeLlamar(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	inner := &fakeQuoter{err: ErrUnavailable}
	guarded := Guard(inner, newBreaker(&now))

	for i := 0; i < 5; i++ {
		if _, err := guarded.Quote(context.Background(), Request{}); !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("llamada %d: %v", i+1, err)
		}
	}
	_, err := guarded.Quote(context.Background(), Request{})
	if !errors.Is(err, ErrCircuitOpen) || !errors.Is(err, ErrUnavailable) || inner.calls != 5 {
		t.Fatalf("con el breaker abierto no se llama: err=%v llamadas=%d", err, inner.calls)
	}

	// A los 30 s deja pasar una prueba; si el cotizador se recuperó, se cierra con 2 éxitos.
	now = now.Add(30 * time.Second)
	inner.err = nil
	for i := 0; i < 2; i++ {
		if _, err := guarded.Quote(context.Background(), Request{}); err != nil {
			t.Fatalf("prueba %d: %v", i+1, err)
		}
	}
	if inner.calls != 7 {
		t.Fatalf("llamadas = %d", inner.calls)
	}
}

func TestGuard_ElRechazoDelCotizadorNoAbreElBreaker(t *testing.T) {
	now := time.Now()
	inner := &fakeQuoter{err: ErrRejected}
	guarded := Guard(inner, newBreaker(&now))
	for i := 0; i < 10; i++ {
		if _, err := guarded.Quote(context.Background(), Request{}); !errors.Is(err, ErrRejected) {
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
	inner := &fakeQuoter{err: context.Canceled, hook: cancel}
	guarded := Guard(inner, newBreaker(&now))
	for i := 0; i < 10; i++ {
		if _, err := guarded.Quote(ctx, Request{}); err == nil {
			t.Fatal("se esperaba el error de la cancelación")
		}
	}
	if inner.calls != 10 {
		t.Fatalf("la cancelación no debe abrir el breaker: llamadas = %d", inner.calls)
	}
}

func TestGuard_UnPanicoNoDejaLaPruebaColgada(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	inner := &fakeQuoter{err: ErrUnavailable}
	breaker := newBreaker(&now)
	guarded := Guard(inner, breaker)
	for i := 0; i < 5; i++ {
		_, _ = guarded.Quote(context.Background(), Request{})
	}
	now = now.Add(30 * time.Second)
	inner.hook = func() { panic("boom") }
	func() {
		defer func() { _ = recover() }()
		_, _ = guarded.Quote(context.Background(), Request{})
	}()
	inner.hook, inner.err = nil, nil
	if _, err := guarded.Quote(context.Background(), Request{}); err != nil {
		t.Fatalf("la prueba del breaker quedó colgada: %v", err)
	}
}
