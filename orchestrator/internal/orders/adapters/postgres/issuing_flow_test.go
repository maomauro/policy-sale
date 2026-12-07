package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/issuing/adapters/out/issuingclient"
	issuingapp "github.com/maomauro/policy-sale/orchestrator/internal/issuing/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox/outboxpg"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
)

// Estas pruebas recorren el camino completo del outbox con PostgreSQL de verdad:
// el relay reclama el mensaje, el caso de uso llama a un servicio de emisión falso por
// HTTP (con el cliente y el circuit breaker reales) y la orden y el mensaje terminan
// en su estado final. El reloj es falso: las esperas del backoff se avanzan a mano.

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// fakeIssuerService imita al servicio de emisión: es idempotente por externalRef, como
// exige el contrato, y cuenta las llamadas y las pólizas realmente emitidas.
type fakeIssuerService struct {
	srv *httptest.Server

	mu        sync.Mutex
	mode      string // "ok", "slow" (emite pero responde tarde), "unavailable" y "business"
	policies  map[string]string
	calls     int
	emissions int
}

func newFakeIssuer(t *testing.T) *fakeIssuerService {
	t.Helper()
	f := &fakeIssuerService{mode: "ok", policies: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIssuerService) handle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ExternalRef string `json:"externalRef"`
		Plate       string `json:"plate"`
		Document    string `json:"document"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)

	f.mu.Lock()
	f.calls++
	mode := f.mode
	if mode == "ok" || mode == "slow" {
		if _, ok := f.policies[in.ExternalRef]; !ok {
			f.emissions++
			f.policies[in.ExternalRef] = "POL-" + in.ExternalRef[:8]
		}
	}
	policy := f.policies[in.ExternalRef]
	f.mu.Unlock()

	switch mode {
	case "ok":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"result": "ISSUED", "externalRef": in.ExternalRef, "policyNumber": policy})
	case "slow":
		time.Sleep(400 * time.Millisecond) // más que el plazo del cliente: la póliza ya existe
	case "unavailable":
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"status":503,"code":"ISSUER_TECHNICAL_ERROR","detail":"el emisor no responde"}`)
	case "business":
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, `{"status":422,"code":"SolicitudInválida","detail":"placa no admitida"}`)
	}
}

func (f *fakeIssuerService) setMode(mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mode = mode
}

func (f *fakeIssuerService) counts() (calls, emissions int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.emissions
}

type flow struct {
	repo   *Repository
	pool   *pgxpool.Pool
	clock  *testClock
	issuer *fakeIssuerService
	relay  *outbox.Relay
}

func newFlow(t *testing.T) *flow {
	t.Helper()
	repo, pool, _ := newTestRepo(t)
	clock := &testClock{t: time.Now().UTC().Add(time.Minute)}
	issuer := newFakeIssuer(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	schedule := outbox.DefaultSchedule()
	schedule.Rand = func() float64 { return 0.5 } // sin jitter: las esperas son exactas
	breaker := resilience.NewBreaker(resilience.BreakerConfig{
		FailureThreshold: 5, OpenFor: 30 * time.Second, SuccessThreshold: 2, Now: clock.Now,
	})
	client := issuingclient.New(issuer.srv.URL, "emision-secreta", issuer.srv.Client(), 100*time.Millisecond)
	service := issuingapp.NewService(repo, issuingapp.Guard(client, breaker), schedule.MaxAttempts(), log)

	relay := outbox.New(outbox.Config{
		Store:    outboxpg.New(pool),
		Handlers: map[string]outbox.Handler{"ISSUE_POLICY": service.Handle},
		Schedule: schedule, Now: clock.Now, Log: log,
	})
	return &flow{repo: repo, pool: pool, clock: clock, issuer: issuer, relay: relay}
}

func (f *flow) tick(t *testing.T) int {
	t.Helper()
	n, err := f.relay.Tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *flow) messageAttempts(t *testing.T, orderID string) int {
	t.Helper()
	return count(t, f.pool, `SELECT attempts FROM outbox_messages WHERE order_id = $1 AND type = 'ISSUE_POLICY'`, orderID)
}

func TestRC05_UnaEmisionLogradaDejaLaOrdenEmitidaYElMensajeFinalizado(t *testing.T) {
	f := newFlow(t)
	order := paidOrder(t, f.repo, "k1")

	if n := f.tick(t); n != 1 {
		t.Fatalf("el relay reclamó %d mensajes", n)
	}
	if s := statusOf(t, f.repo, order.ID); s != domain.StatusIssued || policyOf(t, f.pool, order.ID) == "" {
		t.Fatalf("estado = %s, póliza = %q", s, policyOf(t, f.pool, order.ID))
	}
	if messageStatus(t, f.pool, order.ID) != "DONE" {
		t.Fatalf("mensaje = %s", messageStatus(t, f.pool, order.ID))
	}
	if calls, emissions := f.issuer.counts(); calls != 1 || emissions != 1 {
		t.Fatalf("llamadas=%d emisiones=%d", calls, emissions)
	}
	if n := f.tick(t); n != 0 {
		t.Fatalf("un mensaje terminado no se vuelve a reclamar: %d", n)
	}
}

func TestRC05_UnTimeoutNoEmiteDosVecesLaReintentaConLaMismaReferencia(t *testing.T) {
	f := newFlow(t)
	order := paidOrder(t, f.repo, "k1")
	f.issuer.setMode("slow") // emite, pero responde pasado el plazo

	f.tick(t)
	if s := statusOf(t, f.repo, order.ID); s != domain.StatusIssuing {
		t.Fatalf("tras el timeout la orden sigue en ISSUING: %s", s)
	}
	if messageStatus(t, f.pool, order.ID) != "PENDING" || f.messageAttempts(t, order.ID) != 1 {
		t.Fatalf("el mensaje espera su reintento: %s, intentos=%d", messageStatus(t, f.pool, order.ID), f.messageAttempts(t, order.ID))
	}
	if n := f.tick(t); n != 0 {
		t.Fatal("antes de la espera de 1 s no se reintenta")
	}

	f.issuer.setMode("ok")
	f.clock.Advance(time.Second)
	if n := f.tick(t); n != 1 {
		t.Fatalf("a la hora del reintento se reclama: %d", n)
	}

	if s := statusOf(t, f.repo, order.ID); s != domain.StatusIssued {
		t.Fatalf("estado = %s", s)
	}
	calls, emissions := f.issuer.counts()
	if calls != 2 || emissions != 1 {
		t.Fatalf("hubo %d llamadas pero debe haberse emitido una sola póliza: emisiones=%d", calls, emissions)
	}
}

func TestRC05_UnErrorDeNegocioNoSeReintentaYPideLaDevolucion(t *testing.T) {
	f := newFlow(t)
	order := paidOrder(t, f.repo, "k1")
	f.issuer.setMode("business")

	f.tick(t)
	if s := statusOf(t, f.repo, order.ID); s != domain.StatusRefundRequired {
		t.Fatalf("estado = %s", s)
	}
	if messageStatus(t, f.pool, order.ID) != "DEAD" {
		t.Fatalf("mensaje = %s", messageStatus(t, f.pool, order.ID))
	}
	if n := count(t, f.pool, `SELECT count(*) FROM dead_letters WHERE reason LIKE '%SolicitudInválida%'`); n != 1 {
		t.Fatalf("filas en la DLQ = %d", n)
	}
	if calls, _ := f.issuer.counts(); calls != 1 {
		t.Fatalf("un error de negocio no se reintenta: %d llamadas", calls)
	}
}

func TestRC07_RC06_ConElEmisorCaidoSeAgotanLosReintentosYLaOrdenPideLaDevolucion(t *testing.T) {
	f := newFlow(t)
	order := paidOrder(t, f.repo, "k1")
	f.issuer.setMode("unavailable")

	// Cada vuelta avanza 1 s. Esperas del backoff: 1, 2, 4, 8 y 16 s tras los intentos 1 a 5.
	// El quinto fallo abre el breaker por 30 s: el mensaje espera sin gastar el intento
	// y el sexto, que prueba al emisor, es el último.
	var attemptsWhileOpen []int
	for step := 0; step < 120 && messageStatus(t, f.pool, order.ID) != "DEAD"; step++ {
		f.tick(t)
		if calls, _ := f.issuer.counts(); calls == 5 {
			attemptsWhileOpen = append(attemptsWhileOpen, f.messageAttempts(t, order.ID))
		}
		f.clock.Advance(time.Second)
	}

	if s := statusOf(t, f.repo, order.ID); s != domain.StatusRefundRequired {
		t.Fatalf("estado = %s", s)
	}
	if messageStatus(t, f.pool, order.ID) != "DEAD" || count(t, f.pool, `SELECT count(*) FROM dead_letters`) != 1 {
		t.Fatal("el mensaje debe quedar en la DLQ")
	}
	if calls, emissions := f.issuer.counts(); calls != 6 || emissions != 0 {
		t.Fatalf("se esperaban exactamente 6 llamadas reales (1 inicial y 5 reintentos): llamadas=%d emisiones=%d", calls, emissions)
	}
	// Mientras el breaker estuvo abierto no se gastaron intentos: el mensaje se quedó en 5.
	for _, a := range attemptsWhileOpen {
		if a != 5 {
			t.Fatalf("con el breaker abierto el contador debe quedarse en 5: %v", attemptsWhileOpen)
		}
	}
	if len(attemptsWhileOpen) == 0 {
		t.Fatal("la prueba debía pasar por el tramo con el breaker abierto")
	}
}

func TestRC06_ConElBreakerAbiertoElMensajeNoLlamaAlEmisorNiGastaIntentos(t *testing.T) {
	f := newFlow(t)
	order := paidOrder(t, f.repo, "k1")
	f.issuer.setMode("unavailable")

	// Cinco fallos seguidos abren el breaker.
	for _, wait := range []time.Duration{0, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second} {
		f.clock.Advance(wait)
		f.tick(t)
	}
	if calls, _ := f.issuer.counts(); calls != 5 {
		t.Fatalf("llamadas = %d", calls)
	}

	// Llega el sexto intento (16 s después) pero el breaker sigue abierto 14 s más.
	f.clock.Advance(16 * time.Second)
	f.tick(t)
	if calls, _ := f.issuer.counts(); calls != 5 {
		t.Fatalf("con el breaker abierto no se llama al emisor: llamadas = %d", calls)
	}
	if messageStatus(t, f.pool, order.ID) != "PENDING" || f.messageAttempts(t, order.ID) != 5 {
		t.Fatalf("el mensaje espera con sus 5 intentos: %s, intentos=%d", messageStatus(t, f.pool, order.ID), f.messageAttempts(t, order.ID))
	}

	// El emisor se recupera: cuando el breaker deja probar, la emisión se logra.
	f.issuer.setMode("ok")
	f.clock.Advance(14 * time.Second)
	f.tick(t)
	if s := statusOf(t, f.repo, order.ID); s != domain.StatusIssued {
		t.Fatalf("estado = %s", s)
	}
}

func TestRC12_DosRelaysNoEmitenDosVecesLaMismaPoliza(t *testing.T) {
	f := newFlow(t)
	const total = 12
	var orders []domain.Order
	for i := 0; i < total; i++ {
		orders = append(orders, paidOrder(t, f.repo, fmt.Sprintf("k%d", i)))
	}

	// Un segundo relay sobre la misma base y el mismo emisor.
	second := newFlowSharing(t, f)
	var wg sync.WaitGroup
	for _, r := range []*outbox.Relay{f.relay, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				if _, err := r.Tick(context.Background()); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	for f.tick(t) > 0 { // lo que haya quedado sin procesar
	}

	for _, o := range orders {
		if s := statusOf(t, f.repo, o.ID); s != domain.StatusIssued {
			t.Fatalf("la orden %s quedó en %s", o.ID, s)
		}
	}
	if calls, emissions := f.issuer.counts(); calls != total || emissions != total {
		t.Fatalf("cada orden se llama y se emite una sola vez: llamadas=%d emisiones=%d", calls, emissions)
	}
}

// newFlowSharing crea otro relay con su propio breaker sobre la misma base y el mismo emisor.
func newFlowSharing(t *testing.T, f *flow) *outbox.Relay {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	schedule := outbox.DefaultSchedule()
	schedule.Rand = func() float64 { return 0.5 }
	breaker := resilience.NewBreaker(resilience.BreakerConfig{Now: f.clock.Now})
	client := issuingclient.New(f.issuer.srv.URL, "emision-secreta", f.issuer.srv.Client(), 100*time.Millisecond)
	service := issuingapp.NewService(f.repo, issuingapp.Guard(client, breaker), schedule.MaxAttempts(), log)
	return outbox.New(outbox.Config{
		Store:    outboxpg.New(f.pool),
		Handlers: map[string]outbox.Handler{"ISSUE_POLICY": service.Handle},
		Schedule: schedule, Now: f.clock.Now, Log: log, Batch: 3,
	})
}

func TestRC07_UnDatoQueNoSeDescifraVaALaDLQSinLlamarAlEmisor(t *testing.T) {
	f := newFlow(t)
	order := paidOrder(t, f.repo, "k1")
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE orders SET document_encrypted = decode('deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef', 'hex') WHERE id = $1`, order.ID); err != nil {
		t.Fatal(err)
	}

	f.tick(t)

	if s := statusOf(t, f.repo, order.ID); s != domain.StatusRefundRequired {
		t.Fatalf("estado = %s", s)
	}
	if messageStatus(t, f.pool, order.ID) != "DEAD" || count(t, f.pool, `SELECT count(*) FROM dead_letters WHERE reason LIKE '%descifrar%'`) != 1 {
		t.Fatal("el mensaje debe quedar en la DLQ con su motivo")
	}
	if calls, _ := f.issuer.counts(); calls != 0 {
		t.Fatalf("no hay datos que enviar: llamadas = %d", calls)
	}
	if n := f.tick(t); n != 0 {
		t.Fatalf("no queda nada que reintentar: %d", n)
	}
}
