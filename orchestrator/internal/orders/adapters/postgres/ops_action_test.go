package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
)

// refundRequiredOrder deja una orden en REFUND_REQUIRED, con su mensaje de emisión ya agotado (DEAD).
func refundRequiredOrder(t *testing.T, repo *Repository, pool *pgxpool.Pool) domain.Order {
	t.Helper()
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-ops", "hash-ops")
	order = advance(t, repo, order,
		application.Change{To: domain.StatusQuoted},
		application.Change{To: domain.StatusPaymentPending},
		application.Change{To: domain.StatusPaid, Outbox: application.IssuePolicyMessage(order.ID)},
		application.Change{To: domain.StatusIssuing},
		application.Change{To: domain.StatusRefundRequired},
	)
	if _, err := pool.Exec(ctx, `UPDATE outbox_messages SET status = 'DEAD' WHERE order_id = $1`, order.ID); err != nil {
		t.Fatal(err)
	}
	return order
}

func newOperator(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO operators (username, credential_hash) VALUES ('ana', 'h') RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOpsAction_RetryIssueGuardaLaAccionElEventoYEncolaLaEmisionEnUnaTransaccion(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order := refundRequiredOrder(t, repo, pool)
	operator := newOperator(t, pool)

	got, err := repo.Transition(ctx, order, application.Change{
		To: domain.StatusIssuing, CorrelationID: "corr-op", Outbox: application.IssuePolicyMessage(order.ID),
		OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: "retry-issue", Reason: "el emisor volvió"},
	})
	if err != nil || got.Status != domain.StatusIssuing {
		t.Fatalf("orden=%+v err=%v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM ops_actions WHERE order_id = $1 AND operator_id = $2
		AND action = 'retry-issue' AND reason = 'el emisor volvió'`, order.ID, operator); n != 1 {
		t.Fatalf("acciones guardadas: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND from_status = 'REFUND_REQUIRED'
		AND to_status = 'ISSUING' AND correlation_id = 'corr-op'`, order.ID); n != 1 {
		t.Fatalf("eventos del cambio: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND status = 'PENDING' AND type = 'ISSUE_POLICY'`, order.ID); n != 1 {
		t.Fatalf("mensajes pendientes: %d", n)
	}
}

func TestOpsAction_MarkReversalLlevaLaOrdenARefundedSinEncolarNada(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order := refundRequiredOrder(t, repo, pool)
	operator := newOperator(t, pool)

	got, err := repo.Transition(ctx, order, application.Change{
		To: domain.StatusRefunded, CorrelationID: "corr-op",
		OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: "mark-reversal", Reason: "devuelto"},
	})
	if err != nil || got.Status != domain.StatusRefunded {
		t.Fatalf("orden=%+v err=%v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM ops_actions WHERE order_id = $1 AND action = 'mark-reversal'`, order.ID); n != 1 {
		t.Fatalf("acciones guardadas: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND status = 'PENDING'`, order.ID); n != 0 {
		t.Fatalf("no debe encolar nada: %d", n)
	}
}

func TestOpsAction_UnOperadorInexistenteRevierteTambienElCambioDeEstado(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order := refundRequiredOrder(t, repo, pool)

	_, err := repo.Transition(ctx, order, application.Change{
		To: domain.StatusRefunded, CorrelationID: "corr-op",
		OpsAction: &application.OpsActionRecord{OperatorID: "00000000-0000-0000-0000-0000000000ff", Action: "mark-reversal", Reason: "x"},
	})
	if err == nil {
		t.Fatal("un operador que no existe debe fallar")
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusRefundRequired {
		t.Fatalf("la orden debía seguir en REFUND_REQUIRED y está en %s", s)
	}
	if n := count(t, pool, `SELECT count(*) FROM ops_actions WHERE order_id = $1`, order.ID); n != 0 {
		t.Fatalf("no debe quedar ninguna acción: %d", n)
	}
}

func TestOpsAction_UnaAccionIncompletaOQueNoCorrespondeEsInvalida(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order := refundRequiredOrder(t, repo, pool)
	operator := newOperator(t, pool)

	for name, c := range map[string]application.Change{
		"sin operador":         {To: domain.StatusRefunded, OpsAction: &application.OpsActionRecord{Action: "mark-reversal", Reason: "x"}},
		"sin motivo":           {To: domain.StatusRefunded, OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: "mark-reversal", Reason: "  "}},
		"acción desconocida":   {To: domain.StatusRefunded, OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: "borrar", Reason: "x"}},
		"estado que no aplica": {To: domain.StatusIssued, PolicyNumber: "P", OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: "retry-issue", Reason: "x"}},
	} {
		c.CorrelationID = "corr-op"
		if _, err := repo.Transition(ctx, order, c); !errors.Is(err, application.ErrInvalidChange) {
			t.Fatalf("%s: se esperaba ErrInvalidChange y fue %v", name, err)
		}
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusRefundRequired {
		t.Fatalf("la orden no debía cambiar: %s", s)
	}
}

func TestOpsAction_DosOperadoresSobreLaMismaOrdenSoloUnoGana(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order := refundRequiredOrder(t, repo, pool)
	operator := newOperator(t, pool)
	mk := func(to domain.Status, action string) application.Change {
		return application.Change{To: to, CorrelationID: "corr-op",
			OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: action, Reason: "x"}}
	}

	if _, err := repo.Transition(ctx, order, mk(domain.StatusRefunded, "mark-reversal")); err != nil {
		t.Fatal(err)
	}
	// El segundo operador trabajaba con la versión anterior de la orden.
	_, err := repo.Transition(ctx, order, application.Change{To: domain.StatusIssuing, CorrelationID: "corr-op",
		Outbox:    application.IssuePolicyMessage(order.ID),
		OpsAction: &application.OpsActionRecord{OperatorID: operator, Action: "retry-issue", Reason: "x"}})
	if !errors.Is(err, application.ErrConflict) {
		t.Fatalf("se esperaba ErrConflict y fue %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM ops_actions WHERE order_id = $1`, order.ID); n != 1 {
		t.Fatalf("debe quedar solo la acción que ganó: %d", n)
	}
}
