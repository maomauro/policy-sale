package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
)

// Reader lee las órdenes para la consola. Solo consulta: los cambios pasan por el repositorio de órdenes.
type Reader struct{ pool *pgxpool.Pool }

var _ application.Reader = (*Reader)(nil)

// NewReader crea el lector.
func NewReader(pool *pgxpool.Pool) *Reader { return &Reader{pool: pool} }

// valueJoin trae el valor de la orden: el pago si existe y, si no, la cotización.
const valueJoin = `
	LEFT JOIN LATERAL (SELECT amount, currency FROM payments WHERE order_id = o.id
		ORDER BY created_at DESC, id LIMIT 1) p ON true
	LEFT JOIN LATERAL (SELECT premium, currency FROM quotes WHERE order_id = o.id
		ORDER BY created_at DESC, id LIMIT 1) q ON true`

// List implementa application.Reader. Ordena de la más nueva a la más antigua; el cursor sigue
// el par (created_at, id), así el orden es estable aunque entren órdenes mientras se navega.
func (r *Reader) List(ctx context.Context, f application.ListFilter) (application.Page, error) {
	limit := f.Limit
	var afterAt, afterID any
	if f.After != nil {
		afterAt, afterID = f.After.CreatedAt, f.After.ID
	}
	rows, err := r.pool.Query(ctx, `
		SELECT o.id::text, o.status, COALESCE(p.amount, q.premium)::text, COALESCE(p.currency, q.currency),
		       o.created_at, o.updated_at, o.plate_masked, o.vehicle_type, o.vehicle_year, o.city_code,
		       ARRAY(SELECT e.to_status FROM order_events e
		             WHERE e.order_id = o.id AND e.type = 'STATE_CHANGE' AND e.to_status IS NOT NULL
		             ORDER BY e.created_at, e.id) AS timeline
		FROM orders o`+valueJoin+`
		WHERE ($1::text IS NULL OR o.status = $1)
		  AND ($2::text IS NULL OR o.plate_hash = $2)
		  AND ($3::text IS NULL OR o.document_hash = $3)
		  AND ($4::timestamptz IS NULL OR o.created_at >= $4)
		  AND ($5::timestamptz IS NULL OR o.created_at < $5)
		  AND ($6::timestamptz IS NULL OR (o.created_at, o.id) < ($6::timestamptz, $7::uuid))
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT $8`,
		nullable(f.Status), nullable(f.PlateHash), nullable(f.DocumentHash),
		f.CreatedFrom, f.CreatedTo, afterAt, afterID, limit+1)
	if err != nil {
		return application.Page{}, fmt.Errorf("operations: listar órdenes: %w", err)
	}
	defer rows.Close()

	var page application.Page
	for rows.Next() {
		var s application.OrderSummary
		var plateMasked, vehicleType, cityCode *string
		var vehicleYear *int
		if err := rows.Scan(&s.ID, &s.Status, &s.Amount, &s.Currency, &s.CreatedAt, &s.UpdatedAt,
			&plateMasked, &vehicleType, &vehicleYear, &cityCode, &s.Timeline); err != nil {
			return application.Page{}, fmt.Errorf("operations: leer una orden de la lista: %w", err)
		}
		if plateMasked != nil {
			s.PlateMasked = *plateMasked
		}
		if vehicleType != nil {
			s.VehicleType = *vehicleType
		}
		if vehicleYear != nil {
			s.VehicleYear = *vehicleYear
		}
		if cityCode != nil {
			s.CityCode = *cityCode
		}
		page.Items = append(page.Items, s)
	}
	if err := rows.Err(); err != nil {
		return application.Page{}, fmt.Errorf("operations: listar órdenes: %w", err)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.Next = &application.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	// El total cuenta lo que cumple los filtros, sin cursor ni límite. No lleva los JOIN del valor:
	// ningún filtro depende de él. Se lee aparte de la página, así que puede diferir en una orden
	// si entra una entre las dos lecturas; la consola lo vuelve a leer con cada aviso en vivo.
	err = r.pool.QueryRow(ctx, `
		SELECT count(*) FROM orders o
		WHERE ($1::text IS NULL OR o.status = $1)
		  AND ($2::text IS NULL OR o.plate_hash = $2)
		  AND ($3::text IS NULL OR o.document_hash = $3)
		  AND ($4::timestamptz IS NULL OR o.created_at >= $4)
		  AND ($5::timestamptz IS NULL OR o.created_at < $5)`,
		nullable(f.Status), nullable(f.PlateHash), nullable(f.DocumentHash),
		f.CreatedFrom, f.CreatedTo).Scan(&page.Total)
	if err != nil {
		return application.Page{}, fmt.Errorf("operations: contar órdenes: %w", err)
	}
	return page, nil
}

// Detail implementa application.Reader.
func (r *Reader) Detail(ctx context.Context, id string) (application.OrderDetail, error) {
	var d application.OrderDetail
	var plateMasked *string
	err := r.pool.QueryRow(ctx, `
		SELECT o.id::text, o.status, COALESCE(p.amount, q.premium)::text, COALESCE(p.currency, q.currency),
		       o.created_at, o.updated_at, o.plate_masked, o.vehicle_year, o.vehicle_type, o.city_code,
		       o.policy_number, o.correlation_id, o.version
		FROM orders o`+valueJoin+`
		WHERE o.id = $1`, id).
		Scan(&d.ID, &d.Status, &d.Amount, &d.Currency, &d.CreatedAt, &d.UpdatedAt, &plateMasked,
			&d.VehicleYear, &d.VehicleType, &d.CityCode, &d.PolicyNumber, &d.CorrelationID, &d.Version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return application.OrderDetail{}, ordersapp.ErrNotFound
		}
		return application.OrderDetail{}, fmt.Errorf("operations: leer la orden: %w", err)
	}
	if plateMasked != nil {
		d.PlateMasked = *plateMasked
	}

	events, err := r.pool.Query(ctx, `
		SELECT type, from_status, to_status, third_party_response, correlation_id, created_at
		FROM order_events WHERE order_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return application.OrderDetail{}, fmt.Errorf("operations: leer los eventos: %w", err)
	}
	defer events.Close()
	for events.Next() {
		var e application.Event
		var response []byte // jsonb; nil si el evento no tuvo respuesta de un tercero
		if err := events.Scan(&e.Type, &e.FromStatus, &e.ToStatus, &response, &e.CorrelationID, &e.CreatedAt); err != nil {
			return application.OrderDetail{}, fmt.Errorf("operations: leer un evento: %w", err)
		}
		e.ThirdPartyResponse = response
		d.Events = append(d.Events, e)
	}
	if err := events.Err(); err != nil {
		return application.OrderDetail{}, fmt.Errorf("operations: leer los eventos: %w", err)
	}

	actions, err := r.pool.Query(ctx, `
		SELECT a.action, a.reason, op.username, a.created_at
		FROM ops_actions a JOIN operators op ON op.id = a.operator_id
		WHERE a.order_id = $1 ORDER BY a.created_at, a.id`, id)
	if err != nil {
		return application.OrderDetail{}, fmt.Errorf("operations: leer las acciones: %w", err)
	}
	defer actions.Close()
	for actions.Next() {
		var a application.ActionEntry
		if err := actions.Scan(&a.Action, &a.Reason, &a.Operator, &a.CreatedAt); err != nil {
			return application.OrderDetail{}, fmt.Errorf("operations: leer una acción: %w", err)
		}
		d.Actions = append(d.Actions, a)
	}
	if err := actions.Err(); err != nil {
		return application.OrderDetail{}, fmt.Errorf("operations: leer las acciones: %w", err)
	}
	return d, nil
}

// nullable pasa "" como NULL para que el filtro no se aplique.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func isInvalidUUID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}
