package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
	"github.com/gabrielangelo0/orders-challenge/internal/usecase"
)

type fakeSaver struct {
	saved []domain.Order
	err   error
}

func (f *fakeSaver) Save(_ context.Context, o domain.Order) error {
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, o)
	return nil
}

func newCreate(s usecase.OrderSaver) *usecase.CreateOrderUseCase {
	clock := func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 123456789, time.FixedZone("X", -3*3600)) }
	return usecase.NewCreateOrderUseCase(s, func() string { return "id-1" }, clock)
}

func TestCreateOrder_OK_NormalizesTime(t *testing.T) {
	saver := &fakeSaver{}

	got, err := newCreate(saver).Execute(context.Background(), usecase.CreateOrderInput{CustomerName: "  Maria ", TotalCents: 100})

	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got.ID != "id-1" || got.CustomerName != "Maria" || got.TotalCents != 100 {
		t.Fatalf("pedido inesperado: %+v", got)
	}
	if got.CreatedAt.Location() != time.UTC {
		t.Fatalf("CreatedAt deve estar em UTC, veio %v", got.CreatedAt.Location())
	}
	if got.CreatedAt.Nanosecond()%1000 != 0 {
		t.Fatalf("CreatedAt deve ter precisão de microssegundos, veio %d ns", got.CreatedAt.Nanosecond())
	}
	if len(saver.saved) != 1 || saver.saved[0] != got {
		t.Fatalf("pedido não foi salvo como devolvido: %+v", saver.saved)
	}
}

func TestCreateOrder_Invalid(t *testing.T) {
	cases := map[string]usecase.CreateOrderInput{
		"nome vazio":     {CustomerName: "   ", TotalCents: 10},
		"total negativo": {CustomerName: "Ana", TotalCents: -1},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			saver := &fakeSaver{}
			_, err := newCreate(saver).Execute(context.Background(), in)
			if !errors.Is(err, usecase.ErrInvalidOrder) {
				t.Fatalf("esperava ErrInvalidOrder, veio %v", err)
			}
			if len(saver.saved) != 0 {
				t.Fatal("não deveria salvar pedido inválido")
			}
		})
	}
}

func TestCreateOrder_SaveFailure(t *testing.T) {
	errDB := errors.New("disk full")
	_, err := newCreate(&fakeSaver{err: errDB}).Execute(context.Background(), usecase.CreateOrderInput{CustomerName: "Ana", TotalCents: 1})
	if !errors.Is(err, errDB) {
		t.Fatalf("esperava erro de persistência preservado, veio %v", err)
	}
	if errors.Is(err, usecase.ErrInvalidOrder) {
		t.Fatal("falha de banco não pode virar erro de validação")
	}
}
