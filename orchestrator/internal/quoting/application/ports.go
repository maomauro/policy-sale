// Package application define lo que el orquestador necesita del cotizador (puerto).
package application

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrRejected: el cotizador rechazó la solicitud (4xx). Reintentar no sirve.
	ErrRejected = errors.New("quoting: el cotizador rechazó la solicitud")
	// ErrUnavailable: el cotizador falló o respondió algo inválido. Se puede reintentar.
	ErrUnavailable = errors.New("quoting: el cotizador no está disponible")
	// ErrCircuitOpen: el circuit breaker del cotizador está abierto y no se hizo la llamada.
	// También es un ErrUnavailable, pero reintentar en el momento no sirve.
	ErrCircuitOpen = fmt.Errorf("quoting: circuit breaker del cotizador abierto: %w", ErrUnavailable)
)

// Request es lo que se le pide al cotizador. No lleva placa ni documento.
type Request struct {
	OrderID       string
	VehicleYear   int
	VehicleType   string
	CityCode      string
	CorrelationID string
}

// Quote es la cotización recibida.
type Quote struct {
	ProviderQuoteID string
	Premium         string // decimal en texto, por ejemplo "1200000.00"
	Currency        string
	ValidUntil      time.Time
	// Raw es la respuesta tal como llegó (JSON), para guardarla en el evento.
	Raw []byte
}

// Quoter cotiza una orden.
type Quoter interface {
	Quote(ctx context.Context, req Request) (Quote, error)
}
