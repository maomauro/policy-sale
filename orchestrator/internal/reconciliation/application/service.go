package application

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

const (
	// parallelism son las órdenes que se procesan a la par: la pasarela puede tardar hasta 5 s.
	parallelism = 8
	// settleTimeout es el plazo para anotar el resultado aunque el proceso se esté apagando.
	settleTimeout = 5 * time.Second
	// CodeReconciliationExhausted es el motivo que queda en el evento cuando se agotan los intentos.
	CodeReconciliationExhausted = "RECONCILIATION_EXHAUSTED"
)

// Config reúne los parámetros de la reconciliación. Los que no se indican toman los valores de la ADR-0005.
type Config struct {
	Interval   time.Duration
	StuckAfter time.Duration
	Batch      int
}

// Service es el proceso de reconciliación.
type Service struct {
	store  Store
	orders Orders
	psp    paymentsapp.Lookup
	resume Resumer
	cfg    Config
	now    func() time.Time
	log    *slog.Logger
}

// NewService crea el servicio.
func NewService(store Store, orders Orders, psp paymentsapp.Lookup, resume Resumer, cfg Config, log *slog.Logger) *Service {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if cfg.StuckAfter <= 0 {
		cfg.StuckAfter = DefaultStuckAfter
	}
	if cfg.Batch <= 0 {
		cfg.Batch = DefaultBatch
	}
	return &Service{store: store, orders: orders, psp: psp, resume: resume, cfg: cfg, now: time.Now, log: log}
}

// statuses son los estados que se reconcilian. PAID no tiene acción propia: la cubre el outbox
// (ADR-0005).
var statuses = []domain.Status{
	domain.StatusCreated, domain.StatusQuoted, domain.StatusPaymentPending, domain.StatusIssuing,
}

// Run corre la reconciliación al arrancar y después cada Interval, hasta que ctx termine.
func (s *Service) Run(ctx context.Context) {
	s.log.Info("reconciliación en marcha", "interval", s.cfg.Interval.String(), "stuckAfter", s.cfg.StuckAfter.String(), "batch", s.cfg.Batch)
	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()
	for {
		if _, err := s.RunOnce(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("falló una vuelta de reconciliación", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunOnce reclama un lote de órdenes atascadas y las reconcilia. Devuelve cuántas tomó.
// Un intento nunca espera a otro dentro de la misma orden: cada una se procesa en su propia llamada.
func (s *Service) RunOnce(ctx context.Context) (int, error) {
	// El intervalo mínimo entre intentos de una misma orden es la mitad del periodo: basta para que
	// dos instancias no repitan la orden en la misma vuelta sin perder una vuelta por la variación.
	candidates, err := s.store.Claim(ctx, statuses, s.cfg.StuckAfter, s.cfg.Interval/2, s.cfg.Batch)
	if err != nil {
		return 0, err
	}
	sem := make(chan struct{}, parallelism)
	var wg sync.WaitGroup
	for _, c := range candidates {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if p := recover(); p != nil {
					s.log.Error("la reconciliación de una orden falló con un pánico", "orderId", c.OrderID, "panic", p)
				}
			}()
			s.handle(ctx, c)
		}()
	}
	wg.Wait()
	return len(candidates), nil
}

func (s *Service) handle(ctx context.Context, c Candidate) {
	log := s.log.With("orderId", c.OrderID, "status", string(c.Status), "attempt", c.Attempt, "correlationId", c.CorrelationID)
	switch c.Status {
	case domain.StatusCreated, domain.StatusQuoted:
		s.resumeOrder(ctx, c, log)
	case domain.StatusPaymentPending:
		s.paymentPending(ctx, c, log)
	case domain.StatusIssuing:
		s.issuing(ctx, c, log)
	default:
		s.record(c, log, map[string]any{"result": "UNSUPPORTED_STATUS"})
	}
}

// resumeOrder retoma una orden que se quedó en CREATED o QUOTED con el mismo camino que usa
// Create (cotizar, crear el pago). Cotizar no tiene efectos y crear el pago es idempotente por
// orderId, así que repetirlo es seguro. Si no avanza, el intento cuenta; al tercero sin avanzar
// pasa a FAILED.
func (s *Service) resumeOrder(ctx context.Context, c Candidate, log *slog.Logger) {
	order, err := s.orders.Get(ctx, c.OrderID)
	if err != nil {
		log.Error("no se pudo leer la orden", "error", err)
		return
	}
	if order.Status != c.Status {
		s.record(c, log, map[string]any{"result": "STATE_CHANGED", "to": string(order.Status)})
		return
	}
	next, err := s.resume.Resume(ctx, order)
	switch {
	case errors.Is(err, ordersapp.ErrDeferred):
		// No se llamó a nadie: el intento no cuenta y se repite en la próxima vuelta.
		s.release(c, log)
		return
	case err != nil:
		log.Error("no se pudo retomar la orden", "error", err)
		return
	}
	if next.Status != order.Status {
		s.record(c, log, map[string]any{"result": "RESUMED", "to": string(next.Status)})
		return
	}
	s.inconclusive(ctx, c, log, map[string]any{"result": "NOT_RESOLVED"})
}

// issuing se asegura de que haya un mensaje de emisión activo. No consulta al emisor: el servicio
// de emisión consulta por externalRef antes de emitir, y el límite lo ponen los reintentos del outbox.
func (s *Service) issuing(ctx context.Context, c Candidate, log *slog.Logger) {
	result, err := s.store.EnsureIssueMessage(ctx, c.OrderID)
	if err != nil {
		log.Error("no se pudo comprobar el mensaje de emisión", "error", err)
		return
	}
	if result == IssueMessageRequeued {
		log.Warn("la orden estaba en ISSUING sin mensaje de emisión activo; se volvió a encolar")
	}
	s.record(c, log, map[string]any{"result": string(result)})
}

// paymentPending consulta a la pasarela por orderId y aplica lo que informa como un aviso de pago.
func (s *Service) paymentPending(ctx context.Context, c Candidate, log *slog.Logger) {
	order, err := s.orders.Get(ctx, c.OrderID)
	if err != nil {
		log.Error("no se pudo leer la orden", "error", err)
		return
	}
	if order.Status != domain.StatusPaymentPending {
		s.record(c, log, map[string]any{"result": "STATE_CHANGED", "to": string(order.Status)})
		return
	}

	// Un aviso que quedó pendiente y no se llegó a aplicar (por ejemplo, falló al guardar el pago)
	// se aplica antes de preguntarle nada a la pasarela.
	applied, err := s.orders.ApplyPendingPaymentEvents(ctx, order.ID, order.CorrelationID)
	switch {
	case err != nil:
		log.Error("no se pudieron aplicar los avisos pendientes", "error", err)
	case applied.Order.Status != domain.StatusPaymentPending:
		s.record(c, log, map[string]any{"result": "PENDING_EVENTS_APPLIED", "to": string(applied.Order.Status)})
		return
	}

	payment, err := s.psp.GetPayment(ctx, order.ID, order.CorrelationID)
	switch {
	case errors.Is(err, paymentsapp.ErrCircuitOpen):
		// No se llamó a la pasarela: el intento no cuenta y se repite en la próxima vuelta.
		s.release(c, log)
		return
	case err != nil:
		s.inconclusive(ctx, c, log, map[string]any{"result": "LOOKUP_FAILED", "code": lookupCode(err)})
		return
	}

	result := domain.PaymentResult(payment.Status)
	if !result.Valid() { // PENDING, o un estado que no conocemos: la pasarela aún no decidió.
		s.inconclusive(ctx, c, log, map[string]any{"result": "STILL_PENDING", "paymentId": payment.ProviderPaymentID, "status": payment.Status})
		return
	}
	// Se aplica como un aviso de pago: la misma regla que el webhook, con un eventId propio y
	// estable por pago y estado, así que repetirlo nunca cambia la orden dos veces.
	outcome, err := s.orders.RegisterPaymentEvent(ctx, paymentsapp.Event{
		EventID:    "reconciliation:" + payment.ProviderPaymentID + ":" + payment.Status,
		PaymentID:  payment.ProviderPaymentID,
		OrderID:    order.ID,
		Status:     payment.Status,
		OccurredAt: s.now().UTC(),
	}, order.CorrelationID)
	if err != nil {
		log.Error("no se pudo aplicar el estado del pago", "error", err)
		return
	}
	response := map[string]any{"result": "PAYMENT_" + payment.Status, "paymentId": payment.ProviderPaymentID, "event": string(outcome)}
	if outcome == paymentsapp.EventApplied {
		s.record(c, log, response)
		return
	}
	// El aviso no cambió la orden (por ejemplo, el paymentId no es el del pago guardado).
	s.inconclusive(ctx, c, log, response)
}

// inconclusive anota un intento que no resolvió la orden y, si fue el último, la pasa a FAILED.
func (s *Service) inconclusive(ctx context.Context, c Candidate, log *slog.Logger, response map[string]any) {
	s.record(c, log, response)
	if c.Attempt < MaxAttempts {
		return
	}
	s.exhaust(ctx, c, log)
}

// exhaust pasa a FAILED una orden en CREATED, QUOTED o PAYMENT_PENDING a la que se le acabaron los intentos. Si más
// tarde llega un pago aprobado, la orden pasa a REFUND_REQUIRED y la resuelve el operador (ADR-0011,
// regla 5): nunca hay un reembolso automático.
func (s *Service) exhaust(ctx context.Context, c Candidate, log *slog.Logger) {
	order, err := s.orders.Get(ctx, c.OrderID)
	if err != nil {
		log.Error("no se pudo leer la orden para marcarla FAILED", "error", err)
		return
	}
	if order.Status != c.Status {
		return
	}
	response, _ := json.Marshal(map[string]any{"code": CodeReconciliationExhausted, "attempts": c.Attempt})
	failed, err := s.orders.Transition(ctx, order, ordersapp.Change{
		To: domain.StatusFailed, CorrelationID: order.CorrelationID, ThirdPartyResponse: response,
	})
	if errors.Is(err, ordersapp.ErrConflict) {
		log.Info("la orden cambió mientras se reconciliaba; se revisa en la próxima vuelta")
		return
	}
	if err != nil {
		log.Error("no se pudo marcar la orden como FAILED", "error", err)
		return
	}
	log.Warn("orden fallida: se agotaron los intentos de reconciliación", "attempts", c.Attempt)
	// Un aviso de pago aprobado que esperaba pasa la orden a REFUND_REQUIRED.
	if _, err := s.orders.ApplyPendingPaymentEvents(ctx, failed.ID, failed.CorrelationID); err != nil {
		log.Error("no se pudieron aplicar los avisos pendientes tras FAILED", "error", err)
	}
}

func (s *Service) record(c Candidate, log *slog.Logger, response map[string]any) {
	body, _ := json.Marshal(response)
	ctx, cancel := context.WithTimeout(context.Background(), settleTimeout)
	defer cancel()
	if err := s.store.Record(ctx, c.AttemptID, body); err != nil {
		log.Error("no se pudo anotar el resultado del intento", "error", err)
		return
	}
	log.Info("intento de reconciliación", "response", string(body))
}

func (s *Service) release(c Candidate, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), settleTimeout)
	defer cancel()
	if err := s.store.Release(ctx, c.AttemptID); err != nil {
		log.Error("no se pudo liberar el intento", "error", err)
	}
	log.Info("un tercero tiene el breaker abierto; el intento no cuenta")
}

// lookupCode resume por qué falló la consulta, sin repetir el texto del error.
func lookupCode(err error) string {
	switch {
	case errors.Is(err, paymentsapp.ErrPaymentNotFound):
		return "PSP_PAYMENT_NOT_FOUND"
	case errors.Is(err, paymentsapp.ErrUnavailable):
		return "PSP_UNAVAILABLE"
	case errors.Is(err, paymentsapp.ErrRejected):
		return "PSP_REJECTED"
	default:
		return "PSP_UNKNOWN_OUTCOME"
	}
}
