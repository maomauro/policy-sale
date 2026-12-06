package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

// sesionHasta simula la comprobación de la sesión dejando un operador que vence en expires.
func sesionHasta(expires time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), ctxKey{}, Operator{ID: "id-ana", Username: "ana", ExpiresAt: expires})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func startEvents(t *testing.T, hub *application.Hub, require func(http.Handler) http.Handler, heartbeat time.Duration) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	NewEvents(hub, require, heartbeat, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	srv := httptest.NewServer(httpx.Correlation(mux))
	t.Cleanup(srv.Close)
	return srv
}

func openStream(t *testing.T, srv *httptest.Server) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("abrir el flujo: %v", err)
	}
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	return resp, cancel
}

// readEvent lee del flujo hasta completar un evento con nombre; ignora comentarios y retry.
func readEvent(t *testing.T, sc *bufio.Scanner) (name, data string) {
	t.Helper()
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "" && name != "":
			return name, data
		}
	}
	t.Fatalf("el flujo terminó antes del evento: %v", sc.Err())
	return "", ""
}

func TestEventos_SinSesionDa401(t *testing.T) {
	hub := application.NewHub(5, 4)
	session := New(&fakeAuth{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	NewEvents(hub, session.Require, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)

	rec := do(httpx.Correlation(mux), "GET", "/events", "", nil)
	if rec.Code != http.StatusUnauthorized || hub.Len() != 0 {
		t.Fatalf("status=%d conexiones=%d", rec.Code, hub.Len())
	}
	rec = do(httpx.Correlation(mux), "GET", "/events", "", map[string]string{"X-Operator": "ana"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("una cabecera X-Operator no es sesión: status=%d", rec.Code)
	}
}

func TestEventos_EntregaCadaAvisoConSuFormato(t *testing.T) {
	hub := application.NewHub(5, 4)
	srv := startEvents(t, hub, sesionHasta(time.Now().Add(time.Hour)), time.Minute)
	resp, _ := openStream(t, srv)

	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if resp.Header.Get("Cache-Control") != "no-cache" || resp.Header.Get("X-Correlation-Id") == "" {
		t.Errorf("cabeceras: %v", resp.Header)
	}

	// openStream vuelve cuando llegan las cabeceras, que el servidor envía tras suscribir.
	updated := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	hub.Publish(application.OrderChange{OrderID: "o-1", Status: "PAID", UpdatedAt: updated})
	hub.Publish(application.OrderChange{OrderID: "o-1", Status: "ISSUING", UpdatedAt: updated})

	sc := bufio.NewScanner(resp.Body)
	for _, want := range []string{"PAID", "ISSUING"} {
		name, data := readEvent(t, sc)
		var got application.OrderChange
		if err := json.Unmarshal([]byte(data), &got); err != nil {
			t.Fatalf("data no es JSON: %q", data)
		}
		if name != EventName || got.OrderID != "o-1" || got.Status != want || !got.UpdatedAt.Equal(updated) {
			t.Fatalf("evento %q con %+v; esperaba %s", name, got, want)
		}
	}
}

func TestEventos_NoViajanDatosPersonales(t *testing.T) {
	hub := application.NewHub(5, 4)
	srv := startEvents(t, hub, sesionHasta(time.Now().Add(time.Hour)), time.Minute)
	resp, _ := openStream(t, srv)
	hub.Publish(application.OrderChange{OrderID: "o-1", Status: "PAID", UpdatedAt: time.Now()})
	_, data := readEvent(t, bufio.NewScanner(resp.Body))

	var fields map[string]any
	if err := json.Unmarshal([]byte(data), &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 {
		t.Errorf("el aviso solo lleva orderId, status y updatedAt; trae %v", fields)
	}
}

func TestEventos_EnviaLatidoParaMantenerLaConexion(t *testing.T) {
	srv := startEvents(t, application.NewHub(5, 4), sesionHasta(time.Now().Add(time.Hour)), 20*time.Millisecond)
	resp, _ := openStream(t, srv)
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), ": ") {
			return
		}
	}
	t.Fatalf("no llegó ningún latido: %v", sc.Err())
}

func TestEventos_SeCierraAlVencerElToken(t *testing.T) {
	srv := startEvents(t, application.NewHub(5, 4), sesionHasta(time.Now().Add(150*time.Millisecond)), time.Minute)
	resp, _ := openStream(t, srv)
	start := time.Now()
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatalf("el flujo debía terminar limpio: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("tardó %s en cerrarse tras vencer el token", elapsed)
	}
}

func TestEventos_SeCierraSiElHubDesconecta(t *testing.T) {
	hub := application.NewHub(5, 4)
	srv := startEvents(t, hub, sesionHasta(time.Now().Add(time.Hour)), time.Minute)
	resp, _ := openStream(t, srv)
	hub.DisconnectAll()
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatalf("el flujo debía terminar limpio: %v", err)
	}
}

func TestEventos_LiberaElCupoCuandoLaConsolaSeVa(t *testing.T) {
	hub := application.NewHub(5, 4)
	srv := startEvents(t, hub, sesionHasta(time.Now().Add(time.Hour)), time.Minute)
	_, cancel := openStream(t, srv)
	if hub.Len() != 1 {
		t.Fatalf("conexiones = %d", hub.Len())
	}
	cancel()
	deadline := time.Now().Add(3 * time.Second)
	for hub.Len() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("la conexión cerrada sigue ocupando cupo (%d)", hub.Len())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEventos_SinCupoDa503(t *testing.T) {
	hub := application.NewHub(1, 4)
	srv := startEvents(t, hub, sesionHasta(time.Now().Add(time.Hour)), time.Minute)
	openStream(t, srv)

	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var p problem
	_ = json.NewDecoder(resp.Body).Decode(&p)
	if resp.StatusCode != http.StatusServiceUnavailable || p.Code != "TOO_MANY_STREAMS" || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("status=%d código=%q", resp.StatusCode, p.Code)
	}
}
