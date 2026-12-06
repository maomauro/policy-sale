// Package httpapi expone la API HTTP de órdenes.
package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

const (
	// APIKeyHeader es la cabecera con la clave de API del canal de venta.
	APIKeyHeader = "X-Api-Key"
	// IdempotencyKeyHeader es la cabecera obligatoria de POST /orders (ADR-0006).
	IdempotencyKeyHeader = "Idempotency-Key"

	maxBody           = 1 << 20
	maxIdempotencyKey = 255
	minVehicleYear    = 1950
)

// Creator es lo que el handler necesita del servicio de órdenes.
type Creator interface {
	Create(ctx context.Context, in application.NewOrder, key, requestHash string) (domain.Order, error)
}

// Fingerprinter calcula la huella de una solicitud sin guardar sus datos personales.
type Fingerprinter interface {
	Fingerprint(parts ...string) string
}

// Handler atiende POST /orders.
type Handler struct {
	creator Creator
	fp      Fingerprinter
	apiKey  [sha256.Size]byte
	log     *slog.Logger
	now     func() time.Time
}

// New crea el handler. apiKey es la clave que debe presentar el canal de venta.
func New(creator Creator, fp Fingerprinter, apiKey string, log *slog.Logger) *Handler {
	return &Handler{creator: creator, fp: fp, apiKey: sha256.Sum256([]byte(apiKey)), log: log, now: time.Now}
}

// Register añade las rutas al mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", h.create)
}

type createRequest struct {
	Plate       string `json:"plate"`
	Document    string `json:"document"`
	VehicleYear int    `json:"vehicleYear"`
	VehicleType string `json:"vehicleType"`
	CityCode    string `json:"cityCode"`
}

type createResponse struct {
	OrderID string `json:"orderId"`
	Status  string `json:"status"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.validAPIKey(r.Header.Get(APIKeyHeader)) {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "INVALID_API_KEY", "falta la clave de API del canal o no es válida")
		return
	}
	key := r.Header.Get(IdempotencyKeyHeader)
	if key == "" || len(key) > maxIdempotencyKey {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED",
			"la cabecera Idempotency-Key es obligatoria y tiene hasta 255 caracteres")
		return
	}

	var body createRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		// El mensaje de error del decodificador puede citar el valor recibido: no se devuelve.
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", "el cuerpo no es un JSON válido con los campos esperados")
		return
	}
	plate, document := crypto.Normalize(body.Plate), crypto.Normalize(body.Document)
	if detail := h.validate(body, plate, document); detail != "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", detail)
		return
	}

	hash := h.fp.Fingerprint(plate, document, strconv.Itoa(body.VehicleYear), body.VehicleType, body.CityCode)
	order, err := h.creator.Create(r.Context(), application.NewOrder{
		Plate: body.Plate, Document: body.Document, VehicleYear: body.VehicleYear,
		VehicleType: body.VehicleType, CityCode: body.CityCode, CorrelationID: httpx.CorrelationID(r),
	}, key, hash)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusAccepted, createResponse{OrderID: order.ID, Status: string(order.Status)})
	case errors.Is(err, application.ErrIdempotencyKeyReused):
		httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED",
			"la clave de idempotencia ya se usó con otra solicitud; usa una clave nueva")
	default:
		h.log.Error("no se pudo crear la orden", "error", err, "correlationId", httpx.CorrelationID(r))
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "error interno; reintenta con la misma clave")
	}
}

func (h *Handler) validAPIKey(presented string) bool {
	sum := sha256.Sum256([]byte(presented))
	return subtle.ConstantTimeCompare(sum[:], h.apiKey[:]) == 1
}

// validate devuelve el primer problema del cuerpo, o "" si es válido. Nunca repite
// los valores recibidos: pueden ser datos personales.
func (h *Handler) validate(b createRequest, plate, document string) string {
	switch {
	case plate == "" || len(plate) > 10 || !isAlphanumeric(plate):
		return "plate es obligatoria, de hasta 10 letras o dígitos"
	case len(document) < 4 || len(document) > 20 || !isAlphanumeric(document):
		return "document es obligatorio, de 4 a 20 letras o dígitos"
	case b.VehicleYear < minVehicleYear || b.VehicleYear > h.now().Year()+1:
		return "vehicleYear está fuera de rango"
	case b.VehicleType != "CAR" && b.VehicleType != "MOTORCYCLE" && b.VehicleType != "TRUCK":
		return "vehicleType debe ser CAR, MOTORCYCLE o TRUCK"
	case b.CityCode == "" || len(b.CityCode) > 10 || !isASCIIAlphanumeric(b.CityCode):
		return "cityCode es obligatorio, de hasta 10 letras o dígitos"
	}
	return ""
}

// isASCIIAlphanumeric indica si s solo tiene letras ASCII (A-Z o a-z) y dígitos.
// Con solo ASCII, len() cuenta lo mismo que los caracteres del servicio de emisión.
func isASCIIAlphanumeric(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// isAlphanumeric indica si s solo tiene letras A-Z (mayúsculas, ya normalizadas) y dígitos.
// Al ser solo ASCII, len() cuenta lo mismo que los caracteres del servicio de emisión.
func isAlphanumeric(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
