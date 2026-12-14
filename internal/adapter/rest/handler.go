// Package rest é o adaptador HTTP/JSON. Traduz requisição -> caso de uso ->
// resposta. Nenhuma regra de negócio aqui.
package rest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gabrielangelo0/orders-challenge/internal/domain"
	"github.com/gabrielangelo0/orders-challenge/internal/usecase"
)

// Interfaces pequenas, declaradas aqui porque é este pacote que as usa.
type Lister interface {
	Execute(ctx context.Context) ([]domain.Order, error)
}

type Creator interface {
	Execute(ctx context.Context, in usecase.CreateOrderInput) (domain.Order, error)
}

type orderDTO struct {
	ID           string `json:"id"`
	CustomerName string `json:"customer_name"`
	TotalCents   int64  `json:"total_cents"`
	CreatedAt    string `json:"created_at"` // RFC3339 em UTC
}

type createRequest struct {
	CustomerName string `json:"customer_name"`
	TotalCents   int64  `json:"total_cents"`
}

func toDTO(o domain.Order) orderDTO {
	return orderDTO{
		ID:           o.ID,
		CustomerName: o.CustomerName,
		TotalCents:   o.TotalCents,
		CreatedAt:    o.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

type handler struct {
	list   Lister
	create Creator
	log    *slog.Logger
}

// NewHandler monta as rotas POST /order, GET /order e GET /healthz.
func NewHandler(list Lister, create Creator, log *slog.Logger) http.Handler {
	h := &handler{list: list, create: create, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /order", h.createOrder)
	mux.HandleFunc("GET /order", h.listOrders)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

func (h *handler) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req createRequest
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	order, err := h.create.Execute(r.Context(), usecase.CreateOrderInput{
		CustomerName: req.CustomerName,
		TotalCents:   req.TotalCents,
	})
	switch {
	case errors.Is(err, usecase.ErrInvalidOrder):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		h.log.Error("create order failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		writeJSON(w, http.StatusCreated, toDTO(order))
	}
}

func (h *handler) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.list.Execute(r.Context())
	if err != nil {
		// erro de leitura não pode virar 200 com lista vazia
		h.log.Error("list orders failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	// com make o JSON sai "[]" e não "null"
	out := make([]orderDTO, 0, len(orders))
	for _, o := range orders {
		out = append(out, toDTO(o))
	}
	writeJSON(w, http.StatusOK, out)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
