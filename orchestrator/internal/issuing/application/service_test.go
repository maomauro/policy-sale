package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox"
)

const orderID = "0b0c7a4e-1111-4222-8333-444455556666"

func sampleRequest() Request {
	return Request{
		ExternalRef: orderID, Plate: "ABC123", Document: "1020304050",
		VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001", Premium: "1200000.00", Currency: "COP",
		CorrelationID: "corr-1",
	}
}

type fakeOrders struct {
	prepared    Prepared
	prepareErr  error
	completeErr error
	buryErr     error
	completions []Completion
	burials     []Burial
}

func (f *fakeOrders) PrepareIssue(context.Context, string) (Prepared, error) {
	return f.prepared, f.prepareErr
}

func (f *fakeOrders) CompleteIssue(_ context.Context, c Completion) error {
	if f.completeErr != nil {
		return f.completeErr
	}
	f.completions = append(f.completions, c)
	return nil
}

func (f *fakeOrders) BuryIssue(_ context.Context, b Burial) error {
	if f.buryErr != nil {
		return f.buryErr
	}
	f.burials = append(f.burials, b)
	return nil
}

// fakeIssuer responde en orden con los resultados dados (el último se repite).
type fakeIssuer struct {
	results []Result
	calls   []Request
}

func (f *fakeIssuer) Issue(_ context.Context, req Request) Result {
	f.calls = append(f.calls, req)
	i := min(len(f.calls), len(f.results)) - 1
	return f.results[i]
}

func newService(orders Orders, issuer Issuer) *Service {
	return NewService(orders, issuer, 6, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func toIssue() *fakeOrders {
	return &fakeOrders{prepared: Prepared{Action: ActionIssue, Request: sampleRequest()}}
}

func msg(attempt int) outbox.Message {
	return outbox.Message{ID: "m1", OrderID: orderID, Type: "ISSUE_POLICY", Attempts: attempt}
}

func TestRC05_UnaEmisionLogradaCierraLaOrdenConElNumeroDePoliza(t *testing.T) {
	orders, issuer := toIssue(), &fakeIssuer{results: []Result{{Outcome: OutcomeIssued, PolicyNumber: "POL-1"}}}
	res := newService(orders, issuer).Handle(context.Background(), msg(1))

	if res.Kind != outbox.Settled || len(orders.completions) != 1 || len(orders.burials) != 0 {
		t.Fatalf("res=%+v completions=%d burials=%d", res, len(orders.completions), len(orders.burials))
	}
	c := orders.completions[0]
	if c.MessageID != "m1" || c.OrderID != orderID || c.PolicyNumber != "POL-1" {
		t.Fatalf("%+v", c)
	}
	var response map[string]string
	if err := json.Unmarshal(c.Response, &response); err != nil || response["policyNumber"] != "POL-1" || response["externalRef"] != orderID {
		t.Fatalf("respuesta guardada inesperada: %s", c.Response)
	}
	if bytes.Contains(c.Response, []byte("ABC123")) || bytes.Contains(c.Response, []byte("1020304050")) {
		t.Fatal("la línea de tiempo no debe llevar placa ni documento")
	}
}

func TestRC05_UnTimeoutSeReintentaConLaMismaReferenciaYNoSeEmiteOtraVez(t *testing.T) {
	orders := toIssue()
	issuer := &fakeIssuer{results: []Result{
		{Outcome: OutcomeUnknown, Cause: "tiempo de espera agotado"},
		{Outcome: OutcomeIssued, PolicyNumber: "POL-1"},
	}}
	svc := newService(orders, issuer)

	if res := svc.Handle(context.Background(), msg(1)); res.Kind != outbox.Retry {
		t.Fatalf("el resultado desconocido se reintenta: %+v", res)
	}
	if len(orders.burials) != 0 || len(orders.completions) != 0 {
		t.Fatal("el primer intento no debe cerrar nada")
	}
	if res := svc.Handle(context.Background(), msg(2)); res.Kind != outbox.Settled {
		t.Fatalf("%+v", res)
	}
	if len(issuer.calls) != 2 || issuer.calls[0].ExternalRef != issuer.calls[1].ExternalRef || issuer.calls[0].ExternalRef != orderID {
		t.Fatalf("ambos intentos deben usar la misma externalRef (el orderId): %+v", issuer.calls)
	}
	if len(orders.completions) != 1 {
		t.Fatalf("la póliza se registra una sola vez: %d", len(orders.completions))
	}
}

func TestRC05_UnErrorDeNegocioEsFinalYVaALaDLQSinReintentos(t *testing.T) {
	orders := toIssue()
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeBusinessError, Code: "SolicitudInválida", Message: "placa inválida"}}}
	res := newService(orders, issuer).Handle(context.Background(), msg(1))

	if res.Kind != outbox.Settled || len(issuer.calls) != 1 || len(orders.burials) != 1 {
		t.Fatalf("res=%+v calls=%d burials=%d", res, len(issuer.calls), len(orders.burials))
	}
	if r := orders.burials[0].Reason; !strings.Contains(r, "SolicitudInválida") || !strings.Contains(r, "placa inválida") {
		t.Fatalf("el motivo debe decir qué rechazó el emisor: %q", r)
	}
}

func TestRC07_UnErrorTecnicoSeReintentaHastaElUltimoIntentoYLuegoVaALaDLQ(t *testing.T) {
	for _, outcome := range []Outcome{OutcomeTechnicalError, OutcomeUnknown} {
		t.Run(string(outcome), func(t *testing.T) {
			orders := toIssue()
			issuer := &fakeIssuer{results: []Result{{Outcome: outcome, Cause: "el emisor no responde"}}}
			svc := newService(orders, issuer)

			for attempt := 1; attempt <= 5; attempt++ {
				if res := svc.Handle(context.Background(), msg(attempt)); res.Kind != outbox.Retry {
					t.Fatalf("el intento %d de 6 se reintenta: %+v", attempt, res)
				}
			}
			if len(orders.burials) != 0 {
				t.Fatal("no debe ir a la DLQ antes del último intento")
			}
			res := svc.Handle(context.Background(), msg(6))
			if res.Kind != outbox.Settled || len(orders.burials) != 1 {
				t.Fatalf("tras el sexto intento va a la DLQ: res=%+v burials=%d", res, len(orders.burials))
			}
			b := orders.burials[0]
			if b.MessageID != "m1" || b.OrderID != orderID || !strings.Contains(b.Reason, "6 intentos") || !strings.Contains(b.Reason, "el emisor no responde") {
				t.Fatalf("%+v", b)
			}
		})
	}
}

func TestRC06_ConElBreakerAbiertoNoSeGastaElIntentoNiSeVaALaDLQ(t *testing.T) {
	orders := toIssue()
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeCircuitOpen, RetryAfter: 20 * time.Second}}}
	// Aun en el último intento: no hubo llamada, así que no se rinde.
	res := newService(orders, issuer).Handle(context.Background(), msg(6))

	if res.Kind != outbox.Defer || res.After != 20*time.Second {
		t.Fatalf("debe esperar lo que pide el breaker sin gastar el intento: %+v", res)
	}
	if len(orders.burials) != 0 || len(orders.completions) != 0 {
		t.Fatal("no debe cerrar nada")
	}
}

func TestRC06_LaEsperaConElBreakerAbiertoNuncaEsMenorAUnSegundo(t *testing.T) {
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeCircuitOpen}}}
	if res := newService(toIssue(), issuer).Handle(context.Background(), msg(1)); res.After != time.Second {
		t.Fatalf("%+v", res)
	}
}

func TestUnaOrdenYaEmitidaSoloDaPorHechoElMensaje(t *testing.T) {
	orders := &fakeOrders{prepared: Prepared{Action: ActionAlreadyIssued, PolicyNumber: "POL-9"}}
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeIssued}}}
	res := newService(orders, issuer).Handle(context.Background(), msg(2))

	if res.Kind != outbox.Settled || len(issuer.calls) != 0 || len(orders.completions) != 1 || orders.completions[0].PolicyNumber != "POL-9" {
		t.Fatalf("res=%+v calls=%d completions=%+v", res, len(issuer.calls), orders.completions)
	}
}

func TestUnaOrdenQueNoSePuedeEmitirMandaElMensajeALaDLQSinLlamarAlEmisor(t *testing.T) {
	orders := &fakeOrders{prepared: Prepared{Action: ActionSkip, Reason: "la orden está en FAILED y no se puede emitir"}}
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeIssued}}}
	res := newService(orders, issuer).Handle(context.Background(), msg(1))

	if res.Kind != outbox.Settled || len(issuer.calls) != 0 || len(orders.burials) != 1 || !strings.Contains(orders.burials[0].Reason, "FAILED") {
		t.Fatalf("res=%+v calls=%d burials=%+v", res, len(issuer.calls), orders.burials)
	}
}

func TestUnaFallaPropiaEsperaSinGastarElIntento(t *testing.T) {
	boom := errors.New("la base no responde")
	cases := map[string]*fakeOrders{
		"preparar": {prepareErr: boom},
		"cerrar":   {prepared: Prepared{Action: ActionIssue, Request: sampleRequest()}, completeErr: boom},
		"DLQ":      {prepared: Prepared{Action: ActionSkip, Reason: "x"}, buryErr: boom},
	}
	for name, orders := range cases {
		t.Run(name, func(t *testing.T) {
			issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeIssued, PolicyNumber: "POL-1"}}}
			if res := newService(orders, issuer).Handle(context.Background(), msg(1)); res.Kind != outbox.Defer || res.After != infraWait {
				t.Fatalf("%+v", res)
			}
		})
	}
}

func TestRC10_ElRequestNoEscribeLaPlacaNiElDocumentoEnLosLogsNiConFmt(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	req := sampleRequest()

	log.Info("emisión", "request", req)
	log.Info("emisión", slog.Any("request", &req))
	text := buf.String() + fmt.Sprint(req) + fmt.Sprintf("%v %+v %s", req, req, &req)

	for _, secret := range []string{"ABC123", "1020304050"} {
		if strings.Contains(text, secret) {
			t.Fatalf("se coló %q en la salida: %s", secret, text)
		}
	}
	if !strings.Contains(buf.String(), orderID) {
		t.Fatal("el log sí debe llevar la referencia para poder rastrear la orden")
	}
}

func TestRC10_ElServicioNoEscribeLaPlacaNiElDocumentoEnSusLogs(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	for _, outcome := range []Outcome{OutcomeIssued, OutcomeBusinessError, OutcomeTechnicalError, OutcomeCircuitOpen} {
		issuer := &fakeIssuer{results: []Result{{Outcome: outcome, PolicyNumber: "POL-1", Code: "X", Message: "m", Cause: "c"}}}
		NewService(toIssue(), issuer, 6, log).Handle(context.Background(), msg(1))
	}
	if strings.Contains(buf.String(), "ABC123") || strings.Contains(buf.String(), "1020304050") {
		t.Fatalf("los logs filtran datos personales: %s", buf.String())
	}
	if buf.Len() == 0 {
		t.Fatal("se esperaba algún log")
	}
}

type funcIssuer func(ctx context.Context, req Request) Result

func (f funcIssuer) Issue(ctx context.Context, req Request) Result { return f(ctx, req) }

func TestRC07_UnDatoQueNoSeDescifraVaDirectoALaDLQ(t *testing.T) {
	orders := &fakeOrders{prepared: Prepared{Action: ActionUnprocessable, Reason: "no se pudo descifrar la placa o el documento de la orden"}}
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeIssued}}}
	res := newService(orders, issuer).Handle(context.Background(), msg(1))

	if res.Kind != outbox.Settled || len(orders.burials) != 1 || len(issuer.calls) != 0 {
		t.Fatalf("res=%+v entierros=%d llamadas=%d", res, len(orders.burials), len(issuer.calls))
	}
	if orders.burials[0].Attempts != 1 || !strings.Contains(orders.burials[0].Reason, "descifrar") {
		t.Fatalf("%+v", orders.burials[0])
	}
}

func TestRC12_ElEntierroLlevaElNumeroDeIntentoDelReclamo(t *testing.T) {
	orders := toIssue()
	issuer := &fakeIssuer{results: []Result{{Outcome: OutcomeBusinessError, Code: "SolicitudInválida"}}}
	newService(orders, issuer).Handle(context.Background(), msg(3))
	if len(orders.burials) != 1 || orders.burials[0].Attempts != 3 {
		t.Fatalf("%+v", orders.burials)
	}
}

func TestRC07_UnApagadoEnMitadDeLaLlamadaNoGastaElIntento(t *testing.T) {
	orders := toIssue()
	ctx, cancel := context.WithCancel(context.Background())
	issuer := funcIssuer(func(context.Context, Request) Result {
		cancel() // el orquestador se apaga mientras espera al emisor
		return Result{Outcome: OutcomeUnknown, Cause: "context canceled"}
	})
	res := newService(orders, issuer).Handle(ctx, msg(2))

	if res.Kind != outbox.Defer || len(orders.burials) != 0 || len(orders.completions) != 0 {
		t.Fatalf("res=%+v", res)
	}
}

func TestRC07_UnApagadoNoImpideGuardarUnaEmisionYaLograda(t *testing.T) {
	orders := toIssue()
	ctx, cancel := context.WithCancel(context.Background())
	issuer := funcIssuer(func(context.Context, Request) Result {
		cancel() // el emisor ya respondió cuando llegó el apagado
		return Result{Outcome: OutcomeIssued, PolicyNumber: "POL-9"}
	})
	res := newService(orders, issuer).Handle(ctx, msg(1))

	if res.Kind != outbox.Settled || len(orders.completions) != 1 || orders.completions[0].PolicyNumber != "POL-9" {
		t.Fatalf("res=%+v completions=%+v", res, orders.completions)
	}
}
