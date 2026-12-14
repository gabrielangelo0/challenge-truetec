package main

import "os"

// Os valores padrão servem para rodar com `docker compose up` sem configurar nada.
type config struct {
	DatabaseURL string
	RESTAddr    string
	GraphQLAddr string
	GRPCAddr    string
}

func loadConfig() config {
	return config{
		DatabaseURL: env("DATABASE_URL", "postgres://orders:orders@db:5432/orders?sslmode=disable"),
		RESTAddr:    env("REST_ADDR", ":8080"),
		GraphQLAddr: env("GRAPHQL_ADDR", ":8081"),
		GRPCAddr:    env("GRPC_ADDR", ":50051"),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
