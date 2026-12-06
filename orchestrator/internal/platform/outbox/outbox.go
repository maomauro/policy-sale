// Package outbox lleva a cabo el relay del outbox (ADR-0001): lee los mensajes que
// quedaron anotados en PostgreSQL junto con el cambio de estado y los entrega a su
// manejador, con reintentos espaciados (ADR-0005). La entrega es "al menos una vez":
// un manejador puede recibir dos veces el mismo mensaje y debe tolerarlo.
package outbox

import (
	"context"
	"math/rand/v2"
	"time"
)

// Message es un mensaje reclamado por el relay.
type Message struct {
	ID      string
	OrderID string
	Type    string
	Payload []byte // JSON
	// Attempts son las llamadas hechas a este mensaje, contando la que está en curso:
	// el relay lo incrementa al reclamarlo.
	Attempts int
}

// Kind es lo que el manejador le pide al relay que haga con el mensaje.
type Kind int

const (
	// Settled: el manejador ya dejó el mensaje en DONE o DEAD; el relay no hace nada más.
	Settled Kind = iota
	// Retry: el intento falló; el relay lo vuelve a programar con la espera del backoff.
	Retry
	// Defer: no se hizo ninguna llamada de verdad (breaker abierto, falla propia); el
	// relay lo vuelve a programar sin gastar el intento.
	Defer
)

// Result es la respuesta de un manejador.
type Result struct {
	Kind Kind
	// After es la espera de un Defer.
	After time.Duration
}

// Handler procesa un mensaje de un tipo. Debe dejar el mensaje en DONE o DEAD por su
// cuenta (junto con el cambio de la orden, en una sola transacción) y responder
// Settled, o pedir un Retry o un Defer.
type Handler func(ctx context.Context, msg Message) Result

// Store es la cola. Lo implementa PostgreSQL (Postgres).
type Store interface {
	// Claim reclama hasta limit mensajes vencidos: los PENDING cuya hora ya llegó y los
	// IN_FLIGHT cuyo locked_until venció (un relay que se cayó). Los marca IN_FLIGHT con
	// locked_until = now + lease y suma un intento. Dos relays nunca reclaman el mismo.
	Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]Message, error)
	// Retry devuelve el mensaje a PENDING para la hora at, conservando el intento.
	// attempts es el número de intento con el que se reclamó: solo actúa si el mensaje
	// sigue en curso con ese mismo reclamo, para que un relay rezagado no pise el de otro.
	Retry(ctx context.Context, id string, attempts int, at time.Time) error
	// Defer devuelve el mensaje a PENDING para la hora at y le resta el intento. attempts
	// cumple el mismo papel que en Retry.
	Defer(ctx context.Context, id string, attempts int, at time.Time) error
}

// Schedule es la espera entre reintentos: Delays[i] es lo que se espera tras el
// intento i+1, y tras el último hay que rendirse (DLQ). Con 5 esperas hay un intento
// inicial y 5 reintentos.
type Schedule struct {
	Delays []time.Duration
	// Jitter es la variación como fracción: 0.2 significa ±20 %.
	Jitter float64
	// Rand devuelve un número en [0, 1); si es nil usa el generador del sistema.
	Rand func() float64
}

// DefaultSchedule son los valores de partida de la ADR-0005: esperas de 1, 2, 4, 8 y 16 s con ±20 %.
func DefaultSchedule() Schedule {
	return Schedule{
		Delays: []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second},
		Jitter: 0.2,
	}
}

// MaxAttempts son las llamadas totales antes de rendirse: el intento inicial más un reintento por espera.
func (s Schedule) MaxAttempts() int { return len(s.Delays) + 1 }

// Wait es la espera tras el intento número attempt (desde 1), con jitter. Pasado el
// último intento devuelve la última espera.
func (s Schedule) Wait(attempt int) time.Duration {
	if len(s.Delays) == 0 {
		return 0
	}
	i := min(max(attempt, 1), len(s.Delays)) - 1
	r := rand.Float64
	if s.Rand != nil {
		r = s.Rand
	}
	return time.Duration(float64(s.Delays[i]) * (1 + s.Jitter*(2*r()-1)))
}
