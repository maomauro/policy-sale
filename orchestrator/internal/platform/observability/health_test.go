package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func TestHealthHandler(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"base disponible", nil, http.StatusOK},
		{"base caída", errors.New("sin conexión"), http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			HealthHandler(fakePinger{c.err}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
			if rec.Code != c.want {
				t.Fatalf("código = %d, se esperaba %d", rec.Code, c.want)
			}
		})
	}
}
