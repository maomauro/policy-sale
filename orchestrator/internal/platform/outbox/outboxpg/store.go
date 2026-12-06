// Package outboxpg es la cola del outbox en PostgreSQL (tabla outbox_messages).
package outboxpg

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox"
)

// Store es la cola del outbox en PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

var _ outbox.Store = (*Store)(nil)

// New crea la cola.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Claim implementa outbox.Store. El bloqueo FOR UPDATE SKIP LOCKED dura solo lo que tarda
// este UPDATE: la transacción termina antes de llamar a nadie (ADR-0005).
func (s *Store) Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]outbox.Message, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT id FROM outbox_messages
			WHERE (status = 'PENDING' AND next_attempt_at <= $1)
			   OR (status = 'IN_FLIGHT' AND locked_until < $1)
			ORDER BY next_attempt_at, created_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox_messages m
		SET status = 'IN_FLIGHT', attempts = m.attempts + 1, locked_until = $3, updated_at = now()
		FROM due
		WHERE m.id = due.id
		RETURNING m.id::text, m.order_id::text, m.type, m.payload, m.attempts`,
		now, limit, now.Add(lease))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []outbox.Message
	for rows.Next() {
		var m outbox.Message
		if err := rows.Scan(&m.ID, &m.OrderID, &m.Type, &m.Payload, &m.Attempts); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// Retry implementa outbox.Store. Solo actúa si el mensaje sigue IN_FLIGHT con el mismo
// número de intento con el que se reclamó: cada Claim lo sube, así que si otro relay lo
// reclamó tras vencer el plazo, el número ya no coincide y no se pisa su trabajo.
func (s *Store) Retry(ctx context.Context, id string, attempts int, at time.Time) error {
	return s.requeue(ctx, id, attempts, at, false)
}

// Defer implementa outbox.Store.
func (s *Store) Defer(ctx context.Context, id string, attempts int, at time.Time) error {
	return s.requeue(ctx, id, attempts, at, true)
}

func (s *Store) requeue(ctx context.Context, id string, attempts int, at time.Time, refund bool) error {
	query := `UPDATE outbox_messages
		SET status = 'PENDING', next_attempt_at = $2, locked_until = NULL, updated_at = now()
		WHERE id = $1 AND status = 'IN_FLIGHT' AND attempts = $3`
	if refund {
		query = `UPDATE outbox_messages
		SET status = 'PENDING', next_attempt_at = $2, locked_until = NULL,
		    attempts = GREATEST(attempts - 1, 0), updated_at = now()
		WHERE id = $1 AND status = 'IN_FLIGHT' AND attempts = $3`
	}
	if _, err := s.pool.Exec(ctx, query, id, at, attempts); err != nil {
		return fmt.Errorf("outbox: reprogramar el mensaje: %w", err)
	}
	return nil
}
