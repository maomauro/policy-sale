package application

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
	quotingapp "github.com/maomauro/policy-sale/orchestrator/internal/quoting/application"
)

// Códigos con los que se registra por qué una orden pasó a FAILED.
const (
	CodeQuoterUnavailable = "QUOTER_UNAVAILABLE"
	CodeQuoterCircuitOpen = "QUOTER_CIRCUIT_OPEN"
	CodeQuoterRejected    = "QUOTER_REJECTED"
	CodeQuoteExpired      = "QUOTE_EXPIRED"
	CodePSPUnavailable    = "PSP_UNAVAILABLE"
	CodePSPCircuitOpen    = "PSP_CIRCUIT_OPEN"
	CodePSPRejected       = "PSP_REJECTED"
)

// Service crea órdenes: guarda la orden con su clave de idempotencia, la cotiza
// y crea el pago, todo dentro de un tope de tiempo total (ADR-0006, ADR-0005).
type Service struct {
	repo    Repository
	quoter  quotingapp.Quoter
	psp     paymentsapp.Gateway
	retry   resilience.Policy
	timeout time.Duration
	now     func() time.Time
	log     *slog.Logger
}

// NewService crea el servicio. retry gobierna los intentos al cotizador dentro de
// la solicitud; timeout es el tope total para cotizar y crear el pago.
func NewService(repo Repository, quoter quotingapp.Quoter, psp paymentsapp.Gateway,
	retry resilience.Policy, timeout time.Duration, log *slog.Logger) *Service {
	return &Service{repo: repo, quoter: quoter, psp: psp, retry: retry, timeout: timeout, now: time.Now, log: log}
}

// Create guarda la orden y la lleva lo más lejos que pueda dentro del tope de
// tiempo. Devuelve la orden en el estado en que quedó: PAYMENT_PENDING, FAILED, o
// CREATED o QUOTED si se agotó el tiempo o no se pudo guardar el siguiente paso;
// en esos casos la reconciliación la continúa. Si la clave ya se usó con el mismo
// cuerpo, devuelve la orden existente sin llamar a nadie.
func (s *Service) Create(ctx context.Context, in NewOrder, key, requestHash string) (domain.Order, error) {
	order, created, err := s.repo.CreateWithKey(ctx, in, key, requestHash)
	if err != nil {
		return domain.Order{}, err
	}
	if !created {
		return order, nil
	}
	return s.advance(ctx, order), nil
}

func (s *Service) advance(ctx context.Context, order domain.Order) domain.Order {
	// Solo las llamadas a terceros usan el tope y la cancelación del cliente. Guardar
	// lo que ya se sabe no depende de ellos: si el cliente corta la conexión después
	// de que la pasarela creó el pago, el pago igual se registra.
	limited, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	ctx = context.WithoutCancel(ctx)
	corr := order.CorrelationID

	// 1. Cotizar, con reintentos dentro del tope.
	var quote quotingapp.Quote
	attempts, err := s.retry.Do(limited,
		func(err error) bool {
			return !errors.Is(err, quotingapp.ErrRejected) && !errors.Is(err, quotingapp.ErrCircuitOpen)
		},
		func(c context.Context) error {
			var qerr error
			quote, qerr = s.quoter.Quote(c, quotingapp.Request{
				OrderID: order.ID, VehicleYear: order.VehicleYear, VehicleType: order.VehicleType,
				CityCode: order.CityCode, CorrelationID: corr,
			})
			return qerr
		})
	if err != nil {
		if limited.Err() != nil {
			s.log.Warn("tope de tiempo agotado al cotizar", "orderId", order.ID, "attempts", attempts, "correlationId", corr)
			return order
		}
		code, made := CodeQuoterUnavailable, attempts
		switch {
		case errors.Is(err, quotingapp.ErrRejected):
			code = CodeQuoterRejected
		case errors.Is(err, quotingapp.ErrCircuitOpen):
			// El breaker cortó la llamada: no hay nada que esperar ni reintentar.
			code, made = CodeQuoterCircuitOpen, attempts-1
		}
		return s.fail(ctx, order, code, made, err)
	}
	if !quote.ValidUntil.After(s.now()) {
		return s.fail(ctx, order, CodeQuoteExpired, attempts, nil)
	}

	quoted, err := s.repo.Transition(ctx, order, Change{
		To: domain.StatusQuoted, CorrelationID: corr, ThirdPartyResponse: quote.Raw,
		Quote: &QuoteRecord{
			ProviderQuoteID: quote.ProviderQuoteID, Premium: quote.Premium,
			Currency: quote.Currency, ValidUntil: quote.ValidUntil,
		},
	})
	if err != nil {
		s.log.Error("no se pudo guardar la cotización", "orderId", order.ID, "error", err, "correlationId", corr)
		return order
	}

	// 2. Crear el pago. No hay ninguna transacción abierta sobre la orden mientras
	// se espera a la pasarela, que puede tardar hasta que se agote el tope.
	payment, err := s.psp.CreatePayment(limited, paymentsapp.Request{
		OrderID: quoted.ID, Amount: quote.Premium, Currency: quote.Currency, CorrelationID: corr,
	})
	if err != nil {
		switch {
		case limited.Err() != nil || errors.Is(err, paymentsapp.ErrUnknownOutcome):
			// No se sabe si el pago existe. Crearlo es idempotente por orderId, así que
			// la reconciliación lo consulta o lo reintenta sin riesgo de duplicarlo.
			s.log.Warn("resultado desconocido al crear el pago", "orderId", order.ID, "correlationId", corr)
			return quoted
		case errors.Is(err, paymentsapp.ErrRejected):
			return s.fail(ctx, quoted, CodePSPRejected, 1, err)
		case errors.Is(err, paymentsapp.ErrCircuitOpen):
			// No se llamó a la pasarela: se sabe que no hay pago, y no hay por qué esperar.
			return s.fail(ctx, quoted, CodePSPCircuitOpen, 0, err)
		default:
			return s.fail(ctx, quoted, CodePSPUnavailable, 1, err)
		}
	}

	pending, err := s.repo.Transition(ctx, quoted, Change{
		To: domain.StatusPaymentPending, CorrelationID: corr, ThirdPartyResponse: payment.Raw,
		Payment: &PaymentRecord{
			ProviderPaymentID: payment.ProviderPaymentID, Amount: quote.Premium, Currency: quote.Currency,
		},
	})
	if err != nil {
		// El pago ya existe en la pasarela; la reconciliación lo encuentra por orderId.
		s.log.Error("no se pudo guardar el pago", "orderId", order.ID, "error", err, "correlationId", corr)
		return quoted
	}

	// 3. La pasarela pudo avisar antes de que se guardara el pago (webhook adelantado):
	// ese aviso quedó pendiente y se aplica ahora, sin esperar a la reconciliación.
	return s.applyPending(ctx, pending)
}

// applyPending aplica los avisos de pago que esperaban a esta orden. Si no puede,
// devuelve la orden como estaba: los avisos siguen pendientes y la reconciliación
// los retoma.
func (s *Service) applyPending(ctx context.Context, order domain.Order) domain.Order {
	result, err := s.repo.ApplyPendingPaymentEvents(ctx, order.ID, order.CorrelationID)
	if err != nil {
		s.log.Error("no se pudieron aplicar los avisos de pago pendientes", "orderId", order.ID, "error", err, "correlationId", order.CorrelationID)
		return order
	}
	for _, eventID := range result.Mismatched {
		s.log.Warn("aviso de pago descartado: su paymentId no es el del pago guardado",
			"eventId", eventID, "orderId", order.ID, "correlationId", order.CorrelationID)
	}
	return result.Order
}

// fail pasa la orden a FAILED y deja el motivo en el evento; attempts son las llamadas
// que de verdad se hicieron al tercero. Si no puede guardarlo,
// devuelve la orden como estaba: la reconciliación la retoma.
func (s *Service) fail(ctx context.Context, order domain.Order, code string, attempts int, cause error) domain.Order {
	response, _ := json.Marshal(map[string]any{"code": code, "attempts": attempts})
	failed, err := s.repo.Transition(ctx, order, Change{
		To: domain.StatusFailed, CorrelationID: order.CorrelationID, ThirdPartyResponse: response,
	})
	if err != nil {
		s.log.Error("no se pudo marcar la orden como FAILED", "orderId", order.ID, "code", code, "error", err)
		return order
	}
	s.log.Warn("orden fallida", "orderId", order.ID, "code", code, "attempts", attempts,
		"cause", cause, "correlationId", order.CorrelationID)
	// Un aviso de pago aprobado que llegó antes de que la orden fallara pide la devolución.
	return s.applyPending(ctx, failed)
}
