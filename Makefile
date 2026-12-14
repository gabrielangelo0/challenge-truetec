.PHONY: tools gen tidy test up down reset

# instala as ferramentas de geração (versões fixadas em tools/tools.go)
tools:
	# o buf fica fora do go.mod porque pede um Go mais novo
	cd /tmp && go install github.com/bufbuild/buf/cmd/buf@v1.76.0
	go install google.golang.org/protobuf/cmd/protoc-gen-go
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc
	go install github.com/99designs/gqlgen

# gera gen/ (proto) e internal/adapter/graphql/{generated,model}; o resultado vai no commit
gen:
	buf generate
	gqlgen generate

tidy:
	go mod tidy

test:
	go test -race -count=1 ./...

up:
	docker compose up --build

down:
	docker compose down

# apaga também o volume do banco, ou seja, os pedidos
reset:
	docker compose down -v
