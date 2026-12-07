package psp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
)

// Event es el cuerpo del webhook de pago.
type Event struct {
	EventID    string `json:"eventId"`
	PaymentID  string `json:"paymentId"`
	OrderID    string `json:"orderId"`
	Status     string `json:"status"`
	OccurredAt string `json:"occurredAt"`
}

// Notifier envía los webhooks firmados al orquestador.
type Notifier struct {
	URL     string
	Secret  string
	Client  *http.Client
	Log     *slog.Logger
	Retries int           // reintentos tras el primer intento, solo ante red caída o 5xx
	Backoff time.Duration // espera entre reintentos
}

// Sign calcula la firma HMAC-SHA256, en hexadecimal, del cuerpo crudo.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Send entrega el evento. Una respuesta 5xx o un fallo de red se reintenta,
// como haría una pasarela real; un 4xx no, porque repetirlo no lo arregla.
func (n *Notifier) Send(ctx context.Context, ev Event, correlationID string) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return n.deliver(ctx, body, correlationID)
}

// SendInvalid entrega el evento con el cuerpo corrupto (psp.invalidRate), firmado sobre los bytes
// que realmente se envían: el orquestador lo rechaza por formato y no por firma. La pasarela ya
// decidió el pago, así que el orquestador lo recupera luego consultando GET /psp/payments.
func (n *Notifier) SendInvalid(ctx context.Context, ev Event, correlationID string) error {
	body, err := CorruptBody(ev, chaos.Hit(0.5))
	if err != nil {
		return err
	}
	return n.deliver(ctx, body, correlationID)
}

// CorruptBody devuelve un cuerpo que no cumple el esquema del webhook: con truncate, un JSON cortado
// a la mitad; si no, un JSON válido con un campo de tipo equivocado (status numérico).
func CorruptBody(ev Event, truncate bool) ([]byte, error) {
	body, err := json.Marshal(ev)
	if err != nil {
		return nil, err
	}
	if truncate {
		return body[:len(body)/2], nil
	}
	return json.Marshal(map[string]any{
		"eventId": ev.EventID, "paymentId": ev.PaymentID, "orderId": ev.OrderID,
		"status": 1, "occurredAt": ev.OccurredAt,
	})
}

// deliver envía el cuerpo ya armado, con su firma, y reintenta solo ante red caída o 5xx.
func (n *Notifier) deliver(ctx context.Context, body []byte, correlationID string) error {
	var last error
	for attempt := 0; attempt <= n.Retries; attempt++ {
		if attempt > 0 {
			if err := chaos.Sleep(ctx, n.Backoff); err != nil {
				return err
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.URL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Signature", Sign(n.Secret, body))
		if correlationID != "" {
			req.Header.Set("X-Correlation-Id", correlationID)
		}
		resp, err := n.Client.Do(req)
		if err != nil {
			last = err
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			return nil
		}
		last = fmt.Errorf("el orquestador respondió %d", resp.StatusCode)
		if resp.StatusCode < 500 {
			return last
		}
	}
	return last
}
