package application

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

type fakeStore struct {
	mu         sync.Mutex
	candidates []Candidate
	issue      IssueMessage
	issueErr   error
	records    map[string]map[string]any
	released   []string
	claimArgs  struct {
		statuses   []domain.Status
		stuckAfter time.Duration
		minGap     time.Duration
		limit      int
	}
}

func (f *fakeStore) Claim(_ context.Context, statuses []domain.Status, stuckAfter, minGap time.Duration, limit int) ([]Candidate, error) {
	f.claimArgs.statuses, f.claimArgs.stuckAfter, f.claimArgs.minGap, f.claimArgs.limit = statuses, stuckAfter, minGap, limit
	return f.candidates, nil
}

func (f *fakeStore) Record(_ context.Context, id string, response []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.records == nil {
		f.records = map[string]map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal(response, &m)
	f.records[id] = m
	return nil
}

func (f *fakeStore) Release(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.released = append(f.released, id)
	return nil
}

func (f *fakeStore) EnsureIssueMessage(context.Context, string) (IssueMessage, error) {
	return f.issue, f.issueErr
}

type fakeOrders struct {
	order       domain.Order
	pending     ordersapp.PendingResult
	pendingErr  error
	registerRes paymentsapp.EventResult
	registered  []paymentsapp.Event
	transitions []ordersapp.Change
	transErr    error
	pendingRuns int
}

func (f *fakeOrders) Get(context.Context, string) (domain.Order, error) { return f.order, nil }

func (f *fakeOrders) Transition(_ context.Context, cur domain.Order, ch ordersapp.Change) (domain.Order, error) {
	if f.transErr != nil {
		return domain.Order{}, f.transErr
	}
	f.transitions = append(f.transitions, ch)
	cur.Status = ch.To
	return cur, nil
}

func (f *fakeOrders) RegisterPaymentEvent(_ context.Context, ev paymentsapp.Event, _ string) (paymentsapp.EventResult, error) {
	f.registered = append(f.registered, ev)
	return f.registerRes, nil
}

func (f *fakeOrders) ApplyPendingPaymentEvents(_ context.Context, _, _ string) (ordersapp.PendingResult, error) {
	f.pendingRuns++
	if f.pendingErr != nil {
		return ordersapp.PendingResult{}, f.pendingErr
	}
	if f.pending.Order.ID == "" {
		return ordersapp.PendingResult{Order: f.order}, nil
	}
	return f.pending, nil
}

type fakeLookup struct {
	payment paymentsapp.Payment
	err     error
	calls   int
}

func (f *fakeLookup) GetPayment(context.Context, string, string) (paymentsapp.Payment, error) {
	f.calls++
	return f.payment, f.err
}

func pendingOrder() domain.Order {
	return domain.Order{ID: "o-1", Status: domain.StatusPaymentPending, CorrelationID: "corr-1", Version: 3}
}

func candidate(status domain.Status, attempt int) Candidate {
	return Candidate{OrderID: "o-1", Status: status, CorrelationID: "corr-1", Attempt: attempt, AttemptID: "a-1"}
}

// fakeResumer simula el servicio de órdenes: devuelve la orden en el estado `to` (o la misma si to
// está vacío) y cuenta las llamadas.
type fakeResumer struct {
	to    domain.Status
	err   error
	calls int
}

func (f *fakeResumer) Resume(_ context.Context, order domain.Order) (domain.Order, error) {
	f.calls++
	if f.err != nil {
		return order, f.err
	}
	if f.to != "" {
		order.Status = f.to
	}
	return order, nil
}

func newSvc(store *fakeStore, orders *fakeOrders, psp *fakeLookup) *Service {
	return newSvcResume(store, orders, psp, &fakeResumer{})
}

func newSvcResume(store *fakeStore, orders *fakeOrders, psp *fakeLookup, resume *fakeResumer) *Service {
	svc := NewService(store, orders, psp, resume, Config{}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	svc.now = func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) }
	return svc
}

func TestRunOnce_ReclamaConLosParametrosDeLaADR(t *testing.T) {
	store := &fakeStore{}
	svc := newSvc(store, &fakeOrders{}, &fakeLookup{})
	n, err := svc.RunOnce(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	a := store.claimArgs
	if a.stuckAfter != 30*time.Minute || a.limit != 50 || a.minGap != 150*time.Second {
		t.Fatalf("parámetros = %+v", a)
	}
	want := []domain.Status{domain.StatusCreated, domain.StatusQuoted, domain.StatusPaymentPending, domain.StatusIssuing}
	if len(a.statuses) != len(want) || a.statuses[0] != want[0] || a.statuses[1] != want[1] || a.statuses[2] != want[2] || a.statuses[3] != want[3] {
		t.Fatalf("estados = %v", a.statuses)
	}
}

func TestPaymentPending_PagoAprobadoSeAplicaComoAvisoDePago(t *testing.T) {
	for _, status := range []string{"APPROVED", "REJECTED"} {
		store := &fakeStore{}
		orders := &fakeOrders{order: pendingOrder(), registerRes: paymentsapp.EventApplied}
		psp := &fakeLookup{payment: paymentsapp.Payment{ProviderPaymentID: "pay-9", Status: status}}
		svc := newSvc(store, orders, psp)

		store.candidates = []Candidate{candidate(domain.StatusPaymentPending, 3)}
		if _, err := svc.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(orders.registered) != 1 {
			t.Fatalf("%s: avisos aplicados = %d", status, len(orders.registered))
		}
		ev := orders.registered[0]
		if ev.EventID != "reconciliation:pay-9:"+status || ev.PaymentID != "pay-9" || ev.OrderID != "o-1" || ev.Status != status {
			t.Fatalf("%s: aviso = %+v", status, ev)
		}
		if len(orders.transitions) != 0 {
			t.Fatalf("%s: la orden no debe pasar a FAILED aunque sea el último intento", status)
		}
		if got := store.records["a-1"]["result"]; got != "PAYMENT_"+status {
			t.Fatalf("%s: resultado anotado = %v", status, got)
		}
	}
}

func TestPaymentPending_SigueEnPendienteCuentaElIntentoYAlTercerosPasaAFailed(t *testing.T) {
	for attempt := 1; attempt <= 3; attempt++ {
		store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, attempt)}}
		orders := &fakeOrders{order: pendingOrder()}
		psp := &fakeLookup{payment: paymentsapp.Payment{ProviderPaymentID: "pay-9", Status: "PENDING"}}
		if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := store.records["a-1"]["result"]; got != "STILL_PENDING" {
			t.Fatalf("intento %d: resultado = %v", attempt, got)
		}
		if attempt < 3 {
			if len(orders.transitions) != 0 {
				t.Fatalf("intento %d: no debía pasar a FAILED", attempt)
			}
			continue
		}
		if len(orders.transitions) != 1 || orders.transitions[0].To != domain.StatusFailed {
			t.Fatalf("intento 3: transiciones = %+v", orders.transitions)
		}
		var resp map[string]any
		_ = json.Unmarshal(orders.transitions[0].ThirdPartyResponse, &resp)
		if resp["code"] != CodeReconciliationExhausted || resp["attempts"] != float64(3) {
			t.Fatalf("respuesta del evento = %v", resp)
		}
		// Un aviso aprobado que esperaba pasa la orden a REFUND_REQUIRED: se reaplican los pendientes.
		if orders.pendingRuns < 2 {
			t.Fatalf("avisos pendientes aplicados %d veces, esperaba también tras FAILED", orders.pendingRuns)
		}
	}
}

func TestPaymentPending_PasarelaCaidaCuentaComoIntentoYNoMuestraElTextoDelError(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, 2)}}
	orders := &fakeOrders{order: pendingOrder()}
	psp := &fakeLookup{err: errors.Join(paymentsapp.ErrUnavailable, errors.New("detalle interno"))}
	if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := store.records["a-1"]
	if r["result"] != "LOOKUP_FAILED" || r["code"] != "PSP_UNAVAILABLE" {
		t.Fatalf("anotado = %v", r)
	}
	if len(orders.transitions) != 0 {
		t.Fatal("con 2 intentos no debía fallar")
	}
}

func TestPaymentPending_BreakerAbiertoNoGastaElIntentoNiFallaLaOrden(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, 3)}}
	orders := &fakeOrders{order: pendingOrder()}
	psp := &fakeLookup{err: paymentsapp.ErrCircuitOpen}
	if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.released) != 1 || store.released[0] != "a-1" {
		t.Fatalf("liberados = %v", store.released)
	}
	if len(store.records) != 0 || len(orders.transitions) != 0 {
		t.Fatalf("no debía anotar ni fallar: %v %v", store.records, orders.transitions)
	}
}

func TestPaymentPending_LaOrdenYaCambioNoSeConsultaLaPasarela(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, 1)}}
	paid := pendingOrder()
	paid.Status = domain.StatusPaid
	orders := &fakeOrders{order: paid}
	psp := &fakeLookup{}
	if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if psp.calls != 0 || store.records["a-1"]["result"] != "STATE_CHANGED" {
		t.Fatalf("llamadas=%d anotado=%v", psp.calls, store.records)
	}
}

func TestPaymentPending_AvisosPendientesResuelvenLaOrdenSinConsultarLaPasarela(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, 1)}}
	paid := pendingOrder()
	paid.Status = domain.StatusPaid
	orders := &fakeOrders{order: pendingOrder(), pending: ordersapp.PendingResult{Order: paid}}
	psp := &fakeLookup{}
	if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if psp.calls != 0 || store.records["a-1"]["result"] != "PENDING_EVENTS_APPLIED" {
		t.Fatalf("llamadas=%d anotado=%v", psp.calls, store.records)
	}
}

func TestPaymentPending_AvisoQueNoCambiaLaOrdenEsInconcluso(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, 3)}}
	orders := &fakeOrders{order: pendingOrder(), registerRes: paymentsapp.EventPaymentMismatch}
	psp := &fakeLookup{payment: paymentsapp.Payment{ProviderPaymentID: "otro", Status: "APPROVED"}}
	if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.records["a-1"]["event"] != string(paymentsapp.EventPaymentMismatch) {
		t.Fatalf("anotado = %v", store.records["a-1"])
	}
	if len(orders.transitions) != 1 || orders.transitions[0].To != domain.StatusFailed {
		t.Fatalf("en el tercer intento debía fallar: %+v", orders.transitions)
	}
}

func TestPaymentPending_ConflictoAlFallarNoEsError(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusPaymentPending, 3)}}
	orders := &fakeOrders{order: pendingOrder(), transErr: ordersapp.ErrConflict}
	psp := &fakeLookup{payment: paymentsapp.Payment{ProviderPaymentID: "p", Status: "PENDING"}}
	if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(orders.transitions) != 0 {
		t.Fatal("el conflicto no debía dejar transición")
	}
}

func TestIssuing_AseguraElMensajeYNuncaConsultaAlEmisorNiFalla(t *testing.T) {
	for _, result := range []IssueMessage{IssueMessageActive, IssueMessageRequeued, IssueNotIssuing} {
		store := &fakeStore{issue: result, candidates: []Candidate{candidate(domain.StatusIssuing, 9)}}
		orders := &fakeOrders{order: pendingOrder()}
		psp := &fakeLookup{}
		if _, err := newSvc(store, orders, psp).RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if store.records["a-1"]["result"] != string(result) {
			t.Fatalf("anotado = %v, esperaba %s", store.records["a-1"], result)
		}
		if len(orders.transitions) != 0 || psp.calls != 0 {
			t.Fatalf("ISSUING no usa los 3 intentos ni consulta a la pasarela: %v %d", orders.transitions, psp.calls)
		}
	}
}

func TestIssuing_ErrorDeBaseNoAnotaNada(t *testing.T) {
	store := &fakeStore{issueErr: errors.New("boom"), candidates: []Candidate{candidate(domain.StatusIssuing, 1)}}
	if _, err := newSvc(store, &fakeOrders{}, &fakeLookup{}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.records) != 0 {
		t.Fatalf("anotado = %v", store.records)
	}
}

// --- CREATED y QUOTED: se retoman con el servicio de órdenes ---

func stuckOrder(status domain.Status) domain.Order {
	return domain.Order{ID: "o-1", Status: status, CorrelationID: "corr-1", Version: 2}
}

func TestResume_RetomaLasOrdenesEnCreatedYQuoted(t *testing.T) {
	for _, status := range []domain.Status{domain.StatusCreated, domain.StatusQuoted} {
		store := &fakeStore{candidates: []Candidate{candidate(status, 1)}}
		orders := &fakeOrders{order: stuckOrder(status)}
		resume := &fakeResumer{to: domain.StatusPaymentPending}
		psp := &fakeLookup{}
		if _, err := newSvcResume(store, orders, psp, resume).RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if resume.calls != 1 || psp.calls != 0 || len(orders.transitions) != 0 {
			t.Fatalf("%s: retomadas=%d consultas a la pasarela=%d transiciones=%d", status, resume.calls, psp.calls, len(orders.transitions))
		}
		got := store.records["a-1"]
		if got["result"] != "RESUMED" || got["to"] != "PAYMENT_PENDING" {
			t.Fatalf("%s: anotado = %v", status, got)
		}
	}
}

func TestResume_SiLaOrdenSeFallaSeAnotaYNoCuentaComoAgotada(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusQuoted, 1)}}
	orders := &fakeOrders{order: stuckOrder(domain.StatusQuoted)}
	resume := &fakeResumer{to: domain.StatusFailed}
	if _, err := newSvcResume(store, orders, &fakeLookup{}, resume).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := store.records["a-1"]; got["result"] != "RESUMED" || got["to"] != "FAILED" || len(orders.transitions) != 0 {
		t.Fatalf("anotado = %v transiciones=%d", got, len(orders.transitions))
	}
}

func TestResume_SinAvanzarCuentaElIntentoYAlTercerosPasaAFailed(t *testing.T) {
	for _, status := range []domain.Status{domain.StatusCreated, domain.StatusQuoted} {
		for attempt := 1; attempt <= 3; attempt++ {
			store := &fakeStore{candidates: []Candidate{candidate(status, attempt)}}
			orders := &fakeOrders{order: stuckOrder(status)}
			if _, err := newSvcResume(store, orders, &fakeLookup{}, &fakeResumer{}).RunOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := store.records["a-1"]["result"]; got != "NOT_RESOLVED" {
				t.Fatalf("%s intento %d: anotado = %v", status, attempt, got)
			}
			if attempt < 3 {
				if len(orders.transitions) != 0 {
					t.Fatalf("%s intento %d: no debe fallar todavía", status, attempt)
				}
				continue
			}
			if len(orders.transitions) != 1 || orders.transitions[0].To != domain.StatusFailed {
				t.Fatalf("%s: al tercer intento debe pasar a FAILED: %+v", status, orders.transitions)
			}
			var body map[string]any
			_ = json.Unmarshal(orders.transitions[0].ThirdPartyResponse, &body)
			if body["code"] != CodeReconciliationExhausted || body["attempts"] != float64(3) {
				t.Fatalf("%s: motivo = %v", status, body)
			}
			if orders.pendingRuns != 1 {
				t.Fatalf("%s: tras FAILED deben aplicarse los avisos pendientes (RC-14): %d", status, orders.pendingRuns)
			}
		}
	}
}

func TestResume_BreakerAbiertoNoGastaElIntentoNiFallaLaOrden(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusCreated, 3)}}
	orders := &fakeOrders{order: stuckOrder(domain.StatusCreated)}
	resume := &fakeResumer{err: ordersapp.ErrDeferred}
	if _, err := newSvcResume(store, orders, &fakeLookup{}, resume).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.released) != 1 || store.released[0] != "a-1" || len(store.records) != 0 || len(orders.transitions) != 0 {
		t.Fatalf("liberados=%v anotados=%v transiciones=%d", store.released, store.records, len(orders.transitions))
	}
}

func TestResume_LaOrdenYaCambioNoSeRetoma(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusCreated, 1)}}
	orders := &fakeOrders{order: stuckOrder(domain.StatusQuoted)}
	resume := &fakeResumer{}
	if _, err := newSvcResume(store, orders, &fakeLookup{}, resume).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if resume.calls != 0 || store.records["a-1"]["result"] != "STATE_CHANGED" {
		t.Fatalf("retomadas=%d anotado=%v", resume.calls, store.records["a-1"])
	}
}

func TestResume_ErrorInesperadoNoAnotaNada(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(domain.StatusCreated, 3)}}
	orders := &fakeOrders{order: stuckOrder(domain.StatusCreated)}
	resume := &fakeResumer{err: errors.New("boom")}
	if _, err := newSvcResume(store, orders, &fakeLookup{}, resume).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.records) != 0 || len(store.released) != 0 || len(orders.transitions) != 0 {
		t.Fatalf("anotados=%v liberados=%v", store.records, store.released)
	}
}
