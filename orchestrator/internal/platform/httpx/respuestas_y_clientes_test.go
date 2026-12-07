package httpx

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteJSON_EscribeEstadoCabeceraYCuerpo(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, map[string]string{"status": "ok"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("estado = %d, quiero %d", rec.Code, http.StatusCreated)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("cuerpo = %v", body)
	}
}

func TestWriteProblem_UsaProblemDetailsConElCorrelationId(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Correlation-Id", "abc-123")
	rec := httptest.NewRecorder()

	WriteProblem(rec, req, http.StatusBadRequest, "INVALID_REQUEST", "falta el campo")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("estado = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q", got)
	}
	var p Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	want := Problem{Title: "Bad Request", Status: 400, Code: "INVALID_REQUEST", Detail: "falta el campo", CorrelationID: "abc-123"}
	if p != want {
		t.Fatalf("problema = %+v, quiero %+v", p, want)
	}
}

func TestRandomHex_DaDosCaracteresPorByteYNoSeRepite(t *testing.T) {
	a, b := RandomHex(8), RandomHex(8)
	if len(a) != 16 {
		t.Fatalf("largo = %d, quiero 16", len(a))
	}
	if _, err := hex.DecodeString(a); err != nil {
		t.Fatalf("no es hexadecimal: %v", err)
	}
	if a == b {
		t.Fatalf("dos llamadas dieron el mismo valor: %s", a)
	}
}

// visto es lo que el servidor de prueba recibió de la solicitud.
type visto struct {
	method, contentType, accept, correlationID string
	body                                       []byte
}

// servidor responde siempre con status y cuerpo, y entrega por el canal lo que recibió.
func servidor(t *testing.T, status int, cuerpo []byte) (*httptest.Server, <-chan visto) {
	t.Helper()
	ch := make(chan visto, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ch <- visto{
			method:        r.Method,
			contentType:   r.Header.Get("Content-Type"),
			accept:        r.Header.Get("Accept"),
			correlationID: r.Header.Get("X-Correlation-Id"),
			body:          b,
		}
		w.WriteHeader(status)
		_, _ = w.Write(cuerpo)
	}))
	t.Cleanup(srv.Close)
	return srv, ch
}

func TestPostJSON_EnviaJSONConElCorrelationIdYDevuelveEstadoYCuerpo(t *testing.T) {
	srv, ch := servidor(t, http.StatusAccepted, []byte(`{"ok":true}`))

	status, body, err := PostJSON(context.Background(), srv.Client(), srv.URL, "corr-1", map[string]int{"n": 1})
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusAccepted || string(body) != `{"ok":true}` {
		t.Fatalf("respuesta = %d %q", status, body)
	}
	got := <-ch
	if got.method != http.MethodPost || got.contentType != "application/json" || got.accept != "application/json" {
		t.Fatalf("solicitud inesperada: %+v", got)
	}
	if got.correlationID != "corr-1" {
		t.Fatalf("correlation-id = %q", got.correlationID)
	}
	if string(got.body) != `{"n":1}`+"\n" && string(got.body) != `{"n":1}` {
		t.Fatalf("cuerpo enviado = %q", got.body)
	}
}

func TestPostJSONWithHeaders_EnviaLasCabecerasAdicionales(t *testing.T) {
	var key, ct string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, ct = r.Header.Get("X-Api-Key"), r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	if _, _, err := PostJSONWithHeaders(context.Background(), srv.Client(), srv.URL, "", map[string]string{"X-Api-Key": "clave"}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	if key != "clave" || ct != "application/json" {
		t.Fatalf("X-Api-Key = %q, Content-Type = %q", key, ct)
	}
}

func TestPostJSON_SinCorrelationIdNoMandaLaCabecera(t *testing.T) {
	srv, ch := servidor(t, http.StatusOK, nil)

	if _, _, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", map[string]int{}); err != nil {
		t.Fatal(err)
	}
	if got := <-ch; got.correlationID != "" {
		t.Fatalf("correlation-id = %q, quiero vacío", got.correlationID)
	}
}

func TestPostJSON_UnCodigo5xxNoEsError(t *testing.T) {
	srv, _ := servidor(t, http.StatusInternalServerError, []byte("falló"))

	status, body, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", map[string]int{})
	if err != nil {
		t.Fatalf("un 500 no debe ser error: %v", err)
	}
	if status != http.StatusInternalServerError || string(body) != "falló" {
		t.Fatalf("respuesta = %d %q", status, body)
	}
}

func TestPostJSON_ErroresDeTransporteYDeSolicitud(t *testing.T) {
	cerrado := httptest.NewServer(http.NotFoundHandler())
	url := cerrado.URL
	cliente := cerrado.Client()
	cerrado.Close()

	casos := []struct {
		nombre string
		url    string
		in     any
	}{
		{"servidor caído", url, map[string]int{}},
		{"cuerpo que no se puede serializar", "http://127.0.0.1:1", make(chan int)},
		{"URL inválida", "http://[::1", map[string]int{}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if _, _, err := PostJSON(context.Background(), cliente, c.url, "", c.in); err == nil {
				t.Fatal("esperaba un error")
			}
		})
	}
}

func TestPostJSON_LimitaLoQueLeeDeLaRespuesta(t *testing.T) {
	srv, _ := servidor(t, http.StatusOK, make([]byte, maxBody+100))

	_, body, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", map[string]int{})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != maxBody {
		t.Fatalf("leyó %d bytes, quiero %d", len(body), maxBody)
	}
}

func TestGet_EnviaLaCorrelacionYDevuelveEstadoYCuerpo(t *testing.T) {
	srv, ch := servidor(t, http.StatusOK, []byte(`{"status":"APPROVED"}`))

	status, body, err := Get(context.Background(), srv.Client(), srv.URL, "corr-2")
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusOK || string(body) != `{"status":"APPROVED"}` {
		t.Fatalf("respuesta = %d %q", status, body)
	}
	got := <-ch
	if got.method != http.MethodGet || got.accept != "application/json" || got.correlationID != "corr-2" {
		t.Fatalf("solicitud inesperada: %+v", got)
	}
}

func TestGet_UnCodigo4xxNoEsErrorYSinCorrelacionNoManda(t *testing.T) {
	srv, ch := servidor(t, http.StatusNotFound, nil)

	status, _, err := Get(context.Background(), srv.Client(), srv.URL, "")
	if err != nil {
		t.Fatalf("un 404 no debe ser error: %v", err)
	}
	if status != http.StatusNotFound {
		t.Fatalf("estado = %d", status)
	}
	if got := <-ch; got.correlationID != "" {
		t.Fatalf("correlation-id = %q, quiero vacío", got.correlationID)
	}
}

func TestGet_ErroresDeTransporteYDeSolicitud(t *testing.T) {
	cerrado := httptest.NewServer(http.NotFoundHandler())
	url := cerrado.URL
	cliente := cerrado.Client()
	cerrado.Close()

	if _, _, err := Get(context.Background(), cliente, url, ""); err == nil {
		t.Fatal("servidor caído: esperaba un error")
	}
	if _, _, err := Get(context.Background(), cliente, "http://[::1", ""); err == nil {
		t.Fatal("URL inválida: esperaba un error")
	}
}
