package postgres

import (
	"context"
	"testing"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/testdb"
)

func newTestStore(t *testing.T) *Store { return NewStore(testdb.Pool(t)) }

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
