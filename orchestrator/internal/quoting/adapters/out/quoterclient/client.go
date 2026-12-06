// Package quoterclient llama al cotizador por HTTP.
package quoterclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
	"github.com/maomauro/policy-sale/orchestrator/internal/quoting/application"
)

var decimal = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,2})?$`)

// Client implementa application.Quoter.
type Client struct {
	baseURL string
	hc      *http.Client
}

var _ application.Quoter = (*Client)(nil)

// New crea el cliente. Los plazos los fija el contexto de cada llamada.
func New(baseURL string, hc *http.Client) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), hc: hc}
}

type quoteRequest struct {
	OrderID     string `json:"orderId"`
	VehicleYear int    `json:"vehicleYear"`
	VehicleType string `json:"vehicleType"`
	CityCode    string `json:"cityCode"`
}

type quoteResponse struct {
	QuoteID    string    `json:"quoteId"`
	Premium    string    `json:"premium"`
	Currency   string    `json:"currency"`
	ValidUntil time.Time `json:"validUntil"`
}

// Quote implementa application.Quoter.
func (c *Client) Quote(ctx context.Context, req application.Request) (application.Quote, error) {
	status, body, err := httpx.PostJSON(ctx, c.hc, c.baseURL+"/quoter/quotes", req.CorrelationID, quoteRequest{
		OrderID: req.OrderID, VehicleYear: req.VehicleYear, VehicleType: req.VehicleType, CityCode: req.CityCode,
	})
	if err != nil {
		if ctx.Err() != nil {
			return application.Quote{}, fmt.Errorf("quoting: %w", err)
		}
		return application.Quote{}, fmt.Errorf("%w: %v", application.ErrUnavailable, err)
	}
	switch {
	case status >= 200 && status < 300:
	case status >= 400 && status < 500:
		return application.Quote{}, fmt.Errorf("%w: HTTP %d", application.ErrRejected, status)
	default:
		return application.Quote{}, fmt.Errorf("%w: HTTP %d", application.ErrUnavailable, status)
	}

	var res quoteResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return application.Quote{}, fmt.Errorf("%w: respuesta ilegible", application.ErrUnavailable)
	}
	if err := validate(res); err != nil {
		return application.Quote{}, fmt.Errorf("%w: %v", application.ErrUnavailable, err)
	}
	return application.Quote{
		ProviderQuoteID: res.QuoteID, Premium: res.Premium, Currency: res.Currency,
		ValidUntil: res.ValidUntil, Raw: body,
	}, nil
}

func validate(r quoteResponse) error {
	switch {
	case r.QuoteID == "":
		return errors.New("falta quoteId")
	case !decimal.MatchString(r.Premium):
		return errors.New("premium inválido")
	case r.Currency == "":
		return errors.New("falta currency")
	case r.ValidUntil.IsZero():
		return errors.New("falta validUntil")
	}
	return nil
}
