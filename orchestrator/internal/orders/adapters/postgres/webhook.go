package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

// lockOrder lee la orden y la bloquea hasta que termine la transacción, para que
// los avisos y los cambios de estado de una misma orden se procesen de a uno.
func lockOrder(ctx context.Context, tx pgx.Tx, id string) (domain.Order, error) {
	order, err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1 FOR UPDATE`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return domain.Order{}, application.ErrNotFound
		}
		return domain.Order{}, fmt.Errorf("orders: bloquear la orden: %w", err)
	}
	return order, nil
}

// paymentEventChange arma el cambio de estado que provoca un aviso. Al pasar a PAID
// encola la emisión en la misma transacción (ADR-0001).
func paymentEventChange(order domain.Order, to domain.Status, correlationID, eventID, paymentID string, status string, occurredAt time.Time) (application.Change, error) {
	response, err := json.Marshal(map[string]string{
		"eventId": eventID, "paymentId": paymentID, "status": status,
		"occurredAt": occurredAt.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return application.Change{}, fmt.Errorf("orders: armar la respuesta del aviso: %w", err)
	}
	change := application.Change{To: to, CorrelationID: correlationID, ThirdPartyResponse: response}
	if to == domain.StatusPaid {
		change.Outbox = application.IssuePolicyMessage(order.ID)
	}
	return change, nil
}

func eventResult(o domain.EventOutcome) paymentsapp.EventResult {
	switch o {
	case domain.OutcomeApplied:
		return paymentsapp.EventApplied
	case domain.OutcomePending:
		return paymentsapp.EventPending
	}
	return paymentsapp.EventIgnored
}

// RegisterPaymentEvent implementa application.Repository.
func (r *Repository) RegisterPaymentEvent(ctx context.Context, ev paymentsapp.Event, correlationID string) (paymentsapp.EventResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	order, err := lockOrder(ctx, tx, ev.OrderID)
	if errors.Is(err, application.ErrNotFound) {
		return paymentsapp.EventUnknownOrder, nil
	}
	if err != nil {
		return "", err
	}

	reaction := domain.ReactToPayment(order.Status, domain.PaymentResult(ev.Status))

	// El eventId es único: si ya se registró, no se hace nada más.
	tag, err := tx.Exec(ctx,
		`INSERT INTO webhook_events (order_id, provider_payment_id, provider_event_id, payment_id, status, occurred_at, outcome)
		 VALUES ($1, $2, $3, (SELECT id FROM payments WHERE order_id = $1 AND provider_payment_id = $2), $4, $5, $6)
		 ON CONFLICT (provider_event_id) DO NOTHING`,
		order.ID, ev.PaymentID, ev.EventID, ev.Status, ev.OccurredAt, string(reaction.Outcome))
	if err != nil {
		return "", fmt.Errorf("orders: registrar el aviso de pago: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return paymentsapp.EventDuplicate, nil
	}

	if reaction.To != "" {
		change, err := paymentEventChange(order, reaction.To, correlationID, ev.EventID, ev.PaymentID, ev.Status, ev.OccurredAt)
		if err != nil {
			return "", err
		}
		if _, err := r.transitionTx(ctx, tx, order, change); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("orders: confirmar el aviso de pago: %w", err)
	}
	return eventResult(reaction.Outcome), nil
}

type pendingEvent struct {
	id         string
	eventID    string
	paymentID  string
	status     string
	occurredAt time.Time
}

// ApplyPendingPaymentEvents implementa application.Repository.
func (r *Repository) ApplyPendingPaymentEvents(ctx context.Context, orderID, correlationID string) (domain.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	order, err := lockOrder(ctx, tx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	if order.Status != domain.StatusPaymentPending {
		return order, nil
	}

	rows, err := tx.Query(ctx,
		`SELECT id::text, provider_event_id, provider_payment_id, status, occurred_at
		 FROM webhook_events WHERE order_id = $1 AND outcome = 'PENDING'
		 ORDER BY received_at, id FOR UPDATE`, order.ID)
	if err != nil {
		return domain.Order{}, fmt.Errorf("orders: leer los avisos pendientes: %w", err)
	}
	var pending []pendingEvent
	for rows.Next() {
		var p pendingEvent
		if err := rows.Scan(&p.id, &p.eventID, &p.paymentID, &p.status, &p.occurredAt); err != nil {
			rows.Close()
			return domain.Order{}, fmt.Errorf("orders: leer un aviso pendiente: %w", err)
		}
		pending = append(pending, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return domain.Order{}, fmt.Errorf("orders: leer los avisos pendientes: %w", err)
	}

	for _, p := range pending {
		reaction := domain.ReactToPayment(order.Status, domain.PaymentResult(p.status))
		if reaction.Outcome == domain.OutcomePending {
			break
		}
		if reaction.To != "" {
			change, err := paymentEventChange(order, reaction.To, correlationID, p.eventID, p.paymentID, p.status, p.occurredAt)
			if err != nil {
				return domain.Order{}, err
			}
			if order, err = r.transitionTx(ctx, tx, order, change); err != nil {
				return domain.Order{}, err
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE webhook_events SET outcome = $2,
			        payment_id = (SELECT id FROM payments WHERE order_id = $3 AND provider_payment_id = $4)
			 WHERE id = $1`, p.id, string(reaction.Outcome), order.ID, p.paymentID); err != nil {
			return domain.Order{}, fmt.Errorf("orders: marcar el aviso como %s: %w", reaction.Outcome, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, fmt.Errorf("orders: confirmar los avisos pendientes: %w", err)
	}
	return order, nil
}
