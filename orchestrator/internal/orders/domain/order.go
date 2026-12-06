package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidTransition se devuelve cuando se pide un cambio de estado no permitido.
var ErrInvalidTransition = errors.New("orders: transición de estado no permitida")

// ErrEmptyPolicyNumber se devuelve al emitir una orden sin número de póliza.
var ErrEmptyPolicyNumber = errors.New("orders: el número de póliza está vacío")

// InvalidTransitionError dice qué transición se rechazó.
type InvalidTransitionError struct {
	From, To Status
}

func (e *InvalidTransitionError) Error() string {
	return fmt.Sprintf("%v: %s -> %s", ErrInvalidTransition, e.From, e.To)
}

// Unwrap permite comparar con errors.Is(err, ErrInvalidTransition).
func (e *InvalidTransitionError) Unwrap() error { return ErrInvalidTransition }

// Order es una orden de póliza. Solo lleva la placa enmascarada: el dato en claro
// no sale de la capa de persistencia (ADR-0007).
type Order struct {
	ID            string
	Status        Status
	PlateMasked   string
	VehicleYear   int
	VehicleType   string
	CityCode      string
	PolicyNumber  string
	Version       int
	CorrelationID string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TransitionTo devuelve la orden en el nuevo estado, con la versión incrementada,
// o un error si la transición no está permitida. No modifica la orden original.
func (o Order) TransitionTo(to Status) (Order, error) {
	if !o.Status.CanTransitionTo(to) {
		return Order{}, &InvalidTransitionError{From: o.Status, To: to}
	}
	o.Status = to
	o.Version++
	return o, nil
}

// Issue lleva la orden de ISSUING a ISSUED y le asigna el número de póliza. Una
// orden emitida siempre tiene número de póliza (la base lo exige también).
func (o Order) Issue(policyNumber string) (Order, error) {
	policyNumber = strings.TrimSpace(policyNumber)
	if policyNumber == "" {
		return Order{}, ErrEmptyPolicyNumber
	}
	next, err := o.TransitionTo(StatusIssued)
	if err != nil {
		return Order{}, err
	}
	next.PolicyNumber = policyNumber
	return next, nil
}
