package legacyissuer

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
)

func newServer(t *testing.T, mode string, timeoutMs int) *httptest.Server {
	t.Helper()
	store := chaos.NewStore()
	cfg := store.Get()
	cfg.Issuer = chaos.Issuer{Mode: mode, TimeoutMs: timeoutMs}
	store.Set(cfg)
	mux := http.NewServeMux()
	New(store).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func emit(t *testing.T, srv *httptest.Server, ref string) (int, string) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/legacy-issuer/policies", "application/json",
		strings.NewReader(`{"externalRef":"`+ref+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got policyResponse
	_ = json.NewDecoder(resp.Body).Decode(&got)
	return resp.StatusCode, got.PolicyNumber
}

func TestEmite_UnaSolaVezPorExternalRef(t *testing.T) {
	srv := newServer(t, chaos.ModeOK, 0)
	code1, n1 := emit(t, srv, "ord-1")
	code2, n2 := emit(t, srv, "ord-1")
	if code1 != http.StatusCreated || code2 != http.StatusOK || n1 == "" || n1 != n2 {
		t.Fatalf("primera: %d %q; repetida: %d %q", code1, n1, code2, n2)
	}
	if _, other := emit(t, srv, "ord-2"); other == n1 {
		t.Fatal("otra externalRef debía dar otra póliza")
	}
}

func TestErrorDeNegocio_NoEmite(t *testing.T) {
	srv := newServer(t, chaos.ModeBusinessError, 0)
	if code, _ := emit(t, srv, "ord-1"); code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d, se esperaba 422", code)
	}
	resp, _ := http.Get(srv.URL + "/legacy-issuer/policies?externalRef=ord-1")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("no debía existir póliza, código %d", resp.StatusCode)
	}
}

func TestErrorTecnico_503(t *testing.T) {
	srv := newServer(t, chaos.ModeTechnicalError, 0)
	if code, _ := emit(t, srv, "ord-1"); code != http.StatusServiceUnavailable {
		t.Fatalf("código %d, se esperaba 503", code)
	}
}

func TestCaido_CortaLaConexion(t *testing.T) {
	srv := newServer(t, chaos.ModeDown, 0)
	resp, err := http.Post(srv.URL+"/legacy-issuer/policies", "application/json",
		strings.NewReader(`{"externalRef":"ord-1"}`))
	if err == nil {
		resp.Body.Close()
		t.Fatalf("se esperaba un error de conexión, llegó %d", resp.StatusCode)
	}
}

func TestTimeoutPeroEmitio_LaConsultaEncuentraLaPoliza(t *testing.T) {
	srv := newServer(t, chaos.ModeTimeoutButIssued, 3000)
	client := &http.Client{Timeout: 100 * time.Millisecond}
	_, err := client.Post(srv.URL+"/legacy-issuer/policies", "application/json",
		strings.NewReader(`{"externalRef":"ord-1"}`))
	if err == nil {
		t.Fatal("se esperaba que la llamada agotara su tiempo de espera")
	}
	resp, err := http.Get(srv.URL + "/legacy-issuer/policies?externalRef=ord-1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got policyResponse
	_ = json.NewDecoder(resp.Body).Decode(&got)
	if resp.StatusCode != http.StatusOK || got.PolicyNumber == "" {
		t.Fatalf("la póliza debía existir pese al timeout: %d %+v", resp.StatusCode, got)
	}
}

func TestTimeoutPeroEmitio_RepetirDevuelve200(t *testing.T) {
	srv := newServer(t, chaos.ModeTimeoutButIssued, 0)
	code1, n1 := emit(t, srv, "ord-1")
	code2, n2 := emit(t, srv, "ord-1")
	if code1 != http.StatusCreated || code2 != http.StatusOK || n1 != n2 {
		t.Fatalf("primera: %d %q; repetida: %d %q", code1, n1, code2, n2)
	}
}

func TestSolicitudInvalida_400(t *testing.T) {
	srv := newServer(t, chaos.ModeOK, 0)
	resp, _ := http.Post(srv.URL+"/legacy-issuer/policies", "application/json", strings.NewReader(`{}`))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("código %d, se esperaba 400", resp.StatusCode)
	}
}
