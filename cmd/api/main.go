// Command api sobe REST, gRPC e GraphQL ao mesmo tempo, todos chamando os
// mesmos casos de uso.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	orderv1 "github.com/gabrielangelo0/orders-challenge/gen/order/v1"
	gqladapter "github.com/gabrielangelo0/orders-challenge/internal/adapter/graphql"
	"github.com/gabrielangelo0/orders-challenge/internal/adapter/graphql/generated"
	grpcadapter "github.com/gabrielangelo0/orders-challenge/internal/adapter/grpc"
	"github.com/gabrielangelo0/orders-challenge/internal/adapter/rest"
	"github.com/gabrielangelo0/orders-challenge/internal/infra"
	"github.com/gabrielangelo0/orders-challenge/internal/infra/postgres"
	"github.com/gabrielangelo0/orders-challenge/internal/usecase"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := loadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// liga infra, casos de uso e adaptadores
	repo := postgres.NewRepository(pool)
	listOrders := usecase.NewListOrdersUseCase(repo)
	createOrder := usecase.NewCreateOrderUseCase(repo, infra.NewUUID, time.Now)

	// REST
	restSrv := &http.Server{
		Addr:              cfg.RESTAddr,
		Handler:           rest.NewHandler(listOrders, createOrder, log),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// GraphQL
	gql := handler.New(generated.NewExecutableSchema(generated.Config{
		Resolvers: &gqladapter.Resolver{List: listOrders, Log: log},
	}))
	gql.AddTransport(transport.POST{})
	gql.AddTransport(transport.GET{})
	gql.Use(extension.Introspection{})
	gqlMux := http.NewServeMux()
	gqlMux.Handle("/query", gql)
	gqlMux.Handle("/", playground.Handler("Orders GraphQL", "/query"))
	gqlSrv := &http.Server{Addr: cfg.GraphQLAddr, Handler: gqlMux, ReadHeaderTimeout: 5 * time.Second}

	// gRPC, com reflection para o grpcurl achar o serviço sem o .proto
	grpcSrv := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(grpcSrv, grpcadapter.NewServer(listOrders, log))
	reflection.Register(grpcSrv)
	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return err
	}

	errCh := make(chan error, 3)
	go func() {
		log.Info("rest listening", "addr", cfg.RESTAddr)
		errCh <- ignoreClosed(restSrv.ListenAndServe())
	}()
	go func() {
		log.Info("graphql listening", "addr", cfg.GraphQLAddr)
		errCh <- ignoreClosed(gqlSrv.ListenAndServe())
	}()
	go func() { log.Info("grpc listening", "addr", cfg.GRPCAddr); errCh <- grpcSrv.Serve(lis) }()

	select {
	case <-ctx.Done():
		log.Info("shutting down")
	case err := <-errCh:
		if err != nil {
			log.Error("server failed", "err", err)
		}
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = restSrv.Shutdown(shutdownCtx)
	_ = gqlSrv.Shutdown(shutdownCtx)
	grpcSrv.GracefulStop()
	return nil
}

func ignoreClosed(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
