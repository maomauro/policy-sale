package chaos

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func call(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func newMux() (*Store, *http.ServeMux) {
	s := NewStore()
	mux := http.NewServeMux()
	s.Register(mux)
	return s, mux
}

func TestPost_FusionaSoloLoEnviado(t *testing.T) {
	s, mux := newMux()
	rec := call(mux, "POST", "/chaos", `{"issuer":{"mode":"DOWN"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	cfg := s.Get()
	if cfg.Issuer.Mode != ModeDown {
		t.Fatalf("issuer.mode = %q, se esperaba DOWN", cfg.Issuer.Mode)
	}
	if cfg.Quoter.ErrorRate != 0.05 || cfg.Issuer.TimeoutMs != 30000 || cfg.Quoter.ValiditySeconds != 2592000 {
		t.Fatalf("lo que no se envió debía conservarse: %+v", cfg)
	}
}

func TestPost_RechazaValoresInvalidosYNoCambiaNada(t *testing.T) {
	cuerpos := []string{
		`{"quoter":{"errorRate":2}}`,
		`{"quoter":{"latencyMs":{"min":500,"max":100}}}`,
		`{"quoter":{"validitySeconds":-1}}`,
		`{"psp":{"outcome":"QUIZA"}}`,
		`{"psp":{"duplicateRate":-1}}`,
		`{"issuer":{"mode":"X"}}`,
		`{"inventado":1}`,
	}
	for _, c := range cuerpos {
		s, mux := newMux()
		rec := call(mux, "POST", "/chaos", c)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: código %d, se esperaba 400", c, rec.Code)
		}
		if s.Get() != Default() {
			t.Fatalf("%s: la configuración no debía cambiar", c)
		}
	}
}

func TestReset_VuelveAlCaminoFeliz(t *testing.T) {
	s, mux := newMux()
	call(mux, "POST", "/chaos", `{"psp":{"outcome":"REJECTED"},"issuer":{"mode":"ERROR_BUSINESS"}}`)
	rec := call(mux, "POST", "/chaos/reset", "")
	if rec.Code != http.StatusOK || s.Get() != Default() {
		t.Fatalf("reset: código %d, config %+v", rec.Code, s.Get())
	}
}

func TestGet_DevuelveLaConfiguracion(t *testing.T) {
	_, mux := newMux()
	rec := call(mux, "GET", "/chaos", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"errorRate":0.05`) {
		t.Fatalf("GET /chaos: %d %s", rec.Code, rec.Body)
	}
}
