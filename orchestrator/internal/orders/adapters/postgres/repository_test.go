package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/database"
	"github.com/maomauro/policy-sale/orchestrator/migrations"
)

// Estas pruebas necesitan TEST_DATABASE_URL (una base PostgreSQL desechable).
// Cada una trabaja en un esquema propio que se borra al terminar.
func newTestRepo(t *testing.T) (*Repository, *pgxpool.Pool, *crypto.Protector) {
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

func TestCreateWithKey_GuardaLaOrdenCifradaYSuEvento(t *testing.T) {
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

func TestCreateWithKey_MismaClaveMismoCuerpoDevuelveLaMismaOrden(t *testing.T) {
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

func TestCreateWithKey_SolicitudesSimultaneasCreanUnaSolaOrden(t *testing.T) {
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

	quoted, err := repo.Transition(ctx, order, domain.StatusQuoted, "corr-2", []byte(`{"quoteId":"q-1"}`))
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

	_, err := repo.Transition(ctx, order, domain.StatusPaid, "corr-2", nil)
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

	if _, err := repo.Transition(ctx, order, domain.StatusQuoted, "corr-2", nil); err != nil {
		t.Fatal(err)
	}
	// Otro proceso leyó la misma versión 0 y llega tarde.
	_, err := repo.Transition(ctx, order, domain.StatusFailed, "corr-3", nil)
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
