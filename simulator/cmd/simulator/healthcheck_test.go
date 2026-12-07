package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// sirve levanta un servidor local que responde siempre con status y devuelve su dirección como ":puerto".
func sirve(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return ":" + port
}

func TestHealthcheck_SiRespondeOkSaleCon0(t *testing.T) {
	if got := healthcheck(sirve(t, http.StatusOK)); got != 0 {
		t.Fatalf("código de salida = %d, quiero 0", got)
	}
}

func TestHealthcheck_SiRespondeConErrorSaleCon1(t *testing.T) {
	if got := healthcheck(sirve(t, http.StatusServiceUnavailable)); got != 1 {
		t.Fatalf("código de salida = %d, quiero 1", got)
	}
}

func TestHealthcheck_SinServidorSaleCon1(t *testing.T) {
	if got := healthcheck(":1"); got != 1 {
		t.Fatalf("código de salida = %d, quiero 1", got)
	}
}

func TestHealthcheck_ConUnaDireccionRotaSaleCon1(t *testing.T) {
	if got := healthcheck("sin-puerto"); got != 1 {
		t.Fatalf("código de salida = %d, quiero 1", got)
	}
}
