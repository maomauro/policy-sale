// Package application define lo que el dominio de órdenes necesita del exterior
// (puertos). Los adaptadores (por ejemplo, PostgreSQL) los implementan.
package application

import (
	"context"
	"errors"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
)

var (
	// ErrNotFound: no existe la orden pedida.
	ErrNotFound = errors.New("orders: orden no encontrada")
	// ErrIdempotencyKeyReused: la misma clave llegó con un cuerpo distinto.
	ErrIdempotencyKeyReused = errors.New("orders: la clave de idempotencia ya se usó con otra solicitud")
	// ErrConflict: la orden cambió mientras se procesaba (bloqueo optimista por version).
	ErrConflict = errors.New("orders: la orden cambió mientras se procesaba")
)

// NewOrder son los datos con los que se crea una orden. La placa y el documento
// llegan en claro y el repositorio los protege antes de guardarlos.
type NewOrder struct {
	Plate         string
	Document      string
	VehicleYear   int
	VehicleType   string
	CityCode      string
	CorrelationID string
}

// Repository es el puerto de persistencia de las órdenes.
type Repository interface {
	// CreateWithKey guarda, en una sola transacción, la clave de idempotencia y la
	// orden CREATED. Si la clave ya existe con el mismo requestHash, devuelve la
	// orden existente y created=false; con otro requestHash, ErrIdempotencyKeyReused.
	CreateWithKey(ctx context.Context, in NewOrder, key, requestHash string) (order domain.Order, created bool, err error)

	// Get devuelve la orden, o ErrNotFound.
	Get(ctx context.Context, id string) (domain.Order, error)

	// Transition lleva la orden al nuevo estado y registra el evento STATE_CHANGE en
	// la misma transacción. Falla con domain.ErrInvalidTransition si el cambio no
	// está permitido y con ErrConflict si otro proceso modificó la orden antes.
	// thirdPartyResponse, si no está vacío, es JSON y se guarda en el evento.
	Transition(ctx context.Context, current domain.Order, to domain.Status, correlationID string, thirdPartyResponse []byte) (domain.Order, error)
}
