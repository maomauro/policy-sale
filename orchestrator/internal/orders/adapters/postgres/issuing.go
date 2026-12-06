package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	issuingapp "github.com/maomauro/policy-sale/orchestrator/internal/issuing/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
)

var _ issuingapp.Orders = (*Repository)(nil)

// PrepareIssue implementa issuingapp.Orders. Bloquea la orden mientras lee y, si está en
// PAID, la pasa a ISSUING dentro de la misma transacción: desde ahí la emisión está en curso.
func (r *Repository) PrepareIssue(ctx context.Context, orderID string) (issuingapp.Prepared, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return issuingapp.Prepared{}, fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var plateEnc, documentEnc []byte
	order, err := scanOrder(tx.QueryRow(ctx,
		`SELECT `+orderColumns+`, plate_encrypted, document_encrypted FROM orders WHERE id = $1 FOR UPDATE`, orderID),
		&plateEnc, &documentEnc)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return issuingapp.Prepared{}, application.ErrNotFound
		}
		return issuingapp.Prepared{}, fmt.Errorf("orders: leer la orden para emitir: %w", err)
	}

	switch order.Status {
	case domain.StatusIssued:
		return issuingapp.Prepared{Action: issuingapp.ActionAlreadyIssued, PolicyNumber: order.PolicyNumber}, nil
	case domain.StatusPaid, domain.StatusIssuing:
	default:
		return skip("la orden está en %s y no se puede emitir", order.Status), nil
	}
	if plateEnc == nil || documentEnc == nil {
		// Se borraron los datos personales (supresión) de una orden ya pagada: no se puede
		// emitir ni reintentar. La orden pasa a ISSUING para que BuryIssue la lleve a
		// REFUND_REQUIRED y el operador devuelva el pago (ADR-0003, ADR-0005).
		if order.Status == domain.StatusPaid {
			if _, err := r.transitionTx(ctx, tx, order, application.Change{To: domain.StatusIssuing, CorrelationID: order.CorrelationID}); err != nil {
				return issuingapp.Prepared{}, err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return issuingapp.Prepared{}, fmt.Errorf("orders: confirmar el paso a ISSUING: %w", err)
		}
		return issuingapp.Prepared{
			Action: issuingapp.ActionUnprocessable,
			Reason: "la orden ya no tiene la placa o el documento (supresión de datos personales)",
		}, nil
	}

	var premium, currency string
	err = tx.QueryRow(ctx,
		`SELECT premium::text, currency FROM quotes WHERE order_id = $1 ORDER BY created_at DESC, id LIMIT 1`, order.ID).
		Scan(&premium, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return skip("la orden no tiene cotización"), nil
	}
	if err != nil {
		return issuingapp.Prepared{}, fmt.Errorf("orders: leer la cotización: %w", err)
	}

	// Un dato que no se descifra (llave equivocada o dato dañado) no mejora al reintentar.
	// La orden pasa igual a ISSUING para que BuryIssue la lleve a REFUND_REQUIRED: el pago ya
	// se cobró. El error de descifrado no se propaga: podría arrastrar parte del dato.
	plate, plateErr := r.protector.Decrypt(plateEnc, crypto.ContextPlate)
	document, documentErr := r.protector.Decrypt(documentEnc, crypto.ContextDocument)
	unprocessable := plateErr != nil || documentErr != nil

	if order.Status == domain.StatusPaid {
		if _, err := r.transitionTx(ctx, tx, order, application.Change{To: domain.StatusIssuing, CorrelationID: order.CorrelationID}); err != nil {
			return issuingapp.Prepared{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return issuingapp.Prepared{}, fmt.Errorf("orders: confirmar el paso a ISSUING: %w", err)
	}
	if unprocessable {
		return issuingapp.Prepared{
			Action: issuingapp.ActionUnprocessable,
			Reason: "no se pudo descifrar la placa o el documento de la orden",
		}, nil
	}

	return issuingapp.Prepared{Action: issuingapp.ActionIssue, Request: issuingapp.Request{
		ExternalRef: order.ID, Plate: plate, Document: document,
		VehicleYear: order.VehicleYear, VehicleType: order.VehicleType, CityCode: order.CityCode,
		Premium: premium, Currency: currency, CorrelationID: order.CorrelationID,
	}}, nil
}

func skip(format string, args ...any) issuingapp.Prepared {
	return issuingapp.Prepared{Action: issuingapp.ActionSkip, Reason: fmt.Sprintf(format, args...)}
}

// CompleteIssue implementa issuingapp.Orders: la orden pasa de ISSUING a ISSUED con su
// número de póliza y el mensaje a DONE, en una sola transacción. Si la orden ya está
// ISSUED (el relay se cayó entre las dos cosas, o dos relays coincidieron), solo cierra
// el mensaje. Cerrar una emisión lograda no depende de quién tenga el reclamo: la póliza
// ya existe, así que el mensaje se da por hecho aunque haya vuelto a la cola.
func (r *Repository) CompleteIssue(ctx context.Context, c issuingapp.Completion) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	order, err := lockOrder(ctx, tx, c.OrderID)
	if err != nil {
		return err
	}
	switch order.Status {
	case domain.StatusIssuing:
		change := application.Change{
			To: domain.StatusIssued, PolicyNumber: c.PolicyNumber,
			CorrelationID: order.CorrelationID, ThirdPartyResponse: c.Response,
		}
		if _, err := r.transitionTx(ctx, tx, order, change); err != nil {
			return err
		}
	case domain.StatusIssued:
	default:
		return fmt.Errorf("orders: la orden %s está en %s y no se puede cerrar su emisión", order.ID, order.Status)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE outbox_messages SET status = 'DONE', locked_until = NULL, updated_at = now()
		 WHERE id = $1 AND status IN ('IN_FLIGHT', 'PENDING')`, c.MessageID); err != nil {
		return fmt.Errorf("orders: cerrar el mensaje de outbox: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("orders: confirmar la emisión: %w", err)
	}
	return nil
}

// BuryIssue implementa issuingapp.Orders: el mensaje pasa a DEAD con su fila en la DLQ y
// la orden de ISSUING a REFUND_REQUIRED (ADR-0003), en una sola transacción. Si el
// mensaje ya no está en curso con el reclamo de quien pide (otro relay lo cerró o lo
// reclamó de nuevo), no cambia nada.
func (r *Repository) BuryIssue(ctx context.Context, b issuingapp.Burial) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("orders: iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	order, err := lockOrder(ctx, tx, b.OrderID)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE outbox_messages SET status = 'DEAD', locked_until = NULL, updated_at = now()
		 WHERE id = $1 AND status = 'IN_FLIGHT' AND attempts = $2`, b.MessageID, b.Attempts)
	if err != nil {
		return fmt.Errorf("orders: marcar el mensaje como muerto: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil // otro relay ya lo resolvió o lo tiene reclamado
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO dead_letters (outbox_id, reason) VALUES ($1, $2) ON CONFLICT (outbox_id) DO NOTHING`,
		b.MessageID, b.Reason); err != nil {
		return fmt.Errorf("orders: guardar en la DLQ: %w", err)
	}
	// Solo una emisión en curso pasa a REFUND_REQUIRED. En otro estado, por ejemplo una
	// orden FAILED sin emisión, el mensaje va a la DLQ para que se vea, y la orden se deja como está.
	if order.Status == domain.StatusIssuing {
		change := application.Change{To: domain.StatusRefundRequired, CorrelationID: order.CorrelationID, ThirdPartyResponse: b.Response}
		if _, err := r.transitionTx(ctx, tx, order, change); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("orders: confirmar el paso a la DLQ: %w", err)
	}
	return nil
}
