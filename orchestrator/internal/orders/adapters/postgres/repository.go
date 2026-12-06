// Package postgres implementa en PostgreSQL el repositorio de órdenes.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
)

// Protector cifra y enmascara la placa y el documento (ADR-0007). Solo se descifran
// para pedir la emisión al servicio de emisión (PrepareIssue).
type Protector interface {
	ProtectPlate(plate string) (crypto.Protected, error)
	ProtectDocument(document string) (crypto.Protected, error)
	Decrypt(data []byte, context string) (string, error)
}

// Repository guarda las órdenes en PostgreSQL.
type Repository struct {
	pool      *pgxpool.Pool
	protector Protector
}

var _ application.Repository = (*Repository)(nil)

// NewRepository crea el repositorio.
func NewRepository(pool *pgxpool.Pool, protector Protector) *Repository {
	return &Repository{pool: pool, protector: protector}
}

const orderColumns = `id::text, status, plate_masked, vehicle_year, vehicle_type, city_code,
	policy_number, version, correlation_id, created_at, updated_at`

// scanOrder lee las columnas de orderColumns y, después, las de extra (si la consulta pidió más).
func scanOrder(row pgx.Row, extra ...any) (domain.Order, error) {
	var (
		o           domain.Order
		status      string
		plateMasked *string
		policy      *string
	)
	dest := append([]any{&o.ID, &status, &plateMasked, &o.VehicleYear, &o.VehicleType, &o.CityCode,
		&policy, &o.Version, &o.CorrelationID, &o.CreatedAt, &o.UpdatedAt}, extra...)
	err := row.Scan(dest...)
	if err != nil {
		return domain.Order{}, err
	}
	o.Status = domain.Status(status)
	if plateMasked != nil {
		o.PlateMasked = *plateMasked
	}
	if policy != nil {
		o.PolicyNumber = *policy
	}
	return o, nil
}

// CreateWithKey implementa application.Repository.
func (r *Repository) CreateWithKey(ctx context.Context, in application.NewOrder, key, requestHash string) (domain.Order, bool, error) {
	plate, err := r.protector.ProtectPlate(in.Plate)
	if err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: proteger la placa: %w", err)
	}
	document, err := r.protector.ProtectDocument(in.Document)
	if err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: proteger el documento: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	// Tras el Commit este Rollback no hace nada.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	order, err := scanOrder(tx.QueryRow(ctx,
		`INSERT INTO orders (plate_encrypted, plate_hash, plate_masked, document_encrypted, document_hash,
			vehicle_year, vehicle_type, city_code, correlation_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING `+orderColumns,
		plate.Encrypted, plate.Hash, plate.Masked, document.Encrypted, document.Hash,
		in.VehicleYear, in.VehicleType, in.CityCode, in.CorrelationID))
	if err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: insertar la orden: %w", err)
	}

	// Si otra solicitud con la misma clave está en curso, este INSERT espera a que
	// termine; si ya la guardó, no inserta nada y se devuelve la orden existente.
	tag, err := tx.Exec(ctx,
		`INSERT INTO idempotency_keys (key, request_hash, order_id) VALUES ($1, $2, $3)
		 ON CONFLICT (key) DO NOTHING`, key, requestHash, order.ID)
	if err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: guardar la clave de idempotencia: %w", err)
	}
	if tag.RowsAffected() == 0 {
		_ = tx.Rollback(ctx)
		return r.existing(ctx, key, requestHash)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO order_events (order_id, type, from_status, to_status, correlation_id)
		 VALUES ($1, 'STATE_CHANGE', NULL, $2, $3)`,
		order.ID, string(domain.StatusCreated), in.CorrelationID); err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: registrar el evento de creación: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: confirmar la creación: %w", err)
	}
	return order, true, nil
}

// existing devuelve la orden ligada a una clave ya usada, si el cuerpo es el mismo.
func (r *Repository) existing(ctx context.Context, key, requestHash string) (domain.Order, bool, error) {
	var storedHash, orderID string
	err := r.pool.QueryRow(ctx,
		`SELECT request_hash, order_id::text FROM idempotency_keys WHERE key = $1`, key).
		Scan(&storedHash, &orderID)
	if err != nil {
		return domain.Order{}, false, fmt.Errorf("orders: leer la clave de idempotencia: %w", err)
	}
	if storedHash != requestHash {
		return domain.Order{}, false, application.ErrIdempotencyKeyReused
	}
	order, err := r.Get(ctx, orderID)
	if err != nil {
		return domain.Order{}, false, err
	}
	return order, false, nil
}

// Get implementa application.Repository.
func (r *Repository) Get(ctx context.Context, id string) (domain.Order, error) {
	order, err := scanOrder(r.pool.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return domain.Order{}, application.ErrNotFound
		}
		return domain.Order{}, fmt.Errorf("orders: leer la orden: %w", err)
	}
	return order, nil
}

// LatestQuote implementa application.Repository.
func (r *Repository) LatestQuote(ctx context.Context, orderID string) (application.QuoteRecord, error) {
	var q application.QuoteRecord
	err := r.pool.QueryRow(ctx,
		`SELECT provider_quote_id, premium::text, currency, valid_until
		   FROM quotes WHERE order_id = $1 ORDER BY created_at DESC, id LIMIT 1`, orderID).
		Scan(&q.ProviderQuoteID, &q.Premium, &q.Currency, &q.ValidUntil)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return application.QuoteRecord{}, application.ErrNotFound
		}
		return application.QuoteRecord{}, fmt.Errorf("orders: leer la cotización: %w", err)
	}
	return q, nil
}

// Transition implementa application.Repository.
func (r *Repository) Transition(ctx context.Context, current domain.Order, change application.Change) (domain.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	updated, err := r.transitionTx(ctx, tx, current, change)
	if err != nil {
		return domain.Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, fmt.Errorf("orders: confirmar el cambio de estado: %w", err)
	}
	return updated, nil
}

// transitionTx valida y aplica el cambio dentro de la transacción tx, sin confirmarla.
// Si la orden ya tiene un mensaje de outbox activo del mismo tipo, el nuevo se ignora
// (modelo de datos, decidido el 6 dic 2026): un encolado repetido no debe hacer fallar el cambio.
func (r *Repository) transitionTx(ctx context.Context, tx pgx.Tx, current domain.Order, change application.Change) (domain.Order, error) {
	if strings.TrimSpace(change.CorrelationID) == "" {
		return domain.Order{}, fmt.Errorf("%w: falta el correlationId", application.ErrInvalidChange)
	}
	if change.Outbox != nil && (change.Outbox.Type == "" || !json.Valid(change.Outbox.Payload)) {
		return domain.Order{}, fmt.Errorf("%w: el mensaje de outbox necesita tipo y JSON válido", application.ErrInvalidChange)
	}

	if (change.Quote != nil && change.To != domain.StatusQuoted) ||
		(change.Payment != nil && change.To != domain.StatusPaymentPending) {
		return domain.Order{}, fmt.Errorf("%w: la cotización o el pago no corresponden al estado %s", application.ErrInvalidChange, change.To)
	}

	if change.OpsAction != nil {
		op := change.OpsAction
		if op.OperatorID == "" || strings.TrimSpace(op.Reason) == "" ||
			(op.Action != "retry-issue" && op.Action != "mark-reversal") ||
			(change.To != domain.StatusIssuing && change.To != domain.StatusRefunded) {
			return domain.Order{}, fmt.Errorf("%w: la acción del operador está incompleta o no corresponde al estado %s", application.ErrInvalidChange, change.To)
		}
	}

	var (
		next   domain.Order
		err    error
		policy *string
	)
	if change.To == domain.StatusIssued {
		if next, err = current.Issue(change.PolicyNumber); err != nil {
			if errors.Is(err, domain.ErrEmptyPolicyNumber) {
				return domain.Order{}, fmt.Errorf("%w: falta el número de póliza", application.ErrInvalidChange)
			}
			return domain.Order{}, err
		}
		policy = &next.PolicyNumber
	} else if next, err = current.TransitionTo(change.To); err != nil {
		return domain.Order{}, err
	}

	// El bloqueo optimista: solo actualiza si nadie cambió la orden desde que se leyó.
	updated, err := scanOrder(tx.QueryRow(ctx,
		`UPDATE orders SET status = $1, version = $2, policy_number = COALESCE($3::text, policy_number), updated_at = now()
		 WHERE id = $4 AND version = $5 AND status = $6
		 RETURNING `+orderColumns,
		string(next.Status), next.Version, policy, current.ID, current.Version, string(current.Status)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Order{}, application.ErrConflict
		}
		return domain.Order{}, fmt.Errorf("orders: actualizar la orden: %w", err)
	}

	var response any
	if len(change.ThirdPartyResponse) > 0 {
		response = json.RawMessage(change.ThirdPartyResponse)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO order_events (order_id, type, from_status, to_status, third_party_response, correlation_id)
		 VALUES ($1, 'STATE_CHANGE', $2, $3, $4, $5)`,
		current.ID, string(current.Status), string(next.Status), response, change.CorrelationID); err != nil {
		return domain.Order{}, fmt.Errorf("orders: registrar el evento de estado: %w", err)
	}
	if change.Quote != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO quotes (order_id, provider_quote_id, premium, currency, valid_until)
			 VALUES ($1, $2, $3::text::numeric, $4, $5)`,
			current.ID, change.Quote.ProviderQuoteID, change.Quote.Premium, change.Quote.Currency, change.Quote.ValidUntil); err != nil {
			return domain.Order{}, fmt.Errorf("orders: guardar la cotización: %w", err)
		}
	}
	if change.Payment != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO payments (order_id, provider_payment_id, amount, currency)
			 VALUES ($1, $2, $3::text::numeric, $4)`,
			current.ID, change.Payment.ProviderPaymentID, change.Payment.Amount, change.Payment.Currency); err != nil {
			return domain.Order{}, fmt.Errorf("orders: guardar el pago: %w", err)
		}
	}
	if change.OpsAction != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO ops_actions (order_id, operator_id, action, reason) VALUES ($1, $2::uuid, $3, $4)`,
			current.ID, change.OpsAction.OperatorID, change.OpsAction.Action, change.OpsAction.Reason); err != nil {
			return domain.Order{}, fmt.Errorf("orders: guardar la acción del operador: %w", err)
		}
	}
	if change.Outbox != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO outbox_messages (order_id, type, payload) VALUES ($1, $2, $3)
			 ON CONFLICT (order_id, type) WHERE status IN ('PENDING', 'IN_FLIGHT') DO NOTHING`,
			current.ID, change.Outbox.Type, json.RawMessage(change.Outbox.Payload)); err != nil {
			return domain.Order{}, fmt.Errorf("orders: encolar el mensaje de outbox: %w", err)
		}
	}
	return updated, nil
}

// isInvalidUUID reconoce el error de PostgreSQL por un id que no tiene forma de UUID.
func isInvalidUUID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}
