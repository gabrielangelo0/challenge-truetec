// Package adapter_test confere que REST, gRPC e GraphQL, usando o mesmo
// ListOrdersUseCase, devolvem os mesmos pedidos. Não precisa de banco nem de
// porta de rede: usa um repositório em memória, httptest e bufconn.
package adapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	orderv1 "github.com/gabrielangelo0/orders-challenge/gen/order/v1"
	gqladapter "github.com/gabrielangelo0/orders-challenge/internal/adapter/graphql"
	"github.com/gabrielangelo0/orders-challenge/internal/adapter/graphql/generated"
	grpcadapter "github.com/gabrielangelo0/orders-challenge/internal/adapter/grpc"
	"github.com/gabrielangelo0/orders-challenge/internal/adapter/rest"
	"github.com/gabrielangelo0/orders-challenge/internal/domain"
	"github.com/gabrielangelo0/orders-challenge/internal/usecase"
)

// memRepo é um OrderLister e OrderSaver em memória.
type memRepo struct {
	mu      sync.Mutex
	orders  []domain.Order
	listErr error
}

func (m *memRepo) Save(_ context.Context, o domain.Order) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.orders = append(m.orders, o)
	return nil
}

func (m *memRepo) List(_ context.Context) ([]domain.Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listErr != nil {
		return nil, m.listErr
	}
	return append([]domain.Order(nil), m.orders...), nil
}

// view é o formato comum para comparar os três protocolos.
type view struct {
	CustomerName string
	TotalCents   int64
	CreatedAt    string
}

type env struct {
	repo   *memRepo
	rest   http.Handler
	gql    http.Handler
	grpcCl orderv1.OrderServiceClient
}

func newEnv(t *testing.T) *env {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &memRepo{}

	var n int
	newID := func() string { n++; return "00000000-0000-4000-8000-00000000000" + string(rune('0'+n)) }
	now := func() time.Time { return time.Date(2026, 12, 14, 12, 0, n, 123456789, time.UTC) }

	list := usecase.NewListOrdersUseCase(repo)
	create := usecase.NewCreateOrderUseCase(repo, newID, now)

	gql := handler.New(generated.NewExecutableSchema(generated.Config{
		Resolvers: &gqladapter.Resolver{List: list, Log: log},
	}))
	gql.AddTransport(transport.POST{})

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(srv, grpcadapter.NewServer(list, log))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return &env{
		repo:   repo,
		rest:   rest.NewHandler(list, create, log),
		gql:    gql,
		grpcCl: orderv1.NewOrderServiceClient(conn),
	}
}

func (e *env) createREST(t *testing.T, name string, total int64) (id string, v view) {
	t.Helper()
	body := `{"customer_name":"` + name + `","total_cents":` + strconv.FormatInt(total, 10) + `}`
	rec := httptest.NewRecorder()
	e.rest.ServeHTTP(rec, httptest.NewRequest("POST", "/order", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /order = %d, want 201: %s", rec.Code, rec.Body)
	}
	var o struct {
		ID           string `json:"id"`
		CustomerName string `json:"customer_name"`
		TotalCents   int64  `json:"total_cents"`
		CreatedAt    string `json:"created_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil {
		t.Fatal(err)
	}
	return o.ID, view{o.CustomerName, o.TotalCents, o.CreatedAt}
}

func (e *env) listREST(t *testing.T) map[string]view {
	t.Helper()
	rec := httptest.NewRecorder()
	e.rest.ServeHTTP(rec, httptest.NewRequest("GET", "/order", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /order = %d, want 200", rec.Code)
	}
	var list []struct {
		ID           string `json:"id"`
		CustomerName string `json:"customer_name"`
		TotalCents   int64  `json:"total_cents"`
		CreatedAt    string `json:"created_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("REST body is not a JSON array: %v (%s)", err, rec.Body)
	}
	return index(t, len(list), func(i int) (string, view) {
		return list[i].ID, view{list[i].CustomerName, list[i].TotalCents, list[i].CreatedAt}
	})
}

func (e *env) listGRPC(t *testing.T) map[string]view {
	t.Helper()
	resp, err := e.grpcCl.ListOrders(context.Background(), &orderv1.ListOrdersRequest{})
	if err != nil {
		t.Fatalf("gRPC ListOrders: %v", err)
	}
	os := resp.GetOrders()
	return index(t, len(os), func(i int) (string, view) {
		return os[i].GetId(), view{os[i].GetCustomerName(), os[i].GetTotalCents(), os[i].GetCreatedAt()}
	})
}

const gqlQuery = `{"operationName":"ListOrders","query":"query ListOrders { listOrders { id customerName totalCents createdAt } }"}`

func (e *env) gqlRaw(t *testing.T) (resp struct {
	Data struct {
		ListOrders []struct {
			ID           string `json:"id"`
			CustomerName string `json:"customerName"`
			TotalCents   int64  `json:"totalCents"`
			CreatedAt    string `json:"createdAt"`
		} `json:"listOrders"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}) {
	t.Helper()
	req := httptest.NewRequest("POST", "/query", strings.NewReader(gqlQuery))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.gql.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("GraphQL body: %v (%s)", err, rec.Body)
	}
	return resp
}

func (e *env) listGraphQL(t *testing.T) map[string]view {
	t.Helper()
	resp := e.gqlRaw(t)
	if len(resp.Errors) > 0 {
		t.Fatalf("GraphQL errors: %+v", resp.Errors)
	}
	l := resp.Data.ListOrders
	return index(t, len(l), func(i int) (string, view) {
		return l[i].ID, view{l[i].CustomerName, l[i].TotalCents, l[i].CreatedAt}
	})
}

// index monta o mapa id -> view e falha se um id se repetir.
func index(t *testing.T, n int, at func(int) (string, view)) map[string]view {
	t.Helper()
	m := make(map[string]view, n)
	for i := range n {
		id, v := at(i)
		if _, dup := m[id]; dup {
			t.Fatalf("id %q apareceu mais de uma vez", id)
		}
		m[id] = v
	}
	return m
}

func TestParity_EmptyDatabase(t *testing.T) {
	e := newEnv(t)
	for name, got := range map[string]map[string]view{
		"rest": e.listREST(t), "grpc": e.listGRPC(t), "graphql": e.listGraphQL(t),
	} {
		if len(got) != 0 {
			t.Errorf("%s: want empty, got %v", name, got)
		}
	}
}

func TestParity_SameOrdersInAllProtocols(t *testing.T) {
	e := newEnv(t)
	idA, vA := e.createREST(t, "Maria Silva", 15990)
	idB, vB := e.createREST(t, "João Souza", 4200)
	if idA == idB {
		t.Fatal("os dois pedidos criados têm o mesmo id")
	}
	want := map[string]view{idA: vA, idB: vB}

	for name, got := range map[string]map[string]view{
		"rest": e.listREST(t), "grpc": e.listGRPC(t), "graphql": e.listGraphQL(t),
	} {
		if len(got) != len(want) {
			t.Errorf("%s: want %d orders, got %d", name, len(want), len(got))
		}
		for id, w := range want {
			if got[id] != w {
				t.Errorf("%s: order %s = %+v, want %+v", name, id, got[id], w)
			}
		}
	}
}

func TestParity_ReadFailureIsNotEmptyInAnyProtocol(t *testing.T) {
	e := newEnv(t)
	e.repo.listErr = errors.New("db down")

	rec := httptest.NewRecorder()
	e.rest.ServeHTTP(rec, httptest.NewRequest("GET", "/order", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("rest: status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "db down") {
		t.Errorf("rest vazou erro interno: %s", rec.Body)
	}

	_, err := e.grpcCl.ListOrders(context.Background(), &orderv1.ListOrdersRequest{})
	if status.Code(err) != codes.Internal {
		t.Errorf("grpc: code = %v, want Internal (err=%v)", status.Code(err), err)
	}
	if err != nil && strings.Contains(err.Error(), "db down") {
		t.Errorf("grpc vazou erro interno: %v", err)
	}

	resp := e.gqlRaw(t)
	if len(resp.Errors) == 0 {
		t.Error("graphql: esperava erro, veio resposta sem errors")
	}
	for _, ge := range resp.Errors {
		if strings.Contains(ge.Message, "db down") {
			t.Errorf("graphql vazou erro interno: %s", ge.Message)
		}
	}
}
