package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
	"github.com/gabrielangelo0/orders-challenge/internal/usecase"
)

// fakeLister é um OrderLister em memória, para testar sem banco nem servidor.
type fakeLister struct {
	orders []domain.Order
	err    error
}

func (f fakeLister) List(context.Context) ([]domain.Order, error) { return f.orders, f.err }

func TestListOrders_Empty(t *testing.T) {
	// repositório devolvendo nil: o caso de uso tem que trocar por lista vazia
	// (senão o JSON sairia "null")
	uc := usecase.NewListOrdersUseCase(fakeLister{orders: nil})

	got, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatalf("lista vazia não é erro, veio: %v", err)
	}
	if got == nil {
		t.Fatal("esperava slice vazio não nulo, veio nil")
	}
	if len(got) != 0 {
		t.Fatalf("esperava 0 pedidos, vieram %d", len(got))
	}
}

func TestListOrders_TwoDistinctOrders(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	want := []domain.Order{
		{ID: "11111111-1111-4111-8111-111111111111", CustomerName: "Maria", TotalCents: 15990, CreatedAt: now},
		{ID: "22222222-2222-4222-8222-222222222222", CustomerName: "João", TotalCents: 4200, CreatedAt: now},
	}
	uc := usecase.NewListOrdersUseCase(fakeLister{orders: want})

	got, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("esperava 2 pedidos, vieram %d", len(got))
	}
	// a ordem não importa, então confere por ID e uma vez só cada
	seen := map[string]domain.Order{}
	for _, o := range got {
		if _, dup := seen[o.ID]; dup {
			t.Fatalf("pedido %s apareceu mais de uma vez", o.ID)
		}
		seen[o.ID] = o
	}
	for _, w := range want {
		g, ok := seen[w.ID]
		if !ok {
			t.Fatalf("pedido %s ausente", w.ID)
		}
		if g != w {
			t.Fatalf("pedido %s alterado: got %+v want %+v", w.ID, g, w)
		}
	}
}

func TestListOrders_ReadFailureIsNotEmptyResult(t *testing.T) {
	errDB := errors.New("connection refused")
	uc := usecase.NewListOrdersUseCase(fakeLister{err: errDB})

	got, err := uc.Execute(context.Background())

	// o erro tem que chegar, e dar para identificar com errors.Is
	if err == nil {
		t.Fatal("esperava erro de leitura, veio nil (falha engolida como lista vazia)")
	}
	if !errors.Is(err, errDB) {
		t.Fatalf("erro original deveria ser preservado com %%w, veio: %v", err)
	}
	// e o resultado tem que ser nil, não uma lista vazia "de sucesso"
	if got != nil {
		t.Fatalf("em falha o resultado deve ser nil, veio %#v", got)
	}

	// já uma consulta sem resultados não é erro
	_, errEmpty := usecase.NewListOrdersUseCase(fakeLister{orders: []domain.Order{}}).Execute(context.Background())
	if errEmpty != nil {
		t.Fatalf("consulta vazia não pode ser erro, veio: %v", errEmpty)
	}
}
