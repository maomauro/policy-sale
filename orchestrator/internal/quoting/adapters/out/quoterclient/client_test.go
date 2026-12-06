package quoterclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/quoting/application"
)

func request() application.Request {
	return application.Request{OrderID: "o-1", VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001", CorrelationID: "corr-1"}
}

func server(t *testing.T, status int, body string) (*Client, *http.Request) {
	t.Helper()
	var got http.Request
	var sent map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r.Clone(context.Background())
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		if _, ok := sent["plate"]; ok {
			t.Error("la solicitud al cotizador no debe llevar la placa")
		}
	})
	return New(srv.URL+"/", srv.Client(), 0), &got
}

const okBody = `{"quoteId":"q-1","premium":"1200000.00","currency":"COP","validUntil":"2027-01-05T10:00:00Z"}`

func TestQuote_CaminoFeliz(t *testing.T) {
	c, got := server(t, 200, okBody)
	q, err := c.Quote(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if q.ProviderQuoteID != "q-1" || q.Premium != "1200000.00" || q.Currency != "COP" ||
		!q.ValidUntil.Equal(time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC)) || string(q.Raw) != okBody {
		t.Fatalf("cotización inesperada: %+v", q)
	}
	if got.URL.Path != "/quoter/quotes" || got.Header.Get("X-Correlation-Id") != "corr-1" {
		t.Fatalf("solicitud inesperada: %s %v", got.URL.Path, got.Header)
	}
}

func TestQuote_ClasificaLosErrores(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"500 es reintentable", 500, `{"code":"QUOTER_UNAVAILABLE"}`, application.ErrUnavailable},
		{"503 es reintentable", 503, ``, application.ErrUnavailable},
		{"400 no se reintenta", 400, `{}`, application.ErrRejected},
		{"JSON ilegible", 200, `no es json`, application.ErrUnavailable},
		{"prima inválida", 200, `{"quoteId":"q","premium":"abc","currency":"COP","validUntil":"2027-01-05T10:00:00Z"}`, application.ErrUnavailable},
		{"sin validUntil", 200, `{"quoteId":"q","premium":"10.00","currency":"COP"}`, application.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := server(t, tc.status, tc.body)
			if _, err := c.Quote(context.Background(), request()); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, se esperaba %v", err, tc.want)
			}
		})
	}
}

func TestQuote_ElTopeDeTiempoSeReportaComoContexto(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // sin leer el cuerpo, el servidor no detecta que el cliente cortó
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := New(srv.URL, srv.Client(), 0).Quote(ctx, request())
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestQuote_ServidorCaidoEsNoDisponible(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	if _, err := New(url, http.DefaultClient, 0).Quote(context.Background(), request()); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestRC20_UnCotizadorLentoEsNoDisponibleYNoUnTopeDeLaSolicitud(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer srv.Close()
	// La solicitud tiene tiempo de sobra; el que vence es el plazo de la llamada.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	_, err := New(srv.URL, srv.Client(), 40*time.Millisecond).Quote(ctx, request())
	if !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("un cotizador lento debe contar como no disponible (reintentable y falla del breaker): %v", err)
	}
	if ctx.Err() != nil || time.Since(start) > time.Second {
		t.Fatalf("el plazo de la llamada debe cortar antes que el tope de la solicitud (%v)", time.Since(start))
	}
}

func TestRC20_ElPlazoPorLlamadaPorDefectoDelCotizadorEsDeDosSegundos(t *testing.T) {
	if DefaultTimeout != 2*time.Second || New("http://x", nil, 0).timeout != DefaultTimeout {
		t.Fatalf("plazo = %v", New("http://x", nil, 0).timeout)
	}
}
