package database

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// migrationsLockID es el identificador del bloqueo consultivo (advisory lock)
// que impide que dos réplicas apliquen migraciones al mismo tiempo.
const migrationsLockID int64 = 727274001

type migration struct {
	Version string // por ejemplo "0001"
	Name    string // nombre del archivo
	SQL     string
	number  int
}

// loadMigrations lee los archivos NNNN_descripcion.sql, ignora cualquier otro
// y los devuelve ordenados por número. Rechaza números repetidos.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("migraciones: leer carpeta: %w", err)
	}

	var out []migration
	seen := map[int]string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(name, "_")
		n, convErr := strconv.Atoi(prefix)
		if !ok || convErr != nil {
			return nil, fmt.Errorf("migraciones: %q no cumple el formato NNNN_descripcion.sql", name)
		}
		if other, dup := seen[n]; dup {
			return nil, fmt.Errorf("migraciones: %q y %q tienen el mismo número", other, name)
		}
		seen[n] = name

		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("migraciones: leer %q: %w", name, err)
		}
		out = append(out, migration{Version: prefix, Name: name, SQL: string(body), number: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].number < out[j].number })
	return out, nil
}

// Migrate aplica, en orden y una sola vez cada una, las migraciones de fsys.
// Cada archivo corre dentro de su propia transacción: si falla, no queda a medias.
// Devuelve las versiones que aplicó en esta llamada.
func Migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, log *slog.Logger) ([]string, error) {
	migs, err := loadMigrations(fsys)
	if err != nil {
		return nil, err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("migraciones: obtener conexión: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationsLockID); err != nil {
		return nil, fmt.Errorf("migraciones: tomar el bloqueo: %w", err)
	}
	defer func() {
		// El contexto original puede estar cancelado; el bloqueo se suelta igual.
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationsLockID)
	}()

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    text        PRIMARY KEY,
		name       text        NOT NULL,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return nil, fmt.Errorf("migraciones: crear schema_migrations: %w", err)
	}

	done := map[string]bool{}
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("migraciones: leer aplicadas: %w", err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return nil, fmt.Errorf("migraciones: leer aplicadas: %w", err)
		}
		done[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migraciones: leer aplicadas: %w", err)
	}

	var applied []string
	for _, m := range migs {
		if done[m.Version] {
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return applied, fmt.Errorf("migraciones: iniciar transacción de %s: %w", m.Name, err)
		}
		// Protocolo simple: permite varias sentencias en un mismo archivo.
		if _, err := tx.Exec(ctx, m.SQL, pgx.QueryExecModeSimpleProtocol); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("migraciones: aplicar %s: %w", m.Name, err)
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO schema_migrations (version, name) VALUES ($1, $2)", m.Version, m.Name); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("migraciones: registrar %s: %w", m.Name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, fmt.Errorf("migraciones: confirmar %s: %w", m.Name, err)
		}
		log.Info("migración aplicada", "version", m.Version, "archivo", m.Name)
		applied = append(applied, m.Version)
	}
	return applied, nil
}
