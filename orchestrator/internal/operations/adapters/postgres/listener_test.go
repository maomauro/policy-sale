package postgres

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/testdb"
)

type fakePublisher struct {
	changes chan application.OrderChange
	ready   chan struct{} // se señala al quedar suscrito (el listener desconecta a todas al suscribirse)
}

func newFakePublisher() *fakePublisher {
	return &fakePublisher{changes: make(chan application.OrderChange, 32), ready: make(chan struct{}, 8)}
}

func (f *fakePublisher) Publish(c application.OrderChange) { f.changes <- c }
func (f *fakePublisher) DisconnectAll() {
	select {
	case f.ready <- struct{}{}:
	default:
	}
}

func next(t *testing.T, f *fakePublisher, orderID string) application.OrderChange {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case c := <-f.changes:
			// El canal es de toda la base: se ignoran los avisos de otras órdenes.
			if c.OrderID == orderID {
				return c
			}
		case <-deadline:
			t.Fatalf("no llegó el aviso de la orden %s", orderID)
		}
	}
}

func TestListener_AvisaCadaCambioConfirmadoYNingunoRevertido(t *testing.T) {
	pool := testdb.Pool(t)
	pub := newFakePublisher()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		NewListener(pool, pub, slog.New(slog.NewTextHandler(io.Discard, nil))).Run(ctx)
	}()
	select {
	case <-pub.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("el escuchador no quedó suscrito")
	}

	o := seedOrder(t, pool, 900, "CREATED", time.Now().UTC())
	if got := next(t, pub, o.id); got.Status != "CREATED" || got.UpdatedAt.IsZero() {
		t.Fatalf("al crear: %+v", got)
	}

	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'QUOTED' WHERE id = $1`, o.id); err != nil {
		t.Fatal(err)
	}
	if got := next(t, pub, o.id); got.Status != "QUOTED" {
		t.Fatalf("al cotizar: %+v", got)
	}

	// Una transacción revertida no avisa; el siguiente aviso es el del cambio confirmado.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'PAID' WHERE id = $1`, o.id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'FAILED' WHERE id = $1`, o.id); err != nil {
		t.Fatal(err)
	}
	if got := next(t, pub, o.id); got.Status != "FAILED" {
		t.Fatalf("tras el rollback debía llegar FAILED, llegó %+v", got)
	}

	// Escribir el mismo estado no es un cambio y no avisa.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'FAILED', version = version + 1 WHERE id = $1`, o.id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'REFUND_REQUIRED' WHERE id = $1`, o.id); err != nil {
		t.Fatal(err)
	}
	if got := next(t, pub, o.id); got.Status != "REFUND_REQUIRED" {
		t.Fatalf("repetir el estado no debía avisar; llegó %+v", got)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run no terminó al cancelar el contexto")
	}
}
