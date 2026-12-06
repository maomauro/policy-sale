// Package postgres guarda los operadores de la consola en PostgreSQL.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
)

// Store implementa application.Store sobre la tabla operators.
type Store struct {
	pool *pgxpool.Pool
}

var _ application.Store = (*Store)(nil)

// NewStore crea el almacén.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// FindByUsername busca un operador por su usuario exacto.
func (s *Store) FindByUsername(ctx context.Context, username string) (application.Operator, bool, error) {
	var op application.Operator
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, username, credential_hash FROM operators WHERE username = $1`, username,
	).Scan(&op.ID, &op.Username, &op.CredentialHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Operator{}, false, nil
	}
	if err != nil {
		return application.Operator{}, false, err
	}
	return op, true, nil
}

// Upsert crea el operador o reemplaza su credencial.
func (s *Store) Upsert(ctx context.Context, username, credentialHash string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO operators (username, credential_hash) VALUES ($1, $2)
		 ON CONFLICT (username) DO UPDATE SET credential_hash = EXCLUDED.credential_hash`,
		username, credentialHash)
	return err
}
