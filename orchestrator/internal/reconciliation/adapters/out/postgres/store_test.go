package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	orderspg "github.com/maomauro/policy-sale/orchestrator/internal/orders/adapters/postgres"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/database"
	"github.com/maomauro/policy-sale/orchestrator/internal/reconciliation/application"
	"github.com/maomauro/policy-sale/orchestrator/migrations"
)

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL no definida")
	}
	ctx := context.Background()

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	schema := "test_" + hex.EncodeToString(suffix)

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := database.Migrate(ctx, pool, migrations.FS, log); err != nil {
		t.Fatal(err)
	}
	return pool
}

func orderID(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }

// seed inserta una orden en el estado dado que lleva age sin cambiar de estado.
func seed(t *testing.T, pool *pgxpool.Pool, n int, status string, age time.Duration) string {
	t.Helper()
	id := orderID(n)
	_, err := pool.Exec(context.Background(),
		`INSERT INTO orders (id, status, vehicle_year, vehicle_type, city_code, correlation_id, version, updated_at)
		 VALUES ($1, $2, 2020, 'CAR', '11001', $3, 3, now() - make_interval(secs => $4))`,
		id, status, fmt.Sprintf("corr-%d", n), age.Seconds())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// seedPayment guarda el pago de la orden, como queda al pasar a PAYMENT_PENDING.
func seedPayment(t *testing.T, pool *pgxpool.Pool, id, providerPaymentID string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO payments (order_id, provider_payment_id, amount, currency) VALUES ($1, $2, 1200000, 'COP')`,
		id, providerPaymentID); err != nil {
		t.Fatal(err)
	}
}

func attempts(t *testing.T, pool *pgxpool.Pool, id string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM order_events WHERE order_id = $1 AND type = 'RECONCILIATION_ATTEMPT'`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ageAttempts mueve al pasado los intentos de reconciliación, como si hubiera pasado el tiempo.
func ageAttempts(t *testing.T, pool *pgxpool.Pool, by time.Duration) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`UPDATE order_events SET created_at = created_at - make_interval(secs => $1) WHERE type = 'RECONCILIATION_ATTEMPT'`,
		by.Seconds()); err != nil {
		t.Fatal(err)
	}
}

var (
	thirty = 30 * time.Minute
	gap    = 150 * time.Second
	states = []domain.Status{domain.StatusPaymentPending, domain.StatusIssuing}
)

func ids(cs []application.Candidate) map[string]application.Candidate {
	out := map[string]application.Candidate{}
	for _, c := range cs {
		out[c.OrderID] = c
	}
	return out
}

func TestRC13_ReclamaSoloLasOrdenesAtascadasDeLosEstadosPedidos(t *testing.T) {
	pool := newTestPool(t)
	s := New(pool)
	ctx := context.Background()
	stuck := seed(t, pool, 1, "PAYMENT_PENDING", 40*time.Minute)
	issuing := seed(t, pool, 2, "ISSUING", 50*time.Minute)
	seed(t, pool, 3, "PAYMENT_PENDING", 10*time.Minute) // reciente: aún no está atascada
	seed(t, pool, 4, "FAILED", 3*time.Hour)             // estado final: no se reconcilia
	seed(t, pool, 5, "PAID", 3*time.Hour)               // PAID lo cubre el outbox

	got, err := s.Claim(ctx, states, thirty, gap, 50)
	if err != nil {
		t.Fatal(err)
	}
	byID := ids(got)
	if len(got) != 2 || byID[stuck].Status != domain.StatusPaymentPending || byID[issuing].Status != domain.StatusIssuing {
		t.Fatalf("reclamadas = %+v", got)
	}
	for _, c := range got {
		if c.Attempt != 1 || c.AttemptID == "" || c.CorrelationID == "" {
			t.Fatalf("candidata inesperada: %+v", c)
		}
	}
	if attempts(t, pool, stuck) != 1 || attempts(t, pool, issuing) != 1 {
		t.Fatal("reclamar debe dejar un evento RECONCILIATION_ATTEMPT por orden")
	}
}

func TestRC19_ElIntentoSeAnotaSeLiberaYSoloCuentanLosPosterioresALaEntradaAlEstado(t *testing.T) {
	pool := newTestPool(t)
	s := New(pool)
	ctx := context.Background()
	id := seed(t, pool, 1, "PAYMENT_PENDING", 40*time.Minute)
	// Un intento de cuando la orden estaba en otro estado (antes de entrar a este) no cuenta.
	if _, err := pool.Exec(ctx,
		`INSERT INTO order_events (order_id, type, from_status, correlation_id, created_at)
		 VALUES ($1, 'RECONCILIATION_ATTEMPT', 'QUOTED', 'c', now() - interval '2 hours')`, id); err != nil {
		t.Fatal(err)
	}

	first, err := s.Claim(ctx, states, thirty, gap, 50)
	if err != nil || len(first) != 1 || first[0].Attempt != 1 {
		t.Fatalf("primer reclamo: %+v %v", first, err)
	}
	if err := s.Record(ctx, first[0].AttemptID, []byte(`{"result":"STILL_PENDING"}`)); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT third_party_response FROM order_events WHERE id = $1`, first[0].AttemptID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &response); err != nil || response["result"] != "STILL_PENDING" {
		t.Fatalf("respuesta anotada = %s (%v)", raw, err)
	}

	// Sin que pase el tiempo mínimo entre intentos, no se vuelve a reclamar.
	if again, err := s.Claim(ctx, states, thirty, gap, 50); err != nil || len(again) != 0 {
		t.Fatalf("no debía reclamarse otra vez: %+v %v", again, err)
	}
	ageAttempts(t, pool, 5*time.Minute)
	second, err := s.Claim(ctx, states, thirty, gap, 50)
	if err != nil || len(second) != 1 || second[0].Attempt != 2 {
		t.Fatalf("segundo reclamo: %+v %v", second, err)
	}

	// Liberar borra el intento: no cuenta.
	if err := s.Release(ctx, second[0].AttemptID); err != nil {
		t.Fatal(err)
	}
	if n := attempts(t, pool, id); n != 2 { // el viejo de QUOTED y el primero de este estado
		t.Fatalf("intentos = %d, esperaba 2", n)
	}
}

func TestRC13_DosInstanciasNuncaReclamanLaMismaOrden(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	const orders = 40
	for i := 1; i <= orders; i++ {
		seed(t, pool, i, "PAYMENT_PENDING", time.Hour)
	}

	var mu sync.Mutex
	claimed := map[string]int{}
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := New(pool).Claim(ctx, states, thirty, gap, 15)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, c := range got {
				claimed[c.OrderID]++
			}
		}()
	}
	wg.Wait()
	for id, n := range claimed {
		if n != 1 {
			t.Fatalf("la orden %s se reclamó %d veces", id, n)
		}
	}
	if len(claimed) == 0 || len(claimed) > orders {
		t.Fatalf("órdenes reclamadas = %d", len(claimed))
	}
}

func TestRC13_ElLoteRespetaElLimite(t *testing.T) {
	pool := newTestPool(t)
	for i := 1; i <= 5; i++ {
		seed(t, pool, i, "ISSUING", time.Hour)
	}
	got, err := New(pool).Claim(context.Background(), states, thirty, gap, 3)
	if err != nil || len(got) != 3 {
		t.Fatalf("reclamadas = %d, %v", len(got), err)
	}
}

func TestEnsureIssueMessage_EncolaSoloSiNoHayUnoActivo(t *testing.T) {
	pool := newTestPool(t)
	s := New(pool)
	ctx := context.Background()
	id := seed(t, pool, 1, "ISSUING", time.Hour)

	if got, err := s.EnsureIssueMessage(ctx, id); err != nil || got != application.IssueMessageRequeued {
		t.Fatalf("sin mensaje: %v %v", got, err)
	}
	if got, err := s.EnsureIssueMessage(ctx, id); err != nil || got != application.IssueMessageActive {
		t.Fatalf("con mensaje activo: %v %v", got, err)
	}
	var payload []byte
	if err := pool.QueryRow(ctx, `SELECT payload FROM outbox_messages WHERE order_id = $1`, id).Scan(&payload); err != nil || !bytes.Contains(payload, []byte(id)) {
		t.Fatalf("payload = %s (%v)", payload, err)
	}

	// Un mensaje ya terminado (DONE) no cuenta como activo.
	if _, err := pool.Exec(ctx, `UPDATE outbox_messages SET status = 'DONE' WHERE order_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if got, err := s.EnsureIssueMessage(ctx, id); err != nil || got != application.IssueMessageRequeued {
		t.Fatalf("tras DONE: %v %v", got, err)
	}

	issued := seed(t, pool, 2, "PAYMENT_PENDING", time.Hour)
	if got, err := s.EnsureIssueMessage(ctx, issued); err != nil || got != application.IssueNotIssuing {
		t.Fatalf("otra orden no emitiendo: %v %v", got, err)
	}
	if got, err := s.EnsureIssueMessage(ctx, orderID(99)); err != nil || got != application.IssueNotIssuing {
		t.Fatalf("orden inexistente: %v %v", got, err)
	}
}

// lookup es una pasarela falsa: devuelve el estado que se le pida.
type lookup struct {
	mu      sync.Mutex
	payment paymentsapp.Payment
	err     error
}

func (l *lookup) GetPayment(context.Context, string, string) (paymentsapp.Payment, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.payment, l.err
}

func newService(t *testing.T, pool *pgxpool.Pool, psp paymentsapp.Lookup) *application.Service {
	t.Helper()
	protector, err := crypto.NewProtector(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return application.NewService(New(pool), orderspg.NewRepository(pool, protector), psp, application.Config{}, log)
}

func statusOf(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRC13_UnPagoAprobadoQueElWebhookNoTrajoPasaLaOrdenAPaidYEncolaLaEmision(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	id := seed(t, pool, 1, "PAYMENT_PENDING", time.Hour)
	seedPayment(t, pool, id, "pay-1")
	svc := newService(t, pool, &lookup{payment: paymentsapp.Payment{ProviderPaymentID: "pay-1", Status: "APPROVED"}})

	if n, err := svc.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if got := statusOf(t, pool, id); got != "PAID" {
		t.Fatalf("estado = %s, esperaba PAID", got)
	}
	var outbox int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND type = 'ISSUE_POLICY'`, id).Scan(&outbox); err != nil || outbox != 1 {
		t.Fatalf("mensajes de emisión = %d (%v)", outbox, err)
	}
	var paymentStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM payments WHERE provider_payment_id = 'pay-1'`).Scan(&paymentStatus); err != nil || paymentStatus != "APPROVED" {
		t.Fatalf("estado del pago = %s (%v)", paymentStatus, err)
	}
	var response []byte
	if err := pool.QueryRow(ctx,
		`SELECT third_party_response FROM order_events WHERE order_id = $1 AND type = 'RECONCILIATION_ATTEMPT'`, id).Scan(&response); err != nil ||
		!bytes.Contains(response, []byte("PAYMENT_APPROVED")) {
		t.Fatalf("el intento debe anotar lo que respondió la pasarela: %s (%v)", response, err)
	}
}

func TestRC13_UnPagoRechazadoPasaLaOrdenAFailedSinEmision(t *testing.T) {
	pool := newTestPool(t)
	id := seed(t, pool, 1, "PAYMENT_PENDING", time.Hour)
	seedPayment(t, pool, id, "pay-1")
	svc := newService(t, pool, &lookup{payment: paymentsapp.Payment{ProviderPaymentID: "pay-1", Status: "REJECTED"}})
	if _, err := svc.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(t, pool, id); got != "FAILED" {
		t.Fatalf("estado = %s, esperaba FAILED", got)
	}
}

func TestRC21_TresIntentosSinResolverPasanLaOrdenAFailedYUnPagoAprobadoPosteriorPideDevolucion(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	id := seed(t, pool, 1, "PAYMENT_PENDING", time.Hour)
	seedPayment(t, pool, id, "pay-1")
	psp := &lookup{payment: paymentsapp.Payment{ProviderPaymentID: "pay-1", Status: "PENDING"}}
	svc := newService(t, pool, psp)

	for i := 1; i <= 3; i++ {
		if n, err := svc.RunOnce(ctx); err != nil || n != 1 {
			t.Fatalf("vuelta %d: n=%d err=%v", i, n, err)
		}
		if i < 3 {
			if got := statusOf(t, pool, id); got != "PAYMENT_PENDING" {
				t.Fatalf("vuelta %d: estado = %s", i, got)
			}
			ageAttempts(t, pool, 5*time.Minute) // pasa el tiempo entre vueltas
		}
	}
	if got := statusOf(t, pool, id); got != "FAILED" {
		t.Fatalf("tras 3 intentos el estado = %s, esperaba FAILED", got)
	}
	if n := attempts(t, pool, id); n != 3 {
		t.Fatalf("intentos registrados = %d, esperaba 3", n)
	}
	var code string
	if err := pool.QueryRow(ctx,
		`SELECT third_party_response->>'code' FROM order_events WHERE order_id = $1 AND type = 'STATE_CHANGE' AND to_status = 'FAILED'`, id).Scan(&code); err != nil ||
		code != application.CodeReconciliationExhausted {
		t.Fatalf("motivo del fallo = %q (%v)", code, err)
	}

	// FAILED es un estado final para la reconciliación: no se vuelve a tomar, aunque pase el tiempo.
	ageAttempts(t, pool, time.Hour)
	if n, err := svc.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("una orden FAILED no se reconcilia: n=%d err=%v", n, err)
	}
}

func TestRC13_ElBreakerAbiertoNoGastaIntentos(t *testing.T) {
	pool := newTestPool(t)
	id := seed(t, pool, 1, "PAYMENT_PENDING", time.Hour)
	seedPayment(t, pool, id, "pay-1")
	svc := newService(t, pool, &lookup{err: paymentsapp.ErrCircuitOpen})
	for i := 0; i < 5; i++ {
		if _, err := svc.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := attempts(t, pool, id); n != 0 {
		t.Fatalf("con el breaker abierto no se gastan intentos: %d", n)
	}
	if got := statusOf(t, pool, id); got != "PAYMENT_PENDING" {
		t.Fatalf("estado = %s", got)
	}
}

func TestRC13_UnaOrdenEnIssuingSinMensajeRecuperaSuEmisionYNuncaPasaAFailed(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	id := seed(t, pool, 1, "ISSUING", time.Hour)
	svc := newService(t, pool, &lookup{})

	for i := 0; i < 5; i++ {
		if _, err := svc.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		ageAttempts(t, pool, 5*time.Minute)
	}
	if got := statusOf(t, pool, id); got != "ISSUING" {
		t.Fatalf("ISSUING no usa los 3 intentos: estado = %s", got)
	}
	var active int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND status IN ('PENDING','IN_FLIGHT')`, id).Scan(&active); err != nil || active != 1 {
		t.Fatalf("mensajes activos = %d (%v), esperaba exactamente 1", active, err)
	}
}
