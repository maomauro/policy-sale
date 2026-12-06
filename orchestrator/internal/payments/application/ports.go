// Package application define lo que el orquestador necesita de la pasarela de pagos (puerto).
package application

import (
	"context"
	"errors"
)

var (
	// ErrRejected: la pasarela rechazó la solicitud (4xx).
	ErrRejected = errors.New("payments: la pasarela rechazó la solicitud")
	// ErrUnavailable: la pasarela respondió con un error 5xx; no creó el pago.
	ErrUnavailable = errors.New("payments: la pasarela no está disponible")
	// ErrUnknownOutcome: no se sabe si la pasarela creó el pago (se cortó la
	// conexión o la respuesta es ilegible). La reconciliación lo consulta por orderId.
	ErrUnknownOutcome = errors.New("payments: no se sabe si la pasarela creó el pago")
)

// Request crea un pago. OrderID es la referencia: el mismo OrderID devuelve el
// mismo pago, así que repetir la llamada es seguro (ADR-0011).
type Request struct {
	OrderID       string
	Amount        string // decimal en texto, por ejemplo "1200000.00"
	Currency      string
	CorrelationID string
}

// Payment es el pago creado.
type Payment struct {
	ProviderPaymentID string
	Status            string
	// Raw es la respuesta tal como llegó (JSON), para guardarla en el evento.
	Raw []byte
}

// Gateway crea pagos en la pasarela.
type Gateway interface {
	CreatePayment(ctx context.Context, req Request) (Payment, error)
}
