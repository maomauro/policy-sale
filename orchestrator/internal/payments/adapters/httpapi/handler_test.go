package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

const validBody = `{"eventId":"evt-1","paymentId":"pay-1","orderId":"ord-1","status":"APPROVED","occurredAt":"2026-12-06T10:00:00Z"}`

type fakeProcessor struct {
	calls  int
	got    paymentsapp.Event
	corr   string
	result paymentsapp.EventResult
	err    error
}

func (p *fakeProcessor) ProcessPaymentEvent(_ context.Context, ev paymentsapp.Event, corr string) (paymentsapp.EventResult, error) {
	p.calls++
	p.got, p.corr = ev, corr
	return p.result, p.err
}

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func send(t *testing.T, h *Handler, body, signature string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/payments", strings.NewReader(body))
	if signature != "" {
		req.Header.Set(SignatureHeader, signature)
	}
	rec := httptest.NewRecorder()
	httpx.Correlation(mux).ServeHTTP(rec, req)
	return rec
}

func newHandler(p *fakeProcessor) *Handler {
	return New(p, "actual", "anterior", slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestRC04_FirmaInvalidaDa401SinProcesarElAviso(t *testing.T) {
	for name, signature := range map[string]string{
		"sin firma":             "",
		"no es hexadecimal":     "zzzz",
		"firma de otro secreto": sign("otro", validBody),
		"firma de otro cuerpo":  sign("actual", validBody+" "),
		"largo erróneo":         "abcd",
	} {
		t.Run(name, func(t *testing.T) {
			p := &fakeProcessor{}
			rec := send(t, newHandler(p), validBody, signature)
			if rec.Code != http.StatusUnauthorized || p.calls != 0 {
				t.Fatalf("status=%d procesados=%d cuerpo=%s", rec.Code, p.calls, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), `"code":"INVALID_SIGNATURE"`) {
				t.Fatalf("falta el código: %s", rec.Body)
			}
		})
	}
}

func TestRC04_FormatoInvalidoDa400SinProcesarElAviso(t *testing.T) {
	for name, body := range map[string]string{
		"no es JSON":           `{"eventId":`,
		"falta eventId":        `{"paymentId":"pay-1","orderId":"ord-1","status":"APPROVED","occurredAt":"2026-12-06T10:00:00Z"}`,
		"falta orderId":        `{"eventId":"evt-1","paymentId":"pay-1","status":"APPROVED","occurredAt":"2026-12-06T10:00:00Z"}`,
		"estado desconocido":   `{"eventId":"evt-1","paymentId":"pay-1","orderId":"ord-1","status":"PENDING","occurredAt":"2026-12-06T10:00:00Z"}`,
		"fecha inválida":       `{"eventId":"evt-1","paymentId":"pay-1","orderId":"ord-1","status":"APPROVED","occurredAt":"ayer"}`,
		"identificador enorme": `{"eventId":"` + strings.Repeat("x", 256) + `","paymentId":"pay-1","orderId":"ord-1","status":"APPROVED","occurredAt":"2026-12-06T10:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := &fakeProcessor{}
			// El cuerpo viene bien firmado: el problema es solo su formato.
			rec := send(t, newHandler(p), body, sign("actual", body))
			if rec.Code != http.StatusBadRequest || p.calls != 0 {
				t.Fatalf("status=%d procesados=%d cuerpo=%s", rec.Code, p.calls, rec.Body)
			}
		})
	}
}

func TestRC04_ElErrorDeFormatoNoRepiteLosValoresRecibidos(t *testing.T) {
	body := `{"eventId":"evt-secreto","paymentId":"pay-1","orderId":"ord-1","status":"COBRADO","occurredAt":"2026-12-06T10:00:00Z"}`
	rec := send(t, newHandler(&fakeProcessor{}), body, sign("actual", body))
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "COBRADO") || strings.Contains(rec.Body.String(), "evt-secreto") {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body)
	}
}

func TestReceive_AvisoValidoLlegaAlProcesadorConSusDatos(t *testing.T) {
	p := &fakeProcessor{result: paymentsapp.EventApplied}
	rec := send(t, newHandler(p), validBody, sign("actual", validBody))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"result":"REGISTERED"}` {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body)
	}
	want := paymentsapp.Event{
		EventID: "evt-1", PaymentID: "pay-1", OrderID: "ord-1", Status: "APPROVED",
		OccurredAt: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC),
	}
	if p.calls != 1 || p.got != want || p.corr == "" {
		t.Fatalf("procesados=%d aviso=%+v corr=%q", p.calls, p.got, p.corr)
	}
}

func TestRC04_DuranteUnaRotacionSeAceptanLosDosSecretos(t *testing.T) {
	for _, secret := range []string{"actual", "anterior"} {
		p := &fakeProcessor{result: paymentsapp.EventApplied}
		rec := send(t, newHandler(p), validBody, sign(secret, validBody))
		if rec.Code != http.StatusOK || p.calls != 1 {
			t.Fatalf("secreto %q: status=%d procesados=%d", secret, rec.Code, p.calls)
		}
	}
}

func TestRC04_SinSecretoAnteriorUnaFirmaVaciaNoPasa(t *testing.T) {
	p := &fakeProcessor{}
	h := New(p, "actual", "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if rec := send(t, h, validBody, sign("", validBody)); rec.Code != http.StatusUnauthorized || p.calls != 0 {
		t.Fatalf("status=%d procesados=%d", rec.Code, p.calls)
	}
}

func TestRC02_RC17_TodosLosResultadosSeResponden200(t *testing.T) {
	for result, want := range map[paymentsapp.EventResult]string{
		paymentsapp.EventApplied:         "REGISTERED",
		paymentsapp.EventIgnored:         "REGISTERED",
		paymentsapp.EventUnknownOrder:    "REGISTERED",
		paymentsapp.EventPaymentMismatch: "REGISTERED",
		paymentsapp.EventPending:         "PENDING",
		paymentsapp.EventDuplicate:       "DUPLICATE",
	} {
		p := &fakeProcessor{result: result}
		rec := send(t, newHandler(p), validBody, sign("actual", validBody))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"result":"`+want+`"`) {
			t.Errorf("%s: status=%d cuerpo=%s", result, rec.Code, rec.Body)
		}
	}
}

func TestReceive_SiNoSePuedeGuardarResponde500ParaQueLaPasarelaReintente(t *testing.T) {
	p := &fakeProcessor{err: errors.New("base de datos caída")}
	rec := send(t, newHandler(p), validBody, sign("actual", validBody))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"INTERNAL_ERROR"`) {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "base de datos") {
		t.Fatalf("no debe filtrar el error interno: %s", rec.Body)
	}
}

func TestReceive_IgnoraLosCamposQueNoConoce(t *testing.T) {
	body := `{"eventId":"evt-1","paymentId":"pay-1","orderId":"ord-1","status":"REJECTED","occurredAt":"2026-12-06T10:00:00.250Z","extra":"x"}`
	p := &fakeProcessor{result: paymentsapp.EventApplied}
	if rec := send(t, newHandler(p), body, sign("actual", body)); rec.Code != http.StatusOK || p.got.Status != "REJECTED" {
		t.Fatalf("status=%d aviso=%+v", rec.Code, p.got)
	}
}
