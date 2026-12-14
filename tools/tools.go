//go:build tools

// Fixa no go.mod as ferramentas de geração de código (use `make tools`).
package tools

import (
	_ "github.com/99designs/gqlgen"
	_ "google.golang.org/grpc/cmd/protoc-gen-go-grpc"
	_ "google.golang.org/protobuf/cmd/protoc-gen-go"
)
