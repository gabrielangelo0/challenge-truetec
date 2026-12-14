# Listagem de pedidos em Go

Aplicação em Go que expõe REST, gRPC e GraphQL ao mesmo tempo, todos sobre o mesmo caso de uso (`ListOrdersUseCase`), com Postgres.

## Como iniciar

```bash
docker compose up
```

Não precisa instalar Go. O Compose sobe o Postgres, espera ele aceitar conexões (healthcheck), aplica as migrações pendentes e só então inicia a aplicação. Se uma migração falhar, o erro aparece no log e a aplicação não inicia. Rodar de novo com o banco já migrado não apaga os pedidos, que ficam no volume `pgdata`.

| Interface | Endereço |
|-----------|----------|
| REST      | `http://localhost:8080` (`POST /order`, `GET /order`) |
| GraphQL   | `http://localhost:8081/query` (playground em `http://localhost:8081/`) |
| gRPC      | `localhost:50051` (reflection habilitada) |

Os valores padrão estão no `docker-compose.yaml`, então não é preciso configurar nada. Dá para mudar: `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` e, se alguma porta do host já estiver em uso, `REST_PORT`, `GRAPHQL_PORT`, `GRPC_PORT` (ex.: `REST_PORT=18080 docker compose up`). O banco não publica porta no host.

## Versão de Go
Go 1.26 (`go 1.26.0` no `go.mod`; a imagem de build é `golang:1.26-alpine`). Para rodar o projeto não precisa ter Go instalado, porque o build é feito dentro do Docker.

## Arquitetura

```
cmd/api                      composição (wiring) e servidores
internal/domain              entidade Order
internal/usecase             ListOrdersUseCase, CreateOrderUseCase + interfaces (portas)
internal/adapter/rest        HTTP/JSON
internal/adapter/grpc        gRPC
internal/adapter/graphql     GraphQL (gqlgen)
internal/infra/postgres      implementação das portas com pgx
migrations/                  SQL versionado (golang-migrate)
api/order/v1/order.proto     contrato gRPC
```

Escolhas:
- As interfaces `OrderLister` e `OrderSaver` ficam no pacote `usecase`, que é quem as usa, e são pequenas.
- Existe um só caso de uso de listagem. Os três adaptadores apenas traduzem a requisição, chamam `ListOrdersUseCase.Execute` e formatam a resposta. Para mudar a regra de listagem basta editar `internal/usecase/list_orders.go`.
- Falha de leitura não é lista vazia: o erro chega até o adaptador (REST 500, gRPC `Internal`, erro no GraphQL). Lista vazia é sucesso e volta como `[]`.
- Os campos têm o mesmo valor nos três protocolos; ver "Campos do pedido".
- As migrações rodam num serviço separado do Compose, e a app só inicia depois que ele termina com sucesso (`service_completed_successfully`).

### Caminho de uma consulta até o banco
`GET /order` | `ListOrders` (gRPC) | `listOrders` (GraphQL) → adaptador → `ListOrdersUseCase.Execute` → `OrderLister.List` (porta) → `postgres.Repository.List` → `SELECT ... FROM orders` no Postgres.

## Campos do pedido

| Campo | Tipo | Observação |
|-------|------|------------|
| `id` | string (UUID v4) | gerado no servidor |
| `customer_name` (GraphQL: `customerName`) | string | obrigatório |
| `total_cents` (GraphQL: `totalCents`) | int64 | valor em centavos, >= 0 |
| `created_at` (GraphQL: `createdAt`) | string RFC3339 UTC | microssegundos, ex. `2026-12-14T12:00:00.123456Z` |

## Exemplos

REST: use o [`api.http`](api.http) (extensão REST Client do VS Code ou HTTP Client do JetBrains) ou:

```bash
curl -s -X POST localhost:8080/order -H 'Content-Type: application/json' \
  -d '{"customer_name":"Maria Silva","total_cents":15990}'
curl -s localhost:8080/order
```

gRPC, com [grpcurl](https://github.com/fullstorydev/grpcurl) (`brew install grpcurl` ou `go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest`). A *reflection* está ligada, então não precisa passar o `.proto`:

```bash
grpcurl -plaintext localhost:50051 list
grpcurl -plaintext -d '{}' localhost:50051 order.v1.OrderService/ListOrders
```

Sem instalar nada, usando a imagem Docker do grpcurl (no macOS/Windows `host.docker.internal` aponta para a sua máquina):

```bash
docker run --rm fullstorydev/grpcurl -plaintext -d '{}' host.docker.internal:50051 order.v1.OrderService/ListOrders
```

> O contrato está em [`api/order/v1/order.proto`](api/order/v1/order.proto). Em JSON, o protobuf representa `int64` como string: o `grpcurl` mostra `"totalCents": "15990"`, enquanto REST e GraphQL mostram o número `15990`. É o mesmo valor, a diferença é só da serialização JSON do protobuf; um cliente gRPC tipado recebe um `int64`.

GraphQL (operação `ListOrders`), com `curl` ou pelo playground em <http://localhost:8081/> (o endpoint é `/query`):

```bash
curl -s localhost:8081/query -H 'Content-Type: application/json' -d '{
  "operationName": "ListOrders",
  "query": "query ListOrders { listOrders { id customerName totalCents createdAt } }"
}'
```

Para conferir a equivalência, crie dois pedidos pelo [`api.http`](api.http) e compare os `id` devolvidos com a saída dos três comandos acima.

## Testes

```bash
go test ./...
```

Os testes só precisam de Go, sem servidor nem banco. Para rodar sem ter Go instalado: `docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine go test ./...`.

| Pacote | O que prova |
|--------|-------------|
| `internal/usecase` (`TestListOrders_*`) | O caso de uso com um repositório falso: lista vazia, dois pedidos distintos e falha de leitura. |
| `internal/adapter/rest` | Status HTTP (201, 200, 400, 500) e `[]` (nunca `null`) no JSON. |
| `internal/adapter` (`TestParity_*`) | REST, gRPC (bufconn) e GraphQL sobre o mesmo caso de uso devolvem os mesmos ids e valores, e uma falha de leitura nunca vira lista vazia em nenhum deles. |

Como ler a saída: `ok` quer dizer que o pacote passou; `FAIL` mostra o teste que quebrou e a diferença entre o esperado e o obtido. Os três testes que o desafio pede estão em `internal/usecase/list_orders_test.go`:
- `TestListOrders_Empty`: sem pedidos, a resposta é vazia e não há erro.
- `TestListOrders_TwoDistinctOrders`: dois pedidos distintos, cada um aparecendo uma vez.
- `TestListOrders_ReadFailureIsNotEmptyResult`: se o repositório falha, o caso de uso devolve o erro (a causa continua acessível com `errors.Is`) e não uma lista vazia.

Teste de integração opcional com Postgres real (não roda no `go test ./...`; usa a build tag `integration`). Cria e apaga a tabela `orders`, então use um banco descartável:

```bash
docker run -d --rm --name orders-it -e POSTGRES_USER=orders -e POSTGRES_PASSWORD=orders -e POSTGRES_DB=orders -p 55432:5432 postgres:16-alpine
TEST_DATABASE_URL='postgres://orders:orders@localhost:55432/orders?sslmode=disable' go test -tags integration ./internal/infra/postgres/...
docker stop orders-it
```

## Regenerar código (desenvolvimento)
```bash
make tools && make gen   # proto (buf) e GraphQL (gqlgen); o código gerado vai no commit
```

O `buf` é instalado como binário avulso, fora do `go.mod`, porque a versão atual pede um Go mais novo. Os resolvers escritos à mão estão em `internal/adapter/graphql/schema.resolvers.go`; o resto de `generated/` e `model/` é gerado.

## Limitações conhecidas

- **Migração que falhou deixa a base "dirty".** É comportamento do golang-migrate: o `docker compose up` seguinte recusa rodar (`Dirty database version N`) até alguém marcar a versão. Cada arquivo roda como um único comando multi-statement do Postgres, então nada fica aplicado pela metade. Depois de corrigir o arquivo:
  ```bash
  docker compose run --rm migrate -path=/migrations \
    -database='postgres://orders:orders@db:5432/orders?sslmode=disable' force <última versão boa>
  docker compose up
  ```
  Ou `docker compose down -v` para recomeçar do zero (**apaga os pedidos**). Uma alternativa seria um executor de migrações próprio, transacional; troquei isso pela simplicidade de usar uma ferramenta padrão.
- **`totalCents` em gRPC/JSON aparece como string** (serialização JSON do protobuf para `int64`); ver a nota em "Exemplos".
- **`createdAt` é string RFC3339 UTC**, não um escalar `DateTime`, para ser textualmente idêntico nos três protocolos.
- **Sem paginação, autenticação, TLS nem filtros**, conforme o escopo do desafio. A listagem devolve todos os pedidos, ordenados por `created_at, id`; a ordem não faz parte do contrato.
- **A criação de pedidos só existe por REST** (o desafio pede apenas isso); gRPC e GraphQL são de leitura.
- A reflection do gRPC e o playground do GraphQL ficam ligados para facilitar a avaliação; em produção seriam desligados ou protegidos.
