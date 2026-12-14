// Package graphql é o adaptador GraphQL (gqlgen). generated/ e model/ são
// gerados com `make gen`; o que é escrito à mão está em schema.resolvers.go.
package graphql

import (
	"context"
	"log/slog"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
)

type Lister interface {
	Execute(ctx context.Context) ([]domain.Order, error)
}

// Resolver guarda as dependências dos resolvers. O gqlgen não sobrescreve este
// arquivo.
type Resolver struct {
	List Lister
	Log  *slog.Logger
}
