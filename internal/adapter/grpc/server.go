// Package grpc é o adaptador gRPC. Usa o código gerado em gen/order/v1
// (`make gen`).
package grpc

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	orderv1 "github.com/gabrielangelo0/orders-challenge/gen/order/v1"
	"github.com/gabrielangelo0/orders-challenge/internal/domain"
)

type Lister interface {
	Execute(ctx context.Context) ([]domain.Order, error)
}

type Server struct {
	orderv1.UnimplementedOrderServiceServer
	list Lister
	log  *slog.Logger
}

func NewServer(list Lister, log *slog.Logger) *Server { return &Server{list: list, log: log} }

func (s *Server) ListOrders(ctx context.Context, _ *orderv1.ListOrdersRequest) (*orderv1.ListOrdersResponse, error) {
	orders, err := s.list.Execute(ctx)
	if err != nil {
		s.log.Error("grpc list orders failed", "err", err)
		return nil, status.Error(codes.Internal, "internal error")
	}
	out := make([]*orderv1.Order, 0, len(orders))
	for _, o := range orders {
		out = append(out, &orderv1.Order{
			Id:           o.ID,
			CustomerName: o.CustomerName,
			TotalCents:   o.TotalCents,
			CreatedAt:    o.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return &orderv1.ListOrdersResponse{Orders: out}, nil
}
