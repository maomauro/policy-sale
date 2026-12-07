package quoter

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
)

func newMux(errorRate float64) *http.ServeMux {
	store := chaos.NewStore()
	cfg := store.Get()
	cfg.Quoter.ErrorRate = errorRate
	cfg.Quoter.LatencyMs = chaos.Latency{}
	store.Set(cfg)
	mux := http.NewServeMux()
	(&Handler{Chaos: store}).Register(mux)
	return mux
}

func post(mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/quoter/quotes", strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCotiza_CaminoFeliz(t *testing.T) {
	year := time.Now().Year()
	body := `{"orderId":"o-1","vehicleYear":` + itoa(year) + `,"vehicleType":"CAR","cityCode":"11001"}`
	rec := post(newMux(0), body)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	var got response
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Premium != "1200000.00" || got.Currency != "COP" || got.QuoteID == "" {
		t.Fatalf("respuesta inesperada: %+v", got)
	}
	until, err := time.Parse(time.RFC3339, got.ValidUntil)
	if err != nil {
		t.Fatalf("validUntil no es RFC 3339: %q", got.ValidUntil)
	}
	if d := time.Until(until); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("la vigencia por defecto es de 30 días, llegó %s", d)
	}
}

func TestCotiza_VigenciaConfigurable(t *testing.T) {
	store := chaos.NewStore()
	cfg := store.Get()
	cfg.Quoter = chaos.Quoter{ValiditySeconds: 0}
	store.Set(cfg)
	mux := http.NewServeMux()
	(&Handler{Chaos: store}).Register(mux)

	rec := post(mux, `{"orderId":"o-1","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`)
	var got response
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	until, _ := time.Parse(time.RFC3339, got.ValidUntil)
	if time.Until(until) > time.Second {
		t.Fatalf("con validitySeconds 0 la cotización nace vencida: %s", got.ValidUntil)
	}
}

func TestCotiza_RechazaTipoDeVehiculoDesconocido(t *testing.T) {
	body := `{"orderId":"o-1","vehicleYear":2020,"vehicleType":"BOAT","cityCode":"11001"}`
	if rec := post(newMux(0), body); rec.Code != http.StatusBadRequest {
		t.Fatalf("código %d, se esperaba 400", rec.Code)
	}
}

func TestPrima_AumentaConLaAntiguedadConTope(t *testing.T) {
	if got := premium("CAR", 2016, 2026); got != "1440000.00" {
		t.Fatalf("10 años: %s", got)
	}
	if got := premium("CAR", 1990, 2026); got != "1680000.00" {
		t.Fatalf("el tope es de 20 años: %s", got)
	}
}

func TestCotiza_FallaConErrorRateUno(t *testing.T) {
	body := `{"orderId":"o-1","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`
	rec := post(newMux(1), body)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "QUOTER_UNAVAILABLE") {
		t.Fatalf("se esperaba 500 QUOTER_UNAVAILABLE, llegó %d: %s", rec.Code, rec.Body)
	}
}

func TestCotiza_RechazaSolicitudInvalida(t *testing.T) {
	for _, body := range []string{``, `{}`, `{"orderId":"o-1","vehicleYear":1800,"vehicleType":"CAR","cityCode":"1"}`} {
		if rec := post(newMux(0), body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%q: código %d, se esperaba 400", body, rec.Code)
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestCotiza_ConInvalidRateUnoResponde200ConCuerpoIlegible(t *testing.T) {
	store := chaos.NewStore()
	cfg := store.Get()
	cfg.Quoter = chaos.Quoter{InvalidRate: 1}
	store.Set(cfg)
	mux := http.NewServeMux()
	(&Handler{Chaos: store}).Register(mux)
	rec := post(mux, `{"orderId":"o-1","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`)
	var out map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) == nil {
		t.Fatalf("se esperaba 200 con JSON inválido, llegó %d: %s", rec.Code, rec.Body)
	}
}
