package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

type fakeCreator struct {
	calls int
	in    application.NewOrder
	key   string
	hash  string
	order domain.Order
	err   error
}

func (f *fakeCreator) Create(_ context.Context, in application.NewOrder, key, hash string) (domain.Order, error) {
	f.calls++
	f.in, f.key, f.hash = in, key, hash
	return f.order, f.err
}

type fakeFP struct{}

func (fakeFP) Fingerprint(parts ...string) string { return strings.Join(parts, "|") }

const validBody = `{"plate":"abc-123","document":"1.020.304.050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`

func newHandler(c *fakeCreator) http.Handler {
	h := New(c, fakeFP{}, "secreto-del-canal", slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) }
	mux := http.NewServeMux()
	h.Register(mux)
	return httpx.Correlation(mux)
}

func post(handler http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body))
	req.Header.Set("X-Api-Key", "secreto-del-canal")
	req.Header.Set("Idempotency-Key", "clave-1")
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func problem(t *testing.T, rec *httptest.ResponseRecorder) httpx.Problem {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	var p httpx.Problem
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCreate_Acepta(t *testing.T) {
	c := &fakeCreator{order: domain.Order{ID: "o-1", Status: domain.StatusPaymentPending}}
	rec := post(newHandler(c), validBody, map[string]string{"X-Correlation-Id": "corr-9"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, cuerpo %s", rec.Code, rec.Body)
	}
	var got createResponse
	_ = json.NewDecoder(rec.Body).Decode(&got)
	if got.OrderID != "o-1" || got.Status != "PAYMENT_PENDING" {
		t.Fatalf("respuesta inesperada: %+v", got)
	}
	if c.key != "clave-1" || c.in.CorrelationID != "corr-9" || c.in.Plate != "abc-123" || c.in.VehicleYear != 2020 {
		t.Fatalf("lo recibido por el servicio: %+v clave=%s", c.in, c.key)
	}
	if c.hash != "ABC123|1020304050|2020|CAR|11001" {
		t.Fatalf("la huella se calcula con los datos normalizados, llegó %q", c.hash)
	}
	if rec.Header().Get("X-Correlation-Id") != "corr-9" {
		t.Fatal("la respuesta debe llevar X-Correlation-Id")
	}
}

func TestCreate_GeneraCorrelationIdSiNoLlega(t *testing.T) {
	c := &fakeCreator{order: domain.Order{ID: "o-1", Status: domain.StatusCreated}}
	rec := post(newHandler(c), validBody, nil)
	if id := rec.Header().Get("X-Correlation-Id"); id == "" || c.in.CorrelationID != id {
		t.Fatalf("cabecera=%q servicio=%q", id, c.in.CorrelationID)
	}
}

func TestRC15_ClaveDeAPIFaltanteOInvalidaDa401(t *testing.T) {
	for name, key := range map[string]string{"falta": "", "incorrecta": "otra"} {
		t.Run(name, func(t *testing.T) {
			c := &fakeCreator{}
			rec := post(newHandler(c), validBody, map[string]string{"X-Api-Key": key})
			if rec.Code != http.StatusUnauthorized || problem(t, rec).Code != "INVALID_API_KEY" || c.calls != 0 {
				t.Fatalf("status=%d llamadas=%d", rec.Code, c.calls)
			}
		})
	}
}

func TestRC15_SinIdempotencyKeyDa400(t *testing.T) {
	c := &fakeCreator{}
	rec := post(newHandler(c), validBody, map[string]string{"Idempotency-Key": ""})
	if rec.Code != http.StatusBadRequest || problem(t, rec).Code != "IDEMPOTENCY_KEY_REQUIRED" || c.calls != 0 {
		t.Fatalf("status=%d llamadas=%d", rec.Code, c.calls)
	}
	long := post(newHandler(c), validBody, map[string]string{"Idempotency-Key": strings.Repeat("x", 256)})
	if long.Code != http.StatusBadRequest {
		t.Fatalf("una clave de 256 caracteres debe dar 400, dio %d", long.Code)
	}
}

// Mismos casos que ElDocumentoYLaCiudadSiguenLaMismaReglaQueElOrquestador del servicio de emisión (C#).
// Si cambia una regla, se cambian las dos tablas: así uno no acepta (y cobra) lo que el otro rechaza.
func TestValidacionDocumentoYCiudadCoincideConElServicioDeEmision(t *testing.T) {
	cases := []struct {
		document, cityCode string
		valid              bool
	}{
		{"1020304050", "11001", true},
		{"AB12", "BOG", true},
		{"12345678901234567890", "1100100000", true},
		{"ÑÑ", "11001", false},
		{"ÑÑÑÑ", "11001", false},
		{"12/34*56", "11001", false},
		{"123", "11001", false},
		{"123456789012345678901", "11001", false},
		{"1020304050", "BOGOTÁ", false},
		{"1020304050", "11001000001", false},
	}
	for _, tc := range cases {
		body := fmt.Sprintf(`{"plate":"ABC123","document":%q,"vehicleYear":2020,"vehicleType":"CAR","cityCode":%q}`, tc.document, tc.cityCode)
		rec := post(newHandler(&fakeCreator{}), body, nil)
		want := http.StatusBadRequest
		if tc.valid {
			want = http.StatusAccepted
		}
		if rec.Code != want {
			t.Errorf("document=%q cityCode=%q: esperaba %d, dio %d", tc.document, tc.cityCode, want, rec.Code)
		}
	}
}

func TestRC10_CuerpoInvalidoDa400SinEcoDeLosDatos(t *testing.T) {
	for name, body := range map[string]string{
		"vacío":                  ``,
		"no es JSON":             `{{`,
		"campo desconocido":      `{"plate":"ABC123","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001","x":1}`,
		"tipo equivocado":        `{"plate":"ABC123","document":"1020304050","vehicleYear":"2020","vehicleType":"CAR","cityCode":"11001"}`,
		"placa con símbolos":     `{"plate":"<b>12","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`,
		"placa con tilde":        `{"plate":"ÑAB123","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`,
		"sin placa":              `{"plate":" - ","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`,
		"documento con tilde":    `{"plate":"ABC123","document":"ÑÑ","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`,
		"documento con símbolos": `{"plate":"ABC123","document":"12/34*56","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`,
		"ciudad con tilde":       `{"plate":"ABC123","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"BOGOTÁ"}`,
		"documento corto":        `{"plate":"ABC123","document":"12","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}`,
		"año fuera de rango":     `{"plate":"ABC123","document":"1020304050","vehicleYear":1900,"vehicleType":"CAR","cityCode":"11001"}`,
		"año futuro":             `{"plate":"ABC123","document":"1020304050","vehicleYear":2030,"vehicleType":"CAR","cityCode":"11001"}`,
		"tipo desconocido":       `{"plate":"ABC123","document":"1020304050","vehicleYear":2020,"vehicleType":"BOAT","cityCode":"11001"}`,
		"sin ciudad":             `{"plate":"ABC123","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":""}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := &fakeCreator{}
			rec := post(newHandler(c), body, nil)
			p := problem(t, rec)
			if rec.Code != http.StatusBadRequest || p.Code != "INVALID_REQUEST" || c.calls != 0 {
				t.Fatalf("status=%d code=%s llamadas=%d", rec.Code, p.Code, c.calls)
			}
			if strings.Contains(p.Detail, "ABC123") || strings.Contains(p.Detail, "1020304050") {
				t.Fatalf("el error no debe repetir datos personales: %q", p.Detail)
			}
		})
	}
}

func TestRC15_ClaveReutilizadaDa422(t *testing.T) {
	c := &fakeCreator{err: application.ErrIdempotencyKeyReused}
	rec := post(newHandler(c), validBody, nil)
	if rec.Code != http.StatusUnprocessableEntity || problem(t, rec).Code != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestCreate_FallaInternaDa500SinDetalles(t *testing.T) {
	c := &fakeCreator{err: errors.New("pq: conexión rechazada en 10.0.0.5")}
	rec := post(newHandler(c), validBody, nil)
	p := problem(t, rec)
	if rec.Code != http.StatusInternalServerError || p.Code != "INTERNAL_ERROR" || strings.Contains(p.Detail, "10.0.0.5") {
		t.Fatalf("status=%d problema=%+v", rec.Code, p)
	}
}
