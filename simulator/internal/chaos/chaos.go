// Package chaos guarda la configuración de fallos del simulador y la expone en /chaos.
package chaos

import (
	"context"
	"errors"
	"fmt"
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
	// InvalidRate es la probabilidad (0 a 1) de responder 200 con un cuerpo corrupto.
	InvalidRate float64 `json:"invalidRate"`
}

// PSP configura el comportamiento de la pasarela de pagos.
type PSP struct {
	Outcome               string  `json:"outcome"`
	WebhookDelayMs        int     `json:"webhookDelayMs"`
	DuplicateRate         float64 `json:"duplicateRate"`
	WebhookBeforeResponse bool    `json:"webhookBeforeResponse"`
	// InvalidRate es la probabilidad (0 a 1) de que el webhook salga con el cuerpo corrupto
	// (firmado sobre esos mismos bytes, para que el rechazo sea por formato y no por firma).
	InvalidRate float64 `json:"invalidRate"`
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

// ProfileAnnexB es el nombre del perfil con los fallos mínimos del Anexo B del enunciado.
const ProfileAnnexB = "annex-b"

// AnnexB es el perfil opcional del Anexo B: cotizador con 500 en el 5 % y latencia de 100 ms a 3 s,
// 10 % de webhooks duplicados y 5 % de webhooks con formato inválido. El emisor sigue en OK con
// timeoutMs 30000: el orquestador espera 10 s (ADR-0005), así que un valor menor nunca daría timeout.
// Para el timeout con póliza emitida, se activa a pedido con POST /chaos (issuer.mode TIMEOUT_BUT_ISSUED).
func AnnexB() Config {
	return Config{
		Quoter: Quoter{ErrorRate: 0.05, LatencyMs: Latency{Min: 100, Max: 3000}, ValiditySeconds: 30 * 24 * 3600},
		PSP:    PSP{Outcome: OutcomeApproved, WebhookDelayMs: 1000, DuplicateRate: 0.10, InvalidRate: 0.05},
		Issuer: Issuer{Mode: ModeOK, TimeoutMs: 30000},
	}
}

// Profile devuelve la configuración inicial del perfil; vacío es el camino feliz por defecto.
func Profile(name string) (Config, error) {
	switch name {
	case "":
		return Default(), nil
	case ProfileAnnexB:
		return AnnexB(), nil
	}
	return Config{}, fmt.Errorf("perfil de caos desconocido %q (usa %q o déjalo vacío)", name, ProfileAnnexB)
}

// Validate comprueba que los valores sean coherentes.
func (c Config) Validate() error {
	if c.Quoter.ErrorRate < 0 || c.Quoter.ErrorRate > 1 {
		return errors.New("quoter.errorRate debe estar entre 0 y 1")
	}
	if c.Quoter.LatencyMs.Min < 0 || c.Quoter.LatencyMs.Max < c.Quoter.LatencyMs.Min {
		return errors.New("quoter.latencyMs: min no puede ser negativo ni mayor que max")
	}
	if c.Quoter.InvalidRate < 0 || c.Quoter.InvalidRate > 1 {
		return errors.New("quoter.invalidRate debe estar entre 0 y 1")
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
	if c.PSP.InvalidRate < 0 || c.PSP.InvalidRate > 1 {
		return errors.New("psp.invalidRate debe estar entre 0 y 1")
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

// NewStoreWith crea un almacén que arranca con cfg (p. ej. un perfil). Reset sigue volviendo al camino feliz.
func NewStoreWith(cfg Config) *Store { return &Store{cfg: cfg} }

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
