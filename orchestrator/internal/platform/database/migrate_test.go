package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/migrations"
)

func TestLoadMigrations_OrdenaEIgnoraOtrosArchivos(t *testing.T) {
	fsys := fstest.MapFS{
		"0010_c.sql": {Data: []byte("SELECT 3;")},
		"0002_b.sql": {Data: []byte("SELECT 2;")},
		"0001_a.sql": {Data: []byte("SELECT 1;")},
		".gitkeep":   {Data: nil},
		"README.md":  {Data: []byte("no es una migración")},
	}
	got, err := loadMigrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"0001", "0002", "0010"}
	if len(got) != len(want) {
		t.Fatalf("se esperaban %d migraciones, hay %d", len(want), len(got))
	}
	for i, v := range want {
		if got[i].Version != v {
			t.Fatalf("posición %d: %s, se esperaba %s", i, got[i].Version, v)
		}
	}
}

func TestLoadMigrations_RechazaNumeroRepetido(t *testing.T) {
	fsys := fstest.MapFS{
		"0001_a.sql": {Data: []byte("SELECT 1;")},
		"0001_b.sql": {Data: []byte("SELECT 2;")},
	}
	if _, err := loadMigrations(fsys); err == nil {
		t.Fatal("se esperaba error por número repetido")
	}
}

func TestLoadMigrations_RechazaNombreInvalido(t *testing.T) {
	fsys := fstest.MapFS{"inicial.sql": {Data: []byte("SELECT 1;")}}
	if _, err := loadMigrations(fsys); err == nil {
		t.Fatal("se esperaba error por nombre sin número")
	}
}

// Prueba de integración: necesita TEST_DATABASE_URL (una base PostgreSQL desechable).
// Trabaja en un esquema propio que borra al terminar.
func TestMigrate_AplicaUnaSolaVez(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL no definida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	schema := "test_" + hex.EncodeToString(suffix)

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	first, err := Migrate(ctx, pool, migrations.FS, log)
	if err != nil {
		t.Fatalf("primer arranque: %v", err)
	}
	if len(first) == 0 {
		t.Fatal("el primer arranque debía aplicar al menos una migración")
	}

	second, err := Migrate(ctx, pool, migrations.FS, log)
	if err != nil {
		t.Fatalf("segundo arranque: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("el segundo arranque no debía aplicar nada, aplicó %v", second)
	}

	var tables int
	err = pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = $1 AND table_name <> 'schema_migrations'`, schema).Scan(&tables)
	if err != nil {
		t.Fatal(err)
	}
	if tables != 11 {
		t.Fatalf("se esperaban 11 tablas del modelo, hay %d", tables)
	}

	var registered int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&registered); err != nil {
		t.Fatal(err)
	}
	if registered != len(first) {
		t.Fatalf("schema_migrations tiene %d filas, se aplicaron %d", registered, len(first))
	}
}
