// Package pspclient llama a la pasarela de pagos por HTTP.
package pspclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

// DefaultTimeout es la espera máxima por llamada a la pasarela (ADR-0005).
const DefaultTimeout = 5 * time.Second

// Client implementa application.Gateway.
type Client struct {
	baseURL string
	hc      *http.Client
	timeout time.Duration
}

var (
	_ application.Gateway = (*Client)(nil)
	_ application.Lookup  = (*Client)(nil)
)

// New crea el cliente. timeout es la espera máxima por llamada; si no es positivo usa
// DefaultTimeout. Además rige el tope de la solicitud que trae el contexto.
func New(baseURL string, hc *http.Client, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), hc: hc, timeout: timeout}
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
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	status, body, err := httpx.PostJSON(callCtx, c.hc, c.baseURL+"/psp/payments", req.CorrelationID, paymentRequest{
		OrderID: req.OrderID, Amount: req.Amount, Currency: req.Currency,
	})
	if err != nil {
		// Si el tope de la solicitud sigue vivo, la pasarela fue lenta: resultado desconocido
		// (cuenta para el breaker y la orden queda en QUOTED). Si el tope venció, no cuenta.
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

// GetPayment implementa application.Lookup: GET /psp/payments?orderId=.
func (c *Client) GetPayment(ctx context.Context, orderID, correlationID string) (application.Payment, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	status, body, err := httpx.Get(callCtx, c.hc, c.baseURL+"/psp/payments?orderId="+url.QueryEscape(orderID), correlationID)
	if err != nil {
		if ctx.Err() != nil {
			return application.Payment{}, fmt.Errorf("payments: %w", err)
		}
		return application.Payment{}, fmt.Errorf("%w: %v", application.ErrUnknownOutcome, err)
	}
	switch {
	case status >= 200 && status < 300:
	case status == http.StatusNotFound:
		return application.Payment{}, application.ErrPaymentNotFound
	case status >= 400 && status < 500:
		return application.Payment{}, fmt.Errorf("%w: HTTP %d", application.ErrRejected, status)
	default:
		return application.Payment{}, fmt.Errorf("%w: HTTP %d", application.ErrUnavailable, status)
	}

	var res paymentResponse
	if err := json.Unmarshal(body, &res); err != nil || res.PaymentID == "" || res.OrderID != orderID {
		return application.Payment{}, fmt.Errorf("%w: respuesta inválida", application.ErrUnknownOutcome)
	}
	return application.Payment{ProviderPaymentID: res.PaymentID, Status: res.Status, Raw: body}, nil
}
