//go:build integration

// Teste de integração opcional, precisa de um Postgres de verdade.
//
//	TEST_DATABASE_URL=postgres://orders:orders@localhost:5432/orders?sslmode=disable \
//	  go test -tags integration ./internal/infra/postgres/...
//
// Ele cria e apaga a tabela orders, então use um banco descartável.
package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
	"github.com/gabrielangelo0/orders-challenge/internal/infra/postgres"
)

func setup(t *testing.T) (*postgres.Repository, func()) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definida")
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	up, err := os.ReadFile("../../../migrations/000001_create_orders.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DROP TABLE IF EXISTS orders"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(up)); err != nil {
		t.Fatal(err)
	}
	return postgres.NewRepository(pool), pool.Close
}

func TestRepository_EmptyIsEmptyNotError(t *testing.T) {
	repo, closeFn := setup(t)
	defer closeFn()

	got, err := repo.List(context.Background())
	if err != nil {
		t.Fatalf("List on empty table: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("want 0 orders, got %d", len(got))
	}
}

func TestRepository_SaveThenListRoundTrip(t *testing.T) {
	repo, closeFn := setup(t)
	defer closeFn()
	ctx := context.Background()

	in := domain.Order{
		ID:           "11111111-1111-4111-8111-111111111111",
		CustomerName: "Maria Silva",
		TotalCents:   15990,
		CreatedAt:    time.Date(2026, 12, 14, 12, 0, 0, 123456000, time.UTC), // microssegundos, como o caso de uso grava
	}
	if err := repo.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err := repo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 order, got %d", len(got))
	}
	if got[0].ID != in.ID || got[0].CustomerName != in.CustomerName ||
		got[0].TotalCents != in.TotalCents || !got[0].CreatedAt.Equal(in.CreatedAt) {
		t.Fatalf("round trip mismatch:\n got  %+v\n want %+v", got[0], in)
	}
}

func TestRepository_ReadFailureIsError(t *testing.T) {
	repo, closeFn := setup(t)
	closeFn() // com o pool fechado a leitura tem que falhar, não devolver vazio

	got, err := repo.List(context.Background())
	if err == nil {
		t.Fatalf("want error from closed pool, got %d orders and nil error", len(got))
	}
}
