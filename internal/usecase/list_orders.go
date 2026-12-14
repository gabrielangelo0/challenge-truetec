// Package usecase tem as regras da aplicação. Não sabe nada de HTTP, gRPC,
// GraphQL nem SQL.
package usecase

import (
	"context"
	"fmt"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
)

// OrderLister é a porta de leitura. Fica aqui, no pacote que a usa, e tem só
// o método que o caso de uso precisa.
type OrderLister interface {
	List(ctx context.Context) ([]domain.Order, error)
}

// ListOrdersUseCase é onde fica a regra de listagem. REST, gRPC e GraphQL
// chamam o mesmo caso de uso.
type ListOrdersUseCase struct {
	orders OrderLister
}

func NewListOrdersUseCase(orders OrderLister) *ListOrdersUseCase {
	return &ListOrdersUseCase{orders: orders}
}

// Execute devolve os pedidos. Sem pedidos, devolve um slice vazio (não nil)
// e err nil. Se a leitura falhar, devolve nil e o erro embrulhado com %w;
// falha nunca é tratada como lista vazia.
func (uc *ListOrdersUseCase) Execute(ctx context.Context) ([]domain.Order, error) {
	orders, err := uc.orders.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	if orders == nil {
		orders = []domain.Order{}
	}
	return orders, nil
}
