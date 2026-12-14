// Package domain tem as entidades do negócio.
package domain

import "time"

// Order é um pedido. O valor fica em centavos (int64) para não usar float com
// dinheiro, e CreatedAt é sempre UTC, truncado em microssegundos, para o que o
// POST devolve ser igual ao que o banco guarda.
type Order struct {
	ID           string
	CustomerName string
	TotalCents   int64
	CreatedAt    time.Time
}
