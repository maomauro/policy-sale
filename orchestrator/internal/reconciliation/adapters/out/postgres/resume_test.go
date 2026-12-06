package postgres

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	orderspg "github.com/maomauro/policy-sale/orchestrator/internal/orders/adapters/postgres"
	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/testdb"
	quotingapp "github.com/maomauro/policy-sale/orchestrator/internal/quoting/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/reconciliation/application"
)

// fakeQuoter es un cotizador que se puede romper y al que se le cuentan las llamadas.
type fakeQuoter struct {
	mu    sync.Mutex
	err   error
	calls int
}

func (q *fakeQuoter) Quote(_ context.Context, req quotingapp.Request) (quotingapp.Quote, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls++
	if q.err != nil {
		return quotingapp.Quote{}, q.err
	}
	return quotingapp.Quote{
		ProviderQuoteID: "q-" + req.OrderID, Premium: "1200000.00", Currency: "COP",
		ValidUntil: time.Now().Add(time.Hour), Raw: []byte(`{"quoteId":"q-1"}`),
	}, nil
}

func (q *fakeQuoter) set(err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.err = err
}

func (q *fakeQuoter) count() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.calls
}

// fakeGateway es una pasarela que se puede romper: crea el pago y lo registra por orderId, como la real
// (crearlo dos veces para la misma orden devuelve el mismo pago).
type fakeGateway struct {
	mu    sync.Mutex
	err   error
	calls int
	paid  map[string]bool
}

func (g *fakeGateway) CreatePayment(_ context.Context, req paymentsapp.Request) (paymentsapp.Payment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	if g.err != nil {
		return paymentsapp.Payment{}, g.err
	}
	if g.paid == nil {
		g.paid = map[string]bool{}
	}
	g.paid[req.OrderID] = true
	return paymentsapp.Payment{ProviderPaymentID: "pay-" + req.OrderID, Status: "PENDING", Raw: []byte(`{"paymentId":"pay-1"}`)}, nil
}

func (g *fakeGateway) set(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.err = err
}

func (g *fakeGateway) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

// newServiceWith arma la reconciliación con el servicio de órdenes real sobre la base de pruebas.
func newServiceWith(t *testing.T, pool *pgxpool.Pool, psp paymentsapp.Lookup, quoter quotingapp.Quoter, gateway paymentsapp.Gateway) *application.Service {
	t.Helper()
	protector, err := crypto.NewProtector(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := orderspg.NewRepository(pool, protector)
	retry := resilience.Policy{Attempts: 3, Base: time.Millisecond, Sleep: func(context.Context, time.Duration) error { return nil }}
	orders := ordersapp.NewService(repo, quoter, gateway, retry, time.Second, log)
	return application.NewService(New(pool), repo, psp, orders, application.Config{}, log)
}

// seedQuote guarda la cotización de la orden, que vence dentro de validFor (negativo = ya venció).
func seedQuote(t *testing.T, pool *pgxpool.Pool, id string, validFor time.Duration) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO quotes (order_id, provider_quote_id, premium, currency, valid_until)
		 VALUES ($1, 'q-1', 950000, 'COP', now() + make_interval(secs => $2))`, id, validFor.Seconds()); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func failureCode(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var code string
	if err := pool.QueryRow(context.Background(),
		`SELECT third_party_response->>'code' FROM order_events WHERE order_id = $1 AND type = 'STATE_CHANGE' AND to_status = 'FAILED'`, id).Scan(&code); err != nil {
		t.Fatal(err)
	}
	return code
}

// rounds corre n vueltas de reconciliación dejando pasar el tiempo entre una y otra.
func rounds(t *testing.T, pool *pgxpool.Pool, svc *application.Service, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		if _, err := svc.RunOnce(context.Background()); err != nil {
			t.Fatalf("vuelta %d: %v", i, err)
		}
		ageAttempts(t, pool, 5*time.Minute)
	}
}

func TestRC18_UnaOrdenAtascadaEnCreatedSeCotizaYPasaAPaymentPending(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	id := seed(t, pool, 1, "CREATED", time.Hour)
	quoter, gateway := &fakeQuoter{}, &fakeGateway{}
	svc := newServiceWith(t, pool, &lookup{}, quoter, gateway)

	if n, err := svc.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if got := statusOf(t, pool, id); got != "PAYMENT_PENDING" {
		t.Fatalf("estado = %s, esperaba PAYMENT_PENDING", got)
	}
	if count(t, pool, `SELECT count(*) FROM quotes WHERE order_id = $1`, id) != 1 ||
		count(t, pool, `SELECT count(*) FROM payments WHERE order_id = $1 AND provider_payment_id = $2`, id, "pay-"+id) != 1 {
		t.Fatal("la orden debe quedar con su cotización y su pago guardados")
	}
	// La orden ya cambió de estado: no se vuelve a tomar hasta que se atasque otra vez.
	if n, err := svc.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("segunda vuelta: n=%d err=%v", n, err)
	}
}

func TestRC18_UnaOrdenAtascadaEnQuotedUsaSuCotizacionGuardadaYCreaElPago(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "QUOTED", time.Hour)
	seedQuote(t, pool, id, 10*time.Minute)
	quoter, gateway := &fakeQuoter{}, &fakeGateway{}
	svc := newServiceWith(t, pool, &lookup{}, quoter, gateway)

	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(t, pool, id); got != "PAYMENT_PENDING" {
		t.Fatalf("estado = %s, esperaba PAYMENT_PENDING", got)
	}
	if quoter.count() != 0 || gateway.count() != 1 {
		t.Fatalf("no debe cotizar de nuevo: cotizaciones=%d pagos=%d", quoter.count(), gateway.count())
	}
	var amount string
	if err := pool.QueryRow(context.Background(), `SELECT amount::text FROM payments WHERE order_id = $1`, id).Scan(&amount); err != nil || amount != "950000.00" {
		t.Fatalf("el pago debe salir de la cotización guardada: %s (%v)", amount, err)
	}
}

func TestRC18_UnaOrdenEnQuotedConLaCotizacionVencidaPasaAFailedSinLlamarALaPasarela(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "QUOTED", time.Hour)
	seedQuote(t, pool, id, -time.Minute)
	gateway := &fakeGateway{}
	svc := newServiceWith(t, pool, &lookup{}, &fakeQuoter{}, gateway)

	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(t, pool, id); got != "FAILED" || failureCode(t, pool, id) != ordersapp.CodeQuoteExpired || gateway.count() != 0 {
		t.Fatalf("estado=%s motivo=%s pagos=%d", got, failureCode(t, pool, id), gateway.count())
	}
}

func TestRC21_ElCotizadorCaidoCuentaIntentosYALaTerceraLaOrdenPasaAFailed(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "CREATED", time.Hour)
	quoter := &fakeQuoter{err: quotingapp.ErrUnavailable}
	svc := newServiceWith(t, pool, &lookup{}, quoter, &fakeGateway{})

	rounds(t, pool, svc, 2)
	if got := statusOf(t, pool, id); got != "CREATED" || attempts(t, pool, id) != 2 {
		t.Fatalf("tras 2 vueltas: estado=%s intentos=%d", got, attempts(t, pool, id))
	}
	rounds(t, pool, svc, 1)
	if got := statusOf(t, pool, id); got != "FAILED" || failureCode(t, pool, id) != application.CodeReconciliationExhausted {
		t.Fatalf("tras 3 vueltas: estado=%s motivo=%s", got, failureCode(t, pool, id))
	}
}

func TestRC21_LaPasarelaSeRecuperaAntesDelTercerIntentoYLaOrdenSigue(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "QUOTED", time.Hour)
	seedQuote(t, pool, id, 10*time.Minute)
	gateway := &fakeGateway{err: paymentsapp.ErrUnknownOutcome}
	svc := newServiceWith(t, pool, &lookup{}, &fakeQuoter{}, gateway)

	rounds(t, pool, svc, 1)
	if got := statusOf(t, pool, id); got != "QUOTED" {
		t.Fatalf("con la pasarela sin responder la orden sigue en QUOTED, no %s", got)
	}
	gateway.set(nil)
	rounds(t, pool, svc, 1)
	if got := statusOf(t, pool, id); got != "PAYMENT_PENDING" || gateway.count() != 2 {
		t.Fatalf("estado=%s llamadas a la pasarela=%d", got, gateway.count())
	}
}

func TestRC21_UnaPasarelaQueNuncaRespondePasaLaOrdenQuotedAFailedAlTercerIntento(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "QUOTED", time.Hour)
	seedQuote(t, pool, id, 10*time.Minute)
	svc := newServiceWith(t, pool, &lookup{}, &fakeQuoter{}, &fakeGateway{err: paymentsapp.ErrUnknownOutcome})

	rounds(t, pool, svc, 3)
	if got := statusOf(t, pool, id); got != "FAILED" || failureCode(t, pool, id) != application.CodeReconciliationExhausted {
		t.Fatalf("estado=%s motivo=%s", got, failureCode(t, pool, id))
	}
}

func TestRC18_UnRechazoDefinitivoDeLaPasarelaFallaLaOrdenSinEsperarLosTresIntentos(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "QUOTED", time.Hour)
	seedQuote(t, pool, id, 10*time.Minute)
	svc := newServiceWith(t, pool, &lookup{}, &fakeQuoter{}, &fakeGateway{err: paymentsapp.ErrRejected})

	rounds(t, pool, svc, 1)
	if got := statusOf(t, pool, id); got != "FAILED" || failureCode(t, pool, id) != ordersapp.CodePSPRejected {
		t.Fatalf("estado=%s motivo=%s", got, failureCode(t, pool, id))
	}
}

func TestRC13_ConElBreakerDelCotizadorAbiertoLasOrdenesCreatedNoGastanIntentosNiFallan(t *testing.T) {
	pool := testdb.Pool(t)
	id := seed(t, pool, 1, "CREATED", time.Hour)
	svc := newServiceWith(t, pool, &lookup{}, &fakeQuoter{err: quotingapp.ErrCircuitOpen}, &fakeGateway{})

	for i := 0; i < 5; i++ {
		if _, err := svc.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n, got := attempts(t, pool, id), statusOf(t, pool, id); n != 0 || got != "CREATED" {
		t.Fatalf("intentos=%d estado=%s", n, got)
	}
}

func TestRC13_DosInstanciasRetomandoALaVezNuncaCotizanNiCobranDosVeces(t *testing.T) {
	pool := testdb.Pool(t)
	const total = 12
	for i := 1; i <= total; i++ {
		status := "CREATED"
		if i%2 == 0 {
			status = "QUOTED"
		}
		id := seed(t, pool, i, status, time.Hour)
		if status == "QUOTED" {
			seedQuote(t, pool, id, 10*time.Minute)
		}
	}
	quoter, gateway := &fakeQuoter{}, &fakeGateway{}
	a := newServiceWith(t, pool, &lookup{}, quoter, gateway)
	b := newServiceWith(t, pool, &lookup{}, quoter, gateway)

	var wg sync.WaitGroup
	for _, svc := range []*application.Service{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.RunOnce(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if n := count(t, pool, `SELECT count(*) FROM orders WHERE status = 'PAYMENT_PENDING'`); n != total {
		t.Fatalf("órdenes en PAYMENT_PENDING = %d, esperaba %d", n, total)
	}
	if quoter.count() != total/2 || gateway.count() != total {
		t.Fatalf("cotizaciones=%d (esperaba %d) pagos=%d (esperaba %d): una orden se procesó dos veces",
			quoter.count(), total/2, gateway.count(), total)
	}
	if n := count(t, pool, `SELECT count(*) FROM payments`); n != total {
		t.Fatalf("pagos guardados = %d, esperaba %d", n, total)
	}
}
