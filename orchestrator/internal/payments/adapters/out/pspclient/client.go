// Package pspclient llama a la pasarela de pagos por HTTP.
package pspclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

// Client implementa application.Gateway.
type Client struct {
	baseURL string
	hc      *http.Client
}

var _ application.Gateway = (*Client)(nil)

// New crea el cliente. Los plazos los fija el contexto de cada llamada.
func New(baseURL string, hc *http.Client) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), hc: hc}
}

type paymentRequest struct {
	OrderID  string `json:"orderId"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type paymentResponse struct {
	PaymentID string `json:"paymentId"`
	OrderID   string `json:"orderId"`
	Status    string `json:"status"`
}

// CreatePayment implementa application.Gateway.
func (c *Client) CreatePayment(ctx context.Context, req application.Request) (application.Payment, error) {
	status, body, err := httpx.PostJSON(ctx, c.hc, c.baseURL+"/psp/payments", req.CorrelationID, paymentRequest{
		OrderID: req.OrderID, Amount: req.Amount, Currency: req.Currency,
	})
	if err != nil {
		if ctx.Err() != nil {
			return application.Payment{}, fmt.Errorf("payments: %w", err)
		}
		return application.Payment{}, fmt.Errorf("%w: %v", application.ErrUnknownOutcome, err)
	}
	switch {
	case status >= 200 && status < 300:
	case status >= 400 && status < 500:
		return application.Payment{}, fmt.Errorf("%w: HTTP %d", application.ErrRejected, status)
	default:
		return application.Payment{}, fmt.Errorf("%w: HTTP %d", application.ErrUnavailable, status)
	}

	var res paymentResponse
	if err := json.Unmarshal(body, &res); err != nil || res.PaymentID == "" || res.OrderID != req.OrderID {
		return application.Payment{}, fmt.Errorf("%w: respuesta inválida", application.ErrUnknownOutcome)
	}
	return application.Payment{ProviderPaymentID: res.PaymentID, Status: res.Status, Raw: body}, nil
}
