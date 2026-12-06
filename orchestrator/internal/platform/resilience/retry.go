// Package resilience reúne las políticas de tolerancia a fallas de los terceros
// (ADR-0005).
package resilience

import (
	"context"
	"math/rand/v2"
	"time"
)

// Policy es un reintento con espera exponencial y variación aleatoria.
type Policy struct {
	// Attempts son los intentos totales, incluido el primero.
	Attempts int
	// Base es la espera tras el primer fallo; se duplica en cada intento.
	Base time.Duration
	// Jitter es la variación como fracción: 0.2 significa ±20 %.
	Jitter float64
	// Sleep espera d o termina si ctx se cancela; si es nil usa un temporizador real.
	Sleep func(ctx context.Context, d time.Duration) error
	// Rand devuelve un número en [0, 1); si es nil usa el generador del sistema.
	Rand func() float64
}

// Do ejecuta fn hasta Attempts veces y reintenta solo si retryable(err) es true.
// Se detiene en cuanto ctx termina. Devuelve los intentos hechos y el último error.
func (p Policy) Do(ctx context.Context, retryable func(error) bool, fn func(ctx context.Context) error) (int, error) {
	attempts := max(p.Attempts, 1)
	var err error
	for i := 1; i <= attempts; i++ {
		if err = fn(ctx); err == nil {
			return i, nil
		}
		if ctx.Err() != nil || i == attempts || !retryable(err) {
			return i, err
		}
		if sleepErr := p.sleep(ctx, p.backoff(i)); sleepErr != nil {
			return i, sleepErr
		}
	}
	return attempts, err
}

// backoff calcula la espera tras el intento fallido número attempt (desde 1).
func (p Policy) backoff(attempt int) time.Duration {
	d := float64(p.Base) * float64(int64(1)<<(attempt-1))
	r := rand.Float64
	if p.Rand != nil {
		r = p.Rand
	}
	d *= 1 + p.Jitter*(2*r()-1)
	return time.Duration(d)
}

func (p Policy) sleep(ctx context.Context, d time.Duration) error {
	if p.Sleep != nil {
		return p.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
