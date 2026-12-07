package psp

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
)

const secret = "s3creto"

type received struct {
	event Event
	sig   string
	body  []byte
}

// harness levanta un "orquestador" que registra los webhooks que recibe.
type harness struct {
	pspSrv *httptest.Server
	got    chan received
	store  *chaos.Store
}

func newHarness(t *testing.T, configure func(*chaos.PSP), orchestrator func(attempt int32) int) *harness {
	t.Helper()
	got := make(chan received, 10)
	var attempts atomic.Int32
	orch := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		body, _ := io.ReadAll(r.Body)
		status := http.StatusOK
		if orchestrator != nil {
			status = orchestrator(attempt)
		}
		if status == http.StatusOK {
			var ev Event
			_ = json.Unmarshal(body, &ev)
			got <- received{event: ev, sig: r.Header.Get("X-Signature"), body: body}
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(orch.Close)

	store := chaos.NewStore()
	cfg := store.Get()
	cfg.PSP = chaos.PSP{Outcome: chaos.OutcomeApproved}
	if configure != nil {
		configure(&cfg.PSP)
	}
	store.Set(cfg)

	n := &Notifier{
		URL: orch.URL, Secret: secret, Client: orch.Client(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Retries: 3, Backoff: time.Millisecond,
	}
	mux := http.NewServeMux()
	New(store, n).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &harness{pspSrv: srv, got: got, store: store}
}

func (h *harness) create(t *testing.T, orderID string) (int, paymentResponse) {
	t.Helper()
	body := `{"orderId":"` + orderID + `","amount":"1200000.00","currency":"COP"}`
	resp, err := http.Post(h.pspSrv.URL+"/psp/payments", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out paymentResponse
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (h *harness) next(t *testing.T) received {
	t.Helper()
	select {
	case r := <-h.got:
		return r
	case <-time.After(2 * time.Second):
		t.Fatal("no llegó el webhook")
		return received{}
	}
}

func (h *harness) noMore(t *testing.T) {
	t.Helper()
	select {
	case r := <-h.got:
		t.Fatalf("no debía llegar otro webhook: %+v", r.event)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestPago_EnviaWebhookFirmadoYAprobado(t *testing.T) {
	h := newHarness(t, nil, nil)
	code, p := h.create(t, "ord-1")
	if code != http.StatusAccepted || p.Status != StatusPending || p.OrderID != "ord-1" || p.PaymentID == "" {
		t.Fatalf("creación: %d %+v", code, p)
	}
	r := h.next(t)
	if r.sig != Sign(secret, r.body) {
		t.Fatal("la firma HMAC no coincide con el cuerpo")
	}
	ev := r.event
	if ev.Status != "APPROVED" || ev.OrderID != "ord-1" || ev.PaymentID != p.PaymentID || ev.EventID == "" || ev.OccurredAt == "" {
		t.Fatalf("evento inesperado: %+v", ev)
	}
	resp, _ := http.Get(h.pspSrv.URL + "/psp/payments?orderId=ord-1")
	var got paymentResponse
	_ = json.NewDecoder(resp.Body).Decode(&got)
	if resp.StatusCode != http.StatusOK || got.Status != "APPROVED" {
		t.Fatalf("consulta: %d %+v", resp.StatusCode, got)
	}
}

func TestPago_Rechazado(t *testing.T) {
	h := newHarness(t, func(c *chaos.PSP) { c.Outcome = chaos.OutcomeRejected }, nil)
	h.create(t, "ord-1")
	if ev := h.next(t).event; ev.Status != "REJECTED" {
		t.Fatalf("se esperaba REJECTED, llegó %s", ev.Status)
	}
}

func TestPago_MismaReferenciaDevuelveElMismoPagoYUnSoloWebhook(t *testing.T) {
	h := newHarness(t, nil, nil)
	_, p1 := h.create(t, "ord-1")
	h.next(t)
	_, p2 := h.create(t, "ord-1")
	if p1.PaymentID != p2.PaymentID {
		t.Fatalf("paymentId distinto: %s y %s", p1.PaymentID, p2.PaymentID)
	}
	h.noMore(t)
}

func TestPago_DuplicaElWebhookConElMismoEventId(t *testing.T) {
	h := newHarness(t, func(c *chaos.PSP) { c.DuplicateRate = 1 }, nil)
	h.create(t, "ord-1")
	a, b := h.next(t), h.next(t)
	if a.event.EventID != b.event.EventID {
		t.Fatalf("el duplicado debía repetir el eventId: %s y %s", a.event.EventID, b.event.EventID)
	}
}

func TestPago_WebhookLlegaAntesDeLaRespuesta(t *testing.T) {
	h := newHarness(t, func(c *chaos.PSP) {
		c.WebhookBeforeResponse = true
		c.WebhookDelayMs = 5000
	}, nil)
	h.create(t, "ord-1")
	select {
	case r := <-h.got:
		if r.event.Status != "APPROVED" {
			t.Fatalf("estado %s", r.event.Status)
		}
	default:
		t.Fatal("el webhook debía haber llegado antes de responder el 202")
	}
}

func TestWebhook_ReintentaAnteUn5xx(t *testing.T) {
	h := newHarness(t, nil, func(attempt int32) int {
		if attempt == 1 {
			return http.StatusInternalServerError
		}
		return http.StatusOK
	})
	h.create(t, "ord-1")
	h.next(t) // llega en el segundo intento
}

func TestConsulta_NoExiste404YSinOrderId400(t *testing.T) {
	h := newHarness(t, nil, nil)
	if resp, _ := http.Get(h.pspSrv.URL + "/psp/payments?orderId=nada"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("código %d, se esperaba 404", resp.StatusCode)
	}
	if resp, _ := http.Get(h.pspSrv.URL + "/psp/payments"); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("código %d, se esperaba 400", resp.StatusCode)
	}
}

func TestCrear_RechazaSolicitudInvalida(t *testing.T) {
	h := newHarness(t, nil, nil)
	invalidas := []string{
		``, `{}`,
		`{"orderId":"o","amount":"0","currency":"COP"}`,
		`{"orderId":"o","amount":"x","currency":"COP"}`,
		`{"orderId":"o","amount":"NaN","currency":"COP"}`,
		`{"orderId":"o","amount":"Inf","currency":"COP"}`,
		`{"orderId":"o","amount":"1e6","currency":"COP"}`,
		`{"orderId":"o","amount":"10.123","currency":"COP"}`,
		`{"orderId":"o","amount":"-5","currency":"COP"}`,
	}
	for _, body := range invalidas {
		resp, _ := http.Post(h.pspSrv.URL+"/psp/payments", "application/json", strings.NewReader(body))
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%q: código %d, se esperaba 400", body, resp.StatusCode)
		}
	}
}

// capturing levanta un "orquestador" que rechaza con 400 y guarda cada cuerpo y firma recibidos.
func capturing(t *testing.T) (*httptest.Server, chan received) {
	t.Helper()
	got := make(chan received, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- received{sig: r.Header.Get("X-Signature"), body: body}
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func TestPago_ConInvalidRateUnoElCuerpoEsInvalidoPeroLaFirmaCoincideConEsosBytes(t *testing.T) {
	for range 20 { // las dos variantes de corrupción salen al azar
		orch, got := capturing(t)
		store := chaos.NewStore()
		cfg := store.Get()
		cfg.PSP = chaos.PSP{Outcome: chaos.OutcomeApproved, InvalidRate: 1, DuplicateRate: 1}
		store.Set(cfg)
		n := &Notifier{URL: orch.URL, Secret: secret, Client: orch.Client(),
			Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Retries: 3, Backoff: time.Millisecond}
		mux := http.NewServeMux()
		New(store, n).Register(mux)
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		(&harness{pspSrv: srv}).create(t, "ord-x")

		r := <-got
		var ev Event
		if json.Unmarshal(r.body, &ev) == nil {
			t.Fatalf("el cuerpo debía ser inválido: %s", r.body)
		}
		if r.sig != Sign(secret, r.body) {
			t.Fatal("la firma debe corresponder a los bytes enviados, para que el rechazo sea por formato")
		}
		select {
		case extra := <-got:
			t.Fatalf("un webhook corrupto es un solo intento, sin duplicado ni reintento: %s", extra.body)
		case <-time.After(60 * time.Millisecond):
		}
	}
}

func TestPago_ConInvalidRateCeroElCuerpoEsValido(t *testing.T) {
	h := newHarness(t, func(c *chaos.PSP) { c.InvalidRate = 0 }, nil)
	h.create(t, "ord-ok")
	r := h.next(t)
	if r.event.OrderID != "ord-ok" || r.event.Status != "APPROVED" || r.sig != Sign(secret, r.body) {
		t.Fatalf("webhook válido esperado: %+v", r.event)
	}
}

func TestCorruptBody_AmbasVariantesNoCumplenElEsquema(t *testing.T) {
	ev := Event{EventID: "e1", PaymentID: "p1", OrderID: "o1", Status: "APPROVED", OccurredAt: "2026-12-07T00:00:00Z"}
	for _, truncate := range []bool{true, false} {
		body, err := CorruptBody(ev, truncate)
		if err != nil {
			t.Fatal(err)
		}
		var out Event
		if json.Unmarshal(body, &out) == nil {
			t.Fatalf("truncate=%v: debía ser inválido: %s", truncate, body)
		}
	}
}
