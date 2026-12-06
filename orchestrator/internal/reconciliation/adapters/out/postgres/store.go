// Package postgres es el almacén de la reconciliación en PostgreSQL.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/reconciliation/application"
)

// Store implementa application.Store.
type Store struct {
	pool *pgxpool.Pool
}

var _ application.Store = (*Store)(nil)

// New crea el almacén.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Claim implementa application.Store. El bloqueo FOR UPDATE SKIP LOCKED dura solo lo que tarda esta
// transacción: el evento del intento queda confirmado antes de llamar a nadie, y es lo que impide que
// otra instancia (o la próxima vuelta) tome la misma orden de inmediato.
//
// Una orden está atascada si lleva más de stuckAfter sin cambiar de estado: orders.updated_at solo
// se mueve con un cambio de estado, así que también marca cuándo entró al estado actual, que es
// desde donde se cuentan los intentos.
func (s *Store) Claim(ctx context.Context, statuses []domain.Status, stuckAfter, minGap time.Duration, limit int) ([]application.Candidate, error) {
	names := make([]string, len(statuses))
	for i, st := range statuses {
		names[i] = string(st)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("reconciliation: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	rows, err := tx.Query(ctx, `
		SELECT o.id::text, o.status, o.correlation_id
		FROM orders o
		WHERE o.status = ANY($1)
		  AND o.updated_at < now() - make_interval(secs => $2)
		  AND NOT EXISTS (
		      SELECT 1 FROM order_events e
		      WHERE e.order_id = o.id AND e.type = 'RECONCILIATION_ATTEMPT'
		        AND e.created_at > now() - make_interval(secs => $3))
		ORDER BY o.updated_at
		LIMIT $4
		FOR UPDATE OF o SKIP LOCKED`,
		names, stuckAfter.Seconds(), minGap.Seconds(), limit)
	if err != nil {
		return nil, fmt.Errorf("reconciliation: buscar órdenes atascadas: %w", err)
	}
	var out []application.Candidate
	for rows.Next() {
		var c application.Candidate
		var status string
		if err := rows.Scan(&c.OrderID, &status, &c.CorrelationID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("reconciliation: leer una orden atascada: %w", err)
		}
		c.Status = domain.Status(status)
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reconciliation: buscar órdenes atascadas: %w", err)
	}

	// Con la fila ya bloqueada, se vuelve a comprobar con una consulta nueva que nadie registró un
	// intento reciente: otra instancia pudo confirmar el suyo justo después de que la búsqueda de
	// arriba tomara su instantánea, y esa búsqueda no lo habría visto. Quien tiene el bloqueo de la
	// orden es el único que puede registrar su intento, así que esta comprobación es definitiva.
	claimed := out[:0]
	for _, c := range out {
		err := tx.QueryRow(ctx,
			`INSERT INTO order_events (order_id, type, from_status, correlation_id)
			 SELECT $1::uuid, 'RECONCILIATION_ATTEMPT', $2::text, $3::text
			 WHERE NOT EXISTS (
			     SELECT 1 FROM order_events
			     WHERE order_id = $1::uuid AND type = 'RECONCILIATION_ATTEMPT'
			       AND created_at > now() - make_interval(secs => $4::float8))
			 RETURNING id::text`,
			c.OrderID, string(c.Status), c.CorrelationID, minGap.Seconds()).Scan(&c.AttemptID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // otra instancia ya la tomó
		}
		if err != nil {
			return nil, fmt.Errorf("reconciliation: registrar el intento: %w", err)
		}
		// Los intentos de la orden desde que entró a su estado actual, contando este.
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM order_events
			 WHERE order_id = $1 AND type = 'RECONCILIATION_ATTEMPT'
			   AND created_at >= (SELECT updated_at FROM orders WHERE id = $1)`,
			c.OrderID).Scan(&c.Attempt); err != nil {
			return nil, fmt.Errorf("reconciliation: contar los intentos: %w", err)
		}
		claimed = append(claimed, c)
	}
	out = claimed
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("reconciliation: confirmar el reclamo: %w", err)
	}
	return out, nil
}

// Record implementa application.Store.
func (s *Store) Record(ctx context.Context, attemptID string, response []byte) error {
	if _, err := s.pool.Exec(ctx,
		`UPDATE order_events SET third_party_response = $2::jsonb WHERE id = $1 AND type = 'RECONCILIATION_ATTEMPT'`,
		attemptID, string(response)); err != nil {
		return fmt.Errorf("reconciliation: anotar el resultado del intento: %w", err)
	}
	return nil
}

// Release implementa application.Store.
func (s *Store) Release(ctx context.Context, attemptID string) error {
	if _, err := s.pool.Exec(ctx,
		`DELETE FROM order_events WHERE id = $1 AND type = 'RECONCILIATION_ATTEMPT'`, attemptID); err != nil {
		return fmt.Errorf("reconciliation: liberar el intento: %w", err)
	}
	return nil
}

// EnsureIssueMessage implementa application.Store. El índice único parcial de outbox_messages
// impide dos mensajes activos del mismo tipo para la orden, así que el encolado es seguro aunque
// el relay o la reconciliación de otra instancia coincidan.
func (s *Store) EnsureIssueMessage(ctx context.Context, orderID string) (application.IssueMessage, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO outbox_messages (order_id, type, payload)
		SELECT o.id, $2::text, jsonb_build_object('orderId', o.id::text) FROM orders o
		WHERE o.id = $1 AND o.status = 'ISSUING'
		ON CONFLICT (order_id, type) WHERE status IN ('PENDING', 'IN_FLIGHT') DO NOTHING`,
		orderID, ordersapp.IssuePolicyType)
	if err != nil {
		return "", fmt.Errorf("reconciliation: encolar la emisión: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return application.IssueMessageRequeued, nil
	}
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return application.IssueNotIssuing, nil
		}
		return "", fmt.Errorf("reconciliation: leer la orden: %w", err)
	}
	if domain.Status(status) != domain.StatusIssuing {
		return application.IssueNotIssuing, nil
	}
	return application.IssueMessageActive, nil
}
