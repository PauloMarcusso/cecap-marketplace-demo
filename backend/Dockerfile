# Use a mesma versão do `go` declarada no go.mod
ARG GO_VERSION=1.27
FROM golang:${GO_VERSION}-alpine AS builder
WORKDIR /app
COPY . .
# Os caches do Go (módulos e compilação) ficam em volumes do BuildKit, que sobrevivem entre
# builds: sem eles, qualquer mudança no código baixa e recompila o AWS SDK, o gin etc. do
# zero (mais de 1 minuto). Por isso não há um `go mod download` separado: ele só gravaria
# no volume, e a camada dele ficaria vazia.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -o seed ./cmd/seed

FROM alpine:3.25
RUN apk --no-cache add ca-certificates tzdata \
 && addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=builder --chown=app:app /app/server /app/seed ./
# Sem privilégios: um RCE num handler não ganha root no sistema de arquivos do contêiner.
USER app
EXPOSE 8080
CMD ["./server"]
