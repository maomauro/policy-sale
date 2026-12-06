package domain

import (
	"errors"
	"testing"
)

var todos = []Status{
	StatusCreated, StatusQuoted, StatusPaymentPending, StatusPaid, StatusIssuing,
	StatusIssued, StatusFailed, StatusRefundRequired, StatusRefunded,
}

func TestRC08_TransicionesSoloLasPermitidas(t *testing.T) {
	permitidas := map[[2]Status]bool{
		{StatusCreated, StatusQuoted}:          true,
		{StatusCreated, StatusFailed}:          true,
		{StatusQuoted, StatusPaymentPending}:   true,
		{StatusQuoted, StatusFailed}:           true,
		{StatusPaymentPending, StatusPaid}:     true,
		{StatusPaymentPending, StatusFailed}:   true,
		{StatusPaid, StatusIssuing}:            true,
		{StatusIssuing, StatusIssued}:          true,
		{StatusIssuing, StatusRefundRequired}:  true,
		{StatusFailed, StatusRefundRequired}:   true,
		{StatusRefundRequired, StatusIssuing}:  true,
		{StatusRefundRequired, StatusRefunded}: true,
	}
	for _, from := range todos {
		for _, to := range todos {
			want := permitidas[[2]Status{from, to}]
			if got := from.CanTransitionTo(to); got != want {
				t.Errorf("%s -> %s: CanTransitionTo = %v, se esperaba %v", from, to, got, want)
			}
		}
	}
}

func TestRC08_EstadosFinalesNoTienenSalida(t *testing.T) {
	for _, final := range []Status{StatusIssued, StatusRefunded} {
		for _, to := range todos {
			if final.CanTransitionTo(to) {
				t.Errorf("%s es final y no debe pasar a %s", final, to)
			}
		}
	}
}

func TestStatus_Valid(t *testing.T) {
	for _, s := range todos {
		if !s.Valid() {
			t.Errorf("%s debía ser válido", s)
		}
	}
	if Status("INVENTADO").Valid() || Status("").Valid() {
		t.Error("un estado desconocido no debe ser válido")
	}
}

func TestTransitionTo_AvanzaYIncrementaLaVersion(t *testing.T) {
	original := Order{ID: "o-1", Status: StatusCreated, Version: 4}
	next, err := original.TransitionTo(StatusQuoted)
	if err != nil {
		t.Fatal(err)
	}
	if next.Status != StatusQuoted || next.Version != 5 {
		t.Fatalf("resultado inesperado: %+v", next)
	}
	if original.Status != StatusCreated || original.Version != 4 {
		t.Fatal("la orden original no debe modificarse")
	}
}

func TestTransitionTo_RechazaLasInvalidas(t *testing.T) {
	o := Order{Status: StatusCreated}
	_, err := o.TransitionTo(StatusPaid)
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("se esperaba ErrInvalidTransition, llegó %v", err)
	}
	var ite *InvalidTransitionError
	if !errors.As(err, &ite) || ite.From != StatusCreated || ite.To != StatusPaid {
		t.Fatalf("el error debe decir la transición rechazada: %v", err)
	}
	if _, err := o.TransitionTo(StatusCreated); err == nil {
		t.Fatal("quedarse en el mismo estado no es una transición")
	}
}

func TestIssue_GuardaElNumeroDePoliza(t *testing.T) {
	o := Order{Status: StatusIssuing, Version: 7}
	issued, err := o.Issue("POL-001")
	if err != nil {
		t.Fatal(err)
	}
	if issued.Status != StatusIssued || issued.PolicyNumber != "POL-001" || issued.Version != 8 {
		t.Fatalf("resultado inesperado: %+v", issued)
	}
	if o.PolicyNumber != "" || o.Status != StatusIssuing {
		t.Fatal("la orden original no debe modificarse")
	}
}

func TestIssue_ExigeNumeroDePolizaYEstadoIssuing(t *testing.T) {
	if _, err := (Order{Status: StatusIssuing}).Issue("  "); !errors.Is(err, ErrEmptyPolicyNumber) {
		t.Fatalf("se esperaba ErrEmptyPolicyNumber, llegó %v", err)
	}
	if _, err := (Order{Status: StatusPaid}).Issue("POL-001"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("se esperaba ErrInvalidTransition, llegó %v", err)
	}
}
