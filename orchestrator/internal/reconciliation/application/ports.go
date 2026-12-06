// Package application es la reconciliación de órdenes atascadas (ADR-0005, ADR-0011): un proceso
// periódico que encuentra las órdenes no finales que llevan demasiado tiempo sin cambiar de
// estado, comprueba con el tercero qué pasó de verdad y las avanza. Nunca reembolsa (ADR-0003)
// ni reemite sin comprobar antes el estado real.
package application

import (
	"context"
	"time"

	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

// Valores de partida de la ADR-0005, sin medir; se recalibran con las pruebas de caos.
const (
	// DefaultInterval es cada cuánto corre la reconciliación.
	DefaultInterval = 5 * time.Minute
	// DefaultStuckAfter es cuánto lleva una orden sin cambiar de estado para considerarla atascada
	// (el umbral del SLO de órdenes atascadas).
	DefaultStuckAfter = 30 * time.Minute
	// DefaultBatch es el máximo de órdenes que toma cada vez.
	DefaultBatch = 50
	// MaxAttempts son los intentos de reconciliación, contados desde que la orden entró a su estado
	// actual, antes de pasar a FAILED (solo en CREATED, QUOTED y PAYMENT_PENDING).
	MaxAttempts = 3
)

// IssueMessage es lo que encontró o hizo EnsureIssueMessage.
type IssueMessage string

const (
	// IssueMessageActive: la orden ya tenía un mensaje de emisión activo; no se hizo nada.
	IssueMessageActive IssueMessage = "MESSAGE_ACTIVE"
	// IssueMessageRequeued: no había mensaje activo y se volvió a encolar.
	IssueMessageRequeued IssueMessage = "MESSAGE_REQUEUED"
	// IssueNotIssuing: la orden ya no está en ISSUING (otro proceso la avanzó).
	IssueNotIssuing IssueMessage = "NOT_ISSUING"
)

// Candidate es una orden atascada que esta instancia reclamó. Reclamarla dejó registrado su
// intento de reconciliación (AttemptID), que cuenta como un intento en Attempt.
type Candidate struct {
	OrderID       string
	Status        domain.Status
	CorrelationID string
	// Attempt es el número de este intento, contando los de la orden desde que entró a su estado actual.
	Attempt int
	// AttemptID identifica el evento RECONCILIATION_ATTEMPT de este intento.
	AttemptID string
}

// Store es el puerto de persistencia de la reconciliación.
type Store interface {
	// Claim reclama hasta limit órdenes en alguno de los estados dados que llevan más de
	// stuckAfter sin cambiar y sin un intento de reconciliación en los últimos minGap. Registra
	// un evento RECONCILIATION_ATTEMPT por cada una, en la misma transacción, con bloqueo
	// FOR UPDATE SKIP LOCKED: dos instancias nunca reclaman la misma orden.
	Claim(ctx context.Context, statuses []domain.Status, stuckAfter, minGap time.Duration, limit int) ([]Candidate, error)
	// Record deja en el evento del intento lo que respondió el tercero (JSON).
	Record(ctx context.Context, attemptID string, response []byte) error
	// Release borra el evento del intento: no se llegó a llamar a nadie (breaker abierto), así
	// que el intento no cuenta.
	Release(ctx context.Context, attemptID string) error
	// EnsureIssueMessage se asegura de que una orden en ISSUING tenga un mensaje de emisión
	// activo (PENDING o IN_FLIGHT) y, si no, lo vuelve a encolar.
	EnsureIssueMessage(ctx context.Context, orderID string) (IssueMessage, error)
}

// Orders es lo que la reconciliación necesita del repositorio de órdenes.
type Orders interface {
	Get(ctx context.Context, id string) (domain.Order, error)
	Transition(ctx context.Context, current domain.Order, change ordersapp.Change) (domain.Order, error)
	RegisterPaymentEvent(ctx context.Context, ev paymentsapp.Event, correlationID string) (paymentsapp.EventResult, error)
	ApplyPendingPaymentEvents(ctx context.Context, orderID, correlationID string) (ordersapp.PendingResult, error)
}

// Resumer retoma las órdenes que se quedaron en CREATED o QUOTED (lo implementa el servicio de
// órdenes, para que haya un solo camino de cotizar y cobrar). Devuelve la orden como quedó, y
// ordersapp.ErrDeferred si no pudo avanzar porque un tercero tiene el breaker abierto.
type Resumer interface {
	Resume(ctx context.Context, order domain.Order) (domain.Order, error)
}
