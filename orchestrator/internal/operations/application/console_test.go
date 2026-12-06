package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	ordersdomain "github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
)

// fakeOrders implementa solo lo que usa Console; el resto del puerto queda nil.
type fakeOrders struct {
	ordersapp.Repository
	order       ordersdomain.Order
	getErr      error
	transitions []ordersapp.Change
	transErr    error
}

func (f *fakeOrders) Get(context.Context, string) (ordersdomain.Order, error) {
	return f.order, f.getErr
}

func (f *fakeOrders) Transition(_ context.Context, current ordersdomain.Order, c ordersapp.Change) (ordersdomain.Order, error) {
	f.transitions = append(f.transitions, c)
	if f.transErr != nil {
		return ordersdomain.Order{}, f.transErr
	}
	return current.TransitionTo(c.To)
}

func newConsole(status ordersdomain.Status) (*Console, *fakeOrders) {
	repo := &fakeOrders{order: ordersdomain.Order{ID: "ord-1", Status: status, Version: 3}}
	return NewConsole(nil, repo), repo
}

func TestAct_RetryIssueLlevaLaOrdenAIssuingYEncolaLaEmision(t *testing.T) {
	c, repo := newConsole(ordersdomain.StatusRefundRequired)
	order, err := c.Act(context.Background(), "ord-1", "op-1", ActionRetryIssue, "el emisor ya se recuperó", "corr-1")
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != ordersdomain.StatusIssuing || len(repo.transitions) != 1 {
		t.Fatalf("estado=%s transiciones=%d", order.Status, len(repo.transitions))
	}
	ch := repo.transitions[0]
	if ch.CorrelationID != "corr-1" || ch.OpsAction == nil || *ch.OpsAction != (ordersapp.OpsActionRecord{
		OperatorID: "op-1", Action: "retry-issue", Reason: "el emisor ya se recuperó"}) {
		t.Fatalf("cambio inesperado: %+v", ch)
	}
	var payload map[string]string
	if ch.Outbox == nil || ch.Outbox.Type != ordersapp.IssuePolicyType || json.Unmarshal(ch.Outbox.Payload, &payload) != nil || payload["orderId"] != "ord-1" {
		t.Fatalf("debe encolar la emisión de la orden: %+v", ch.Outbox)
	}
}

func TestAct_MarkReversalLlevaLaOrdenARefundedSinEncolarNada(t *testing.T) {
	c, repo := newConsole(ordersdomain.StatusRefundRequired)
	order, err := c.Act(context.Background(), "ord-1", "op-1", ActionMarkReversal, "devuelto por la pasarela", "corr-1")
	if err != nil {
		t.Fatal(err)
	}
	ch := repo.transitions[0]
	if order.Status != ordersdomain.StatusRefunded || ch.Outbox != nil || ch.OpsAction.Action != "mark-reversal" {
		t.Fatalf("estado=%s cambio=%+v", order.Status, ch)
	}
}

func TestAct_SoloAplicaDesdeRefundRequired(t *testing.T) {
	for _, status := range []ordersdomain.Status{
		ordersdomain.StatusCreated, ordersdomain.StatusQuoted, ordersdomain.StatusPaymentPending, ordersdomain.StatusPaid,
		ordersdomain.StatusIssuing, ordersdomain.StatusIssued, ordersdomain.StatusFailed, ordersdomain.StatusRefunded,
	} {
		for _, action := range []string{ActionRetryIssue, ActionMarkReversal} {
			c, repo := newConsole(status)
			_, err := c.Act(context.Background(), "ord-1", "op-1", action, "motivo", "corr-1")
			var invalid *InvalidStateError
			if !errors.As(err, &invalid) || invalid.Status != status || len(repo.transitions) != 0 {
				t.Fatalf("%s desde %s: err=%v transiciones=%d", action, status, err, len(repo.transitions))
			}
		}
	}
}

func TestAct_AccionDesconocidaYOrdenInexistente(t *testing.T) {
	c, repo := newConsole(ordersdomain.StatusRefundRequired)
	if _, err := c.Act(context.Background(), "ord-1", "op-1", "borrar", "motivo", "corr-1"); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("acción desconocida: %v", err)
	}
	repo.getErr = ordersapp.ErrNotFound
	if _, err := c.Act(context.Background(), "ord-9", "op-1", ActionRetryIssue, "motivo", "corr-1"); !errors.Is(err, ordersapp.ErrNotFound) {
		t.Fatalf("orden inexistente: %v", err)
	}
}

func TestAct_UnConflictoDeVersionSePropaga(t *testing.T) {
	c, repo := newConsole(ordersdomain.StatusRefundRequired)
	repo.transErr = ordersapp.ErrConflict
	if _, err := c.Act(context.Background(), "ord-1", "op-1", ActionMarkReversal, "motivo", "corr-1"); !errors.Is(err, ordersapp.ErrConflict) {
		t.Fatalf("debe propagar ErrConflict: %v", err)
	}
}

func TestCursor_IdaYVuelta(t *testing.T) {
	in := Cursor{CreatedAt: time.Date(2026, 12, 6, 17, 30, 15, 123456000, time.UTC), ID: "0d6f0f3e-83d7-4f4c-8a9f-4a2a2b7f9a10"}
	out, err := DecodeCursor(in.Encode())
	if err != nil || !out.CreatedAt.Equal(in.CreatedAt) || out.ID != in.ID {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	for _, bad := range []string{"", "***", "bm8tZXMtdW4tY3Vyc29y", Cursor{ID: ""}.Encode()} {
		if _, err := DecodeCursor(bad); err == nil {
			t.Fatalf("%q no debe decodificar", bad)
		}
	}
}
