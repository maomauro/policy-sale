package resilience

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// ErrOpen se devuelve cuando el circuit breaker está abierto y no se debe llamar al tercero.
var ErrOpen = errors.New("resilience: circuit breaker abierto")

// probeRetry es lo que se pide esperar cuando otra llamada ya está probando al tercero.
const probeRetry = time.Second

// BreakerConfig son los valores de un circuit breaker (ADR-0005).
type BreakerConfig struct {
	// FailureThreshold son los fallos seguidos que lo abren.
	FailureThreshold int
	// OpenFor es cuánto espera abierto antes de dejar pasar una llamada de prueba.
	OpenFor time.Duration
	// SuccessThreshold son los éxitos seguidos, en semiabierto, que lo cierran.
	SuccessThreshold int
	// Now devuelve la hora actual; si es nil usa time.Now.
	Now func() time.Time
	// Name identifica al tercero en los logs (por ejemplo "issuer"). Log, si no es nil,
	// registra cada cambio de estado del breaker.
	Name string
	Log  *slog.Logger
}

type breakerState int

const (
	stateClosed breakerState = iota
	stateOpen
	stateHalfOpen
)

// Breaker es un cortacircuitos para un tercero. Es seguro entre goroutines.
//
// Cerrado deja pasar todo y cuenta los fallos seguidos; al llegar al umbral se abre.
// Abierto rechaza todo hasta que pasa OpenFor. Después queda semiabierto: deja pasar
// una sola llamada de prueba a la vez; si falla, vuelve a abrirse, y si hay
// SuccessThreshold éxitos seguidos, se cierra.
type Breaker struct {
	cfg BreakerConfig

	mu        sync.Mutex
	state     breakerState
	failures  int
	successes int
	openedAt  time.Time
	probing   bool
}

// NewBreaker crea un breaker cerrado. Los valores no positivos se reemplazan por
// los de partida de la ADR-0005: 5 fallos, 30 s y 2 éxitos.
func NewBreaker(cfg BreakerConfig) *Breaker {
	if cfg.FailureThreshold <= 0 {
		cfg.FailureThreshold = 5
	}
	if cfg.OpenFor <= 0 {
		cfg.OpenFor = 30 * time.Second
	}
	if cfg.SuccessThreshold <= 0 {
		cfg.SuccessThreshold = 2
	}
	return &Breaker{cfg: cfg}
}

func (b *Breaker) now() time.Time {
	if b.cfg.Now != nil {
		return b.cfg.Now()
	}
	return time.Now()
}

// Allow pide permiso para llamar al tercero. Si no hay permiso devuelve ErrOpen y
// cuánto conviene esperar antes de volver a preguntar. Con permiso, quien llamó
// debe informar el resultado con Success o Failure.
func (b *Breaker) Allow() (retryAfter time.Duration, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.state == stateOpen {
		if wait := b.cfg.OpenFor - b.now().Sub(b.openedAt); wait > 0 {
			return wait, ErrOpen
		}
		b.state, b.successes, b.probing = stateHalfOpen, 0, false
		b.logf(slog.LevelInfo, "circuit breaker semiabierto: se prueba al tercero")
	}
	if b.state == stateHalfOpen {
		if b.probing {
			return probeRetry, ErrOpen
		}
		b.probing = true
	}
	return 0, nil
}

// Success informa que la llamada permitida salió bien.
func (b *Breaker) Success() {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case stateHalfOpen:
		b.probing = false
		if b.successes++; b.successes >= b.cfg.SuccessThreshold {
			b.state, b.failures, b.successes = stateClosed, 0, 0
			b.logf(slog.LevelInfo, "circuit breaker cerrado: el tercero se recuperó")
		}
	case stateClosed:
		b.failures = 0
	}
}

// Release devuelve el permiso de una llamada que no llegó a dar un resultado (se
// canceló o falló por algo propio). No cuenta como éxito ni como fallo; solo libera la
// llamada de prueba del estado semiabierto para que otra pueda ocupar su lugar.
func (b *Breaker) Release() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.probing = false
}

// Failure informa que la llamada permitida falló por culpa del tercero.
func (b *Breaker) Failure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case stateHalfOpen:
		b.open()
	case stateClosed:
		if b.failures++; b.failures >= b.cfg.FailureThreshold {
			b.open()
		}
	}
}

func (b *Breaker) open() {
	b.state, b.openedAt, b.failures, b.successes, b.probing = stateOpen, b.now(), 0, 0, false
	b.logf(slog.LevelWarn, "circuit breaker abierto: se deja de llamar al tercero", "openFor", b.cfg.OpenFor.String())
}

// logf registra un cambio de estado. Se llama con el cerrojo tomado: el log no debe bloquear.
func (b *Breaker) logf(level slog.Level, msg string, args ...any) {
	if b.cfg.Log == nil {
		return
	}
	b.cfg.Log.Log(context.Background(), level, msg, append([]any{"breaker", b.cfg.Name}, args...)...)
}

// Open indica si ahora mismo rechazaría una llamada. No reserva la llamada de prueba.
func (b *Breaker) Open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case stateOpen:
		return b.cfg.OpenFor-b.now().Sub(b.openedAt) > 0
	case stateHalfOpen:
		return b.probing
	}
	return false
}
