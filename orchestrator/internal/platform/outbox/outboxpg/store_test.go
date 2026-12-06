package outboxpg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/database"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox"
	"github.com/maomauro/policy-sale/orchestrator/migrations"
)

// Estas pruebas necesitan TEST_DATABASE_URL (una base PostgreSQL desechable).
// Cada una trabaja en un esquema propio que se borra al terminar.
func newPool(t *testing.T) *pgxpool.Pool {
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

// enqueue crea una orden y un mensaje de outbox con el estado y la hora dados.
func enqueue(t *testing.T, pool *pgxpool.Pool, status string, nextAt time.Time, lockedUntil *time.Time) string {
	t.Helper()
	ctx := context.Background()
	var orderID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO orders (vehicle_year, vehicle_type, city_code, correlation_id)
		 VALUES (2020, 'CAR', '11001', 'corr') RETURNING id::text`).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO outbox_messages (order_id, type, payload, status, next_attempt_at, locked_until)
		 VALUES ($1::uuid, 'ISSUE_POLICY', jsonb_build_object('orderId', $1::text), $2, $3, $4) RETURNING id::text`,
		orderID, status, nextAt, lockedUntil).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type row struct {
	Status      string
	Attempts    int
	NextAt      time.Time
	LockedUntil *time.Time
}

func load(t *testing.T, pool *pgxpool.Pool, id string) row {
	t.Helper()
	var r row
	if err := pool.QueryRow(context.Background(),
		`SELECT status, attempts, next_attempt_at, locked_until FROM outbox_messages WHERE id = $1`, id).
		Scan(&r.Status, &r.Attempts, &r.NextAt, &r.LockedUntil); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestClaim_ReclamaLosPendientesQueYaLlegaronYSumaUnIntento(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC().Truncate(time.Millisecond)
	due := enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)
	future := enqueue(t, pool, "PENDING", now.Add(time.Minute), nil)

	msgs, err := store.Claim(context.Background(), now, 30*time.Second, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].ID != due || msgs[0].Attempts != 1 || msgs[0].Type != "ISSUE_POLICY" {
		t.Fatalf("se esperaba solo el vencido con 1 intento: %+v", msgs)
	}
	if string(msgs[0].Payload) == "" || msgs[0].OrderID == "" {
		t.Fatalf("falta el payload o la orden: %+v", msgs[0])
	}

	got := load(t, pool, due)
	if got.Status != "IN_FLIGHT" || got.Attempts != 1 || got.LockedUntil == nil || !got.LockedUntil.Equal(now.Add(30*time.Second)) {
		t.Fatalf("el reclamado debe quedar IN_FLIGHT con su plazo: %+v", got)
	}
	if other := load(t, pool, future); other.Status != "PENDING" || other.Attempts != 0 {
		t.Fatalf("el que aún no toca no debe cambiar: %+v", other)
	}
}

func TestClaim_UnMensajeReclamadoNoSeReclamaMientrasDuraSuPlazo(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC()
	enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)

	if msgs, _ := store.Claim(context.Background(), now, 30*time.Second, 10); len(msgs) != 1 {
		t.Fatalf("reclamó %d", len(msgs))
	}
	if msgs, _ := store.Claim(context.Background(), now.Add(29*time.Second), 30*time.Second, 10); len(msgs) != 0 {
		t.Fatal("dentro del plazo nadie más puede reclamarlo")
	}
}

func TestClaim_SeRetomaUnMensajeCuyoRelaySeCayo(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC().Truncate(time.Millisecond)
	expired := now.Add(-time.Second)
	live := now.Add(time.Minute)
	crashed := enqueue(t, pool, "IN_FLIGHT", now.Add(-time.Hour), &expired)
	working := enqueue(t, pool, "IN_FLIGHT", now.Add(-time.Hour), &live)

	msgs, err := store.Claim(context.Background(), now, 30*time.Second, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].ID != crashed || msgs[0].Attempts != 1 {
		t.Fatalf("solo se retoma el de plazo vencido: %+v", msgs)
	}
	if other := load(t, pool, working); other.Attempts != 0 {
		t.Fatalf("el que sigue en curso no se toca: %+v", other)
	}
}

func TestRC12_DosRelaysNoReclamanElMismoMensaje(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC()
	const total = 60
	for i := 0; i < total; i++ {
		enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)
	}

	var (
		mu     sync.Mutex
		claims = map[string]int{}
		wg     sync.WaitGroup
	)
	for relay := 0; relay < 4; relay++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				msgs, err := store.Claim(context.Background(), now, 30*time.Second, 7)
				if err != nil {
					t.Error(err)
					return
				}
				if len(msgs) == 0 {
					return
				}
				mu.Lock()
				for _, m := range msgs {
					claims[m.ID]++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if len(claims) != total {
		t.Fatalf("se reclamaron %d de %d mensajes", len(claims), total)
	}
	for id, n := range claims {
		if n != 1 {
			t.Fatalf("el mensaje %s lo reclamaron %d relays", id, n)
		}
	}
}

func TestRetry_ProgramaLaHoraYConservaElIntento(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC().Truncate(time.Millisecond)
	id := enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)
	_, _ = store.Claim(context.Background(), now, 30*time.Second, 10)

	at := now.Add(4 * time.Second)
	if err := store.Retry(context.Background(), id, 1, at); err != nil {
		t.Fatal(err)
	}
	got := load(t, pool, id)
	if got.Status != "PENDING" || got.Attempts != 1 || !got.NextAt.Equal(at) || got.LockedUntil != nil {
		t.Fatalf("%+v", got)
	}
	if msgs, _ := store.Claim(context.Background(), now.Add(3*time.Second), time.Second, 10); len(msgs) != 0 {
		t.Fatal("antes de la hora programada no se reclama")
	}
	if msgs, _ := store.Claim(context.Background(), at, time.Second, 10); len(msgs) != 1 || msgs[0].Attempts != 2 {
		t.Fatalf("a la hora programada se reclama como segundo intento: %+v", msgs)
	}
}

func TestDefer_DevuelveElIntentoYNuncaBajaDeCero(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC().Truncate(time.Millisecond)
	id := enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)
	_, _ = store.Claim(context.Background(), now, 30*time.Second, 10)

	if err := store.Defer(context.Background(), id, 1, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := load(t, pool, id); got.Status != "PENDING" || got.Attempts != 0 {
		t.Fatalf("el defer no gasta el intento: %+v", got)
	}
	// Un segundo defer sobre un mensaje que ya no está en curso no cambia nada.
	if err := store.Defer(context.Background(), id, 1, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := load(t, pool, id); got.Attempts != 0 || !got.NextAt.Equal(now.Add(time.Second)) {
		t.Fatalf("%+v", got)
	}
}

func TestRetry_NoPisaAUnMensajeQueYaNoEstaEnCurso(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	now := time.Now().UTC()
	id := enqueue(t, pool, "DONE", now, nil)

	if err := store.Retry(context.Background(), id, 0, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := load(t, pool, id); got.Status != "DONE" {
		t.Fatalf("un mensaje terminado no vuelve a la cola: %+v", got)
	}
}

func TestRelay_ConPostgresUnReintentoQuedaProgramadoYSeRetomaAlLlegarSuHora(t *testing.T) {
	pool := newPool(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	id := enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)

	calls := 0
	schedule := outbox.DefaultSchedule()
	schedule.Rand = func() float64 { return 0.5 } // sin jitter
	relay := outbox.New(outbox.Config{
		Store: New(pool),
		Handlers: map[string]outbox.Handler{"ISSUE_POLICY": func(context.Context, outbox.Message) outbox.Result {
			calls++
			return outbox.Result{Kind: outbox.Retry}
		}},
		Schedule: schedule,
		Now:      func() time.Time { return now },
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	if n, err := relay.Tick(context.Background()); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	got := load(t, pool, id)
	if got.Status != "PENDING" || got.Attempts != 1 || !got.NextAt.Equal(now.Add(time.Second)) {
		t.Fatalf("tras el primer intento espera 1 s: %+v", got)
	}
	if n, _ := relay.Tick(context.Background()); n != 0 || calls != 1 {
		t.Fatalf("antes de su hora no se vuelve a llamar: n=%d calls=%d", n, calls)
	}
}

func TestRC12_UnRelayRezagadoNoDevuelveALaColaUnMensajeQueOtroTieneReclamado(t *testing.T) {
	pool := newPool(t)
	store := New(pool)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	id := enqueue(t, pool, "PENDING", now.Add(-time.Second), nil)

	// El relay A reclama el mensaje (intento 1) y se pasa de su plazo.
	a, _ := store.Claim(ctx, now, 30*time.Second, 10)
	if len(a) != 1 || a[0].Attempts != 1 {
		t.Fatalf("A: %+v", a)
	}
	// El relay B lo reclama de nuevo al vencer el plazo (intento 2).
	later := now.Add(31 * time.Second)
	b, _ := store.Claim(ctx, later, 30*time.Second, 10)
	if len(b) != 1 || b[0].Attempts != 2 {
		t.Fatalf("B: %+v", b)
	}

	// A termina tarde y pide Retry y Defer con su número de intento: no deben pisar a B.
	if err := store.Retry(ctx, id, a[0].Attempts, later.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := store.Defer(ctx, id, a[0].Attempts, later.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	got := load(t, pool, id)
	if got.Status != "IN_FLIGHT" || got.Attempts != 2 || got.LockedUntil == nil {
		t.Fatalf("el reclamo de B debe seguir intacto: %+v", got)
	}
	if msgs, _ := store.Claim(ctx, later.Add(2*time.Second), 30*time.Second, 10); len(msgs) != 0 {
		t.Fatal("un tercer relay no debe poder tomar el mensaje mientras B lo tiene")
	}

	// B sí puede reprogramarlo.
	if err := store.Retry(ctx, id, b[0].Attempts, later.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := load(t, pool, id); got.Status != "PENDING" || got.Attempts != 2 {
		t.Fatalf("%+v", got)
	}
}
