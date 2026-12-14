package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
)

// ErrInvalidOrder é devolvido quando os dados do pedido são inválidos.
var ErrInvalidOrder = errors.New("invalid order")

// OrderSaver é a porta de escrita.
type OrderSaver interface {
	Save(ctx context.Context, order domain.Order) error
}

type CreateOrderInput struct {
	CustomerName string
	TotalCents   int64
}

type CreateOrderUseCase struct {
	orders OrderSaver
	newID  func() string
	now    func() time.Time
}

// NewCreateOrderUseCase recebe o gerador de ID e o relógio de fora para dar
// para testar sem depender de UUID aleatório nem da hora real.
func NewCreateOrderUseCase(orders OrderSaver, newID func() string, now func() time.Time) *CreateOrderUseCase {
	return &CreateOrderUseCase{orders: orders, newID: newID, now: now}
}

func (uc *CreateOrderUseCase) Execute(ctx context.Context, in CreateOrderInput) (domain.Order, error) {
	name := strings.TrimSpace(in.CustomerName)
	if name == "" {
		return domain.Order{}, fmt.Errorf("%w: customer_name is required", ErrInvalidOrder)
	}
	if in.TotalCents < 0 {
		return domain.Order{}, fmt.Errorf("%w: total_cents must be >= 0", ErrInvalidOrder)
	}

	order := domain.Order{
		ID:           uc.newID(),
		CustomerName: name,
		TotalCents:   in.TotalCents,
		// o timestamptz do Postgres guarda microssegundos
		CreatedAt: uc.now().UTC().Truncate(time.Microsecond),
	}
	if err := uc.orders.Save(ctx, order); err != nil {
		return domain.Order{}, fmt.Errorf("save order: %w", err)
	}
	return order, nil
}
