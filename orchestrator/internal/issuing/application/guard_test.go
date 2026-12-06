package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

type tick struct{ t time.Time }

func (c *tick) now() time.Time { return c.t }

func newGuarded(inner Issuer) (*Guarded, *tick) {
	c := &tick{t: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	b := resilience.NewBreaker(resilience.BreakerConfig{FailureThreshold: 5, OpenFor: 30 * time.Second, SuccessThreshold: 2, Now: c.now})
	return Guard(inner, b), c
}

func TestRC06_ElBreakerDelEmisorSeAbreTrasCincoFallosYYaNoLlamaAlServicio(t *testing.T) {
	for _, failure := range []Outcome{OutcomeTechnicalError, OutcomeUnknown} {
		t.Run(string(failure), func(t *testing.T) {
			inner := &fakeIssuer{results: []Result{{Outcome: failure}}}
			g, _ := newGuarded(inner)

			for i := 1; i <= 5; i++ {
				if res := g.Issue(context.Background(), sampleRequest()); res.Outcome != failure {
					t.Fatalf("la llamada %d debe llegar al servicio: %+v", i, res)
				}
			}
			res := g.Issue(context.Background(), sampleRequest())
			if res.Outcome != OutcomeCircuitOpen || res.RetryAfter != 30*time.Second {
				t.Fatalf("tras 5 fallos seguidos debe estar abierto: %+v", res)
			}
			if len(inner.calls) != 5 {
				t.Fatalf("abierto no debe llamar al servicio: %d llamadas", len(inner.calls))
			}
		})
	}
}

func TestRC06_ElErrorDeNegocioNoAbreElBreaker(t *testing.T) {
	inner := &fakeIssuer{results: []Result{{Outcome: OutcomeBusinessError, Code: "X"}}}
	g, _ := newGuarded(inner)
	for i := 0; i < 20; i++ {
		if res := g.Issue(context.Background(), sampleRequest()); res.Outcome != OutcomeBusinessError {
			t.Fatalf("la llamada %d: %+v", i, res)
		}
	}
	if len(inner.calls) != 20 {
		t.Fatal("el servicio contestó bien las 20 veces")
	}
}

func TestRC06_ElBreakerSeCierraSoloAlRecuperarseElEmisor(t *testing.T) {
	inner := &fakeIssuer{results: []Result{{Outcome: OutcomeTechnicalError}}}
	g, clock := newGuarded(inner)
	for i := 0; i < 5; i++ {
		g.Issue(context.Background(), sampleRequest())
	}

	clock.t = clock.t.Add(30 * time.Second)
	inner.results = []Result{{Outcome: OutcomeIssued, PolicyNumber: "POL-1"}}
	inner.calls = nil

	for i := 1; i <= 2; i++ {
		if res := g.Issue(context.Background(), sampleRequest()); res.Outcome != OutcomeIssued {
			t.Fatalf("la prueba %d debe llegar al servicio: %+v", i, res)
		}
	}
	for i := 0; i < 4; i++ { // cerrado: hacen falta 5 fallos nuevos para abrirlo
		inner.results = []Result{{Outcome: OutcomeTechnicalError}}
		g.Issue(context.Background(), sampleRequest())
	}
	if res := g.Issue(context.Background(), sampleRequest()); res.Outcome == OutcomeCircuitOpen {
		t.Fatal("tras cerrarse, 4 fallos no bastan para abrirlo otra vez")
	}
}

func TestRC06_UnaLlamadaCanceladaNoCuentaComoFalloNiDejaLaPruebaTrabada(t *testing.T) {
	inner := &fakeIssuer{results: []Result{{Outcome: OutcomeUnknown, Cause: "cancelado"}}}
	g, clock := newGuarded(inner)
	for i := 0; i < 5; i++ {
		g.Issue(context.Background(), sampleRequest())
	}
	clock.t = clock.t.Add(30 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g.Issue(ctx, sampleRequest()) // la prueba se cancela

	inner.results = []Result{{Outcome: OutcomeIssued, PolicyNumber: "POL-1"}}
	if res := g.Issue(context.Background(), sampleRequest()); res.Outcome != OutcomeIssued {
		t.Fatalf("otra llamada debe poder probar al servicio: %+v", res)
	}
}

type panicIssuer struct{}

func (panicIssuer) Issue(context.Context, Request) Result { panic("fallo del cliente") }

func TestRC06_UnPanicEnLaLlamadaLiberaLaPrueba(t *testing.T) {
	g, clock := newGuarded(panicIssuer{})
	for i := 0; i < 5; i++ {
		g.breaker.Failure()
	}
	clock.t = clock.t.Add(30 * time.Second)

	func() {
		defer func() { _ = recover() }()
		g.Issue(context.Background(), sampleRequest())
	}()
	if _, err := g.breaker.Allow(); errors.Is(err, resilience.ErrOpen) {
		t.Fatal("tras el pánico otra llamada debe poder probar al servicio")
	}
}
