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
	request := domain.OrderRequest{
		Plate: plate, Document: document, VehicleYear: body.VehicleYear,
		VehicleType: body.VehicleType, CityCode: body.CityCode,
	}
	if detail := request.Validate(h.now().Year()); detail != "" {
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
