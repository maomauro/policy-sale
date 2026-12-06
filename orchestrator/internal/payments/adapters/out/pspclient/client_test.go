package pspclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

func request() application.Request {
	return application.Request{OrderID: "o-1", Amount: "1200000.00", Currency: "COP", CorrelationID: "corr-1"}
}

func server(t *testing.T, status int, body string) (*Client, *map[string]any) {
	t.Helper()
	sent := map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/psp/payments" || r.Header.Get("X-Correlation-Id") != "corr-1" {
			t.Errorf("solicitud inesperada: %s %v", r.URL.Path, r.Header)
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, srv.Client(), 0), &sent
}

func TestCreatePayment_CaminoFeliz(t *testing.T) {
	body := `{"paymentId":"pay-1","orderId":"o-1","status":"PENDING"}`
	c, sent := server(t, 202, body)
	p, err := c.CreatePayment(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if p.ProviderPaymentID != "pay-1" || p.Status != "PENDING" || string(p.Raw) != body {
		t.Fatalf("pago inesperado: %+v", p)
	}
	if (*sent)["orderId"] != "o-1" || (*sent)["amount"] != "1200000.00" || (*sent)["currency"] != "COP" {
		t.Fatalf("cuerpo enviado inesperado: %v", *sent)
	}
}

func TestCreatePayment_ClasificaLosErrores(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"400 se rechaza", 400, `{}`, application.ErrRejected},
		{"500 no creó el pago", 500, `{}`, application.ErrUnavailable},
		{"503 no creó el pago", 503, ``, application.ErrUnavailable},
		{"JSON ilegible: no se sabe", 202, `no es json`, application.ErrUnknownOutcome},
		{"sin paymentId: no se sabe", 202, `{"orderId":"o-1"}`, application.ErrUnknownOutcome},
		{"otro orderId: no se sabe", 202, `{"paymentId":"p","orderId":"otro"}`, application.ErrUnknownOutcome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := server(t, tc.status, tc.body)
			if _, err := c.CreatePayment(context.Background(), request()); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, se esperaba %v", err, tc.want)
			}
		})
	}
}

func TestCreatePayment_ConexionCortadaEsResultadoDesconocido(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		_ = conn.Close()
	}))
	defer srv.Close()
	_, err := New(srv.URL, srv.Client(), 0).CreatePayment(context.Background(), request())
	if !errors.Is(err, application.ErrUnknownOutcome) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreatePayment_ElTopeDeTiempoSeReportaComoContexto(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // sin leer el cuerpo, el servidor no detecta que el cliente cortó
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := New(srv.URL, srv.Client(), 0).CreatePayment(ctx, request())
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, application.ErrUnknownOutcome) {
		t.Fatalf("err = %v", err)
	}
}

func TestRC20_UnaPasarelaLentaEsResultadoDesconocidoYNoUnTopeDeLaSolicitud(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	_, err := New(srv.URL, srv.Client(), 40*time.Millisecond).CreatePayment(ctx, request())
	if !errors.Is(err, application.ErrUnknownOutcome) {
		t.Fatalf("una pasarela lenta debe contar como resultado desconocido (falla del breaker): %v", err)
	}
	if ctx.Err() != nil || time.Since(start) > time.Second {
		t.Fatalf("el plazo de la llamada debe cortar antes que el tope de la solicitud (%v)", time.Since(start))
	}
}

func TestRC20_ElPlazoPorLlamadaPorDefectoDeLaPasarelaEsDeCincoSegundos(t *testing.T) {
	if DefaultTimeout != 5*time.Second || New("http://x", nil, 0).timeout != DefaultTimeout {
		t.Fatalf("plazo = %v", New("http://x", nil, 0).timeout)
	}
}

func lookupServer(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/psp/payments" || r.URL.Query().Get("orderId") != "o 1&x" ||
			r.Header.Get("X-Correlation-Id") != "corr-1" {
			t.Errorf("solicitud inesperada: %s %s %v", r.Method, r.URL.String(), r.Header)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, srv.Client(), 0)
}

func TestGetPayment_CaminoFelizYEscapaLaReferencia(t *testing.T) {
	body := `{"paymentId":"pay-1","orderId":"o 1&x","status":"APPROVED"}`
	p, err := lookupServer(t, 200, body).GetPayment(context.Background(), "o 1&x", "corr-1")
	if err != nil {
		t.Fatal(err)
	}
	if p.ProviderPaymentID != "pay-1" || p.Status != "APPROVED" || string(p.Raw) != body {
		t.Fatalf("pago inesperado: %+v", p)
	}
}

func TestGetPayment_ClasificaLosErrores(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"404: no hay pago", 404, `{}`, application.ErrPaymentNotFound},
		{"400 se rechaza", 400, `{}`, application.ErrRejected},
		{"503 no disponible", 503, ``, application.ErrUnavailable},
		{"JSON ilegible: no se sabe", 200, `no es json`, application.ErrUnknownOutcome},
		{"otra orden: no se sabe", 200, `{"paymentId":"p","orderId":"otra","status":"PENDING"}`, application.ErrUnknownOutcome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := lookupServer(t, tc.status, tc.body).GetPayment(context.Background(), "o 1&x", "corr-1"); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, esperaba %v", err, tc.want)
			}
		})
	}
}

func TestGetPayment_ConexionCortadaEsResultadoDesconocido(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		_ = conn.Close()
	}))
	t.Cleanup(srv.Close)
	_, err := New(srv.URL, srv.Client(), time.Second).GetPayment(context.Background(), "o-1", "corr-1")
	if !errors.Is(err, application.ErrUnknownOutcome) {
		t.Fatalf("err = %v", err)
	}
}
