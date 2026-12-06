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

// ErrDeferred lo devuelve Resume cuando no pudo avanzar la orden porque el breaker de un
// tercero está abierto: no se llamó a nadie, así que no cuenta como intento y se retoma luego.
var ErrDeferred = errors.New("orders: tercero no disponible, se retoma más tarde")

// Resume retoma una orden que quedó en CREATED o QUOTED (la reconciliación, CU-06): desde
// CREATED repite todo el camino de Create (cotizar, crear el pago, aplicar avisos pendientes);
// desde QUOTED usa la cotización guardada: si ya venció la orden pasa a FAILED, y si no, crea
// el pago. Crear el pago es idempotente por orderId, así que repetirlo no cobra dos veces.
// Devuelve la orden como quedó; si no avanzó, el mismo estado. Con un breaker abierto
// no llama a nadie ni falla la orden: devuelve ErrDeferred. En otros estados no hace nada.
func (s *Service) Resume(ctx context.Context, order domain.Order) (domain.Order, error) {
	switch order.Status {
	case domain.StatusCreated:
		return s.run(ctx, order, true)
	case domain.StatusQuoted:
		return s.resumeQuoted(ctx, order)
	default:
		return order, nil
	}
}

func (s *Service) advance(ctx context.Context, order domain.Order) domain.Order {
	next, _ := s.run(ctx, order, false)
	return next
}

// run lleva una orden CREATED lo más lejos que pueda. Con resuming (la reconciliación) un
// breaker abierto no falla la orden: devuelve ErrDeferred; en Create falla de inmediato
// porque quien la pidió no tiene por qué esperar.
func (s *Service) run(ctx context.Context, order domain.Order, resuming bool) (domain.Order, error) {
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
			return order, nil
		}
		code, made := CodeQuoterUnavailable, attempts
		switch {
		case errors.Is(err, quotingapp.ErrRejected):
			code = CodeQuoterRejected
		case errors.Is(err, quotingapp.ErrCircuitOpen):
			if resuming {
				return order, ErrDeferred
			}
			// El breaker cortó la llamada: no hay nada que esperar ni reintentar.
			code, made = CodeQuoterCircuitOpen, attempts-1
		case resuming:
			// La reconciliación cuenta los intentos: tres seguidos sin respuesta la fallan.
			s.log.Warn("el cotizador no respondió al retomar la orden", "orderId", order.ID, "attempts", attempts, "correlationId", corr)
			return order, nil
		}
		return s.fail(ctx, order, code, made, err), nil
	}
	if !quote.ValidUntil.After(s.now()) {
		return s.fail(ctx, order, CodeQuoteExpired, attempts, nil), nil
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
		return order, nil
	}
	return s.pay(limited, ctx, quoted, quote.Premium, quote.Currency, resuming)
}

// resumeQuoted retoma una orden QUOTED con su cotización guardada.
func (s *Service) resumeQuoted(ctx context.Context, order domain.Order) (domain.Order, error) {
	quote, err := s.repo.LatestQuote(ctx, order.ID)
	if err != nil {
		// Sin cotización no hay con qué cobrar: se deja como está y los intentos de la
		// reconciliación la llevan a FAILED si no se arregla.
		s.log.Error("no se pudo leer la cotización de la orden", "orderId", order.ID, "error", err, "correlationId", order.CorrelationID)
		return order, nil
	}
	if !quote.ValidUntil.After(s.now()) {
		// Si la pasarela alcanzó a crear el pago y a avisar, el aviso quedó pendiente y fail lo aplica.
		return s.fail(context.WithoutCancel(ctx), order, CodeQuoteExpired, 0, nil), nil
	}
	limited, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	return s.pay(limited, context.WithoutCancel(ctx), order, quote.Premium, quote.Currency, true)
}

// pay crea el pago de una orden QUOTED y la pasa a PAYMENT_PENDING. limited gobierna la
// espera a la pasarela; ctx, lo que se guarda. No hay ninguna transacción abierta sobre la
// orden mientras se espera a la pasarela, que puede tardar hasta que se agote el tope.
func (s *Service) pay(limited, ctx context.Context, quoted domain.Order, premium, currency string, resuming bool) (domain.Order, error) {
	corr := quoted.CorrelationID
	payment, err := s.psp.CreatePayment(limited, paymentsapp.Request{
		OrderID: quoted.ID, Amount: premium, Currency: currency, CorrelationID: corr,
	})
	if err != nil {
		switch {
		case limited.Err() != nil || errors.Is(err, paymentsapp.ErrUnknownOutcome):
			// No se sabe si el pago existe. Crearlo es idempotente por orderId, así que
			// la reconciliación lo consulta o lo reintenta sin riesgo de duplicarlo.
			s.log.Warn("resultado desconocido al crear el pago", "orderId", quoted.ID, "correlationId", corr)
			return quoted, nil
		case errors.Is(err, paymentsapp.ErrRejected):
			return s.fail(ctx, quoted, CodePSPRejected, 1, err), nil
		case errors.Is(err, paymentsapp.ErrCircuitOpen):
			if resuming {
				return quoted, ErrDeferred
			}
			// No se llamó a la pasarela: se sabe que no hay pago, y no hay por qué esperar.
			return s.fail(ctx, quoted, CodePSPCircuitOpen, 0, err), nil
		case resuming:
			// La reconciliación cuenta los intentos: tres seguidos sin respuesta la fallan.
			s.log.Warn("la pasarela no respondió al retomar la orden", "orderId", quoted.ID, "correlationId", corr)
			return quoted, nil
		default:
			return s.fail(ctx, quoted, CodePSPUnavailable, 1, err), nil
		}
	}

	pending, err := s.repo.Transition(ctx, quoted, Change{
		To: domain.StatusPaymentPending, CorrelationID: corr, ThirdPartyResponse: payment.Raw,
		Payment: &PaymentRecord{
			ProviderPaymentID: payment.ProviderPaymentID, Amount: premium, Currency: currency,
		},
	})
	if err != nil {
		// El pago ya existe en la pasarela; la reconciliación lo encuentra por orderId.
		s.log.Error("no se pudo guardar el pago", "orderId", quoted.ID, "error", err, "correlationId", corr)
		return quoted, nil
	}

	// La pasarela pudo avisar antes de que se guardara el pago (webhook adelantado):
	// ese aviso quedó pendiente y se aplica ahora, sin esperar a la reconciliación.
	return s.applyPending(ctx, pending), nil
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
