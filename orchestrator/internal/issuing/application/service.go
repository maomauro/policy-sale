package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox"
)

// infraWait es lo que espera un mensaje cuando falla algo propio (la base de datos) y
// no hubo llamada al emisor: no gasta el intento.
const infraWait = 5 * time.Second

// Service procesa los mensajes ISSUE_POLICY del outbox.
type Service struct {
	orders      Orders
	issuer      Issuer
	maxAttempts int
	log         *slog.Logger
}

// NewService crea el caso de uso. maxAttempts son las llamadas totales al emisor antes
// de rendirse (el intento inicial más los reintentos); issuer ya debe venir protegido
// con su circuit breaker (Guard).
func NewService(orders Orders, issuer Issuer, maxAttempts int, log *slog.Logger) *Service {
	return &Service{orders: orders, issuer: issuer, maxAttempts: max(maxAttempts, 1), log: log}
}

// Handle es el manejador del relay para ISSUE_POLICY.
//
// Pide la emisión con el orderId como referencia: el servicio de emisión consulta antes
// de emitir, así que repetir la llamada tras un timeout no emite dos veces (ADR-0005).
func (s *Service) Handle(ctx context.Context, msg outbox.Message) outbox.Result {
	log := s.log.With("outboxId", msg.ID, "orderId", msg.OrderID, "attempt", msg.Attempts)

	prep, err := s.orders.PrepareIssue(ctx, msg.OrderID)
	if err != nil {
		log.Error("no se pudo preparar la emisión", "error", err)
		return outbox.Result{Kind: outbox.Defer, After: infraWait}
	}

	switch prep.Action {
	case ActionAlreadyIssued:
		log.Info("la orden ya estaba emitida")
		return s.complete(ctx, log, msg, prep.PolicyNumber, issuedResponse(msg.OrderID, prep.PolicyNumber))
	case ActionSkip:
		log.Warn("la orden no se puede emitir", "reason", prep.Reason)
		return s.bury(ctx, log, msg, prep.Reason, mustJSON(map[string]string{"result": "SKIPPED", "reason": prep.Reason}))
	case ActionUnprocessable:
		// Un dato que no se descifra no mejora con otro intento: se ve en la DLQ (ADR-0005).
		log.Error("la orden no se puede procesar", "reason", prep.Reason)
		return s.bury(ctx, log, msg, prep.Reason, mustJSON(map[string]string{"result": "UNPROCESSABLE", "reason": prep.Reason}))
	}

	res := s.issuer.Issue(ctx, prep.Request)
	if ctx.Err() != nil && res.Outcome != OutcomeIssued && res.Outcome != OutcomeBusinessError {
		// El orquestador se está apagando: la llamada se cortó y no dice nada del emisor, así
		// que no se gasta el intento. Si el emisor sí respondió, se cierra normalmente abajo.
		log.Info("apagado en medio de la llamada al emisor; no se gasta el intento")
		return outbox.Result{Kind: outbox.Defer, After: time.Second}
	}
	// Con una respuesta ya en la mano, guardarla no debe depender de que siga vivo el contexto del relay.
	ctx = context.WithoutCancel(ctx)
	switch res.Outcome {
	case OutcomeIssued:
		log.Info("póliza emitida", "policyNumber", res.PolicyNumber)
		return s.complete(ctx, log, msg, res.PolicyNumber, issuedResponse(msg.OrderID, res.PolicyNumber))

	case OutcomeBusinessError:
		// Final: repetir la solicitud no la mejora (Contratos de API, sección 5).
		reason := fmt.Sprintf("ErrorDeNegocio %s: %s", res.Code, res.Message)
		log.Warn("el emisor rechazó la emisión", "code", res.Code)
		return s.bury(ctx, log, msg, reason,
			mustJSON(map[string]string{"result": string(res.Outcome), "code": res.Code, "message": res.Message}))

	case OutcomeCircuitOpen:
		// No hubo llamada: no gasta el intento (ADR-0005).
		log.Info("circuit breaker del emisor abierto", "retryAfter", res.RetryAfter.String())
		return outbox.Result{Kind: outbox.Defer, After: max(res.RetryAfter, time.Second)}

	default: // ErrorTécnico y ResultadoDesconocido: se reintentan
		if msg.Attempts >= s.maxAttempts {
			reason := fmt.Sprintf("se agotaron los %d intentos; último resultado: %s (%s)", s.maxAttempts, res.Outcome, res.Cause)
			log.Error("se agotaron los intentos de emisión", "outcome", string(res.Outcome))
			return s.bury(ctx, log, msg, reason,
				mustJSON(map[string]string{"result": string(res.Outcome), "cause": res.Cause, "reason": "attempts exhausted"}))
		}
		log.Warn("la emisión no se logró; se reintenta", "outcome", string(res.Outcome), "cause", res.Cause)
		return outbox.Result{Kind: outbox.Retry}
	}
}

func (s *Service) complete(ctx context.Context, log *slog.Logger, msg outbox.Message, policy string, response []byte) outbox.Result {
	err := s.orders.CompleteIssue(ctx, Completion{MessageID: msg.ID, OrderID: msg.OrderID, PolicyNumber: policy, Response: response})
	if err != nil {
		// La póliza ya existe en el emisor: al reintentar, el servicio de emisión devuelve la misma.
		log.Error("no se pudo cerrar la emisión; se reintenta sin gastar el intento", "error", err)
		return outbox.Result{Kind: outbox.Defer, After: infraWait}
	}
	return outbox.Result{Kind: outbox.Settled}
}

func (s *Service) bury(ctx context.Context, log *slog.Logger, msg outbox.Message, reason string, response []byte) outbox.Result {
	err := s.orders.BuryIssue(ctx, Burial{MessageID: msg.ID, Attempts: msg.Attempts, OrderID: msg.OrderID, Reason: reason, Response: response})
	if err != nil {
		log.Error("no se pudo mandar el mensaje a la DLQ; se reintenta sin gastar el intento", "error", err)
		return outbox.Result{Kind: outbox.Defer, After: infraWait}
	}
	return outbox.Result{Kind: outbox.Settled}
}

func issuedResponse(orderID, policyNumber string) []byte {
	return mustJSON(map[string]string{"result": string(OutcomeIssued), "externalRef": orderID, "policyNumber": policyNumber})
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
