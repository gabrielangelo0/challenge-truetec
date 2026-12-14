package rest_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gabrielangelo0/orders-challenge/internal/adapter/rest"
	"github.com/gabrielangelo0/orders-challenge/internal/domain"
	"github.com/gabrielangelo0/orders-challenge/internal/usecase"
)

type listFn func(context.Context) ([]domain.Order, error)

func (f listFn) Execute(ctx context.Context) ([]domain.Order, error) { return f(ctx) }

type createFn func(context.Context, usecase.CreateOrderInput) (domain.Order, error)

func (f createFn) Execute(ctx context.Context, in usecase.CreateOrderInput) (domain.Order, error) {
	return f(ctx, in)
}

func srv(l listFn, c createFn) http.Handler {
	return rest.NewHandler(l, c, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGetOrder_EmptyIsJSONArrayNotNull(t *testing.T) {
	// o caso de uso devolve nil de propósito: o JSON tem que sair "[]"
	h := srv(func(context.Context) ([]domain.Order, error) { return nil, nil }, nil)

	rec := do(h, http.MethodGet, "/order", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("esperava [], veio %s", got)
	}
}

func TestGetOrder_ReadFailureIs500(t *testing.T) {
	h := srv(func(context.Context) ([]domain.Order, error) { return nil, errors.New("db down") }, nil)

	rec := do(h, http.MethodGet, "/order", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, veio %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "db down") {
		t.Fatal("não deve vazar detalhe interno ao cliente")
	}
}

func TestPostOrder_Created201(t *testing.T) {
	created := domain.Order{ID: "abc", CustomerName: "Maria", TotalCents: 15990, CreatedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	h := srv(nil, func(context.Context, usecase.CreateOrderInput) (domain.Order, error) { return created, nil })

	rec := do(h, http.MethodPost, "/order", `{"customer_name":"Maria","total_cents":15990}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, veio %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{`"id":"abc"`, `"customer_name":"Maria"`, `"total_cents":15990`, `"created_at":"2026-12-14T12:00:00Z"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("resposta sem %s: %s", want, body)
		}
	}
}

func TestPostOrder_Errors(t *testing.T) {
	invalid := createFn(func(context.Context, usecase.CreateOrderInput) (domain.Order, error) {
		return domain.Order{}, usecase.ErrInvalidOrder
	})
	boom := createFn(func(context.Context, usecase.CreateOrderInput) (domain.Order, error) {
		return domain.Order{}, errors.New("db down")
	})
	cases := []struct {
		name string
		h    http.Handler
		body string
		want int
	}{
		{"json quebrado", srv(nil, invalid), `{`, http.StatusBadRequest},
		{"campo desconhecido", srv(nil, invalid), `{"foo":1}`, http.StatusBadRequest},
		{"validação", srv(nil, invalid), `{"customer_name":"","total_cents":1}`, http.StatusBadRequest},
		{"falha de persistência", srv(nil, boom), `{"customer_name":"A","total_cents":1}`, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if rec := do(c.h, http.MethodPost, "/order", c.body); rec.Code != c.want {
				t.Fatalf("esperava %d, veio %d", c.want, rec.Code)
			}
		})
	}
}
