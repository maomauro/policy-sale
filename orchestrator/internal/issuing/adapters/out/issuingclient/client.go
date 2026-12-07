// Package issuingclient llama al servicio de emisión por HTTP (Contratos de API, sección 5.1).
package issuingclient

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maomauro/policy-sale/orchestrator/internal/issuing/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

// DefaultTimeout es la espera máxima por llamada (ADR-0005).
const DefaultTimeout = 10 * time.Second

// maxText limita lo que se copia de la respuesta del servicio a un resultado y a los logs.
const maxText = 200

// Client implementa application.Issuer.
type Client struct {
	baseURL string
	apiKey  string
	hc      *http.Client
	timeout time.Duration
}

var _ application.Issuer = (*Client)(nil)

// APIKeyHeader es la cabecera con la que el servicio de emisión reconoce al orquestador.
const APIKeyHeader = "X-Api-Key"

// New crea el cliente. apiKey es la clave que se envía en X-Api-Key; timeout es la espera máxima
// por llamada y, si no es positivo, usa DefaultTimeout.
func New(baseURL, apiKey string, hc *http.Client, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, hc: hc, timeout: timeout}
}

type issueRequest struct {
	ExternalRef string `json:"externalRef"`
	Plate       string `json:"plate"`
	Document    string `json:"document"`
	VehicleYear int    `json:"vehicleYear"`
	VehicleType string `json:"vehicleType"`
	CityCode    string `json:"cityCode"`
	Premium     string `json:"premium"`
	Currency    string `json:"currency"`
}

type issuedResponse struct {
	Result       string `json:"result"`
	ExternalRef  string `json:"externalRef"`
	PolicyNumber string `json:"policyNumber"`
}

// Issue implementa application.Issuer. Nunca devuelve OutcomeCircuitOpen: eso lo hace Guarded.
//
// El código HTTP decide el resultado. Cualquier cosa que no sea una de las cuatro
// respuestas del contrato (otro código, un cuerpo ilegible, una conexión cortada o pasar
// el tiempo de espera) es OutcomeUnknown, porque no se sabe si la póliza se emitió: nunca
// se toma por un error de negocio.
func (c *Client) Issue(ctx context.Context, req application.Request) application.Result {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	status, body, err := httpx.PostJSONWithHeaders(ctx, c.hc, c.baseURL+"/issuing/policies", req.CorrelationID, map[string]string{APIKeyHeader: c.apiKey}, issueRequest{
		ExternalRef: req.ExternalRef, Plate: req.Plate, Document: req.Document,
		VehicleYear: req.VehicleYear, VehicleType: req.VehicleType, CityCode: req.CityCode,
		Premium: req.Premium, Currency: req.Currency,
	})
	if err != nil {
		// El texto del error de transporte no incluye el cuerpo enviado, solo la dirección.
		return unknown("sin respuesta del servicio de emisión: " + truncate(err.Error()))
	}

	switch status {
	case http.StatusOK:
		var res issuedResponse
		if json.Unmarshal(body, &res) != nil || res.Result != "ISSUED" || strings.TrimSpace(res.PolicyNumber) == "" {
			return unknown("respuesta 200 ilegible o sin número de póliza")
		}
		if res.ExternalRef != "" && res.ExternalRef != req.ExternalRef {
			return unknown("la respuesta es de otra referencia")
		}
		return application.Result{Outcome: application.OutcomeIssued, PolicyNumber: strings.TrimSpace(res.PolicyNumber)}

	case http.StatusUnprocessableEntity:
		p := problem(body)
		return application.Result{Outcome: application.OutcomeBusinessError, Code: p.Code, Message: truncate(p.Detail)}

	case http.StatusUnauthorized:
		// El servicio rechazó la clave antes de leer la solicitud: la póliza no se emitió.
		// Es un error de configuración, no un resultado desconocido.
		return application.Result{Outcome: application.OutcomeTechnicalError, Cause: "el servicio de emisión rechazó la clave de API (HTTP 401)"}

	case http.StatusServiceUnavailable:
		return application.Result{Outcome: application.OutcomeTechnicalError, Cause: truncate(problem(body).Detail)}

	case http.StatusGatewayTimeout:
		return unknown("el servicio de emisión no sabe si la póliza se emitió")

	default:
		return unknown("respuesta inesperada del servicio de emisión: HTTP " + http.StatusText(status))
	}
}

func unknown(cause string) application.Result {
	return application.Result{Outcome: application.OutcomeUnknown, Cause: cause}
}

// problem lee un Problem Details; si el cuerpo no lo es, devuelve uno vacío con un código genérico.
func problem(body []byte) httpx.Problem {
	var p httpx.Problem
	if json.Unmarshal(body, &p) != nil || p.Code == "" {
		p.Code = "ISSUER_ERROR"
	}
	return p
}

func truncate(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= maxText {
		return s
	}
	r := []rune(s)
	return string(r[:maxText])
}
