package issuingclient

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/issuing/application"
)

func sampleRequest() application.Request {
	return application.Request{
		ExternalRef: "0b0c7a4e-1111-4222-8333-444455556666", Plate: "ABC123", Document: "1020304050",
		VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001", Premium: "1200000.00", Currency: "COP",
		CorrelationID: "corr-1",
	}
}

// testKey es la clave de API que el cliente de las pruebas presenta al servicio de emisión.
const testKey = "emision-secreta"

func serve(t *testing.T, status int, body string) (*Client, *http.Request, *[]byte) {
	t.Helper()
	var got http.Request
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r.Clone(context.Background())
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, testKey, srv.Client(), time.Second), &got, &gotBody
}

func TestIssue_EnviaElContratoConLaReferenciaYElCorrelationId(t *testing.T) {
	c, got, body := serve(t, 200, `{"result":"ISSUED","externalRef":"0b0c7a4e-1111-4222-8333-444455556666","policyNumber":"POL-1"}`)
	res := c.Issue(context.Background(), sampleRequest())

	if got.Method != "POST" || got.URL.Path != "/issuing/policies" || got.Header.Get("X-Correlation-Id") != "corr-1" {
		t.Fatalf("solicitud inesperada: %s %s corr=%q", got.Method, got.URL.Path, got.Header.Get("X-Correlation-Id"))
	}
	if got.Header.Get(APIKeyHeader) != testKey {
		t.Fatalf("falta la clave de API en %s: %q", APIKeyHeader, got.Header.Get(APIKeyHeader))
	}
	var sent map[string]any
	if err := json.Unmarshal(*body, &sent); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"externalRef": "0b0c7a4e-1111-4222-8333-444455556666", "plate": "ABC123", "document": "1020304050",
		"vehicleYear": float64(2020), "vehicleType": "CAR", "cityCode": "11001", "premium": "1200000.00", "currency": "COP",
	}
	if len(sent) != len(want) {
		t.Fatalf("campos inesperados: %v", sent)
	}
	for k, v := range want {
		if sent[k] != v {
			t.Errorf("campo %s: %v, se esperaba %v", k, sent[k], v)
		}
	}
	if res.Outcome != application.OutcomeIssued || res.PolicyNumber != "POL-1" {
		t.Fatalf("%+v", res)
	}
}

func TestIssue_UnaRespuesta200SinReferenciaSeAcepta(t *testing.T) {
	c, _, _ := serve(t, 200, `{"result":"ISSUED","policyNumber":"POL-2"}`)
	if res := c.Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeIssued || res.PolicyNumber != "POL-2" {
		t.Fatalf("%+v", res)
	}
}

func TestIssue_Respuestas200QueNoSeEntiendenSonResultadoDesconocido(t *testing.T) {
	for name, body := range map[string]string{
		"sin número de póliza": `{"result":"ISSUED","policyNumber":"  "}`,
		"otro resultado":       `{"result":"PENDING","policyNumber":"POL-1"}`,
		"otra referencia":      `{"result":"ISSUED","externalRef":"otra","policyNumber":"POL-1"}`,
		"no es JSON":           `<html>ok</html>`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _, _ := serve(t, 200, body)
			if res := c.Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeUnknown {
				t.Fatalf("%+v", res)
			}
		})
	}
}

func TestIssue_422EsErrorDeNegocioConSuCodigo(t *testing.T) {
	c, _, _ := serve(t, 422, `{"title":"Unprocessable Entity","status":422,"code":"SolicitudInválida","detail":"falta la placa"}`)
	res := c.Issue(context.Background(), sampleRequest())
	if res.Outcome != application.OutcomeBusinessError || res.Code != "SolicitudInválida" || res.Message != "falta la placa" {
		t.Fatalf("%+v", res)
	}
}

func TestIssue_503EsErrorTecnico(t *testing.T) {
	c, _, _ := serve(t, 503, `{"status":503,"code":"ISSUER_TECHNICAL_ERROR","detail":"el emisor no responde"}`)
	res := c.Issue(context.Background(), sampleRequest())
	if res.Outcome != application.OutcomeTechnicalError || res.Cause != "el emisor no responde" {
		t.Fatalf("%+v", res)
	}
}

func TestIssue_401EsErrorTecnicoYNoUnResultadoDesconocido(t *testing.T) {
	c, _, _ := serve(t, 401, `{"status":401,"code":"UNAUTHORIZED","detail":"clave de API inválida"}`)
	res := c.Issue(context.Background(), sampleRequest())
	if res.Outcome != application.OutcomeTechnicalError || res.Cause == "" {
		t.Fatalf("%+v", res)
	}
}

func TestRC05_504EsResultadoDesconocidoYNoSeTomaPorUnErrorDeNegocio(t *testing.T) {
	c, _, _ := serve(t, 504, `{"status":504,"code":"ISSUER_RESULT_UNKNOWN","externalRef":"x"}`)
	if res := c.Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeUnknown {
		t.Fatalf("%+v", res)
	}
}

func TestRC05_CualquierOtraRespuestaEsResultadoDesconocido(t *testing.T) {
	for _, status := range []int{201, 204, 301, 400, 404, 409, 500, 502} {
		c, _, _ := serve(t, status, `{"code":"ISSUER_BUSINESS_ERROR"}`)
		if res := c.Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeUnknown {
			t.Errorf("HTTP %d: %+v", status, res)
		}
	}
}

func TestRC05_PasarElTiempoDeEsperaEsResultadoDesconocido(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select { // el emisor emite pero tarda más que el plazo
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })

	c := New(srv.URL, testKey, srv.Client(), 50*time.Millisecond)
	if res := c.Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeUnknown {
		t.Fatalf("%+v", res)
	}
}

func TestRC05_UnaConexionCortadaOUnServicioCaidoEsResultadoDesconocido(t *testing.T) {
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close() // modo DOWN del emisor: corta sin responder
	}))
	t.Cleanup(cut.Close)
	if res := New(cut.URL, testKey, cut.Client(), time.Second).Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeUnknown {
		t.Fatalf("conexión cortada: %+v", res)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // nadie escucha
	if res := New("http://"+addr, testKey, http.DefaultClient, time.Second).Issue(context.Background(), sampleRequest()); res.Outcome != application.OutcomeUnknown {
		t.Fatalf("servicio caído: %+v", res)
	}
}

func TestIssue_ElTextoCopiadoDeLaRespuestaTieneLimite(t *testing.T) {
	long := strings.Repeat("ñ", 500)
	c, _, _ := serve(t, 422, `{"code":"X","detail":"`+long+`"}`)
	if res := c.Issue(context.Background(), sampleRequest()); len([]rune(res.Message)) != maxText {
		t.Fatalf("largo %d", len([]rune(res.Message)))
	}
}

func TestIssue_UnProblemSinCodigoUsaUnoGenerico(t *testing.T) {
	c, _, _ := serve(t, 422, `no es json`)
	if res := c.Issue(context.Background(), sampleRequest()); res.Code != "ISSUER_ERROR" {
		t.Fatalf("%+v", res)
	}
}
