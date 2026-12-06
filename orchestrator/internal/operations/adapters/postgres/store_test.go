package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/database"
	"github.com/maomauro/policy-sale/orchestrator/migrations"
)

// Estas pruebas necesitan TEST_DATABASE_URL (una base PostgreSQL desechable).
// Cada una trabaja en un esquema propio que se borra al terminar.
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

func newTestStore(t *testing.T) *Store { return NewStore(newTestPool(t)) }

func TestStore_UpsertCreaYReemplazaLaCredencial(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, found, err := s.FindByUsername(ctx, "ana"); err != nil || found {
		t.Fatalf("antes de sembrar no debe existir: found=%v err=%v", found, err)
	}
	if err := s.Upsert(ctx, "ana", "hash-1"); err != nil {
		t.Fatal(err)
	}
	first, found, err := s.FindByUsername(ctx, "ana")
	if err != nil || !found || first.CredentialHash != "hash-1" || first.ID == "" || first.Username != "ana" {
		t.Fatalf("operador inesperado: %+v found=%v err=%v", first, found, err)
	}

	if err := s.Upsert(ctx, "ana", "hash-2"); err != nil {
		t.Fatal(err)
	}
	second, _, _ := s.FindByUsername(ctx, "ana")
	if second.CredentialHash != "hash-2" || second.ID != first.ID {
		t.Fatalf("debe reemplazar la credencial sin cambiar el id: %+v", second)
	}
}

func TestStore_ElUsuarioSeBuscaExacto(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if err := s.Upsert(ctx, "ana", "h"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := s.FindByUsername(ctx, "ANA"); found {
		t.Fatal("la búsqueda en la base es exacta; la normalización es del servicio")
	}
}
