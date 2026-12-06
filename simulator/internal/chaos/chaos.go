// Package chaos guarda la configuración de fallos del simulador y la expone en /chaos.
package chaos

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

// Resultados que puede decidir la pasarela.
const (
	OutcomeApproved = "APPROVED"
	OutcomeRejected = "REJECTED"
)

// Modos del emisor legado.
const (
	ModeOK               = "OK"
	ModeBusinessError    = "ERROR_BUSINESS"
	ModeTechnicalError   = "ERROR_TECHNICAL"
	ModeDown             = "DOWN"
	ModeTimeoutButIssued = "TIMEOUT_BUT_ISSUED"
)

// Latency es un rango de latencia en milisegundos.
type Latency struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// Quoter configura los fallos del cotizador.
type Quoter struct {
	ErrorRate       float64 `json:"errorRate"`
	LatencyMs       Latency `json:"latencyMs"`
	ValiditySeconds int     `json:"validitySeconds"` // vigencia de la cotización; por defecto 30 días
}

// PSP configura el comportamiento de la pasarela de pagos.
type PSP struct {
	Outcome               string  `json:"outcome"`
	WebhookDelayMs        int     `json:"webhookDelayMs"`
	DuplicateRate         float64 `json:"duplicateRate"`
	WebhookBeforeResponse bool    `json:"webhookBeforeResponse"`
}

// Issuer configura el emisor legado. TimeoutMs es cuánto tarda en responder
// en el modo TIMEOUT_BUT_ISSUED (más que el tiempo de espera de quien llama).
type Issuer struct {
	Mode      string `json:"mode"`
	TimeoutMs int    `json:"timeoutMs"`
}

// Config es la configuración completa de fallos.
type Config struct {
	Quoter Quoter `json:"quoter"`
	PSP    PSP    `json:"psp"`
	Issuer Issuer `json:"issuer"`
}

// Default es el camino feliz, con el 5 % de fallos del cotizador que pide P-11.
func Default() Config {
	return Config{
		Quoter: Quoter{ErrorRate: 0.05, LatencyMs: Latency{Min: 50, Max: 300}, ValiditySeconds: 30 * 24 * 3600},
		PSP:    PSP{Outcome: OutcomeApproved, WebhookDelayMs: 1000},
		Issuer: Issuer{Mode: ModeOK, TimeoutMs: 30000},
	}
}

// Validate comprueba que los valores sean coherentes.
func (c Config) Validate() error {
	if c.Quoter.ErrorRate < 0 || c.Quoter.ErrorRate > 1 {
		return errors.New("quoter.errorRate debe estar entre 0 y 1")
	}
	if c.Quoter.LatencyMs.Min < 0 || c.Quoter.LatencyMs.Max < c.Quoter.LatencyMs.Min {
		return errors.New("quoter.latencyMs: min no puede ser negativo ni mayor que max")
	}
	if c.Quoter.ValiditySeconds < 0 {
		return errors.New("quoter.validitySeconds no puede ser negativo")
	}
	if c.PSP.Outcome != OutcomeApproved && c.PSP.Outcome != OutcomeRejected {
		return errors.New("psp.outcome debe ser APPROVED o REJECTED")
	}
	if c.PSP.WebhookDelayMs < 0 {
		return errors.New("psp.webhookDelayMs no puede ser negativo")
	}
	if c.PSP.DuplicateRate < 0 || c.PSP.DuplicateRate > 1 {
		return errors.New("psp.duplicateRate debe estar entre 0 y 1")
	}
	switch c.Issuer.Mode {
	case ModeOK, ModeBusinessError, ModeTechnicalError, ModeDown, ModeTimeoutButIssued:
	default:
		return errors.New("issuer.mode debe ser OK, ERROR_BUSINESS, ERROR_TECHNICAL, DOWN o TIMEOUT_BUT_ISSUED")
	}
	if c.Issuer.TimeoutMs < 0 {
		return errors.New("issuer.timeoutMs no puede ser negativo")
	}
	return nil
}

// Store guarda la configuración vigente, segura para uso concurrente.
type Store struct {
	mu  sync.RWMutex
	cfg Config
	log *slog.Logger
}

// SetLogger activa el registro de los cambios de configuración.
func (s *Store) SetLogger(l *slog.Logger) { s.log = l }

func (s *Store) logChange(msg string, cfg Config) {
	if s.log != nil {
		s.log.Info(msg, "config", cfg)
	}
}

// NewStore crea un almacén con la configuración por defecto.
func NewStore() *Store { return &Store{cfg: Default()} }

// Get devuelve una copia de la configuración vigente.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Set reemplaza la configuración vigente.
func (s *Store) Set(c Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = c
}

// Reset vuelve al camino feliz.
func (s *Store) Reset() { s.Set(Default()) }

// Pick elige una latencia al azar dentro del rango.
func (l Latency) Pick() time.Duration {
	if l.Max <= l.Min {
		return time.Duration(l.Min) * time.Millisecond
	}
	return time.Duration(l.Min+rand.IntN(l.Max-l.Min+1)) * time.Millisecond
}

// Hit decide al azar si ocurre un evento con la probabilidad rate (0 a 1).
func Hit(rate float64) bool { return rand.Float64() < rate }

// Sleep espera d, o devuelve el error del contexto si se cancela antes.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
