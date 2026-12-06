package postgres

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/testdb"
)

// Estas pruebas necesitan TEST_DATABASE_URL (una base PostgreSQL desechable).
// Cada una trabaja en un esquema propio que se borra al terminar.
func newTestRepo(t *testing.T) (*Repository, *pgxpool.Pool, *crypto.Protector) {
	t.Helper()
	pool := testdb.Pool(t)

	protector, err := crypto.NewProtector(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return NewRepository(pool, protector), pool, protector
}

func sampleOrder() application.NewOrder {
	return application.NewOrder{
		Plate: "abc-123", Document: "1.020.304.050",
		VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001", CorrelationID: "corr-1",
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

func TestRC10_RC16_GuardaLaOrdenCifradaConSuClaveYSuEvento(t *testing.T) {
	repo, pool, protector := newTestRepo(t)
	ctx := context.Background()

	order, created, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if order.Status != domain.StatusCreated || order.Version != 0 || order.PlateMasked != "***123" || order.ID == "" {
		t.Fatalf("orden inesperada: %+v", order)
	}

	var encrypted []byte
	var plateHash, documentHash string
	err = pool.QueryRow(ctx,
		`SELECT plate_encrypted, plate_hash, document_hash FROM orders WHERE id = $1`, order.ID).
		Scan(&encrypted, &plateHash, &documentHash)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, []byte("ABC123")) {
		t.Fatal("la placa no debe guardarse en claro")
	}
	if plateHash != protector.Hash("ABC123") || documentHash != protector.Hash("1020304050") {
		t.Fatal("las huellas guardadas no coinciden con las esperadas")
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND type = 'STATE_CHANGE'
		AND from_status IS NULL AND to_status = 'CREATED'`, order.ID); n != 1 {
		t.Fatalf("se esperaba 1 evento de creación, hay %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM idempotency_keys WHERE key = 'clave-1' AND order_id = $1`, order.ID); n != 1 {
		t.Fatalf("se esperaba 1 clave de idempotencia, hay %d", n)
	}
}

func TestRC01_MismaClaveMismoCuerpoDevuelveLaMismaOrden(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()

	first, _, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	again, created, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	if err != nil || created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if again.ID != first.ID {
		t.Fatalf("debía devolver la misma orden: %s y %s", first.ID, again.ID)
	}
	if n := count(t, pool, `SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("no debía crearse otra orden, hay %d", n)
	}
}

func TestCreateWithKey_MismaClaveOtroCuerpoSeRechaza(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()

	if _, _, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1"); err != nil {
		t.Fatal(err)
	}
	_, _, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-OTRO")
	if !errors.Is(err, application.ErrIdempotencyKeyReused) {
		t.Fatalf("se esperaba ErrIdempotencyKeyReused, llegó %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("la solicitud rechazada no debe dejar una orden, hay %d", n)
	}
}

func TestRC01_SolicitudesSimultaneasCreanUnaSolaOrden(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()

	const n = 10
	var wg sync.WaitGroup
	ids := make([]string, n)
	createdFlags := make([]bool, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			o, created, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-simultanea", "hash-1")
			ids[i], createdFlags[i], errs[i] = o.ID, created, err
		}(i)
	}
	wg.Wait()

	creadas := 0
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("solicitud %d: %v", i, errs[i])
		}
		if ids[i] != ids[0] {
			t.Fatalf("todas debían devolver la misma orden: %s y %s", ids[0], ids[i])
		}
		if createdFlags[i] {
			creadas++
		}
	}
	if creadas != 1 {
		t.Fatalf("exactamente una solicitud debía crear la orden, crearon %d", creadas)
	}
	if got := count(t, pool, `SELECT count(*) FROM orders`); got != 1 {
		t.Fatalf("hay %d órdenes, se esperaba 1", got)
	}
}

func TestTransition_AvanzaYRegistraElEvento(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, err := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	if err != nil {
		t.Fatal(err)
	}

	quoted, err := repo.Transition(ctx, order, application.Change{To: domain.StatusQuoted, CorrelationID: "corr-2", ThirdPartyResponse: []byte(`{"quoteId":"q-1"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if quoted.Status != domain.StatusQuoted || quoted.Version != 1 || !quoted.UpdatedAt.After(time.Time{}) {
		t.Fatalf("orden inesperada: %+v", quoted)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND from_status = 'CREATED'
		AND to_status = 'QUOTED' AND third_party_response->>'quoteId' = 'q-1' AND correlation_id = 'corr-2'`, order.ID); n != 1 {
		t.Fatalf("se esperaba 1 evento CREATED -> QUOTED con la respuesta del tercero, hay %d", n)
	}

	stored, err := repo.Get(ctx, order.ID)
	if err != nil || stored.Status != domain.StatusQuoted || stored.Version != 1 {
		t.Fatalf("Get = %+v, %v", stored, err)
	}
}

func TestTransition_RechazaLasInvalidas(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")

	_, err := repo.Transition(ctx, order, application.Change{To: domain.StatusPaid, CorrelationID: "corr-2"})
	if !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("se esperaba ErrInvalidTransition, llegó %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1`, order.ID); n != 1 {
		t.Fatalf("una transición rechazada no debe dejar eventos, hay %d", n)
	}
}

func TestTransition_DosProcesosConLaMismaVersion(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")

	if _, err := repo.Transition(ctx, order, application.Change{To: domain.StatusQuoted, CorrelationID: "corr-2"}); err != nil {
		t.Fatal(err)
	}
	// Otro proceso leyó la misma versión 0 y llega tarde.
	_, err := repo.Transition(ctx, order, application.Change{To: domain.StatusFailed, CorrelationID: "corr-3"})
	if !errors.Is(err, application.ErrConflict) {
		t.Fatalf("se esperaba ErrConflict, llegó %v", err)
	}
}

func TestGet_NoExiste(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	ctx := context.Background()
	for _, id := range []string{"7f9a1c2e-0000-4000-8000-000000000000", "no-es-un-uuid"} {
		if _, err := repo.Get(ctx, id); !errors.Is(err, application.ErrNotFound) {
			t.Errorf("Get(%q): se esperaba ErrNotFound, llegó %v", id, err)
		}
	}
}

// advance lleva la orden por los estados indicados, con un correlationId fijo.
func advance(t *testing.T, repo *Repository, order domain.Order, path ...application.Change) domain.Order {
	t.Helper()
	var err error
	for _, change := range path {
		if change.CorrelationID == "" {
			change.CorrelationID = "corr-x"
		}
		if order, err = repo.Transition(context.Background(), order, change); err != nil {
			t.Fatalf("-> %s: %v", change.To, err)
		}
	}
	return order
}

func TestTransition_RecorreElCaminoCompletoHastaISSUED(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")

	issued := advance(t, repo, order,
		application.Change{To: domain.StatusQuoted},
		application.Change{To: domain.StatusPaymentPending},
		application.Change{To: domain.StatusPaid,
			Outbox: &application.OutboxMessage{Type: "ISSUE_POLICY", Payload: []byte(`{"attempt":1}`)}},
		application.Change{To: domain.StatusIssuing},
		application.Change{To: domain.StatusIssued, PolicyNumber: "POL-001"},
	)
	if issued.Status != domain.StatusIssued || issued.PolicyNumber != "POL-001" || issued.Version != 5 {
		t.Fatalf("orden inesperada: %+v", issued)
	}
	stored, err := repo.Get(ctx, order.ID)
	if err != nil || stored.PolicyNumber != "POL-001" {
		t.Fatalf("Get = %+v, %v", stored, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND type = 'STATE_CHANGE'`, order.ID); n != 6 {
		t.Fatalf("se esperaban 6 eventos (creación + 5 cambios), hay %d", n)
	}
}

func TestTransition_EncolaElOutboxEnLaMismaTransaccion(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	order = advance(t, repo, order,
		application.Change{To: domain.StatusQuoted},
		application.Change{To: domain.StatusPaymentPending},
	)

	paid := advance(t, repo, order, application.Change{To: domain.StatusPaid,
		Outbox: &application.OutboxMessage{Type: "ISSUE_POLICY", Payload: []byte(`{"attempt":1}`)}})
	if n := count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND type = 'ISSUE_POLICY'
		AND status = 'PENDING' AND payload->>'attempt' = '1'`, order.ID); n != 1 {
		t.Fatalf("se esperaba 1 mensaje pendiente, hay %d", n)
	}

	// Un encolado repetido (ya hay un mensaje activo del mismo tipo) se ignora y no
	// hace fallar el cambio de estado (modelo de datos, decidido el 6 dic 2026).
	issuing := advance(t, repo, paid, application.Change{To: domain.StatusIssuing})
	refund, err := repo.Transition(ctx, issuing, application.Change{To: domain.StatusRefundRequired, CorrelationID: "corr-y",
		Outbox: &application.OutboxMessage{Type: "ISSUE_POLICY", Payload: []byte(`{"attempt":2}`)}})
	if err != nil || refund.Status != domain.StatusRefundRequired {
		t.Fatalf("el encolado repetido no debía fallar: %+v, %v", refund, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND type = 'ISSUE_POLICY'`, order.ID); n != 1 {
		t.Fatalf("se esperaba 1 mensaje, hay %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND payload->>'attempt' = '1'`, order.ID); n != 1 {
		t.Fatal("debe quedar el mensaje original")
	}
}

func TestTransition_ElOutboxSeRevierteJuntoConElCambioDeEstado(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	order = advance(t, repo, order,
		application.Change{To: domain.StatusQuoted},
		application.Change{To: domain.StatusPaymentPending},
	)

	// Si la transacción no se confirma, ni el estado ni el mensaje quedan.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.transitionTx(ctx, tx, order, application.Change{To: domain.StatusPaid, CorrelationID: "corr-z",
		Outbox: application.IssuePolicyMessage(order.ID)}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	stored, _ := repo.Get(ctx, order.ID)
	if stored.Status != domain.StatusPaymentPending || stored.Version != order.Version {
		t.Fatalf("la orden no debía cambiar: %+v", stored)
	}
	if n := count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1`, order.ID); n != 0 {
		t.Fatalf("no debía quedar ningún mensaje, hay %d", n)
	}
}

func TestTransition_RechazaCambiosIncompletos(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")

	if _, err := repo.Transition(ctx, order, application.Change{To: domain.StatusQuoted}); !errors.Is(err, application.ErrInvalidChange) {
		t.Fatalf("sin correlationId: se esperaba ErrInvalidChange, llegó %v", err)
	}
	if _, err := repo.Transition(ctx, order, application.Change{To: domain.StatusQuoted, CorrelationID: "c",
		Outbox: &application.OutboxMessage{Type: "", Payload: []byte(`{}`)}}); !errors.Is(err, application.ErrInvalidChange) {
		t.Fatalf("outbox sin tipo: se esperaba ErrInvalidChange, llegó %v", err)
	}
	if _, err := repo.Transition(ctx, order, application.Change{To: domain.StatusQuoted, CorrelationID: "c",
		Outbox: &application.OutboxMessage{Type: "X", Payload: []byte(`no es json`)}}); !errors.Is(err, application.ErrInvalidChange) {
		t.Fatalf("outbox sin JSON: se esperaba ErrInvalidChange, llegó %v", err)
	}
	issuing := advance(t, repo, order,
		application.Change{To: domain.StatusQuoted},
		application.Change{To: domain.StatusPaymentPending},
		application.Change{To: domain.StatusPaid},
		application.Change{To: domain.StatusIssuing},
	)
	if _, err := repo.Transition(ctx, issuing, application.Change{To: domain.StatusIssued, CorrelationID: "c"}); !errors.Is(err, application.ErrInvalidChange) {
		t.Fatalf("ISSUED sin póliza: se esperaba ErrInvalidChange, llegó %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM orders WHERE id = $1 AND status = 'ISSUING'`, order.ID); n != 1 {
		t.Fatal("un cambio rechazado no debe modificar la orden")
	}
}

func TestTransition_OrdenInexistenteDaConflicto(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	ghost := domain.Order{ID: "7f9a1c2e-0000-4000-8000-000000000000", Status: domain.StatusCreated}
	_, err := repo.Transition(context.Background(), ghost, application.Change{To: domain.StatusQuoted, CorrelationID: "c"})
	if !errors.Is(err, application.ErrConflict) {
		t.Fatalf("se esperaba ErrConflict, llegó %v", err)
	}
}

func TestTransition_GuardaLaCotizacionYElPago(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")

	validUntil := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Second)
	quoted := advance(t, repo, order, application.Change{To: domain.StatusQuoted,
		Quote: &application.QuoteRecord{ProviderQuoteID: "q-1", Premium: "1200000.50", Currency: "COP", ValidUntil: validUntil}})
	advance(t, repo, quoted, application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: "pay-1", Amount: "1200000.50", Currency: "COP"}})

	var premium string
	var gotValid time.Time
	if err := pool.QueryRow(ctx, `SELECT premium::text, valid_until FROM quotes WHERE order_id = $1 AND provider_quote_id = 'q-1'`,
		order.ID).Scan(&premium, &gotValid); err != nil {
		t.Fatal(err)
	}
	if premium != "1200000.50" || !gotValid.Equal(validUntil) {
		t.Fatalf("cotización guardada: %s %v", premium, gotValid)
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE order_id = $1 AND provider_payment_id = 'pay-1'
		AND status = 'PENDING' AND amount = 1200000.50 AND currency = 'COP'`, order.ID); n != 1 {
		t.Fatalf("se esperaba 1 pago pendiente, hay %d", n)
	}
}

func TestTransition_CotizacionOPagoEnElEstadoEquivocado(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, _ := repo.CreateWithKey(ctx, sampleOrder(), "clave-1", "hash-1")
	_, err := repo.Transition(ctx, order, application.Change{To: domain.StatusFailed, CorrelationID: "c",
		Quote: &application.QuoteRecord{ProviderQuoteID: "q", Premium: "1.00", Currency: "COP", ValidUntil: time.Now()}})
	if !errors.Is(err, application.ErrInvalidChange) {
		t.Fatalf("se esperaba ErrInvalidChange, llegó %v", err)
	}
}

func TestRC18_LatestQuoteDevuelveLaCotizacionMasReciente(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	order, _, err := repo.CreateWithKey(ctx, sampleOrder(), "k-latest-quote", "h-latest-quote")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.LatestQuote(ctx, order.ID); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("una orden sin cotización devuelve ErrNotFound, no %v", err)
	}

	if _, err := pool.Exec(ctx,
		`INSERT INTO quotes (order_id, provider_quote_id, premium, currency, valid_until, created_at) VALUES
		 ($1, 'q-vieja', 100, 'COP', now() + interval '1 hour', now() - interval '2 hours'),
		 ($1, 'q-nueva', 200.5, 'COP', now() + interval '1 hour', now())`, order.ID); err != nil {
		t.Fatal(err)
	}
	got, err := repo.LatestQuote(ctx, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProviderQuoteID != "q-nueva" || got.Premium != "200.50" || got.Currency != "COP" || !got.ValidUntil.After(time.Now()) {
		t.Fatalf("cotización = %+v", got)
	}

	if _, err := repo.LatestQuote(ctx, "no-es-un-uuid"); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("un id que no es uuid devuelve ErrNotFound, no %v", err)
	}
}
