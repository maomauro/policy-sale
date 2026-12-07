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

func TestDefault_SigueSinDuplicadosNiFormatoInvalido(t *testing.T) {
	d := Default()
	if d.PSP.DuplicateRate != 0 || d.PSP.InvalidRate != 0 || d.Quoter.InvalidRate != 0 {
		t.Fatalf("el camino feliz no debe duplicar ni corromper: %+v", d)
	}
	if d.Quoter.ErrorRate != 0.05 || d.Quoter.LatencyMs != (Latency{Min: 50, Max: 300}) || d.Issuer.Mode != ModeOK {
		t.Fatalf("Default cambió: %+v", d)
	}
}

func TestAnnexB_DevuelveLosValoresDelEnunciadoYEsValido(t *testing.T) {
	c := AnnexB()
	if c.Quoter.ErrorRate != 0.05 || c.Quoter.LatencyMs != (Latency{Min: 100, Max: 3000}) {
		t.Fatalf("cotizador: %+v", c.Quoter)
	}
	if c.PSP.DuplicateRate != 0.10 || c.PSP.InvalidRate != 0.05 || c.PSP.WebhookDelayMs != 1000 || c.PSP.Outcome != OutcomeApproved {
		t.Fatalf("pasarela: %+v", c.PSP)
	}
	if c.Issuer.Mode != ModeOK || c.Issuer.TimeoutMs != 30000 {
		t.Fatalf("emisor: %+v", c.Issuer)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("el perfil debe ser válido: %v", err)
	}
}

func TestProfile_ElegidoPorNombre(t *testing.T) {
	if c, err := Profile(""); err != nil || c != Default() {
		t.Fatalf("vacío debe ser Default: %v %+v", err, c)
	}
	if c, err := Profile("annex-b"); err != nil || c != AnnexB() {
		t.Fatalf("annex-b debe ser AnnexB: %v %+v", err, c)
	}
	if _, err := Profile("otro"); err == nil {
		t.Fatal("un perfil desconocido debe fallar")
	}
}

func TestValidate_RechazaInvalidRateFueraDeRango(t *testing.T) {
	for _, v := range []float64{-0.1, 1.1} {
		c := Default()
		c.PSP.InvalidRate = v
		if c.Validate() == nil {
			t.Fatalf("psp.invalidRate=%v debía rechazarse", v)
		}
		c = Default()
		c.Quoter.InvalidRate = v
		if c.Validate() == nil {
			t.Fatalf("quoter.invalidRate=%v debía rechazarse", v)
		}
	}
	c := Default()
	c.PSP.InvalidRate = 1
	if err := c.Validate(); err != nil {
		t.Fatalf("1 es un valor válido: %v", err)
	}
}

func TestPost_AceptaInvalidRateYElPerfilArrancaDesdeElStore(t *testing.T) {
	s := NewStoreWith(AnnexB())
	mux := http.NewServeMux()
	s.Register(mux)
	if rec := call(mux, "GET", "/chaos", ""); !strings.Contains(rec.Body.String(), `"invalidRate":0.05`) {
		t.Fatalf("GET /chaos debía mostrar el perfil: %s", rec.Body)
	}
	if rec := call(mux, "POST", "/chaos", `{"psp":{"invalidRate":0.5}}`); rec.Code != http.StatusOK || s.Get().PSP.InvalidRate != 0.5 {
		t.Fatalf("POST /chaos: %d %+v", rec.Code, s.Get().PSP)
	}
	call(mux, "POST", "/chaos/reset", "")
	if s.Get() != Default() {
		t.Fatal("reset debe volver al camino feliz, no al perfil")
	}
}
