package application

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
	quotingapp "github.com/maomauro/policy-sale/orchestrator/internal/quoting/application"
)

// fakeRepo guarda las órdenes en memoria y aplica las mismas reglas de dominio.
type fakeRepo struct {
	mu          sync.Mutex
	order       domain.Order
	keys        map[string]string
	changes     []Change
	failOn      domain.Status // si no es "", Transition a ese estado devuelve error
	transitions int

	// Avisos de pago.
	early        []paymentsapp.Event // avisos que llegaron antes de PAYMENT_PENDING
	mismatched   []string            // eventId que el repositorio descartó por otro paymentId
	applyErr     error
	applyCalls   int
	registered   []paymentsapp.Event
	registerOut  paymentsapp.EventResult
	registerErr  error
	registerCorr string

	// Cotización guardada: si quote es nil, LatestQuote devuelve la de la última transición.
	quote    *QuoteRecord
	quoteErr error
}

func (r *fakeRepo) LatestQuote(context.Context, string) (QuoteRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.quoteErr != nil {
		return QuoteRecord{}, r.quoteErr
	}
	if r.quote != nil {
		return *r.quote, nil
	}
	for i := len(r.changes) - 1; i >= 0; i-- {
		if r.changes[i].Quote != nil {
			return *r.changes[i].Quote, nil
		}
	}
	return QuoteRecord{}, ErrNotFound
}

func newFakeRepo() *fakeRepo { return &fakeRepo{keys: map[string]string{}} }

func (r *fakeRepo) CreateWithKey(_ context.Context, in NewOrder, key, requestHash string) (domain.Order, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if hash, ok := r.keys[key]; ok {
		if hash != requestHash {
			return domain.Order{}, false, ErrIdempotencyKeyReused
		}
		return r.order, false, nil
	}
	r.keys[key] = requestHash
	r.order = domain.Order{
		ID: "order-1", Status: domain.StatusCreated, VehicleYear: in.VehicleYear,
		VehicleType: in.VehicleType, CityCode: in.CityCode, CorrelationID: in.CorrelationID,
	}
	return r.order, true, nil
}

func (r *fakeRepo) Get(context.Context, string) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.order, nil
}

func (r *fakeRepo) Transition(ctx context.Context, current domain.Order, change Change) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Order{}, err
	}
	if r.failOn != "" && change.To == r.failOn {
		return domain.Order{}, errors.New("base de datos caída")
	}
	next, err := current.TransitionTo(change.To)
	if err != nil {
		return domain.Order{}, err
	}
	r.order = next
	r.changes = append(r.changes, change)
	r.transitions++
	return next, nil
}

func (r *fakeRepo) RegisterPaymentEvent(_ context.Context, ev paymentsapp.Event, corr string) (paymentsapp.EventResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registered = append(r.registered, ev)
	r.registerCorr = corr
	return r.registerOut, r.registerErr
}

// ApplyPendingPaymentEvents aplica los avisos adelantados con las mismas reglas de dominio.
func (r *fakeRepo) ApplyPendingPaymentEvents(_ context.Context, _, corr string) (PendingResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.applyCalls++
	if r.applyErr != nil {
		return PendingResult{}, r.applyErr
	}
	if r.order.Status != domain.StatusPaymentPending && r.order.Status != domain.StatusFailed {
		return PendingResult{Order: r.order}, nil
	}
	for _, ev := range r.early {
		reaction := domain.ReactToPayment(r.order.Status, domain.PaymentResult(ev.Status))
		if reaction.To == "" {
			continue
		}
		next, err := r.order.TransitionTo(reaction.To)
		if err != nil {
			return PendingResult{}, err
		}
		change := Change{To: reaction.To, CorrelationID: corr}
		if reaction.To == domain.StatusPaid {
			change.Outbox = IssuePolicyMessage(r.order.ID)
		}
		r.order = next
		r.changes = append(r.changes, change)
	}
	return PendingResult{Order: r.order, Mismatched: r.mismatched}, nil
}

func (r *fakeRepo) status() domain.Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.order.Status
}

type fakeQuoter struct {
	results []error // un resultado por llamada; nil = éxito; se repite el último
	calls   int
	quote   quotingapp.Quote
	block   bool // espera a que el contexto termine
}

func (q *fakeQuoter) Quote(ctx context.Context, _ quotingapp.Request) (quotingapp.Quote, error) {
	q.calls++
	if q.block {
		<-ctx.Done()
		return quotingapp.Quote{}, ctx.Err()
	}
	i := min(q.calls-1, len(q.results)-1)
	if i >= 0 && q.results[i] != nil {
		return quotingapp.Quote{}, q.results[i]
	}
	return q.quote, nil
}

type fakePSP struct {
	err        error
	block      bool
	calls      int
	req        paymentsapp.Request
	statusSeen domain.Status
	repo       *fakeRepo
	afterOK    func() // se ejecuta justo después de que la pasarela creó el pago
}

func (p *fakePSP) CreatePayment(ctx context.Context, req paymentsapp.Request) (paymentsapp.Payment, error) {
	p.calls++
	p.req = req
	p.statusSeen = p.repo.status()
	if p.block {
		<-ctx.Done()
		return paymentsapp.Payment{}, ctx.Err()
	}
	if p.err != nil {
		return paymentsapp.Payment{}, p.err
	}
	if p.afterOK != nil {
		p.afterOK()
	}
	return paymentsapp.Payment{ProviderPaymentID: "pay-1", Status: "PENDING", Raw: []byte(`{"paymentId":"pay-1"}`)}, nil
}

type fixture struct {
	repo   *fakeRepo
	quoter *fakeQuoter
	psp    *fakePSP
	svc    *Service
	now    time.Time
}

func newFixture(timeout time.Duration) *fixture {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	repo := newFakeRepo()
	quoter := &fakeQuoter{quote: quotingapp.Quote{
		ProviderQuoteID: "q-1", Premium: "1200000.00", Currency: "COP",
		ValidUntil: now.Add(30 * 24 * time.Hour), Raw: []byte(`{"quoteId":"q-1"}`),
	}}
	psp := &fakePSP{repo: repo}
	retry := resilience.Policy{
		Attempts: 3, Base: 200 * time.Millisecond, Jitter: 0.2,
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	svc := NewService(repo, quoter, psp, retry, timeout, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.now = func() time.Time { return now }
	return &fixture{repo: repo, quoter: quoter, psp: psp, svc: svc, now: now}
}

func (f *fixture) create(t *testing.T) domain.Order {
	t.Helper()
	order, err := f.svc.Create(context.Background(), NewOrder{
		Plate: "ABC123", Document: "1020304050", VehicleYear: 2020, VehicleType: "CAR",
		CityCode: "11001", CorrelationID: "corr-1",
	}, "clave-1", "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	return order
}

func TestCreate_CaminoFelizTerminaEnPaymentPending(t *testing.T) {
	f := newFixture(time.Second)
	order := f.create(t)
	if order.Status != domain.StatusPaymentPending || f.quoter.calls != 1 || f.psp.calls != 1 {
		t.Fatalf("estado=%s cotizaciones=%d pagos=%d", order.Status, f.quoter.calls, f.psp.calls)
	}
	if f.psp.req.OrderID != "order-1" || f.psp.req.Amount != "1200000.00" || f.psp.req.Currency != "COP" || f.psp.req.CorrelationID != "corr-1" {
		t.Fatalf("solicitud al PSP inesperada: %+v", f.psp.req)
	}
	if f.psp.statusSeen != domain.StatusQuoted {
		t.Fatalf("la cotización debe estar guardada antes de llamar al PSP, estado visto: %s", f.psp.statusSeen)
	}
	if len(f.repo.changes) != 2 {
		t.Fatalf("se esperaban 2 cambios, hay %d", len(f.repo.changes))
	}
	q, p := f.repo.changes[0], f.repo.changes[1]
	if q.To != domain.StatusQuoted || q.Quote == nil || q.Quote.ProviderQuoteID != "q-1" || q.Quote.Premium != "1200000.00" || string(q.ThirdPartyResponse) != `{"quoteId":"q-1"}` {
		t.Fatalf("cambio a QUOTED inesperado: %+v", q)
	}
	if p.To != domain.StatusPaymentPending || p.Payment == nil || p.Payment.ProviderPaymentID != "pay-1" || p.Payment.Amount != "1200000.00" {
		t.Fatalf("cambio a PAYMENT_PENDING inesperado: %+v", p)
	}
}

func TestCreate_ElCotizadorSeRecuperaDentroDeLaSolicitud(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrUnavailable, nil}
	order := f.create(t)
	if order.Status != domain.StatusPaymentPending || f.quoter.calls != 2 {
		t.Fatalf("estado=%s cotizaciones=%d", order.Status, f.quoter.calls)
	}
}

func TestCreate_ElCotizadorAgotaLosTresIntentos(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrUnavailable}
	order := f.create(t)
	if order.Status != domain.StatusFailed || f.quoter.calls != 3 || f.psp.calls != 0 {
		t.Fatalf("estado=%s cotizaciones=%d pagos=%d", order.Status, f.quoter.calls, f.psp.calls)
	}
	last := f.repo.changes[len(f.repo.changes)-1]
	if string(last.ThirdPartyResponse) != `{"attempts":3,"code":"QUOTER_UNAVAILABLE"}` {
		t.Fatalf("motivo guardado: %s", last.ThirdPartyResponse)
	}
}

func TestCreate_ElCotizadorRechazaYNoSeReintenta(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrRejected}
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || f.quoter.calls != 1 || string(last.ThirdPartyResponse) != `{"attempts":1,"code":"QUOTER_REJECTED"}` {
		t.Fatalf("estado=%s cotizaciones=%d motivo=%s", order.Status, f.quoter.calls, last.ThirdPartyResponse)
	}
}

func TestRC09_CotizacionVencidaFallaSinLlamarAlPSP(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.quote.ValidUntil = f.now.Add(-time.Minute)
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || f.psp.calls != 0 || string(last.ThirdPartyResponse) != `{"attempts":1,"code":"QUOTE_EXPIRED"}` {
		t.Fatalf("estado=%s pagos=%d motivo=%s", order.Status, f.psp.calls, last.ThirdPartyResponse)
	}
}

func TestCreate_TopeAgotadoCotizandoDejaLaOrdenEnCreated(t *testing.T) {
	f := newFixture(30 * time.Millisecond)
	f.quoter.block = true
	order := f.create(t)
	if order.Status != domain.StatusCreated || f.repo.transitions != 0 || f.psp.calls != 0 {
		t.Fatalf("estado=%s cambios=%d pagos=%d", order.Status, f.repo.transitions, f.psp.calls)
	}
}

func TestCreate_ElPSPFallaCon5xxYLaOrdenFalla(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrUnavailable
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || string(last.ThirdPartyResponse) != `{"attempts":1,"code":"PSP_UNAVAILABLE"}` {
		t.Fatalf("estado=%s motivo=%s", order.Status, last.ThirdPartyResponse)
	}
}

func TestCreate_ElPSPRechazaYLaOrdenFalla(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrRejected
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || string(last.ThirdPartyResponse) != `{"attempts":1,"code":"PSP_REJECTED"}` {
		t.Fatalf("estado=%s motivo=%s", order.Status, last.ThirdPartyResponse)
	}
}

func TestCreate_ResultadoDesconocidoDelPSPDejaLaOrdenEnQuoted(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrUnknownOutcome
	order := f.create(t)
	if order.Status != domain.StatusQuoted || f.repo.status() != domain.StatusQuoted {
		t.Fatalf("estado=%s", order.Status)
	}
}

func TestCreate_TopeAgotadoEnElPSPDejaLaOrdenEnQuoted(t *testing.T) {
	f := newFixture(30 * time.Millisecond)
	f.psp.block = true
	order := f.create(t)
	if order.Status != domain.StatusQuoted || f.psp.calls != 1 {
		t.Fatalf("estado=%s pagos=%d", order.Status, f.psp.calls)
	}
}

func TestCreate_SiNoSePuedeGuardarLaCotizacionLaOrdenSigueEnCreated(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.failOn = domain.StatusQuoted
	order := f.create(t)
	if order.Status != domain.StatusCreated || f.psp.calls != 0 {
		t.Fatalf("estado=%s pagos=%d", order.Status, f.psp.calls)
	}
}

func TestCreate_SiNoSePuedeGuardarElPagoLaOrdenSigueEnQuoted(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.failOn = domain.StatusPaymentPending
	order := f.create(t)
	if order.Status != domain.StatusQuoted || f.psp.calls != 1 {
		t.Fatalf("estado=%s pagos=%d", order.Status, f.psp.calls)
	}
}

func TestRC01_LaMismaClaveNoLlamaANadie(t *testing.T) {
	f := newFixture(time.Second)
	first := f.create(t)
	second := f.create(t)
	if second.ID != first.ID || f.quoter.calls != 1 || f.psp.calls != 1 {
		t.Fatalf("misma orden=%v cotizaciones=%d pagos=%d", second.ID == first.ID, f.quoter.calls, f.psp.calls)
	}
}

func TestCreate_LaMismaClaveConOtroCuerpoSeRechaza(t *testing.T) {
	f := newFixture(time.Second)
	f.create(t)
	_, err := f.svc.Create(context.Background(), NewOrder{CorrelationID: "c"}, "clave-1", "otro-hash")
	if !errors.Is(err, ErrIdempotencyKeyReused) {
		t.Fatalf("se esperaba ErrIdempotencyKeyReused, llegó %v", err)
	}
}

func TestCreate_SiElClienteCortaDespuesDelPagoIgualSeGuarda(t *testing.T) {
	f := newFixture(time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.psp.afterOK = cancel // el cliente se desconecta justo cuando la pasarela responde
	order, err := f.svc.Create(ctx, NewOrder{VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001", CorrelationID: "corr-1"}, "clave-1", "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != domain.StatusPaymentPending || f.repo.status() != domain.StatusPaymentPending {
		t.Fatalf("estado=%s guardado=%s", order.Status, f.repo.status())
	}
}

func TestRC03_ElAvisoAdelantadoSeAplicaAlLlegarAPaymentPending(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.early = []paymentsapp.Event{{EventID: "evt-1", PaymentID: "pay-1", OrderID: "order-1", Status: "APPROVED"}}
	order := f.create(t)
	if order.Status != domain.StatusPaid || f.repo.status() != domain.StatusPaid || f.repo.applyCalls != 1 {
		t.Fatalf("estado=%s guardado=%s aplicaciones=%d", order.Status, f.repo.status(), f.repo.applyCalls)
	}
	last := f.repo.changes[len(f.repo.changes)-1]
	if last.To != domain.StatusPaid || last.CorrelationID != "corr-1" || last.Outbox == nil || last.Outbox.Type != IssuePolicyType ||
		string(last.Outbox.Payload) != `{"orderId":"order-1"}` {
		t.Fatalf("cambio a PAID inesperado: %+v", last)
	}
}

func TestRC03_ElAvisoAdelantadoRechazadoLlevaLaOrdenAFailed(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.early = []paymentsapp.Event{{EventID: "evt-1", PaymentID: "pay-1", OrderID: "order-1", Status: "REJECTED"}}
	if order := f.create(t); order.Status != domain.StatusFailed {
		t.Fatalf("estado=%s", order.Status)
	}
}

func TestCreate_SinAvisosAdelantadosLaOrdenQuedaEnPaymentPending(t *testing.T) {
	f := newFixture(time.Second)
	if order := f.create(t); order.Status != domain.StatusPaymentPending || f.repo.applyCalls != 1 {
		t.Fatalf("estado=%s aplicaciones=%d", order.Status, f.repo.applyCalls)
	}
}

func TestCreate_SiNoSePuedenAplicarLosAvisosPendientesLaOrdenSigueEnPaymentPending(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.applyErr = errors.New("base de datos caída")
	if order := f.create(t); order.Status != domain.StatusPaymentPending {
		t.Fatalf("estado=%s", order.Status)
	}
}

func TestRC17_ProcessPaymentEventEntregaElAvisoAlRepositorio(t *testing.T) {
	f := newFixture(time.Second)
	ev := paymentsapp.Event{EventID: "evt-1", PaymentID: "pay-1", OrderID: "order-1", Status: "APPROVED"}
	for _, want := range []paymentsapp.EventResult{
		paymentsapp.EventApplied, paymentsapp.EventPending, paymentsapp.EventDuplicate, paymentsapp.EventUnknownOrder,
	} {
		f.repo.registerOut = want
		got, err := f.svc.ProcessPaymentEvent(context.Background(), ev, "corr-9")
		if err != nil || got != want {
			t.Fatalf("esperaba %s, llegó %s (%v)", want, got, err)
		}
	}
	if len(f.repo.registered) != 4 || f.repo.registered[0] != ev || f.repo.registerCorr != "corr-9" {
		t.Fatalf("registrados=%d corr=%q", len(f.repo.registered), f.repo.registerCorr)
	}
}

func TestProcessPaymentEvent_SiNoSePuedeGuardarDevuelveElError(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.registerErr = errors.New("base de datos caída")
	if _, err := f.svc.ProcessPaymentEvent(context.Background(), paymentsapp.Event{}, "c"); err == nil {
		t.Fatal("se esperaba el error")
	}
}

func TestRC14_UnPagoAprobadoAdelantadoNoSePierdeSiLaOrdenFalla(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrRejected // la orden falla en QUOTED
	f.repo.early = []paymentsapp.Event{{EventID: "evt-1", PaymentID: "pay-1", OrderID: "order-1", Status: "APPROVED"}}
	order := f.create(t)
	if order.Status != domain.StatusRefundRequired || f.repo.status() != domain.StatusRefundRequired {
		t.Fatalf("estado=%s guardado=%s", order.Status, f.repo.status())
	}
}

func TestRC14_UnPagoRechazadoAdelantadoNoCambiaUnaOrdenFailed(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrRejected
	f.repo.early = []paymentsapp.Event{{EventID: "evt-1", PaymentID: "pay-1", OrderID: "order-1", Status: "REJECTED"}}
	if order := f.create(t); order.Status != domain.StatusFailed {
		t.Fatalf("estado=%s", order.Status)
	}
}

func TestCreate_UnAvisoDeOtroPagoNoDetieneLaSolicitud(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.mismatched = []string{"evt-9"}
	if order := f.create(t); order.Status != domain.StatusPaymentPending {
		t.Fatalf("estado=%s", order.Status)
	}
}

func TestProcessPaymentEvent_UnPaymentIdDistintoSeAtiendeSinError(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.registerOut = paymentsapp.EventPaymentMismatch
	got, err := f.svc.ProcessPaymentEvent(context.Background(), paymentsapp.Event{EventID: "evt-1"}, "c")
	if err != nil || got != paymentsapp.EventPaymentMismatch {
		t.Fatalf("resultado=%s err=%v", got, err)
	}
}

func TestRC20_ConElBreakerDelCotizadorAbiertoLaOrdenFallaSinLlamarYSinReintentar(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrCircuitOpen}
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || f.quoter.calls != 1 || f.psp.calls != 0 {
		t.Fatalf("estado=%s cotizaciones=%d pagos=%d", order.Status, f.quoter.calls, f.psp.calls)
	}
	if string(last.ThirdPartyResponse) != `{"attempts":0,"code":"QUOTER_CIRCUIT_OPEN"}` {
		t.Fatalf("motivo guardado: %s", last.ThirdPartyResponse)
	}
}

func TestRC20_ElBreakerDelCotizadorSeAbreEnMitadDeLosReintentos(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrUnavailable, quotingapp.ErrCircuitOpen}
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || f.quoter.calls != 2 {
		t.Fatalf("estado=%s cotizaciones=%d", order.Status, f.quoter.calls)
	}
	// Solo una llamada llegó de verdad al cotizador.
	if string(last.ThirdPartyResponse) != `{"attempts":1,"code":"QUOTER_CIRCUIT_OPEN"}` {
		t.Fatalf("motivo guardado: %s", last.ThirdPartyResponse)
	}
}

func TestRC20_ConElBreakerDeLaPasarelaAbiertaLaOrdenFallaYNoQuedaEnQuoted(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrCircuitOpen
	order := f.create(t)
	last := f.repo.changes[len(f.repo.changes)-1]
	if order.Status != domain.StatusFailed || f.psp.calls != 1 {
		t.Fatalf("estado=%s pagos=%d", order.Status, f.psp.calls)
	}
	if string(last.ThirdPartyResponse) != `{"attempts":0,"code":"PSP_CIRCUIT_OPEN"}` {
		t.Fatalf("motivo guardado: %s", last.ThirdPartyResponse)
	}
}

// --- Resume: la reconciliación retoma órdenes en CREATED y QUOTED (CU-06) ---

// stuck deja la orden del repositorio en el estado dado, como si hubiera quedado atascada.
func (f *fixture) stuck(status domain.Status, quote *QuoteRecord) domain.Order {
	f.repo.order = domain.Order{ID: "order-1", Status: status, VehicleYear: 2020, VehicleType: "CAR",
		CityCode: "11001", CorrelationID: "corr-r", Version: 1}
	f.repo.quote = quote
	return f.repo.order
}

func (f *fixture) validQuote() *QuoteRecord {
	return &QuoteRecord{ProviderQuoteID: "q-9", Premium: "950000.00", Currency: "COP", ValidUntil: f.now.Add(10 * time.Minute)}
}

func lastCode(t *testing.T, f *fixture) string {
	t.Helper()
	return string(f.repo.changes[len(f.repo.changes)-1].ThirdPartyResponse)
}

func TestRC18_ResumeDesdeCreatedCotizaYCreaElPago(t *testing.T) {
	f := newFixture(time.Second)
	order := f.stuck(domain.StatusCreated, nil)
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusPaymentPending || f.quoter.calls != 1 || f.psp.calls != 1 {
		t.Fatalf("estado=%s err=%v cotizaciones=%d pagos=%d", got.Status, err, f.quoter.calls, f.psp.calls)
	}
	if f.psp.req.OrderID != "order-1" || f.psp.req.CorrelationID != "corr-r" {
		t.Fatalf("el pago debe llevar el orderId y el correlationId de la orden: %+v", f.psp.req)
	}
}

func TestRC18_ResumeDesdeCreatedSinRespuestaDelCotizadorNoFallaLaOrden(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrUnavailable}
	order := f.stuck(domain.StatusCreated, nil)
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusCreated || f.repo.transitions != 0 || f.psp.calls != 0 {
		t.Fatalf("estado=%s err=%v transiciones=%d pagos=%d", got.Status, err, f.repo.transitions, f.psp.calls)
	}
}

func TestRC18_ResumeDesdeCreatedConElTopeAgotadoNoFallaLaOrden(t *testing.T) {
	f := newFixture(30 * time.Millisecond)
	f.quoter.block = true
	order := f.stuck(domain.StatusCreated, nil)
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusCreated || f.repo.transitions != 0 {
		t.Fatalf("estado=%s err=%v transiciones=%d", got.Status, err, f.repo.transitions)
	}
}

func TestRC18_ResumeDesdeCreatedConElCotizadorRechazandoFallaLaOrden(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrRejected}
	order := f.stuck(domain.StatusCreated, nil)
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusFailed || lastCode(t, f) != `{"attempts":1,"code":"QUOTER_REJECTED"}` {
		t.Fatalf("estado=%s err=%v motivo=%s", got.Status, err, lastCode(t, f))
	}
}

func TestRC18_ResumeConElBreakerDelCotizadorAbiertoDifiereSinFallarLaOrden(t *testing.T) {
	f := newFixture(time.Second)
	f.quoter.results = []error{quotingapp.ErrCircuitOpen}
	order := f.stuck(domain.StatusCreated, nil)
	got, err := f.svc.Resume(context.Background(), order)
	if !errors.Is(err, ErrDeferred) || got.Status != domain.StatusCreated || f.repo.transitions != 0 {
		t.Fatalf("estado=%s err=%v transiciones=%d", got.Status, err, f.repo.transitions)
	}
}

func TestRC18_ResumeDesdeQuotedUsaLaCotizacionGuardadaYCreaElPago(t *testing.T) {
	f := newFixture(time.Second)
	order := f.stuck(domain.StatusQuoted, f.validQuote())
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusPaymentPending {
		t.Fatalf("estado=%s err=%v", got.Status, err)
	}
	if f.quoter.calls != 0 {
		t.Fatalf("no debe volver a cotizar: %d llamadas", f.quoter.calls)
	}
	if f.psp.req.Amount != "950000.00" || f.psp.req.Currency != "COP" || f.psp.req.OrderID != "order-1" {
		t.Fatalf("el pago debe salir de la cotización guardada: %+v", f.psp.req)
	}
	pay := f.repo.changes[len(f.repo.changes)-1].Payment
	if pay == nil || pay.ProviderPaymentID != "pay-1" || pay.Amount != "950000.00" {
		t.Fatalf("pago guardado: %+v", pay)
	}
}

func TestRC18_ResumeDesdeQuotedConCotizacionVencidaFallaSinLlamarAlPSP(t *testing.T) {
	f := newFixture(time.Second)
	q := f.validQuote()
	q.ValidUntil = f.now.Add(-time.Second)
	order := f.stuck(domain.StatusQuoted, q)
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusFailed || f.psp.calls != 0 || lastCode(t, f) != `{"attempts":0,"code":"QUOTE_EXPIRED"}` {
		t.Fatalf("estado=%s err=%v pagos=%d motivo=%s", got.Status, err, f.psp.calls, lastCode(t, f))
	}
}

func TestRC18_RC14_ResumeConCotizacionVencidaAplicaElAvisoDePagoAprobadoPendiente(t *testing.T) {
	f := newFixture(time.Second)
	q := f.validQuote()
	q.ValidUntil = f.now.Add(-time.Second)
	order := f.stuck(domain.StatusQuoted, q)
	f.repo.early = []paymentsapp.Event{{EventID: "ev-1", OrderID: "order-1", PaymentID: "pay-1", Status: "APPROVED"}}
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusRefundRequired {
		t.Fatalf("un pago aprobado sobre una orden fallida pide la devolución: estado=%s err=%v", got.Status, err)
	}
}

func TestRC18_ResumeDesdeQuotedSinRespuestaDeLaPasarelaNoFallaLaOrden(t *testing.T) {
	for name, perr := range map[string]error{
		"resultado desconocido": paymentsapp.ErrUnknownOutcome,
		"pasarela caída":        paymentsapp.ErrUnavailable,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(time.Second)
			f.psp.err = perr
			order := f.stuck(domain.StatusQuoted, f.validQuote())
			got, err := f.svc.Resume(context.Background(), order)
			if err != nil || got.Status != domain.StatusQuoted || f.repo.transitions != 0 {
				t.Fatalf("estado=%s err=%v transiciones=%d", got.Status, err, f.repo.transitions)
			}
		})
	}
}

func TestRC18_ResumeDesdeQuotedConElTopeAgotadoNoFallaLaOrden(t *testing.T) {
	f := newFixture(30 * time.Millisecond)
	f.psp.block = true
	order := f.stuck(domain.StatusQuoted, f.validQuote())
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusQuoted || f.psp.calls != 1 {
		t.Fatalf("estado=%s err=%v pagos=%d", got.Status, err, f.psp.calls)
	}
}

func TestRC18_ResumeDesdeQuotedConLaPasarelaRechazandoFallaLaOrden(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrRejected
	order := f.stuck(domain.StatusQuoted, f.validQuote())
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusFailed || lastCode(t, f) != `{"attempts":1,"code":"PSP_REJECTED"}` {
		t.Fatalf("estado=%s err=%v motivo=%s", got.Status, err, lastCode(t, f))
	}
}

func TestRC18_ResumeConElBreakerDeLaPasarelaAbiertoDifiereSinFallarLaOrden(t *testing.T) {
	f := newFixture(time.Second)
	f.psp.err = paymentsapp.ErrCircuitOpen
	order := f.stuck(domain.StatusQuoted, f.validQuote())
	got, err := f.svc.Resume(context.Background(), order)
	if !errors.Is(err, ErrDeferred) || got.Status != domain.StatusQuoted || f.repo.transitions != 0 {
		t.Fatalf("estado=%s err=%v transiciones=%d", got.Status, err, f.repo.transitions)
	}
}

func TestRC18_ResumeDesdeQuotedSinCotizacionGuardadaNoHaceNada(t *testing.T) {
	f := newFixture(time.Second)
	f.repo.quoteErr = ErrNotFound
	order := f.stuck(domain.StatusQuoted, nil)
	got, err := f.svc.Resume(context.Background(), order)
	if err != nil || got.Status != domain.StatusQuoted || f.psp.calls != 0 || f.repo.transitions != 0 {
		t.Fatalf("estado=%s err=%v pagos=%d", got.Status, err, f.psp.calls)
	}
}

func TestRC18_ResumeNoTocaLasOrdenesEnOtrosEstados(t *testing.T) {
	for _, status := range []domain.Status{domain.StatusPaymentPending, domain.StatusPaid, domain.StatusIssuing, domain.StatusFailed} {
		f := newFixture(time.Second)
		order := f.stuck(status, nil)
		got, err := f.svc.Resume(context.Background(), order)
		if err != nil || got.Status != status || f.quoter.calls != 0 || f.psp.calls != 0 || f.repo.transitions != 0 {
			t.Fatalf("%s: estado=%s err=%v", status, got.Status, err)
		}
	}
}
