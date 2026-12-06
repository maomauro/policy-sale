// Package quoter simula el cotizador de primas.
package quoter

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
	"github.com/maomauro/policy-sale/simulator/internal/httpx"
)

// Handler atiende POST /quoter/quotes.
type Handler struct {
	Chaos *chaos.Store
}

type request struct {
	OrderID     string `json:"orderId"`
	VehicleYear int    `json:"vehicleYear"`
	VehicleType string `json:"vehicleType"`
	CityCode    string `json:"cityCode"`
}

type response struct {
	QuoteID  string `json:"quoteId"`
	Premium  string `json:"premium"`
	Currency string `json:"currency"`
}

// Register publica las rutas del cotizador.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /quoter/quotes", h.create)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req request
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	year := time.Now().Year()
	if req.OrderID == "" || req.VehicleType == "" || req.CityCode == "" ||
		req.VehicleYear < 1950 || req.VehicleYear > year+1 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_REQUEST",
			"orderId, vehicleType y cityCode son obligatorios y vehicleYear debe ser razonable")
		return
	}

	cfg := h.Chaos.Get().Quoter
	if err := chaos.Sleep(r.Context(), cfg.LatencyMs.Pick()); err != nil {
		return
	}
	if chaos.Hit(cfg.ErrorRate) {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "QUOTER_UNAVAILABLE",
			"el cotizador no está disponible")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response{
		QuoteID:  httpx.StableID("q-", req.OrderID),
		Premium:  premium(req.VehicleType, req.VehicleYear, year),
		Currency: "COP",
	})
}

// premium aplica una regla simple y fija: una base por tipo de vehículo y
// un 2 % más por cada año de antigüedad, hasta 20 años.
func premium(vehicleType string, vehicleYear, currentYear int) string {
	base := int64(1_000_000)
	switch strings.ToUpper(vehicleType) {
	case "CAR":
		base = 1_200_000
	case "MOTORCYCLE":
		base = 600_000
	case "TRUCK":
		base = 2_400_000
	}
	age := min(max(currentYear-vehicleYear, 0), 20)
	return fmt.Sprintf("%d.00", base*int64(100+2*age)/100)
}
