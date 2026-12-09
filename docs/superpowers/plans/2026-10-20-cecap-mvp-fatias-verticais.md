# Cecap Marketplace MVP — Plano de Implementação (fatias verticais)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Construir o MVP do Cecap Marketplace — PWA onde moradores do Cecap anunciam e navegam classificados (venda, desapego, serviço, procuro), com verificação por boleto e controle de visibilidade de contato.

**Architecture:** Monorepo com `backend/` (API REST em Go + PostgreSQL) e `frontend/` (React PWA). O plano é organizado em **fatias verticais**: cada task entrega algo que roda e pode ser testado de ponta a ponta (banco → API → tela), do mais simples para o mais complexo. Dependências externas (S3, SMTP, jobs agendados) entram por último, cada uma com um substituto local no `docker-compose` (MinIO, Mailpit). Services dependem de **interfaces pequenas** (declaradas em `internal/service/ports.go`), o que permite testar regras de negócio e rotas HTTP com stores em memória, sem banco.

**Tech Stack:** Go 1.23+, Gin, pgx/v5, golang-jwt/jwt/v5, golang-migrate (fonte `iofs` + `go:embed`), bcrypt, aws-sdk-go-v2, testify | React 18, Vite, TypeScript, React Router v6, Zustand, Axios, Tailwind CSS v3, Vitest, jsdom, Testing Library, MSW v2 | Docker Compose (Postgres 16, MinIO, Mailpit)

**Spec:** `docs/superpowers/specs/2026-07-31-cecap-marketplace-design.md`

**Substitui:** `docs/superpowers/plans/2026-07-31-cecap-mvp.md` (mantido para referência; o código foi reaproveitado e corrigido aqui).

## Global Constraints

- Go module: `example.com/cecap-marketplace`
- PostgreSQL 15+ (o compose usa 16)
- JWT: access token 15 min, refresh token 7 dias; tokens carregam `typ` = `access` | `refresh` e só são aceitos no papel certo
- Listing expiry: 30 dias a partir da criação (ou da renovação)
- E-mail de aviso: 3 dias antes de expirar, uma única vez por ciclo
- Máximo de fotos por anúncio: 6
- Compressão de imagem: frontend comprime para < 1 MB antes do upload; backend recusa foto > 2 MB
- Upload de boleto: PDF ou JPEG/PNG, máx 10 MB — tipo detectado pelo conteúdo, não pelo header do cliente
- Boleto é **privado**: guardado por chave no bucket; admin acessa só por URL pré-assinada (15 min)
- ViaCEP: `https://viacep.com.br/ws/{cep}/json/`
- `contact_visibility`: `public` | `registered_only` — vale para **todas** as rotas que devolvem anúncios
- Admin identificado por `is_admin = true` na tabela `users`
- HTTP com Gin: `gin.New()` + `gin.Logger()` + `gin.Recovery()`; handlers `func(c *gin.Context)`; parâmetros de rota `:id`; `GIN_MODE=release` em produção, `gin.TestMode` nos testes
- JSON da API sempre em `snake_case`; os tipos TypeScript do frontend usam os mesmos nomes
- Erros da API: `{"error": "<mensagem em português>"}` e, em erros de validação, também `"field"`
- Copy do badge: "Verificação em andamento"

## Review Focus

Cinco situações que o spec implica, mas que o plano original não testava — cada uma tem teste na task indicada:

1. **Visitante anônimo vê contato `registered_only` pela listagem do feed** (não só pelo detalhe) → esperado: telefone/WhatsApp omitidos. Testes na Task 3 (`TestFeed_HidesRegisteredOnlyContactForAnonymous`, `TestListingRoutes_FeedRedactsContact`).
2. **Refresh token usado como access token** (ou vice-versa) → esperado: 401. Testes na Task 2 (`TestValidateAccessToken_RejectsRefreshToken`, `TestRefresh_RejectsAccessToken`, `TestAuthRoutes_MeRejectsRefreshToken`).
3. **Anúncio já expirado precisa ser renovável em 1 clique** → esperado: volta a `active` com +30 dias. Testes na Task 3 (`TestRenew_ExpiredBecomesActive`) e Task 6 (`MyListingsPage` mostra "Renovar" para expirado).
4. **Boleto acessível por URL pública** → esperado: só a chave é guardada e o admin recebe URL pré-assinada. Teste na Task 8 (`TestListPending_ReturnsPresignedURL`, `TestSubmit_StoresDocumentPrivately`).
5. **Cadastro com e-mail já existente** → esperado: 409 com "e-mail já cadastrado", mostrado na tela. Testes na Task 2 (`TestRegister_DuplicateEmail`, `TestAuthRoutes_RegisterDuplicate409`) e Task 5 (`RegisterPage` mostra a mensagem).

## Mudanças em relação ao plano original

| # | Problema no plano original | Correção aqui |
|---|---|---|
| 1 | Migrations com `-- +migrate Up` (formato do sql-migrate); o golang-migrate exige `NNN_nome.up.sql` / `.down.sql`. Caminho `file://internal/...` relativo quebrava nos testes e no Docker | Arquivos `.up.sql`/`.down.sql` embutidos com `go:embed` (Task 1) |
| 2 | Testes de integração rodavam contra banco sem schema | `testutil.Pool` aplica as migrations uma vez por processo (Task 1) |
| 3 | `ListingRepo.Update` não gravava `expires_at` → "renovar" não renovava | `Update` grava todos os campos mutáveis; teste cobre (Task 3) |
| 4 | Feed (`GET /listings`) devolvia contato de anúncios `registered_only` | Redação aplicada no feed e no detalhe (Task 3) |
| 5 | Rota `/auth/refresh` inexistente; refresh token valia como access; sem `WithValidMethods` | `Refresh`, claim `typ`, método HS256 fixo (Task 2) |
| 6 | Backend em snake_case, frontend lia camelCase → contato, status e badge nunca apareciam | Tipos TS em snake_case (Task 4) |
| 7 | "Meus anúncios" usava `?userId=` (ignorado) → listava anúncios de todos; expirado sem "Renovar" | `GET /me/listings` com todos os status (Tasks 3 e 6) |
| 8 | Badge "verificação pendente" nunca aparecia | Anúncio traz `owner_verification_status` via JOIN (Tasks 3 e 4) |
| 9 | Preço obrigatório em venda e limite de 6 fotos só no frontend | Validados no service (Tasks 3 e 7) |
| 10 | E-mail de expiração nunca era enviado (loop vazio) | `RunExpiryJob` envia e marca `expiry_notified_at` (Task 9) |
| 11 | Remoção pelo admin sem motivo e sem e-mail ao anunciante | `AdminRemove` exige motivo e notifica (Task 9) |
| 12 | Boleto com URL pública do S3 | Chave privada + URL pré-assinada (Task 8) |
| 13 | URL do S3 fixa em `amazonaws.com` mesmo com endpoint customizado; `PutObject` com stream não-seekable falha em HTTP | `S3_PUBLIC_URL` configurável; corpo lido em memória (Task 7) |
| 14 | `config.Load()` exigia credenciais S3 para subir o `/health` | S3 e SMTP opcionais; sem eles, upload responde 503 e e-mail vai para o log (Tasks 1, 7, 8) |
| 15 | Faltava `jsdom`; `npx tailwindcss init -p` não funciona no Tailwind v4 | `jsdom` instalado; Tailwind fixado em v3 (Task 4) |
| 16 | Erros de compilação: imports faltando (`fmt`, `strings`, `domain`, `uuid`, `pgxpool`) | Código revisado |
| 17 | E-mail duplicado → 500 genérico | 409 `ErrEmailTaken` (Task 2) |
| 18 | Sem tela para reenviar boleto após rejeição | `AccountPage` em `/account` (Task 8) |
| 19 | Nenhum teste de handler/rota; nenhum teste das regras de anúncio | Testes de rota com `httptest` + stores em memória em todas as tasks de backend |

---

## File Structure

### Raiz

```
docker-compose.yml                       -- Postgres (T1), MinIO (T7), Mailpit (T8)
docker/postgres-init.sql                 -- cria o banco cecap_test
README.md                                -- como rodar tudo (T10)
```

### Backend (`backend/`)

```
backend/
  cmd/api/main.go                        -- bootstrap: config, DB, migrations, stores, services, router, job
  internal/
    config/config.go                     -- env vars; só DATABASE_URL e JWT_SECRET são obrigatórias
    database/
      postgres.go                        -- NewPool
      migrate.go                         -- RunMigrations com go:embed
      migrations/                        -- 000001..000004 *.up.sql / *.down.sql
    domain/                              -- structs e enums (condominium, user, listing, verification)
    repository/                          -- implementações Postgres das interfaces de service
      errors.go                          -- ErrNotFound, ErrDuplicate, ErrInvalidReference, mapPgError
    service/
      ports.go                           -- interfaces UserStore, ListingStore, VerificationStore, FileStore, Notifier
      errors.go                          -- erros de negócio + ValidationError
      auth_service.go, listing_service.go, verification_service.go, upload.go
      memstore/                          -- implementações em memória das interfaces (usadas nos testes)
    middleware/auth.go                   -- RequireAuth, OptionalAuth, RequireAdmin
    handler/                             -- HTTP handlers + respond.go (JSON e mapeamento de erros)
    router/router.go                     -- rotas Gin
    router/*_test.go                     -- testes de rota (httptest + memstore, sem banco)
    storage/s3.go                        -- FileStore sobre S3/MinIO
    email/email.go                       -- Notifier via SMTP (ou log)
    testutil/testutil.go                 -- Pool de teste + seeds via SQL
  scripts/seed-dev.sh                    -- popula anúncios de exemplo pela API (T4)
  .env.example
  Dockerfile                             -- (T10)
```

### Frontend (`frontend/`)

```
frontend/src/
  main.tsx, App.tsx, index.css
  api/          client.ts, types.ts, auth.ts, listings.ts, condominiums.ts, viacep.ts, verifications.ts, admin.ts
  store/        authStore.ts
  lib/          format.ts, apiError.ts, validateListing.ts, imageCompressor.ts, retry.ts
  hooks/        useCEP.ts
  components/   Layout, RequireAuth, ListingCard, VerificationBadge, ContactSection, AddressForm,
                ListingForm, ImageUploader, DocumentUploader, admin/VerificationQueue, admin/ListingModeration
  pages/        HomePage, ListingDetailPage, LoginPage, RegisterPage, CreateListingPage,
                MyListingsPage, AccountPage, AdminPage
  test/         setup.ts, server.ts, fixtures.ts, render.tsx
frontend/public/ manifest.json, sw.js, icon-192.png, icon-512.png
```

### Ordem das fatias

| Task | Entrega | Como verificar |
|---|---|---|
| 1 | Infra local + scaffold + `/health` e `/condominiums` | `curl` + `go test` |
| 2 | Auth (cadastro, login, refresh, `/me`) | `curl` + `go test` |
| 3 | Anúncios sem fotos (CRUD, regras, renovação) | `curl` + `go test` |
| 4 | Frontend: vitrine pública (feed + detalhe) | navegador com backend real + `npm test` |
| 5 | Frontend: login, cadastro com CEP, sessão com refresh | navegador + `npm test` |
| 6 | Frontend: anunciar e gerenciar anúncios | navegador + `npm test` |
| 7 | Fotos (MinIO/S3 + compressão) | upload real local |
| 8 | Verificação por boleto + painel admin + e-mails | Mailpit mostra os e-mails |
| 9 | Moderação de anúncios + expiração + aviso por e-mail | `go test` com relógio falso + Mailpit |
| 10 | PWA + Dockerfile + README + roteiro E2E manual | build de produção + checklist |

### Como rodar os testes (vale para todas as tasks)

```bash
docker compose up -d postgres
cd backend
export TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable"
go test ./...                 # sem TEST_DATABASE_URL, os testes de repository são pulados (t.Skip)
```

```bash
cd frontend && npm test -- --run
```

---
## Task 1: Infra local + scaffold do backend + condomínios de ponta a ponta

Primeira fatia: Postgres no Docker, módulo Go, config, migrations embutidas, o repositório mais simples (condomínios, só leitura, com seed) e **já com router e `main.go`**, para que exista um endpoint de verdade desde o primeiro commit.

**Files:**
- Create: `docker-compose.yml`, `docker/postgres-init.sql`, `.gitignore`
- Create: `backend/go.mod`, `backend/.env.example`
- Create: `backend/internal/config/config.go`, `backend/internal/config/config_test.go`
- Create: `backend/internal/database/postgres.go`, `backend/internal/database/migrate.go`
- Create: `backend/internal/database/migrations/000001_create_condominiums.up.sql` / `.down.sql`
- Create: `backend/internal/domain/condominium.go`
- Create: `backend/internal/repository/errors.go`, `backend/internal/repository/condominium_repo.go`, `backend/internal/repository/condominium_repo_test.go`
- Create: `backend/internal/testutil/testutil.go`
- Create: `backend/internal/service/memstore/condominiums.go`
- Create: `backend/internal/handler/respond.go`, `backend/internal/handler/condominium_handler.go`
- Create: `backend/internal/router/router.go`, `backend/internal/router/api_test.go`, `backend/internal/router/condominium_test.go`
- Create: `backend/cmd/api/main.go`

**Interfaces:**
- Produces:
  - `config.Load() config.Config`; `(config.Config).S3Enabled() bool`
  - `database.NewPool(url string) (*pgxpool.Pool, error)`; `database.RunMigrations(url string) error`
  - `repository.ErrNotFound`, `repository.ErrDuplicate`, `repository.ErrInvalidReference`, `mapPgError(err) error` (interno)
  - `repository.NewCondominiumRepo(*pgxpool.Pool) *CondominiumRepo` com `List(ctx) ([]domain.Condominium, error)`
  - `testutil.Pool(t) *pgxpool.Pool`
  - `memstore.NewCondominiums(names ...string) *memstore.Condominiums`
  - `handler.CondominiumLister` (interface `List(ctx) ([]domain.Condominium, error)`)
  - `handler.writeError(c, status, msg)`, `handler.bindJSON(c, dst) bool` (internos ao pacote)
  - `router.Deps{Condos handler.CondominiumLister}`; `router.New(router.Deps) *gin.Engine` (`*gin.Engine` implementa `http.Handler`)
  - Teste: `newTestAPI(t) *testAPI`, `(*testAPI).do(t, method, path, body, token) *httptest.ResponseRecorder`, `decodeBody[T](t, rec) T`

- [ ] **Step 1: Infra local**

`docker-compose.yml` (na raiz do repositório):
```yaml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: cecap
      POSTGRES_PASSWORD: cecap
      POSTGRES_DB: cecap
    ports: ["5432:5432"]
    volumes:
      - pgdata:/var/lib/postgresql/data
      - ./docker/postgres-init.sql:/docker-entrypoint-initdb.d/01-test-db.sql:ro

volumes:
  pgdata:
```

`docker/postgres-init.sql`:
```sql
CREATE DATABASE cecap_test;
```

`.gitignore`:
```
.env
node_modules/
dist/
.DS_Store
```

```bash
git init && docker compose up -d postgres
```

Expected: `docker compose ps` mostra `postgres` como `running`.

- [ ] **Step 2: Inicializar módulo Go**

```bash
mkdir -p backend && cd backend
go mod init example.com/cecap-marketplace
go get github.com/gin-gonic/gin github.com/jackc/pgx/v5 github.com/google/uuid \
  github.com/golang-migrate/migrate/v4 github.com/golang-migrate/migrate/v4/database/postgres \
  github.com/golang-migrate/migrate/v4/source/iofs github.com/stretchr/testify
```

(As demais dependências entram nas tasks que as usam; rode `go mod tidy` ao fim de cada task.)

- [ ] **Step 3: Escrever o teste de config**

`internal/config/config_test.go`:
```go
package config_test

import (
    "testing"

    "example.com/cecap-marketplace/internal/config"
    "github.com/stretchr/testify/assert"
)

const secret = "0123456789abcdef0123456789abcdef"

func TestLoad_WorksWithoutS3AndSMTP(t *testing.T) {
    t.Setenv("DATABASE_URL", "postgres://x")
    t.Setenv("JWT_SECRET", secret)
    cfg := config.Load()
    assert.Equal(t, "8080", cfg.Port)
    assert.False(t, cfg.S3Enabled())
    assert.Equal(t, "", cfg.SMTPHost)
}

func TestLoad_PanicsWithoutDatabaseURL(t *testing.T) {
    t.Setenv("DATABASE_URL", "")
    t.Setenv("JWT_SECRET", secret)
    assert.Panics(t, func() { config.Load() })
}

func TestLoad_PanicsWithShortJWTSecret(t *testing.T) {
    t.Setenv("DATABASE_URL", "postgres://x")
    t.Setenv("JWT_SECRET", "curto")
    assert.Panics(t, func() { config.Load() })
}
```

- [ ] **Step 4: Rodar para confirmar FAIL**

```bash
go test ./internal/config/...
```

Expected: FAIL — pacote `config` não existe.

- [ ] **Step 5: Implementar `internal/config/config.go`**

```go
package config

import "os"

type Config struct {
    DatabaseURL string
    JWTSecret   string
    Port        string
    AppURL      string // usado em links de e-mail

    // S3/MinIO — opcional até a Task 7. Sem S3_BUCKET, uploads respondem 503.
    S3Bucket    string
    S3Region    string
    S3Endpoint  string // ex.: http://localhost:9000 (MinIO)
    S3PublicURL string // base pública dos objetos, ex.: http://localhost:9000/cecap-uploads
    AWSKeyID    string
    AWSSecret   string

    // SMTP — opcional. Sem SMTP_HOST, e-mails são impressos no log.
    SMTPHost  string
    SMTPPort  string
    SMTPUser  string
    SMTPPass  string
    FromEmail string
}

func Load() Config {
    cfg := Config{
        DatabaseURL: mustGetenv("DATABASE_URL"),
        JWTSecret:   mustGetenv("JWT_SECRET"),
        Port:        getenv("PORT", "8080"),
        AppURL:      getenv("APP_URL", "http://localhost:5173"),
        S3Bucket:    getenv("S3_BUCKET", ""),
        S3Region:    getenv("S3_REGION", "us-east-1"),
        S3Endpoint:  getenv("S3_ENDPOINT", ""),
        S3PublicURL: getenv("S3_PUBLIC_URL", ""),
        AWSKeyID:    getenv("AWS_ACCESS_KEY_ID", ""),
        AWSSecret:   getenv("AWS_SECRET_ACCESS_KEY", ""),
        SMTPHost:    getenv("SMTP_HOST", ""),
        SMTPPort:    getenv("SMTP_PORT", "587"),
        SMTPUser:    getenv("SMTP_USER", ""),
        SMTPPass:    getenv("SMTP_PASS", ""),
        FromEmail:   getenv("FROM_EMAIL", "noreply@cecap.example"),
    }
    if len(cfg.JWTSecret) < 32 {
        panic("JWT_SECRET precisa ter ao menos 32 caracteres")
    }
    return cfg
}

func (c Config) S3Enabled() bool { return c.S3Bucket != "" }

func mustGetenv(key string) string {
    v := os.Getenv(key)
    if v == "" {
        panic("env var obrigatória não definida: " + key)
    }
    return v
}

func getenv(key, def string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return def
}
```

- [ ] **Step 6: Rodar config test**

```bash
go test ./internal/config/...
```

Expected: PASS (3 testes).

- [ ] **Step 7: Database pool, migrator embutido e primeira migration**

`internal/database/postgres.go`:
```go
package database

import (
    "context"

    "github.com/jackc/pgx/v5/pgxpool"
)

func NewPool(databaseURL string) (*pgxpool.Pool, error) {
    return pgxpool.New(context.Background(), databaseURL)
}
```

`internal/database/migrate.go`:
```go
package database

import (
    "embed"
    "errors"

    "github.com/golang-migrate/migrate/v4"
    _ "github.com/golang-migrate/migrate/v4/database/postgres"
    "github.com/golang-migrate/migrate/v4/source/iofs"
)

// As migrations vão dentro do binário: funcionam igual em `go run`, nos testes
// (qualquer diretório de trabalho) e na imagem Docker.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

func RunMigrations(databaseURL string) error {
    src, err := iofs.New(migrationsFS, "migrations")
    if err != nil {
        return err
    }
    m, err := migrate.NewWithSourceInstance("iofs", src, databaseURL)
    if err != nil {
        return err
    }
    defer m.Close()
    if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
        return err
    }
    return nil
}
```

`internal/database/migrations/000001_create_condominiums.up.sql`:
```sql
CREATE TABLE condominiums (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO condominiums (name) VALUES
    ('Condomínio Cecap I'),
    ('Condomínio Cecap II'),
    ('Condomínio Cecap III'),
    ('Condomínio Cecap IV'),
    ('Condomínio Cecap V'),
    ('Condomínio Cecap VI'),
    ('Condomínio Cecap VII'),
    ('Condomínio Cecap VIII'),
    ('Condomínio Cecap IX'),
    ('Condomínio Cecap X');
```

`internal/database/migrations/000001_create_condominiums.down.sql`:
```sql
DROP TABLE condominiums;
```

`internal/domain/condominium.go`:
```go
package domain

import (
    "time"

    "github.com/google/uuid"
)

type Condominium struct {
    ID        uuid.UUID `json:"id"`
    Name      string    `json:"name"`
    CreatedAt time.Time `json:"created_at"`
}
```

- [ ] **Step 8: Helpers de teste de integração e erros do repositório**

`internal/testutil/testutil.go`:
```go
// Package testutil reúne helpers para testes de integração com Postgres.
package testutil

import (
    "os"
    "sync"
    "testing"

    "github.com/jackc/pgx/v5/pgxpool"
    "example.com/cecap-marketplace/internal/database"
    "github.com/stretchr/testify/require"
)

var (
    migrateOnce sync.Once
    migrateErr  error
)

// Pool conecta em TEST_DATABASE_URL e garante o schema atualizado.
// Sem a variável, o teste é pulado — `go test ./...` continua verde sem Docker.
func Pool(t *testing.T) *pgxpool.Pool {
    t.Helper()
    url := os.Getenv("TEST_DATABASE_URL")
    if url == "" {
        t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração")
    }
    migrateOnce.Do(func() { migrateErr = database.RunMigrations(url) })
    require.NoError(t, migrateErr)

    pool, err := database.NewPool(url)
    require.NoError(t, err)
    t.Cleanup(pool.Close)
    return pool
}
```

`internal/repository/errors.go`:
```go
package repository

import (
    "errors"

    "github.com/jackc/pgx/v5/pgconn"
)

var (
    ErrNotFound         = errors.New("não encontrado")
    ErrDuplicate        = errors.New("registro duplicado")
    ErrInvalidReference = errors.New("referência inválida")
)

// mapPgError traduz violações de constraint do Postgres em erros do pacote,
// para que os services não precisem conhecer códigos SQLSTATE.
func mapPgError(err error) error {
    var pgErr *pgconn.PgError
    if errors.As(err, &pgErr) {
        switch pgErr.Code {
        case "23505": // unique_violation
            return ErrDuplicate
        case "23503": // foreign_key_violation
            return ErrInvalidReference
        }
    }
    return err
}
```

- [ ] **Step 9: Escrever o teste do CondominiumRepo**

`internal/repository/condominium_repo_test.go`:
```go
package repository_test

import (
    "context"
    "testing"

    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/testutil"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestCondominiumRepo_ListReturnsSeedSortedByName(t *testing.T) {
    repo := repository.NewCondominiumRepo(testutil.Pool(t))

    condos, err := repo.List(context.Background())

    require.NoError(t, err)
    assert.Len(t, condos, 10)
    assert.Equal(t, "Condomínio Cecap I", condos[0].Name)
}
```

- [ ] **Step 10: Rodar para confirmar FAIL**

```bash
TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable" \
  go test ./internal/repository/... -run TestCondominiumRepo -v
```

Expected: FAIL — `repository.NewCondominiumRepo` não existe.

- [ ] **Step 11: Implementar `internal/repository/condominium_repo.go`**

```go
package repository

import (
    "context"

    "github.com/jackc/pgx/v5/pgxpool"
    "example.com/cecap-marketplace/internal/domain"
)

type CondominiumRepo struct{ db *pgxpool.Pool }

func NewCondominiumRepo(db *pgxpool.Pool) *CondominiumRepo { return &CondominiumRepo{db: db} }

func (r *CondominiumRepo) List(ctx context.Context) ([]domain.Condominium, error) {
    rows, err := r.db.Query(ctx, `SELECT id, name, created_at FROM condominiums ORDER BY name`)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    result := []domain.Condominium{}
    for rows.Next() {
        var c domain.Condominium
        if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt); err != nil {
            return nil, err
        }
        result = append(result, c)
    }
    return result, rows.Err()
}
```

> "Condomínio Cecap X" ordena antes de "Condomínio Cecap VI" alfabeticamente; o teste só fixa o primeiro item. Se quiser ordem numérica, adicione uma coluna `position` — fora do escopo.

- [ ] **Step 12: Rodar o teste do repositório**

```bash
TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable" \
  go test ./internal/repository/... -v
```

Expected: PASS.

- [ ] **Step 13: Store em memória para os testes de rota**

`internal/service/memstore/condominiums.go`:
```go
// Package memstore implementa em memória as interfaces de store usadas pelos services.
// Serve para testes de service e de rota rodarem sem Postgres.
package memstore

import (
    "context"
    "time"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
)

type Condominiums struct{ items []domain.Condominium }

func NewCondominiums(names ...string) *Condominiums {
    s := &Condominiums{}
    for _, n := range names {
        s.items = append(s.items, domain.Condominium{ID: uuid.New(), Name: n, CreatedAt: time.Now()})
    }
    return s
}

func (s *Condominiums) List(context.Context) ([]domain.Condominium, error) {
    return append([]domain.Condominium{}, s.items...), nil
}
```

- [ ] **Step 14: Escrever os testes de rota**

`internal/router/api_test.go` (helper compartilhado por todos os testes de rota; as próximas tasks o estendem):
```go
package router_test

import (
    "bytes"
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "os"
    "testing"

    "github.com/gin-gonic/gin"
    "example.com/cecap-marketplace/internal/router"
    "example.com/cecap-marketplace/internal/service/memstore"
    "github.com/stretchr/testify/require"
)

// TestMain silencia o modo debug do Gin (avisos de rota e log por requisição).
func TestMain(m *testing.M) {
    gin.SetMode(gin.TestMode)
    os.Exit(m.Run())
}

type testAPI struct {
    h      http.Handler
    condos *memstore.Condominiums
}

func newTestAPI(t *testing.T) *testAPI {
    t.Helper()
    a := &testAPI{condos: memstore.NewCondominiums("Condomínio Cecap I", "Condomínio Cecap II")}
    a.h = router.New(router.Deps{Condos: a.condos})
    return a
}

// do envia uma requisição JSON (body nil = sem corpo) com token Bearer opcional.
func (a *testAPI) do(t *testing.T, method, path string, body any, token string) *httptest.ResponseRecorder {
    t.Helper()
    var buf bytes.Buffer
    if body != nil {
        require.NoError(t, json.NewEncoder(&buf).Encode(body))
    }
    req := httptest.NewRequest(method, path, &buf)
    req.Header.Set("Content-Type", "application/json")
    if token != "" {
        req.Header.Set("Authorization", "Bearer "+token)
    }
    rec := httptest.NewRecorder()
    a.h.ServeHTTP(rec, req)
    return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
    t.Helper()
    var v T
    require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v), rec.Body.String())
    return v
}
```

`internal/router/condominium_test.go`:
```go
package router_test

import (
    "net/http"
    "testing"

    "example.com/cecap-marketplace/internal/domain"
    "github.com/stretchr/testify/assert"
)

func TestHealth(t *testing.T) {
    rec := newTestAPI(t).do(t, http.MethodGet, "/health", nil, "")
    assert.Equal(t, http.StatusOK, rec.Code)
    assert.Equal(t, "ok", rec.Body.String())
}

func TestListCondominiums(t *testing.T) {
    rec := newTestAPI(t).do(t, http.MethodGet, "/condominiums", nil, "")

    assert.Equal(t, http.StatusOK, rec.Code)
    assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
    condos := decodeBody[[]domain.Condominium](t, rec)
    assert.Len(t, condos, 2)
}

func TestCORSPreflight(t *testing.T) {
    rec := newTestAPI(t).do(t, http.MethodOptions, "/condominiums", nil, "")
    assert.Equal(t, http.StatusNoContent, rec.Code)
    assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
}
```

- [ ] **Step 15: Rodar para confirmar FAIL**

```bash
go test ./internal/router/...
```

Expected: FAIL — pacote `router` não existe.

- [ ] **Step 16: Implementar helpers de resposta, handler e router**

`internal/handler/respond.go`:
```go
package handler

import (
    "net/http"

    "github.com/gin-gonic/gin"
)

// writeError responde {"error": msg} e interrompe a cadeia de handlers.
func writeError(c *gin.Context, status int, msg string) {
    c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// bindJSON lê o corpo (até 1 MB) em dst. Em caso de erro já responde 400 e retorna false.
func bindJSON(c *gin.Context, dst any) bool {
    c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
    if err := c.ShouldBindJSON(dst); err != nil {
        writeError(c, http.StatusBadRequest, "JSON inválido")
        return false
    }
    return true
}
```

> Respostas de sucesso usam direto `c.JSON(status, v)` (Content-Type `application/json; charset=utf-8`) ou `c.Status(http.StatusNoContent)`.

`internal/handler/condominium_handler.go`:
```go
package handler

import (
    "context"
    "net/http"

    "github.com/gin-gonic/gin"
    "example.com/cecap-marketplace/internal/domain"
)

type CondominiumLister interface {
    List(ctx context.Context) ([]domain.Condominium, error)
}

type CondominiumHandler struct{ condos CondominiumLister }

func NewCondominiumHandler(c CondominiumLister) *CondominiumHandler {
    return &CondominiumHandler{condos: c}
}

// GET /condominiums
func (h *CondominiumHandler) List(c *gin.Context) {
    condos, err := h.condos.List(c.Request.Context())
    if err != nil {
        writeError(c, http.StatusInternalServerError, "erro interno")
        return
    }
    c.JSON(http.StatusOK, condos)
}
```

`internal/router/router.go`:
```go
package router

import (
    "net/http"

    "github.com/gin-gonic/gin"
    "example.com/cecap-marketplace/internal/handler"
)

// Deps cresce a cada task; campos novos não quebram quem já monta o router.
type Deps struct {
    Condos handler.CondominiumLister
}

func New(d Deps) *gin.Engine {
    r := gin.New()
    r.Use(gin.Logger(), gin.Recovery(), cors())

    r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
    r.GET("/condominiums", handler.NewCondominiumHandler(d.Condos).List)

    return r
}

// cors libera qualquer origem: a API usa token no header (não cookie), então não há
// risco de CSRF por ser permissivo. Middleware global do Gin também roda em rotas
// inexistentes (404), por isso o preflight OPTIONS é respondido aqui mesmo sem rota OPTIONS.
func cors() gin.HandlerFunc {
    return func(c *gin.Context) {
        h := c.Writer.Header()
        h.Set("Access-Control-Allow-Origin", "*")
        h.Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
        h.Set("Access-Control-Allow-Headers", "Authorization,Content-Type")
        if c.Request.Method == http.MethodOptions {
            c.AbortWithStatus(http.StatusNoContent)
            return
        }
        c.Next()
    }
}
```

- [ ] **Step 17: Rodar os testes de rota**

```bash
go test ./internal/router/... -v
```

Expected: PASS (3 testes).

- [ ] **Step 18: Implementar `cmd/api/main.go` e `.env.example`**

```go
package main

import (
    "context"
    "errors"
    "log"
    "net/http"
    "os/signal"
    "syscall"
    "time"

    "example.com/cecap-marketplace/internal/config"
    "example.com/cecap-marketplace/internal/database"
    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/router"
)

func main() {
    cfg := config.Load()
    ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
    defer stop()

    if err := database.RunMigrations(cfg.DatabaseURL); err != nil {
        log.Fatalf("migrations: %v", err)
    }
    pool, err := database.NewPool(cfg.DatabaseURL)
    if err != nil {
        log.Fatalf("db pool: %v", err)
    }
    defer pool.Close()

    condoRepo := repository.NewCondominiumRepo(pool)

    srv := &http.Server{
        Addr:              ":" + cfg.Port,
        Handler:           router.New(router.Deps{Condos: condoRepo}),
        ReadHeaderTimeout: 10 * time.Second,
    }

    go func() {
        log.Printf("servidor em :%s", cfg.Port)
        if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
            log.Fatalf("listen: %v", err)
        }
    }()

    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    _ = srv.Shutdown(shutdownCtx)
}
```

`.env.example`:
```
DATABASE_URL=postgres://cecap:cecap@localhost:5432/cecap?sslmode=disable
JWT_SECRET=troque-por-um-segredo-aleatorio-com-32+-caracteres
PORT=8080
APP_URL=http://localhost:5173
GIN_MODE=debug   # em produção: release
```

- [ ] **Step 19: Smoke test local**

```bash
cd backend && go mod tidy && set -a && source .env.example && set +a && go run ./cmd/api
# em outro terminal:
curl -s localhost:8080/health          # → ok
curl -s localhost:8080/condominiums    # → JSON com 10 condomínios
```

- [ ] **Step 20: Commit**

```bash
git add docker-compose.yml docker/ .gitignore backend/
git commit -m "feat: infra local, scaffold do backend e GET /condominiums de ponta a ponta"
```

---
## Task 2: Auth — cadastro, login, refresh e `/me`

Cadastro **sem boleto** (o boleto entra na Task 8 — o spec permite anunciar com verificação pendente). O `AuthService` depende da interface `UserStore`, então as regras são testadas com store em memória; o `UserRepo` é testado contra o Postgres.

**Files:**
- Create: `backend/internal/database/migrations/000002_create_users.up.sql` / `.down.sql`
- Create: `backend/internal/domain/user.go`
- Create: `backend/internal/repository/user_repo.go`, `backend/internal/repository/user_repo_test.go`
- Modify: `backend/internal/testutil/testutil.go` (adicionar `SeedUser`)
- Create: `backend/internal/service/ports.go`, `backend/internal/service/errors.go`
- Create: `backend/internal/service/auth_service.go`, `backend/internal/service/auth_service_test.go`
- Create: `backend/internal/service/memstore/users.go`
- Create: `backend/internal/middleware/auth.go`
- Create: `backend/internal/handler/auth_handler.go`
- Modify: `backend/internal/handler/respond.go` (adicionar `writeServiceError`)
- Modify: `backend/internal/router/router.go`, `backend/internal/router/api_test.go`
- Create: `backend/internal/router/auth_test.go`
- Modify: `backend/cmd/api/main.go`

**Interfaces:**
- Consumes: `repository.ErrNotFound`, `ErrDuplicate`, `ErrInvalidReference`, `mapPgError` (Task 1); `testutil.Pool` (Task 1)
- Produces:
  - `service.UserStore` (interface): `Create(ctx, domain.User) error`, `GetByEmail(ctx, string) (domain.User, error)`, `GetByID(ctx, uuid.UUID) (domain.User, error)`, `UpdateVerificationStatus(ctx, uuid.UUID, domain.VerificationStatus) error`
  - `repository.NewUserRepo(*pgxpool.Pool) *UserRepo` (implementa `UserStore`)
  - `memstore.NewUsers() *memstore.Users` (implementa `UserStore`) + `SetAdmin(id uuid.UUID, admin bool)`
  - `service.ErrInvalidCredentials`, `ErrInvalidToken`, `ErrEmailTaken`, `ErrForbidden`, `ErrStorageUnavailable`; `*service.ValidationError{Field, Message}`
  - `service.NewAuthService(users UserStore, secret []byte) *AuthService` — campo exportado `Now func() time.Time`
  - `(*AuthService).Register(ctx, RegisterInput) (TokenPair, error)`, `Login(ctx, email, password string) (TokenPair, error)`, `Refresh(ctx, refreshToken string) (TokenPair, error)`, `ValidateAccessToken(token string) (*Claims, error)`, `Me(ctx, uuid.UUID) (domain.User, error)`
  - `service.TokenPair{AccessToken, RefreshToken}` → JSON `access_token`, `refresh_token`
  - `middleware.TokenValidator` (interface `ValidateAccessToken`), `RequireAuth(v) gin.HandlerFunc`, `OptionalAuth(v) gin.HandlerFunc`, `RequireAdmin() gin.HandlerFunc`, `UserID(c *gin.Context) (uuid.UUID, bool)`, `IsAdmin(c *gin.Context) bool`
  - `handler.writeServiceError(c, err)` — mapeia erros de service para status HTTP
  - `testutil.SeedUser(t, pool) uuid.UUID`
  - Teste: `(*testAPI).signUp(t, email) (token string, userID uuid.UUID)`, `validRegisterBody(email) map[string]any`
  - Rotas: `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `GET /me`

- [ ] **Step 1: Migration e domínio de usuário**

```bash
go get github.com/golang-jwt/jwt/v5 golang.org/x/crypto
```

`migrations/000002_create_users.up.sql`:
```sql
CREATE TYPE verification_status AS ENUM ('pending', 'verified', 'rejected');

CREATE TABLE users (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT NOT NULL,
    email               TEXT NOT NULL UNIQUE,
    password_hash       TEXT NOT NULL,
    phone               TEXT NOT NULL DEFAULT '',
    whatsapp            TEXT NOT NULL DEFAULT '',
    cep                 TEXT NOT NULL DEFAULT '',
    street              TEXT NOT NULL DEFAULT '',
    number              TEXT NOT NULL DEFAULT '',
    complement          TEXT NOT NULL DEFAULT '',
    neighborhood        TEXT NOT NULL DEFAULT '',
    city                TEXT NOT NULL DEFAULT '',
    state               TEXT NOT NULL DEFAULT '',
    condominium_id      UUID REFERENCES condominiums(id),
    block               TEXT,
    apartment           TEXT,
    verification_status verification_status NOT NULL DEFAULT 'pending',
    is_admin            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

`migrations/000002_create_users.down.sql`:
```sql
DROP TABLE users;
DROP TYPE verification_status;
```

`internal/domain/user.go`:
```go
package domain

import (
    "time"

    "github.com/google/uuid"
)

type VerificationStatus string

const (
    VerificationPending  VerificationStatus = "pending"
    VerificationVerified VerificationStatus = "verified"
    VerificationRejected VerificationStatus = "rejected"
)

type User struct {
    ID                 uuid.UUID          `json:"id"`
    Name               string             `json:"name"`
    Email              string             `json:"email"`
    PasswordHash       string             `json:"-"`
    Phone              string             `json:"phone"`
    WhatsApp           string             `json:"whatsapp"`
    CEP                string             `json:"cep"`
    Street             string             `json:"street"`
    Number             string             `json:"number"`
    Complement         string             `json:"complement"` // complemento de rua; distinto de Block/Apartment
    Neighborhood       string             `json:"neighborhood"`
    City               string             `json:"city"`
    State              string             `json:"state"`
    CondominiumID      *uuid.UUID         `json:"condominium_id,omitempty"`
    Block              *string            `json:"block,omitempty"`
    Apartment          *string            `json:"apartment,omitempty"`
    VerificationStatus VerificationStatus `json:"verification_status"`
    IsAdmin            bool               `json:"is_admin"`
    CreatedAt          time.Time          `json:"created_at"`
}
```

- [ ] **Step 2: Escrever testes do UserRepo**

Adicionar a `internal/testutil/testutil.go` (imports: `context`, `github.com/google/uuid`):
```go
// SeedUser insere um usuário mínimo via SQL e devolve o ID.
// Usa SQL direto para não acoplar testutil ao pacote repository.
func SeedUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
    t.Helper()
    id := uuid.New()
    _, err := pool.Exec(context.Background(),
        `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Usuário Teste', $2, 'hash')`,
        id, "test_"+id.String()+"@test.com")
    require.NoError(t, err)
    return id
}
```

`internal/repository/user_repo_test.go`:
```go
package repository_test

import (
    "context"
    "testing"
    "time"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/testutil"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func newUser() domain.User {
    return domain.User{
        ID: uuid.New(), Name: "João Silva", Email: "joao_" + uuid.NewString() + "@test.com",
        PasswordHash: "hash", Phone: "11999990000",
        CEP: "07111000", Street: "Rua A", Number: "1", Neighborhood: "Cecap", City: "Guarulhos", State: "SP",
        VerificationStatus: domain.VerificationPending, CreatedAt: time.Now(),
    }
}

func TestUserRepo_CreateAndGet(t *testing.T) {
    repo := repository.NewUserRepo(testutil.Pool(t))
    ctx := context.Background()
    u := newUser()

    require.NoError(t, repo.Create(ctx, u))

    byEmail, err := repo.GetByEmail(ctx, u.Email)
    require.NoError(t, err)
    assert.Equal(t, u.ID, byEmail.ID)
    assert.Equal(t, "hash", byEmail.PasswordHash)

    byID, err := repo.GetByID(ctx, u.ID)
    require.NoError(t, err)
    assert.Equal(t, u.Email, byID.Email)
}

func TestUserRepo_GetByEmail_NotFound(t *testing.T) {
    repo := repository.NewUserRepo(testutil.Pool(t))
    _, err := repo.GetByEmail(context.Background(), "naoexiste_"+uuid.NewString()+"@test.com")
    assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestUserRepo_Create_DuplicateEmail(t *testing.T) {
    repo := repository.NewUserRepo(testutil.Pool(t))
    ctx := context.Background()
    u := newUser()
    require.NoError(t, repo.Create(ctx, u))

    dup := newUser()
    dup.Email = u.Email
    assert.ErrorIs(t, repo.Create(ctx, dup), repository.ErrDuplicate)
}

func TestUserRepo_Create_UnknownCondominium(t *testing.T) {
    repo := repository.NewUserRepo(testutil.Pool(t))
    u := newUser()
    bogus := uuid.New()
    u.CondominiumID = &bogus
    assert.ErrorIs(t, repo.Create(context.Background(), u), repository.ErrInvalidReference)
}

func TestUserRepo_UpdateVerificationStatus(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewUserRepo(pool)
    ctx := context.Background()
    id := testutil.SeedUser(t, pool)

    require.NoError(t, repo.UpdateVerificationStatus(ctx, id, domain.VerificationVerified))

    got, err := repo.GetByID(ctx, id)
    require.NoError(t, err)
    assert.Equal(t, domain.VerificationVerified, got.VerificationStatus)
    assert.ErrorIs(t, repo.UpdateVerificationStatus(ctx, uuid.New(), domain.VerificationVerified), repository.ErrNotFound)
}
```

- [ ] **Step 3: Rodar para confirmar FAIL**

```bash
go test ./internal/repository/... -run TestUserRepo -v
```

Expected: FAIL — `repository.NewUserRepo` não existe.

- [ ] **Step 4: Implementar `internal/repository/user_repo.go`**

```go
package repository

import (
    "context"
    "errors"

    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
    "example.com/cecap-marketplace/internal/domain"
)

type UserRepo struct{ db *pgxpool.Pool }

func NewUserRepo(db *pgxpool.Pool) *UserRepo { return &UserRepo{db: db} }

const userColumns = `id,name,email,password_hash,phone,whatsapp,cep,street,number,complement,
    neighborhood,city,state,condominium_id,block,apartment,verification_status,is_admin,created_at`

func (r *UserRepo) Create(ctx context.Context, u domain.User) error {
    _, err := r.db.Exec(ctx, `INSERT INTO users (`+userColumns+`)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
        u.ID, u.Name, u.Email, u.PasswordHash, u.Phone, u.WhatsApp,
        u.CEP, u.Street, u.Number, u.Complement, u.Neighborhood, u.City, u.State,
        u.CondominiumID, u.Block, u.Apartment, u.VerificationStatus, u.IsAdmin, u.CreatedAt,
    )
    return mapPgError(err)
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
    return scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
    return scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (r *UserRepo) UpdateVerificationStatus(ctx context.Context, id uuid.UUID, s domain.VerificationStatus) error {
    tag, err := r.db.Exec(ctx, `UPDATE users SET verification_status = $1 WHERE id = $2`, s, id)
    if err != nil {
        return err
    }
    if tag.RowsAffected() == 0 {
        return ErrNotFound
    }
    return nil
}

func scanUser(row pgx.Row) (domain.User, error) {
    var u domain.User
    err := row.Scan(
        &u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Phone, &u.WhatsApp,
        &u.CEP, &u.Street, &u.Number, &u.Complement, &u.Neighborhood, &u.City, &u.State,
        &u.CondominiumID, &u.Block, &u.Apartment, &u.VerificationStatus, &u.IsAdmin, &u.CreatedAt,
    )
    if errors.Is(err, pgx.ErrNoRows) {
        return domain.User{}, ErrNotFound
    }
    return u, err
}
```

- [ ] **Step 5: Rodar testes do UserRepo**

```bash
go test ./internal/repository/... -v
```

Expected: PASS.

- [ ] **Step 6: Ports, erros de negócio e store em memória**

`internal/service/ports.go`:
```go
package service

import (
    "context"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
)

// Interfaces declaradas por quem consome (os services). Implementações:
// Postgres em internal/repository, memória em internal/service/memstore.

type UserStore interface {
    Create(ctx context.Context, u domain.User) error
    GetByEmail(ctx context.Context, email string) (domain.User, error)
    GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
    UpdateVerificationStatus(ctx context.Context, id uuid.UUID, s domain.VerificationStatus) error
}
```

`internal/service/errors.go`:
```go
package service

import "errors"

var (
    ErrInvalidCredentials = errors.New("e-mail ou senha incorretos")
    ErrInvalidToken       = errors.New("sessão inválida ou expirada")
    ErrEmailTaken         = errors.New("e-mail já cadastrado")
    ErrForbidden          = errors.New("operação não permitida")
    ErrStorageUnavailable = errors.New("armazenamento de arquivos não configurado")
)

// ValidationError indica entrada inválida do usuário; vira HTTP 400 com o campo.
type ValidationError struct {
    Field   string
    Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

func invalid(field, msg string) error { return &ValidationError{Field: field, Message: msg} }
```

`internal/service/memstore/users.go`:
```go
package memstore

import (
    "context"
    "sync"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
)

type Users struct {
    mu   sync.Mutex
    byID map[uuid.UUID]domain.User
}

func NewUsers() *Users { return &Users{byID: map[uuid.UUID]domain.User{}} }

func (s *Users) Create(_ context.Context, u domain.User) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    for _, existing := range s.byID {
        if existing.Email == u.Email {
            return repository.ErrDuplicate
        }
    }
    s.byID[u.ID] = u
    return nil
}

func (s *Users) GetByEmail(_ context.Context, email string) (domain.User, error) {
    s.mu.Lock()
    defer s.mu.Unlock()
    for _, u := range s.byID {
        if u.Email == email {
            return u, nil
        }
    }
    return domain.User{}, repository.ErrNotFound
}

func (s *Users) GetByID(_ context.Context, id uuid.UUID) (domain.User, error) {
    s.mu.Lock()
    defer s.mu.Unlock()
    u, ok := s.byID[id]
    if !ok {
        return domain.User{}, repository.ErrNotFound
    }
    return u, nil
}

func (s *Users) UpdateVerificationStatus(_ context.Context, id uuid.UUID, st domain.VerificationStatus) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    u, ok := s.byID[id]
    if !ok {
        return repository.ErrNotFound
    }
    u.VerificationStatus = st
    s.byID[id] = u
    return nil
}

// SetAdmin é um atalho de teste (em produção: UPDATE users SET is_admin = true).
func (s *Users) SetAdmin(id uuid.UUID, admin bool) {
    s.mu.Lock()
    defer s.mu.Unlock()
    u := s.byID[id]
    u.IsAdmin = admin
    s.byID[id] = u
}
```

- [ ] **Step 7: Escrever testes do AuthService**

`internal/service/auth_service_test.go`:
```go
package service_test

import (
    "context"
    "testing"
    "time"

    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/service"
    "example.com/cecap-marketplace/internal/service/memstore"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

var testSecret = []byte("test-secret-with-at-least-32-chars!!")

func newAuth() (*service.AuthService, *memstore.Users) {
    users := memstore.NewUsers()
    return service.NewAuthService(users, testSecret), users
}

func validInput(email string) service.RegisterInput {
    return service.RegisterInput{
        Name: "Maria", Email: email, Password: "senha123", Phone: "(11) 98888-0000",
        CEP: "07111-000", Street: "Rua B", Number: "2", Neighborhood: "Cecap", City: "Guarulhos", State: "SP",
    }
}

func TestRegister_ThenLogin(t *testing.T) {
    svc, users := newAuth()
    ctx := context.Background()

    tokens, err := svc.Register(ctx, validInput("  Maria@Example.com "))
    require.NoError(t, err)
    assert.NotEmpty(t, tokens.AccessToken)
    assert.NotEmpty(t, tokens.RefreshToken)

    u, err := users.GetByEmail(ctx, "maria@example.com")
    require.NoError(t, err, "e-mail deve ser normalizado (trim + minúsculas)")
    assert.Equal(t, "07111000", u.CEP, "CEP guardado só com dígitos")
    assert.Equal(t, domain.VerificationPending, u.VerificationStatus)
    assert.NotEqual(t, "senha123", u.PasswordHash)

    _, err = svc.Login(ctx, "MARIA@example.com", "senha123")
    assert.NoError(t, err)
}

func TestRegister_DuplicateEmail(t *testing.T) {
    svc, _ := newAuth()
    ctx := context.Background()
    _, err := svc.Register(ctx, validInput("dup@example.com"))
    require.NoError(t, err)

    _, err = svc.Register(ctx, validInput("dup@example.com"))
    assert.ErrorIs(t, err, service.ErrEmailTaken)
}

func TestRegister_Validation(t *testing.T) {
    cases := map[string]struct {
        mutate func(*service.RegisterInput)
        field  string
    }{
        "nome vazio":     {func(in *service.RegisterInput) { in.Name = " " }, "name"},
        "e-mail inválido": {func(in *service.RegisterInput) { in.Email = "sem-arroba" }, "email"},
        "senha curta":    {func(in *service.RegisterInput) { in.Password = "1234567" }, "password"},
        "sem telefone":   {func(in *service.RegisterInput) { in.Phone = "" }, "phone"},
        "CEP com 7 dígitos": {func(in *service.RegisterInput) { in.CEP = "0711100" }, "cep"},
        "sem número":     {func(in *service.RegisterInput) { in.Number = "" }, "address"},
    }
    for name, tc := range cases {
        t.Run(name, func(t *testing.T) {
            svc, _ := newAuth()
            in := validInput("v@example.com")
            tc.mutate(&in)

            _, err := svc.Register(context.Background(), in)

            var verr *service.ValidationError
            require.ErrorAs(t, err, &verr)
            assert.Equal(t, tc.field, verr.Field)
        })
    }
}

func TestLogin_WrongPasswordAndUnknownEmail(t *testing.T) {
    svc, _ := newAuth()
    ctx := context.Background()
    _, err := svc.Register(ctx, validInput("a@example.com"))
    require.NoError(t, err)

    _, err = svc.Login(ctx, "a@example.com", "errada123")
    assert.ErrorIs(t, err, service.ErrInvalidCredentials)
    _, err = svc.Login(ctx, "ninguem@example.com", "senha123")
    assert.ErrorIs(t, err, service.ErrInvalidCredentials)
}

func TestRefresh_ReturnsNewPairWithCurrentAdminFlag(t *testing.T) {
    svc, users := newAuth()
    ctx := context.Background()
    tokens, err := svc.Register(ctx, validInput("r@example.com"))
    require.NoError(t, err)
    claims, err := svc.ValidateAccessToken(tokens.AccessToken)
    require.NoError(t, err)
    users.SetAdmin(claims.UserID, true)

    refreshed, err := svc.Refresh(ctx, tokens.RefreshToken)
    require.NoError(t, err)

    newClaims, err := svc.ValidateAccessToken(refreshed.AccessToken)
    require.NoError(t, err)
    assert.True(t, newClaims.IsAdmin, "refresh relê o usuário: promoção a admin vale sem novo login")
}

func TestRefresh_RejectsAccessToken(t *testing.T) {
    svc, _ := newAuth()
    tokens, err := svc.Register(context.Background(), validInput("x@example.com"))
    require.NoError(t, err)

    _, err = svc.Refresh(context.Background(), tokens.AccessToken)
    assert.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestValidateAccessToken_RejectsRefreshToken(t *testing.T) {
    svc, _ := newAuth()
    tokens, err := svc.Register(context.Background(), validInput("y@example.com"))
    require.NoError(t, err)

    _, err = svc.ValidateAccessToken(tokens.RefreshToken)
    assert.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestValidateAccessToken_ExpiresAfter15Minutes(t *testing.T) {
    svc, _ := newAuth()
    start := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
    svc.Now = func() time.Time { return start }
    tokens, err := svc.Register(context.Background(), validInput("z@example.com"))
    require.NoError(t, err)

    svc.Now = func() time.Time { return start.Add(14 * time.Minute) }
    _, err = svc.ValidateAccessToken(tokens.AccessToken)
    assert.NoError(t, err)

    svc.Now = func() time.Time { return start.Add(16 * time.Minute) }
    _, err = svc.ValidateAccessToken(tokens.AccessToken)
    assert.ErrorIs(t, err, service.ErrInvalidToken)
}
```

- [ ] **Step 8: Rodar para confirmar FAIL**

```bash
go test ./internal/service/... -v
```

Expected: FAIL — `service.NewAuthService` não existe.

- [ ] **Step 9: Implementar `internal/service/auth_service.go`**

```go
package service

import (
    "context"
    "errors"
    "strings"
    "time"
    "unicode"

    "github.com/golang-jwt/jwt/v5"
    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
    "golang.org/x/crypto/bcrypt"
)

const (
    accessTTL    = 15 * time.Minute
    refreshTTL   = 7 * 24 * time.Hour
    tokenAccess  = "access"
    tokenRefresh = "refresh"
)

type TokenPair struct {
    AccessToken  string `json:"access_token"`
    RefreshToken string `json:"refresh_token"`
}

type Claims struct {
    UserID    uuid.UUID `json:"uid"`
    IsAdmin   bool      `json:"adm"`
    TokenType string    `json:"typ"`
    jwt.RegisteredClaims
}

type RegisterInput struct {
    Name          string     `json:"name"`
    Email         string     `json:"email"`
    Password      string     `json:"password"`
    Phone         string     `json:"phone"`
    WhatsApp      string     `json:"whatsapp"`
    CEP           string     `json:"cep"`
    Street        string     `json:"street"`
    Number        string     `json:"number"`
    Complement    string     `json:"complement"`
    Neighborhood  string     `json:"neighborhood"`
    City          string     `json:"city"`
    State         string     `json:"state"`
    CondominiumID *uuid.UUID `json:"condominium_id"`
    Block         *string    `json:"block"`
    Apartment     *string    `json:"apartment"`
}

type AuthService struct {
    users  UserStore
    secret []byte
    Now    func() time.Time // substituível nos testes
}

func NewAuthService(users UserStore, secret []byte) *AuthService {
    return &AuthService{users: users, secret: secret, Now: time.Now}
}

func (s *AuthService) Register(ctx context.Context, in RegisterInput) (TokenPair, error) {
    in = normalizeRegister(in)
    if err := validateRegister(in); err != nil {
        return TokenPair{}, err
    }
    hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
    if err != nil {
        return TokenPair{}, err
    }
    u := domain.User{
        ID: uuid.New(), Name: in.Name, Email: in.Email, PasswordHash: string(hash),
        Phone: in.Phone, WhatsApp: in.WhatsApp,
        CEP: in.CEP, Street: in.Street, Number: in.Number, Complement: in.Complement,
        Neighborhood: in.Neighborhood, City: in.City, State: in.State,
        CondominiumID: in.CondominiumID, Block: in.Block, Apartment: in.Apartment,
        VerificationStatus: domain.VerificationPending, CreatedAt: s.Now(),
    }
    if err := s.users.Create(ctx, u); err != nil {
        switch {
        case errors.Is(err, repository.ErrDuplicate):
            return TokenPair{}, ErrEmailTaken
        case errors.Is(err, repository.ErrInvalidReference):
            return TokenPair{}, invalid("condominium_id", "condomínio inválido")
        }
        return TokenPair{}, err
    }
    return s.issue(u)
}

func (s *AuthService) Login(ctx context.Context, email, password string) (TokenPair, error) {
    u, err := s.users.GetByEmail(ctx, normalizeEmail(email))
    if errors.Is(err, repository.ErrNotFound) {
        return TokenPair{}, ErrInvalidCredentials
    }
    if err != nil {
        return TokenPair{}, err
    }
    if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
        return TokenPair{}, ErrInvalidCredentials
    }
    return s.issue(u)
}

// Refresh troca um refresh token válido por um par novo. Relê o usuário para
// refletir mudanças (ex.: promoção a admin) sem exigir novo login.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
    claims, err := s.parse(refreshToken, tokenRefresh)
    if err != nil {
        return TokenPair{}, err
    }
    u, err := s.users.GetByID(ctx, claims.UserID)
    if errors.Is(err, repository.ErrNotFound) {
        return TokenPair{}, ErrInvalidToken
    }
    if err != nil {
        return TokenPair{}, err
    }
    return s.issue(u)
}

func (s *AuthService) ValidateAccessToken(token string) (*Claims, error) {
    return s.parse(token, tokenAccess)
}

func (s *AuthService) Me(ctx context.Context, id uuid.UUID) (domain.User, error) {
    return s.users.GetByID(ctx, id)
}

func (s *AuthService) issue(u domain.User) (TokenPair, error) {
    now := s.Now()
    sign := func(typ string, ttl time.Duration) (string, error) {
        return jwt.NewWithClaims(jwt.SigningMethodHS256, &Claims{
            UserID: u.ID, IsAdmin: u.IsAdmin, TokenType: typ,
            RegisteredClaims: jwt.RegisteredClaims{
                IssuedAt:  jwt.NewNumericDate(now),
                ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
            },
        }).SignedString(s.secret)
    }
    access, err := sign(tokenAccess, accessTTL)
    if err != nil {
        return TokenPair{}, err
    }
    refresh, err := sign(tokenRefresh, refreshTTL)
    if err != nil {
        return TokenPair{}, err
    }
    return TokenPair{AccessToken: access, RefreshToken: refresh}, nil
}

// parse valida assinatura (só HS256), expiração (pelo relógio s.Now) e o tipo do token.
func (s *AuthService) parse(tokenStr, wantType string) (*Claims, error) {
    claims := &Claims{}
    _, err := jwt.ParseWithClaims(tokenStr, claims,
        func(*jwt.Token) (any, error) { return s.secret, nil },
        jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
        jwt.WithTimeFunc(s.Now),
    )
    if err != nil || claims.TokenType != wantType {
        return nil, ErrInvalidToken
    }
    return claims, nil
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func digitsOnly(s string) string {
    return strings.Map(func(r rune) rune {
        if unicode.IsDigit(r) {
            return r
        }
        return -1
    }, s)
}

func normalizeRegister(in RegisterInput) RegisterInput {
    in.Name = strings.TrimSpace(in.Name)
    in.Email = normalizeEmail(in.Email)
    in.Phone = digitsOnly(in.Phone)
    in.WhatsApp = digitsOnly(in.WhatsApp)
    in.CEP = digitsOnly(in.CEP)
    in.Street = strings.TrimSpace(in.Street)
    in.Number = strings.TrimSpace(in.Number)
    in.Complement = strings.TrimSpace(in.Complement)
    in.Neighborhood = strings.TrimSpace(in.Neighborhood)
    in.City = strings.TrimSpace(in.City)
    in.State = strings.ToUpper(strings.TrimSpace(in.State))
    return in
}

func validateRegister(in RegisterInput) error {
    switch {
    case in.Name == "":
        return invalid("name", "informe seu nome")
    case !strings.Contains(in.Email, "@") || strings.ContainsAny(in.Email, " "):
        return invalid("email", "e-mail inválido")
    case len(in.Password) < 8:
        return invalid("password", "a senha precisa ter ao menos 8 caracteres")
    case in.Phone == "":
        return invalid("phone", "informe um telefone")
    case len(in.CEP) != 8:
        return invalid("cep", "o CEP deve ter 8 dígitos")
    case in.Street == "" || in.Number == "" || in.City == "" || in.State == "":
        return invalid("address", "endereço incompleto")
    }
    return nil
}
```

- [ ] **Step 10: Rodar testes do AuthService**

```bash
go test ./internal/service/... -v
```

Expected: PASS (todos os testes do Step 7).

- [ ] **Step 11: Escrever testes de rota de auth**

Modificar `internal/router/api_test.go`: `testAPI` ganha `users *memstore.Users` e `auth *service.AuthService`; `newTestAPI` passa a montar:
```go
const testSecret = "test-secret-with-at-least-32-chars!!"

func newTestAPI(t *testing.T) *testAPI {
    t.Helper()
    a := &testAPI{
        condos: memstore.NewCondominiums("Condomínio Cecap I", "Condomínio Cecap II"),
        users:  memstore.NewUsers(),
    }
    a.auth = service.NewAuthService(a.users, []byte(testSecret))
    a.h = router.New(router.Deps{Condos: a.condos, Auth: a.auth})
    return a
}

func validRegisterBody(email string) map[string]any {
    return map[string]any{
        "name": "Maria", "email": email, "password": "senha123", "phone": "11988880000",
        "cep": "07111000", "street": "Rua B", "number": "2", "neighborhood": "Cecap",
        "city": "Guarulhos", "state": "SP",
    }
}

// signUp cadastra um usuário pela API e devolve o access token e o ID.
func (a *testAPI) signUp(t *testing.T, email string) (string, uuid.UUID) {
    t.Helper()
    rec := a.do(t, http.MethodPost, "/auth/register", validRegisterBody(email), "")
    require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
    tokens := decodeBody[service.TokenPair](t, rec)
    claims, err := a.auth.ValidateAccessToken(tokens.AccessToken)
    require.NoError(t, err)
    return tokens.AccessToken, claims.UserID
}
```

`internal/router/auth_test.go`:
```go
package router_test

import (
    "net/http"
    "testing"

    "example.com/cecap-marketplace/internal/service"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestAuthRoutes_Register201(t *testing.T) {
    rec := newTestAPI(t).do(t, http.MethodPost, "/auth/register", validRegisterBody("m@example.com"), "")
    assert.Equal(t, http.StatusCreated, rec.Code)
    assert.NotEmpty(t, decodeBody[service.TokenPair](t, rec).RefreshToken)
}

func TestAuthRoutes_RegisterDuplicate409(t *testing.T) {
    api := newTestAPI(t)
    api.signUp(t, "dup@example.com")

    rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("dup@example.com"), "")

    assert.Equal(t, http.StatusConflict, rec.Code)
    assert.Equal(t, "e-mail já cadastrado", decodeBody[map[string]string](t, rec)["error"])
}

func TestAuthRoutes_RegisterInvalid400WithField(t *testing.T) {
    body := validRegisterBody("p@example.com")
    body["password"] = "123"

    rec := newTestAPI(t).do(t, http.MethodPost, "/auth/register", body, "")

    assert.Equal(t, http.StatusBadRequest, rec.Code)
    assert.Equal(t, "password", decodeBody[map[string]string](t, rec)["field"])
}

func TestAuthRoutes_LoginWrongPassword401(t *testing.T) {
    api := newTestAPI(t)
    api.signUp(t, "l@example.com")

    rec := api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "l@example.com", "password": "errada123"}, "")

    assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthRoutes_Me(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "me@example.com")

    assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, "/me", nil, "").Code)

    rec := api.do(t, http.MethodGet, "/me", nil, token)
    require.Equal(t, http.StatusOK, rec.Code)
    body := decodeBody[map[string]any](t, rec)
    assert.Equal(t, "me@example.com", body["email"])
    assert.Equal(t, "pending", body["verification_status"])
    assert.NotContains(t, body, "password_hash")
}

func TestAuthRoutes_MeRejectsRefreshToken(t *testing.T) {
    api := newTestAPI(t)
    rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("rt@example.com"), "")
    tokens := decodeBody[service.TokenPair](t, rec)

    assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, "/me", nil, tokens.RefreshToken).Code)
}

func TestAuthRoutes_Refresh(t *testing.T) {
    api := newTestAPI(t)
    rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("rf@example.com"), "")
    tokens := decodeBody[service.TokenPair](t, rec)

    rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": tokens.RefreshToken}, "")
    require.Equal(t, http.StatusOK, rec.Code)
    assert.NotEmpty(t, decodeBody[service.TokenPair](t, rec).AccessToken)

    rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": "lixo"}, "")
    assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
```

- [ ] **Step 12: Rodar para confirmar FAIL**

```bash
go test ./internal/router/...
```

Expected: FAIL — `router.Deps` não tem campo `Auth`.

- [ ] **Step 13: Implementar middleware de auth**

`internal/middleware/auth.go`:
```go
package middleware

import (
    "net/http"
    "strings"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/service"
)

type TokenValidator interface {
    ValidateAccessToken(token string) (*service.Claims, error)
}

// Chaves no contexto do Gin (c.Set / c.Get).
const (
    keyUserID  = "auth.userID"
    keyIsAdmin = "auth.isAdmin"
)

func setUser(c *gin.Context, claims *service.Claims) {
    c.Set(keyUserID, claims.UserID)
    c.Set(keyIsAdmin, claims.IsAdmin)
}

// UserID devolve o usuário autenticado, se houver.
func UserID(c *gin.Context) (uuid.UUID, bool) {
    v, ok := c.Get(keyUserID)
    if !ok {
        return uuid.Nil, false
    }
    id, ok := v.(uuid.UUID)
    return id, ok
}

func IsAdmin(c *gin.Context) bool {
    return c.GetBool(keyIsAdmin)
}

func bearer(c *gin.Context) string {
    h := c.GetHeader("Authorization")
    if !strings.HasPrefix(h, "Bearer ") {
        return ""
    }
    return strings.TrimPrefix(h, "Bearer ")
}

// RequireAuth exige access token válido.
func RequireAuth(v TokenValidator) gin.HandlerFunc {
    return func(c *gin.Context) {
        claims, err := v.ValidateAccessToken(bearer(c))
        if err != nil {
            c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
            return
        }
        setUser(c, claims)
        c.Next()
    }
}

// OptionalAuth identifica o usuário se houver token válido, mas nunca bloqueia.
func OptionalAuth(v TokenValidator) gin.HandlerFunc {
    return func(c *gin.Context) {
        if tok := bearer(c); tok != "" {
            if claims, err := v.ValidateAccessToken(tok); err == nil {
                setUser(c, claims)
            }
        }
        c.Next()
    }
}

// RequireAdmin deve vir depois de RequireAuth.
func RequireAdmin() gin.HandlerFunc {
    return func(c *gin.Context) {
        if !IsAdmin(c) {
            c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "acesso restrito a administradores"})
            return
        }
        c.Next()
    }
}
```

> No Gin, um middleware **precisa** chamar `c.Abort...` para parar a cadeia — um simples `return` sem `Abort` deixaria o handler seguinte rodar.

- [ ] **Step 14: Implementar mapeamento de erros e handler de auth**

Adicionar a `internal/handler/respond.go` (imports: `errors`, `log`, `repository`, `service`):
```go
// writeServiceError traduz erros de negócio em status HTTP. Erros desconhecidos
// viram 500 e são logados — a mensagem interna nunca vai para o cliente.
func writeServiceError(c *gin.Context, err error) {
    var verr *service.ValidationError
    switch {
    case errors.As(err, &verr):
        c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": verr.Message, "field": verr.Field})
    case errors.Is(err, service.ErrEmailTaken):
        writeError(c, http.StatusConflict, err.Error())
    case errors.Is(err, service.ErrInvalidCredentials), errors.Is(err, service.ErrInvalidToken):
        writeError(c, http.StatusUnauthorized, err.Error())
    case errors.Is(err, service.ErrForbidden):
        writeError(c, http.StatusForbidden, err.Error())
    case errors.Is(err, repository.ErrNotFound):
        writeError(c, http.StatusNotFound, "não encontrado")
    case errors.Is(err, service.ErrStorageUnavailable):
        writeError(c, http.StatusServiceUnavailable, err.Error())
    default:
        log.Printf("erro interno: %v", err)
        writeError(c, http.StatusInternalServerError, "erro interno")
    }
}
```

`internal/handler/auth_handler.go`:
```go
package handler

import (
    "net/http"

    "github.com/gin-gonic/gin"
    "example.com/cecap-marketplace/internal/middleware"
    "example.com/cecap-marketplace/internal/service"
)

type AuthHandler struct{ auth *service.AuthService }

func NewAuthHandler(auth *service.AuthService) *AuthHandler { return &AuthHandler{auth: auth} }

// POST /auth/register
func (h *AuthHandler) Register(c *gin.Context) {
    var in service.RegisterInput
    if !bindJSON(c, &in) {
        return
    }
    tokens, err := h.auth.Register(c.Request.Context(), in)
    if err != nil {
        writeServiceError(c, err)
        return
    }
    c.JSON(http.StatusCreated, tokens)
}

// POST /auth/login
func (h *AuthHandler) Login(c *gin.Context) {
    var body struct {
        Email    string `json:"email"`
        Password string `json:"password"`
    }
    if !bindJSON(c, &body) {
        return
    }
    tokens, err := h.auth.Login(c.Request.Context(), body.Email, body.Password)
    if err != nil {
        writeServiceError(c, err)
        return
    }
    c.JSON(http.StatusOK, tokens)
}

// POST /auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
    var body struct {
        RefreshToken string `json:"refresh_token"`
    }
    if !bindJSON(c, &body) {
        return
    }
    tokens, err := h.auth.Refresh(c.Request.Context(), body.RefreshToken)
    if err != nil {
        writeServiceError(c, err)
        return
    }
    c.JSON(http.StatusOK, tokens)
}

// GET /me
func (h *AuthHandler) Me(c *gin.Context) {
    id, _ := middleware.UserID(c)
    u, err := h.auth.Me(c.Request.Context(), id)
    if err != nil {
        writeServiceError(c, err)
        return
    }
    c.JSON(http.StatusOK, u)
}
```

- [ ] **Step 15: Registrar rotas**

Em `internal/router/router.go`: `Deps` ganha `Auth *service.AuthService`; dentro de `New`, depois de `/condominiums`:
```go
    authH := handler.NewAuthHandler(d.Auth)
    r.POST("/auth/register", authH.Register)
    r.POST("/auth/login", authH.Login)
    r.POST("/auth/refresh", authH.Refresh)

    // Rotas autenticadas (as próximas tasks adicionam aqui)
    authed := r.Group("", middleware.RequireAuth(d.Auth))
    authed.GET("/me", authH.Me)
```
(import `example.com/cecap-marketplace/internal/middleware` e `internal/service`)

- [ ] **Step 16: Rodar todos os testes**

```bash
go test ./... 
```

Expected: PASS.

- [ ] **Step 17: Ligar no `main.go` e smoke test**

Em `cmd/api/main.go`, depois de `condoRepo`:
```go
    userRepo := repository.NewUserRepo(pool)
    authSvc := service.NewAuthService(userRepo, []byte(cfg.JWTSecret))
```
e `router.Deps{Condos: condoRepo, Auth: authSvc}`.

```bash
go run ./cmd/api &
curl -s -X POST localhost:8080/auth/register -H 'Content-Type: application/json' -d '{
  "name":"Ana","email":"ana@example.com","password":"senha123","phone":"11999990000",
  "cep":"07111000","street":"Rua A","number":"1","neighborhood":"Cecap","city":"Guarulhos","state":"SP"}'
# → {"access_token":"...","refresh_token":"..."}
curl -s localhost:8080/me -H "Authorization: Bearer <access_token>"
# → dados da Ana, sem password_hash
```

- [ ] **Step 18: Commit**

```bash
git add backend/
git commit -m "feat: auth — cadastro, login, refresh com tipo de token e GET /me"
```

---
## Task 3: Anúncios no backend (sem fotos)

O coração do produto. Criação em JSON (fotos entram como upload separado na Task 7), feed paginado, detalhe, "meus anúncios", renovação, mudança de status e exclusão. **Todas as regras do spec ficam no `ListingService` e são testadas com store em memória.**

**Files:**
- Create: `backend/internal/database/migrations/000003_create_listings.up.sql` / `.down.sql`
- Create: `backend/internal/domain/listing.go`
- Create: `backend/internal/repository/listing_repo.go`, `backend/internal/repository/listing_repo_test.go`
- Modify: `backend/internal/testutil/testutil.go` (adicionar `NewListing`)
- Modify: `backend/internal/service/ports.go` (adicionar `ListingStore`)
- Create: `backend/internal/service/listing_service.go`, `backend/internal/service/listing_service_test.go`
- Create: `backend/internal/service/memstore/listings.go`
- Create: `backend/internal/handler/listing_handler.go`
- Modify: `backend/internal/handler/respond.go` (adicionar `paramID`, `currentUser`, `viewer`)
- Modify: `backend/internal/router/router.go`, `backend/internal/router/api_test.go`
- Create: `backend/internal/router/listing_test.go`
- Modify: `backend/cmd/api/main.go`

**Interfaces:**
- Consumes: `service.UserStore`, `ValidationError`, `ErrForbidden`, `invalid()` (Task 2); `memstore.Users` (Task 2); `middleware.OptionalAuth`, `middleware.UserID` (Task 2); `testutil.SeedUser` (Task 2)
- Produces:
  - `domain.Listing` (+ `OwnerVerificationStatus`, `ExpiryNotifiedAt`), enums com método `Valid() bool`
  - `repository.ListingFilter{Status, Category, UserID *uuid.UUID, Limit, Offset int}`
  - `service.ListingStore` (interface): `Create(ctx, domain.Listing) error`, `List(ctx, repository.ListingFilter) ([]domain.Listing, error)`, `GetByID(ctx, uuid.UUID) (domain.Listing, error)`, `Update(ctx, domain.Listing) error`, `Delete(ctx, uuid.UUID) error`
  - `repository.NewListingRepo(*pgxpool.Pool) *ListingRepo`; `memstore.NewListings(users *memstore.Users) *memstore.Listings`
  - `service.ListingDeps{Listings ListingStore; Users UserStore; Files FileStore; Notifier Notifier; AppURL string}` — `Files`/`Notifier`/`AppURL` só passam a ser usados nas Tasks 7 e 9
  - `service.NewListingService(ListingDeps) *ListingService` — campo `Now func() time.Time`
  - `service.ListingTTL = 30*24h`, `service.PageSize = 20`, `service.MaxPhotos = 6`
  - `service.ListingInput` (JSON: `title, description, price, category, contact_phone, contact_whatsapp, contact_visibility`)
  - `service.ListingPage{Items []domain.Listing "items"; HasMore bool "has_more"}`
  - Métodos: `Create(ctx, ownerID, ListingInput) (domain.Listing, error)`, `Feed(ctx, category, page int, viewer *uuid.UUID) (ListingPage, error)`, `Get(ctx, id, viewer *uuid.UUID) (domain.Listing, error)`, `Mine(ctx, ownerID) ([]domain.Listing, error)`, `Renew(ctx, ownerID, id) (domain.Listing, error)`, `SetStatus(ctx, ownerID, id, domain.ListingStatus) (domain.Listing, error)`, `Delete(ctx, ownerID, id) error`, `owned(ctx, ownerID, id)` (interno)
  - Rotas: `GET /listings?category=&page=`, `GET /listings/:id` (auth opcional); `POST /listings`, `GET /me/listings`, `PATCH /listings/:id/renew`, `PATCH /listings/:id/status`, `DELETE /listings/:id` (autenticadas)
  - Teste: `(*testAPI).createListing(t, token, body) domain.Listing`, `validListingBody() map[string]any`

- [ ] **Step 1: Migration e domínio**

`migrations/000003_create_listings.up.sql`:
```sql
CREATE TYPE listing_category AS ENUM ('sale', 'giveaway', 'service', 'wanted');
CREATE TYPE listing_status AS ENUM ('active', 'paused', 'sold', 'expired');
CREATE TYPE contact_visibility AS ENUM ('public', 'registered_only');

CREATE TABLE listings (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title              TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    price              NUMERIC(12,2),
    category           listing_category NOT NULL,
    photos             TEXT[] NOT NULL DEFAULT '{}',
    contact_phone      TEXT,
    contact_whatsapp   TEXT,
    contact_visibility contact_visibility NOT NULL DEFAULT 'public',
    status             listing_status NOT NULL DEFAULT 'active',
    expires_at         TIMESTAMPTZ NOT NULL,
    expiry_notified_at TIMESTAMPTZ,            -- aviso de expiração já enviado (Task 9)
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_listings_feed ON listings (status, created_at DESC);
CREATE INDEX idx_listings_expires_at ON listings (expires_at) WHERE status = 'active';
CREATE INDEX idx_listings_user_id ON listings (user_id);
```

`migrations/000003_create_listings.down.sql`:
```sql
DROP TABLE listings;
DROP TYPE contact_visibility;
DROP TYPE listing_status;
DROP TYPE listing_category;
```

`internal/domain/listing.go`:
```go
package domain

import (
    "time"

    "github.com/google/uuid"
)

type ListingCategory string

const (
    CategorySale     ListingCategory = "sale"
    CategoryGiveaway ListingCategory = "giveaway"
    CategoryService  ListingCategory = "service"
    CategoryWanted   ListingCategory = "wanted"
)

func (c ListingCategory) Valid() bool {
    switch c {
    case CategorySale, CategoryGiveaway, CategoryService, CategoryWanted:
        return true
    }
    return false
}

type ListingStatus string

const (
    ListingActive  ListingStatus = "active"
    ListingPaused  ListingStatus = "paused"
    ListingSold    ListingStatus = "sold"
    ListingExpired ListingStatus = "expired"
)

type ContactVisibility string

const (
    ContactPublic         ContactVisibility = "public"
    ContactRegisteredOnly ContactVisibility = "registered_only"
)

func (v ContactVisibility) Valid() bool { return v == ContactPublic || v == ContactRegisteredOnly }

type Listing struct {
    ID                uuid.UUID         `json:"id"`
    UserID            uuid.UUID         `json:"user_id"`
    Title             string            `json:"title"`
    Description       string            `json:"description"`
    Price             *float64          `json:"price,omitempty"`
    Category          ListingCategory   `json:"category"`
    Photos            []string          `json:"photos"`
    ContactPhone      *string           `json:"contact_phone,omitempty"`
    ContactWhatsApp   *string           `json:"contact_whatsapp,omitempty"`
    ContactVisibility ContactVisibility `json:"contact_visibility"`
    Status            ListingStatus     `json:"status"`
    ExpiresAt         time.Time         `json:"expires_at"`
    ExpiryNotifiedAt  *time.Time        `json:"-"`
    CreatedAt         time.Time         `json:"created_at"`

    // Somente leitura, vem do JOIN com users — alimenta o badge "Verificação em andamento".
    OwnerVerificationStatus VerificationStatus `json:"owner_verification_status"`
}
```

- [ ] **Step 2: Escrever testes do ListingRepo**

Adicionar a `internal/testutil/testutil.go` (imports: `time`, `domain`):
```go
// NewListing monta um anúncio ativo válido do usuário (não persiste).
func NewListing(userID uuid.UUID, title string) domain.Listing {
    now := time.Now().Truncate(time.Microsecond) // precisão do TIMESTAMPTZ
    phone := "11999990000"
    return domain.Listing{
        ID: uuid.New(), UserID: userID, Title: title, Category: domain.CategoryGiveaway,
        Photos: []string{}, ContactPhone: &phone, ContactVisibility: domain.ContactPublic,
        Status: domain.ListingActive, ExpiresAt: now.Add(30 * 24 * time.Hour), CreatedAt: now,
    }
}
```

`internal/repository/listing_repo_test.go`:
```go
package repository_test

import (
    "context"
    "testing"
    "time"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/testutil"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestListingRepo_CreateAndGetByID_IncludesOwnerStatus(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewListingRepo(pool)
    ctx := context.Background()
    l := testutil.NewListing(testutil.SeedUser(t, pool), "TV 50 polegadas")
    price := 800.0
    l.Category, l.Price = domain.CategorySale, &price

    require.NoError(t, repo.Create(ctx, l))
    got, err := repo.GetByID(ctx, l.ID)

    require.NoError(t, err)
    assert.Equal(t, "TV 50 polegadas", got.Title)
    assert.Equal(t, 800.0, *got.Price)
    assert.Equal(t, domain.VerificationPending, got.OwnerVerificationStatus)
    assert.Equal(t, []string{}, got.Photos)
}

func TestListingRepo_ListFiltersByUserAndStatusNewestFirst(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewListingRepo(pool)
    ctx := context.Background()
    owner := testutil.SeedUser(t, pool)

    older := testutil.NewListing(owner, "antigo")
    older.CreatedAt = older.CreatedAt.Add(-time.Hour)
    newer := testutil.NewListing(owner, "novo")
    paused := testutil.NewListing(owner, "pausado")
    paused.Status = domain.ListingPaused
    for _, l := range []domain.Listing{older, newer, paused} {
        require.NoError(t, repo.Create(ctx, l))
    }

    active, err := repo.List(ctx, repository.ListingFilter{UserID: &owner, Status: domain.ListingActive})
    require.NoError(t, err)
    require.Len(t, active, 2)
    assert.Equal(t, "novo", active[0].Title)

    page, err := repo.List(ctx, repository.ListingFilter{UserID: &owner, Limit: 1, Offset: 1})
    require.NoError(t, err)
    require.Len(t, page, 1)
}

func TestListingRepo_UpdatePersistsExpiryAndStatus(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewListingRepo(pool)
    ctx := context.Background()
    l := testutil.NewListing(testutil.SeedUser(t, pool), "renovável")
    require.NoError(t, repo.Create(ctx, l))

    l.Status = domain.ListingExpired
    l.ExpiresAt = l.ExpiresAt.Add(10 * 24 * time.Hour)
    l.Photos = []string{"http://x/1.jpg"}
    require.NoError(t, repo.Update(ctx, l))

    got, err := repo.GetByID(ctx, l.ID)
    require.NoError(t, err)
    assert.Equal(t, domain.ListingExpired, got.Status)
    assert.WithinDuration(t, l.ExpiresAt, got.ExpiresAt, time.Second)
    assert.Equal(t, []string{"http://x/1.jpg"}, got.Photos)
}

func TestListingRepo_Delete(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewListingRepo(pool)
    ctx := context.Background()
    l := testutil.NewListing(testutil.SeedUser(t, pool), "apagar")
    require.NoError(t, repo.Create(ctx, l))

    require.NoError(t, repo.Delete(ctx, l.ID))
    _, err := repo.GetByID(ctx, l.ID)
    assert.ErrorIs(t, err, repository.ErrNotFound)
    assert.ErrorIs(t, repo.Delete(ctx, uuid.New()), repository.ErrNotFound)
}
```

- [ ] **Step 3: Rodar para confirmar FAIL**

```bash
go test ./internal/repository/... -run TestListingRepo -v
```

Expected: FAIL — `repository.NewListingRepo` não existe.

- [ ] **Step 4: Implementar `internal/repository/listing_repo.go`**

```go
package repository

import (
    "context"
    "errors"
    "fmt"
    "strings"

    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
    "example.com/cecap-marketplace/internal/domain"
)

type ListingFilter struct {
    Status   domain.ListingStatus   // vazio = qualquer
    Category domain.ListingCategory // vazio = qualquer
    UserID   *uuid.UUID
    Limit    int // 0 = sem limite
    Offset   int
}

type ListingRepo struct{ db *pgxpool.Pool }

func NewListingRepo(db *pgxpool.Pool) *ListingRepo { return &ListingRepo{db: db} }

const listingSelect = `
SELECT l.id, l.user_id, l.title, l.description, l.price, l.category, l.photos,
       l.contact_phone, l.contact_whatsapp, l.contact_visibility, l.status,
       l.expires_at, l.expiry_notified_at, l.created_at, u.verification_status
FROM listings l JOIN users u ON u.id = l.user_id`

func (r *ListingRepo) Create(ctx context.Context, l domain.Listing) error {
    _, err := r.db.Exec(ctx, `
        INSERT INTO listings
            (id, user_id, title, description, price, category, photos,
             contact_phone, contact_whatsapp, contact_visibility, status, expires_at, created_at)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
        l.ID, l.UserID, l.Title, l.Description, l.Price, l.Category, l.Photos,
        l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility, l.Status, l.ExpiresAt, l.CreatedAt,
    )
    return mapPgError(err)
}

func (r *ListingRepo) List(ctx context.Context, f ListingFilter) ([]domain.Listing, error) {
    var where []string
    var args []any
    add := func(cond string, v any) {
        args = append(args, v)
        where = append(where, fmt.Sprintf(cond, len(args)))
    }
    if f.Status != "" {
        add("l.status = $%d", f.Status)
    }
    if f.Category != "" {
        add("l.category = $%d", f.Category)
    }
    if f.UserID != nil {
        add("l.user_id = $%d", *f.UserID)
    }

    q := listingSelect
    if len(where) > 0 {
        q += " WHERE " + strings.Join(where, " AND ")
    }
    q += " ORDER BY l.created_at DESC, l.id"
    if f.Limit > 0 {
        args = append(args, f.Limit, f.Offset)
        q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
    }
    return r.query(ctx, q, args...)
}

func (r *ListingRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Listing, error) {
    var l domain.Listing
    err := scanListing(r.db.QueryRow(ctx, listingSelect+" WHERE l.id = $1", id), &l)
    if errors.Is(err, pgx.ErrNoRows) {
        return domain.Listing{}, ErrNotFound
    }
    return l, err
}

// Update grava todos os campos mutáveis. A checagem de dono fica no service.
func (r *ListingRepo) Update(ctx context.Context, l domain.Listing) error {
    tag, err := r.db.Exec(ctx, `
        UPDATE listings SET title=$2, description=$3, price=$4, category=$5, photos=$6,
            contact_phone=$7, contact_whatsapp=$8, contact_visibility=$9, status=$10,
            expires_at=$11, expiry_notified_at=$12
        WHERE id=$1`,
        l.ID, l.Title, l.Description, l.Price, l.Category, l.Photos,
        l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility, l.Status,
        l.ExpiresAt, l.ExpiryNotifiedAt,
    )
    if err != nil {
        return err
    }
    if tag.RowsAffected() == 0 {
        return ErrNotFound
    }
    return nil
}

func (r *ListingRepo) Delete(ctx context.Context, id uuid.UUID) error {
    tag, err := r.db.Exec(ctx, `DELETE FROM listings WHERE id = $1`, id)
    if err != nil {
        return err
    }
    if tag.RowsAffected() == 0 {
        return ErrNotFound
    }
    return nil
}

func (r *ListingRepo) query(ctx context.Context, q string, args ...any) ([]domain.Listing, error) {
    rows, err := r.db.Query(ctx, q, args...)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    result := []domain.Listing{}
    for rows.Next() {
        var l domain.Listing
        if err := scanListing(rows, &l); err != nil {
            return nil, err
        }
        result = append(result, l)
    }
    return result, rows.Err()
}

func scanListing(row pgx.Row, l *domain.Listing) error {
    return row.Scan(&l.ID, &l.UserID, &l.Title, &l.Description, &l.Price, &l.Category, &l.Photos,
        &l.ContactPhone, &l.ContactWhatsApp, &l.ContactVisibility, &l.Status,
        &l.ExpiresAt, &l.ExpiryNotifiedAt, &l.CreatedAt, &l.OwnerVerificationStatus)
}
```

- [ ] **Step 5: Rodar testes do ListingRepo**

```bash
go test ./internal/repository/... -v
```

Expected: PASS.

- [ ] **Step 6: Interface `ListingStore` e store em memória**

Adicionar a `internal/service/ports.go` (import `repository`):
```go
type ListingStore interface {
    Create(ctx context.Context, l domain.Listing) error
    List(ctx context.Context, f repository.ListingFilter) ([]domain.Listing, error)
    GetByID(ctx context.Context, id uuid.UUID) (domain.Listing, error)
    Update(ctx context.Context, l domain.Listing) error
    Delete(ctx context.Context, id uuid.UUID) error
}
```

Também declare agora, vazias por enquanto, as interfaces usadas pelo `ListingDeps` (preenchidas nas Tasks 7 e 8):
```go
type FileStore interface{}  // Task 7 define os métodos
type Notifier interface{}   // Task 8 define os métodos
```

`internal/service/memstore/listings.go` — implementa `service.ListingStore` espelhando o SQL:
- guarda `map[uuid.UUID]domain.Listing` com `sync.Mutex`; `NewListings(users *Users)`
- `Create`: copia o slice `Photos` (nunca `nil`: use `[]string{}`)
- `List`: filtra por `Status`/`Category`/`UserID`, ordena por `CreatedAt` desc e depois `ID.String()`, aplica `Offset`/`Limit` (0 = sem limite)
- `GetByID`/`Update`/`Delete`: `repository.ErrNotFound` quando não existe
- toda leitura preenche `OwnerVerificationStatus` consultando `users.GetByID` (o JOIN do SQL)

- [ ] **Step 7: Escrever testes do ListingService**

`internal/service/listing_service_test.go`:
```go
package service_test

import (
    "context"
    "testing"
    "time"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/service"
    "example.com/cecap-marketplace/internal/service/memstore"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

var t0 = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

type listingFixture struct {
    svc      *service.ListingService
    users    *memstore.Users
    listings *memstore.Listings
    clock    *time.Time
}

func newListingFixture(t *testing.T) *listingFixture {
    t.Helper()
    users := memstore.NewUsers()
    listings := memstore.NewListings(users)
    svc := service.NewListingService(service.ListingDeps{Listings: listings, Users: users})
    clock := t0
    svc.Now = func() time.Time { return clock }
    return &listingFixture{svc: svc, users: users, listings: listings, clock: &clock}
}

func (f *listingFixture) user(t *testing.T) uuid.UUID {
    t.Helper()
    id := uuid.New()
    require.NoError(t, f.users.Create(context.Background(), domain.User{
        ID: id, Email: id.String() + "@x.com", VerificationStatus: domain.VerificationPending,
    }))
    return id
}

func ptr[T any](v T) *T { return &v }

func saleInput() service.ListingInput {
    return service.ListingInput{
        Title: "Bicicleta aro 29", Category: domain.CategorySale, Price: ptr(450.0),
        ContactWhatsApp: ptr("11988887777"), ContactVisibility: domain.ContactPublic,
    }
}

func TestCreate_SetsActiveAnd30DayExpiry(t *testing.T) {
    f := newListingFixture(t)
    l, err := f.svc.Create(context.Background(), f.user(t), saleInput())

    require.NoError(t, err)
    assert.Equal(t, domain.ListingActive, l.Status)
    assert.Equal(t, t0.Add(30*24*time.Hour), l.ExpiresAt)
    assert.Equal(t, domain.VerificationPending, l.OwnerVerificationStatus, "anúncio de usuário pendente é aceito")
}

func TestCreate_Validation(t *testing.T) {
    cases := map[string]struct {
        mutate func(*service.ListingInput)
        field  string
    }{
        "venda sem preço":       {func(in *service.ListingInput) { in.Price = nil }, "price"},
        "venda com preço zero":  {func(in *service.ListingInput) { in.Price = ptr(0.0) }, "price"},
        "serviço preço negativo": {func(in *service.ListingInput) { in.Category = domain.CategoryService; in.Price = ptr(-1.0) }, "price"},
        "título curto":          {func(in *service.ListingInput) { in.Title = " ab " }, "title"},
        "categoria inválida":    {func(in *service.ListingInput) { in.Category = "troca" }, "category"},
        "sem contato":           {func(in *service.ListingInput) { in.ContactWhatsApp = ptr("  ") }, "contact"},
        "visibilidade inválida": {func(in *service.ListingInput) { in.ContactVisibility = "amigos" }, "contact_visibility"},
    }
    for name, tc := range cases {
        t.Run(name, func(t *testing.T) {
            f := newListingFixture(t)
            in := saleInput()
            tc.mutate(&in)

            _, err := f.svc.Create(context.Background(), f.user(t), in)

            var verr *service.ValidationError
            require.ErrorAs(t, err, &verr)
            assert.Equal(t, tc.field, verr.Field)
        })
    }
}

func TestCreate_GiveawayDropsPriceAndServiceAllowsNoPrice(t *testing.T) {
    f := newListingFixture(t)
    owner := f.user(t)

    in := saleInput()
    in.Category = domain.CategoryGiveaway
    l, err := f.svc.Create(context.Background(), owner, in)
    require.NoError(t, err)
    assert.Nil(t, l.Price)

    in.Category, in.Price = domain.CategoryService, nil
    _, err = f.svc.Create(context.Background(), owner, in)
    assert.NoError(t, err)
}

func TestFeed_HidesRegisteredOnlyContactForAnonymous(t *testing.T) {
    f := newListingFixture(t)
    in := saleInput()
    in.ContactVisibility = domain.ContactRegisteredOnly
    _, err := f.svc.Create(context.Background(), f.user(t), in)
    require.NoError(t, err)

    anon, err := f.svc.Feed(context.Background(), "", 1, nil)
    require.NoError(t, err)
    require.Len(t, anon.Items, 1)
    assert.Nil(t, anon.Items[0].ContactWhatsApp)

    viewer := f.user(t)
    logged, err := f.svc.Feed(context.Background(), "", 1, &viewer)
    require.NoError(t, err)
    assert.Equal(t, "11988887777", *logged.Items[0].ContactWhatsApp)
}

func TestFeed_OnlyActiveNewestFirstAndPaginated(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    for i := 0; i < service.PageSize+1; i++ {
        *f.clock = t0.Add(time.Duration(i) * time.Minute)
        _, err := f.svc.Create(ctx, owner, saleInput())
        require.NoError(t, err)
    }
    last, err := f.svc.Create(ctx, owner, saleInput())
    require.NoError(t, err)
    _, err = f.svc.SetStatus(ctx, owner, last.ID, domain.ListingPaused)
    require.NoError(t, err)

    page1, err := f.svc.Feed(ctx, "", 1, nil)
    require.NoError(t, err)
    assert.Len(t, page1.Items, service.PageSize)
    assert.True(t, page1.HasMore)
    assert.True(t, page1.Items[0].CreatedAt.After(page1.Items[1].CreatedAt))

    page2, err := f.svc.Feed(ctx, "", 2, nil)
    require.NoError(t, err)
    assert.Len(t, page2.Items, 1, "o pausado não aparece no feed")
    assert.False(t, page2.HasMore)
}

func TestFeed_FiltersCategoryAndRejectsInvalid(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    _, err := f.svc.Create(ctx, f.user(t), saleInput())
    require.NoError(t, err)

    gifts, err := f.svc.Feed(ctx, domain.CategoryGiveaway, 1, nil)
    require.NoError(t, err)
    assert.Empty(t, gifts.Items)
    assert.NotNil(t, gifts.Items, "lista vazia vira [] no JSON, não null")

    _, err = f.svc.Feed(ctx, "troca", 1, nil)
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr)
}

func TestGet_NonActiveOnlyVisibleToOwner(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner, other := f.user(t), f.user(t)
    l, err := f.svc.Create(ctx, owner, saleInput())
    require.NoError(t, err)
    _, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingSold)
    require.NoError(t, err)

    _, err = f.svc.Get(ctx, l.ID, &other)
    assert.ErrorIs(t, err, repository.ErrNotFound)
    _, err = f.svc.Get(ctx, l.ID, nil)
    assert.ErrorIs(t, err, repository.ErrNotFound)
    got, err := f.svc.Get(ctx, l.ID, &owner)
    require.NoError(t, err)
    assert.Equal(t, domain.ListingSold, got.Status)
}

func TestRenew_ExpiredBecomesActive(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, err := f.svc.Create(ctx, owner, saleInput())
    require.NoError(t, err)
    l.Status = domain.ListingExpired
    l.ExpiryNotifiedAt = ptr(t0)
    require.NoError(t, f.listings.Update(ctx, l))

    *f.clock = t0.Add(40 * 24 * time.Hour)
    renewed, err := f.svc.Renew(ctx, owner, l.ID)

    require.NoError(t, err)
    assert.Equal(t, domain.ListingActive, renewed.Status)
    assert.Equal(t, f.clock.Add(30*24*time.Hour), renewed.ExpiresAt)
    assert.Nil(t, renewed.ExpiryNotifiedAt, "novo ciclo: o aviso de expiração pode ser enviado de novo")
}

func TestRenew_SoldFails(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())
    _, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingSold)
    require.NoError(t, err)

    _, err = f.svc.Renew(ctx, owner, l.ID)
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr)
}

func TestSetStatus_Transitions(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())

    paused, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
    require.NoError(t, err)
    assert.Equal(t, domain.ListingPaused, paused.Status)

    active, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingActive)
    require.NoError(t, err)
    assert.Equal(t, domain.ListingActive, active.Status)

    _, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingExpired)
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr, "expirar é papel do job, não do usuário")
}

func TestOwnership_OtherUserIsForbidden(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner, intruder := f.user(t), f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())

    _, err := f.svc.Renew(ctx, intruder, l.ID)
    assert.ErrorIs(t, err, service.ErrForbidden)
    _, err = f.svc.SetStatus(ctx, intruder, l.ID, domain.ListingSold)
    assert.ErrorIs(t, err, service.ErrForbidden)
    assert.ErrorIs(t, f.svc.Delete(ctx, intruder, l.ID), service.ErrForbidden)
    assert.NoError(t, f.svc.Delete(ctx, owner, l.ID))
}

func TestMine_ReturnsAllStatusesWithContact(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    in := saleInput()
    in.ContactVisibility = domain.ContactRegisteredOnly
    l, _ := f.svc.Create(ctx, owner, in)
    _, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
    require.NoError(t, err)
    _, _ = f.svc.Create(ctx, f.user(t), saleInput()) // de outro usuário

    mine, err := f.svc.Mine(ctx, owner)

    require.NoError(t, err)
    require.Len(t, mine, 1)
    assert.Equal(t, domain.ListingPaused, mine[0].Status)
    assert.NotNil(t, mine[0].ContactWhatsApp)
}
```

- [ ] **Step 8: Rodar para confirmar FAIL**

```bash
go test ./internal/service/... -run 'TestCreate|TestFeed|TestGet|TestRenew|TestSetStatus|TestOwnership|TestMine' -v
```

Expected: FAIL — `service.NewListingService` não existe.

- [ ] **Step 9: Implementar `internal/service/listing_service.go`**

```go
package service

import (
    "context"
    "strings"
    "time"
    "unicode/utf8"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
)

const (
    ListingTTL = 30 * 24 * time.Hour
    PageSize   = 20
    MaxPhotos  = 6
)

// ListingDeps usa struct para que dependências novas (Tasks 7 e 9) não mudem a assinatura do construtor.
type ListingDeps struct {
    Listings ListingStore
    Users    UserStore
    Files    FileStore // Task 7
    Notifier Notifier  // Task 9
    AppURL   string    // Task 9: link de renovação no e-mail
}

type ListingService struct {
    d   ListingDeps
    Now func() time.Time
}

func NewListingService(d ListingDeps) *ListingService {
    return &ListingService{d: d, Now: time.Now}
}

type ListingInput struct {
    Title             string                   `json:"title"`
    Description       string                   `json:"description"`
    Price             *float64                 `json:"price"`
    Category          domain.ListingCategory   `json:"category"`
    ContactPhone      *string                  `json:"contact_phone"`
    ContactWhatsApp   *string                  `json:"contact_whatsapp"`
    ContactVisibility domain.ContactVisibility `json:"contact_visibility"`
}

type ListingPage struct {
    Items   []domain.Listing `json:"items"`
    HasMore bool             `json:"has_more"`
}

func (s *ListingService) Create(ctx context.Context, ownerID uuid.UUID, in ListingInput) (domain.Listing, error) {
    in, err := normalizeListing(in)
    if err != nil {
        return domain.Listing{}, err
    }
    now := s.Now()
    l := domain.Listing{
        ID: uuid.New(), UserID: ownerID,
        Title: in.Title, Description: in.Description, Price: in.Price, Category: in.Category,
        Photos:       []string{},
        ContactPhone: in.ContactPhone, ContactWhatsApp: in.ContactWhatsApp, ContactVisibility: in.ContactVisibility,
        Status: domain.ListingActive, ExpiresAt: now.Add(ListingTTL), CreatedAt: now,
    }
    if err := s.d.Listings.Create(ctx, l); err != nil {
        return domain.Listing{}, err
    }
    return s.d.Listings.GetByID(ctx, l.ID) // relê para trazer owner_verification_status
}

// Feed devolve anúncios ativos, do mais novo para o mais antigo, PageSize por página.
func (s *ListingService) Feed(ctx context.Context, category domain.ListingCategory, page int, viewer *uuid.UUID) (ListingPage, error) {
    if category != "" && !category.Valid() {
        return ListingPage{}, invalid("category", "categoria inválida")
    }
    if page < 1 {
        page = 1
    }
    items, err := s.d.Listings.List(ctx, repository.ListingFilter{
        Status: domain.ListingActive, Category: category,
        Limit: PageSize + 1, Offset: (page - 1) * PageSize, // +1 para saber se há próxima página
    })
    if err != nil {
        return ListingPage{}, err
    }
    hasMore := len(items) > PageSize
    if hasMore {
        items = items[:PageSize]
    }
    for i := range items {
        redactContact(&items[i], viewer)
    }
    if items == nil {
        items = []domain.Listing{}
    }
    return ListingPage{Items: items, HasMore: hasMore}, nil
}

// Get devolve o anúncio. Anúncio não ativo só é visível para o dono.
func (s *ListingService) Get(ctx context.Context, id uuid.UUID, viewer *uuid.UUID) (domain.Listing, error) {
    l, err := s.d.Listings.GetByID(ctx, id)
    if err != nil {
        return domain.Listing{}, err
    }
    isOwner := viewer != nil && *viewer == l.UserID
    if l.Status != domain.ListingActive && !isOwner {
        return domain.Listing{}, repository.ErrNotFound
    }
    redactContact(&l, viewer)
    return l, nil
}

func (s *ListingService) Mine(ctx context.Context, ownerID uuid.UUID) ([]domain.Listing, error) {
    return s.d.Listings.List(ctx, repository.ListingFilter{UserID: &ownerID, Limit: 100})
}

func (s *ListingService) Renew(ctx context.Context, ownerID, id uuid.UUID) (domain.Listing, error) {
    l, err := s.owned(ctx, ownerID, id)
    if err != nil {
        return domain.Listing{}, err
    }
    if l.Status == domain.ListingSold {
        return domain.Listing{}, invalid("status", "anúncio vendido não pode ser renovado")
    }
    l.Status = domain.ListingActive
    l.ExpiresAt = s.Now().Add(ListingTTL)
    l.ExpiryNotifiedAt = nil
    return l, s.d.Listings.Update(ctx, l)
}

// SetStatus aplica as transições permitidas ao dono:
// active→paused, paused→active, (active|paused|expired)→sold. Expirar é papel do job.
func (s *ListingService) SetStatus(ctx context.Context, ownerID, id uuid.UUID, status domain.ListingStatus) (domain.Listing, error) {
    l, err := s.owned(ctx, ownerID, id)
    if err != nil {
        return domain.Listing{}, err
    }
    ok := false
    switch status {
    case domain.ListingPaused:
        ok = l.Status == domain.ListingActive
    case domain.ListingActive:
        ok = l.Status == domain.ListingPaused
    case domain.ListingSold:
        ok = l.Status != domain.ListingSold
    }
    if !ok {
        return domain.Listing{}, invalid("status", "mudança de status não permitida")
    }
    l.Status = status
    return l, s.d.Listings.Update(ctx, l)
}

func (s *ListingService) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
    if _, err := s.owned(ctx, ownerID, id); err != nil {
        return err
    }
    return s.d.Listings.Delete(ctx, id)
}

func (s *ListingService) owned(ctx context.Context, ownerID, id uuid.UUID) (domain.Listing, error) {
    l, err := s.d.Listings.GetByID(ctx, id)
    if err != nil {
        return domain.Listing{}, err
    }
    if l.UserID != ownerID {
        return domain.Listing{}, ErrForbidden
    }
    return l, nil
}

// redactContact aplica contact_visibility: visitante anônimo não vê contato registered_only.
func redactContact(l *domain.Listing, viewer *uuid.UUID) {
    if l.ContactVisibility == domain.ContactRegisteredOnly && viewer == nil {
        l.ContactPhone, l.ContactWhatsApp = nil, nil
    }
}

func trimOrNil(s *string) *string {
    if s == nil {
        return nil
    }
    v := strings.TrimSpace(*s)
    if v == "" {
        return nil
    }
    return &v
}

func normalizeListing(in ListingInput) (ListingInput, error) {
    in.Title = strings.TrimSpace(in.Title)
    in.Description = strings.TrimSpace(in.Description)
    in.ContactPhone = trimOrNil(in.ContactPhone)
    in.ContactWhatsApp = trimOrNil(in.ContactWhatsApp)
    if in.ContactVisibility == "" {
        in.ContactVisibility = domain.ContactPublic
    }

    if n := utf8.RuneCountInString(in.Title); n < 3 || n > 100 {
        return in, invalid("title", "o título deve ter entre 3 e 100 caracteres")
    }
    if !in.Category.Valid() {
        return in, invalid("category", "categoria inválida")
    }
    if !in.ContactVisibility.Valid() {
        return in, invalid("contact_visibility", "visibilidade de contato inválida")
    }
    if in.ContactPhone == nil && in.ContactWhatsApp == nil {
        return in, invalid("contact", "informe telefone ou WhatsApp")
    }
    switch in.Category {
    case domain.CategorySale:
        if in.Price == nil || *in.Price <= 0 {
            return in, invalid("price", "informe o preço da venda")
        }
    case domain.CategoryGiveaway:
        in.Price = nil // desapego não exibe preço
    default:
        if in.Price != nil && *in.Price < 0 {
            return in, invalid("price", "preço inválido")
        }
    }
    return in, nil
}
```

- [ ] **Step 10: Rodar testes do ListingService**

```bash
go test ./internal/service/... -v
```

Expected: PASS.

- [ ] **Step 11: Escrever testes de rota de anúncios**

Modificar `internal/router/api_test.go`: `testAPI` ganha `listings *memstore.Listings` e `listingSvc *service.ListingService`; em `newTestAPI`:
```go
    a.listings = memstore.NewListings(a.users)
    a.listingSvc = service.NewListingService(service.ListingDeps{Listings: a.listings, Users: a.users})
    a.h = router.New(router.Deps{Condos: a.condos, Auth: a.auth, Listings: a.listingSvc})
```
e os helpers:
```go
func validListingBody() map[string]any {
    return map[string]any{
        "title": "Sofá 3 lugares", "category": "sale", "price": 350,
        "contact_phone": "11977776666", "contact_visibility": "public",
    }
}

func (a *testAPI) createListing(t *testing.T, token string, body map[string]any) domain.Listing {
    t.Helper()
    rec := a.do(t, http.MethodPost, "/listings", body, token)
    require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
    return decodeBody[domain.Listing](t, rec)
}
```

`internal/router/listing_test.go`:
```go
package router_test

import (
    "net/http"
    "testing"

    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/service"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestListingRoutes_CreateRequiresAuth(t *testing.T) {
    rec := newTestAPI(t).do(t, http.MethodPost, "/listings", validListingBody(), "")
    assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestListingRoutes_CreateValidation400(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "v@example.com")
    body := validListingBody()
    delete(body, "price")

    rec := api.do(t, http.MethodPost, "/listings", body, token)

    assert.Equal(t, http.StatusBadRequest, rec.Code)
    assert.Equal(t, "price", decodeBody[map[string]string](t, rec)["field"])
}

func TestListingRoutes_FeedRedactsContact(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "c@example.com")
    body := validListingBody()
    body["contact_visibility"] = "registered_only"
    api.createListing(t, token, body)

    anon := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings", nil, ""))
    item := anon["items"].([]any)[0].(map[string]any)
    assert.NotContains(t, item, "contact_phone")
    assert.Equal(t, "pending", item["owner_verification_status"])

    logged := decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/listings", nil, token))
    assert.Equal(t, "11977776666", *logged.Items[0].ContactPhone)
}

func TestListingRoutes_GetByID(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "g@example.com")
    l := api.createListing(t, token, validListingBody())

    assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, "").Code)
    assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodGet, "/listings/nao-e-uuid", nil, "").Code)
    assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/listings/00000000-0000-0000-0000-000000000000", nil, "").Code)
}

func TestListingRoutes_RenewByOtherUser403(t *testing.T) {
    api := newTestAPI(t)
    owner, _ := api.signUp(t, "o@example.com")
    intruder, _ := api.signUp(t, "i@example.com")
    l := api.createListing(t, owner, validListingBody())

    rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String()+"/renew", nil, intruder)
    assert.Equal(t, http.StatusForbidden, rec.Code)

    rec = api.do(t, http.MethodPatch, "/listings/"+l.ID.String()+"/renew", nil, owner)
    assert.Equal(t, http.StatusOK, rec.Code)
}

func TestListingRoutes_MineIncludesPausedAndDeleteWorks(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "mine@example.com")
    l := api.createListing(t, token, validListingBody())

    rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String()+"/status", map[string]string{"status": "paused"}, token)
    require.Equal(t, http.StatusOK, rec.Code)

    mine := decodeBody[[]domain.Listing](t, api.do(t, http.MethodGet, "/me/listings", nil, token))
    require.Len(t, mine, 1)
    assert.Equal(t, domain.ListingPaused, mine[0].Status)

    assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodDelete, "/listings/"+l.ID.String(), nil, token).Code)
    assert.Empty(t, decodeBody[[]domain.Listing](t, api.do(t, http.MethodGet, "/me/listings", nil, token)))
}
```

- [ ] **Step 12: Rodar para confirmar FAIL**

```bash
go test ./internal/router/...
```

Expected: FAIL — `router.Deps` não tem campo `Listings`.

- [ ] **Step 13: Implementar helpers de request e o handler**

Adicionar a `internal/handler/respond.go` (imports: `uuid`, `middleware`):
```go
// paramID lê :id da rota; responde 400 e retorna false se não for UUID.
func paramID(c *gin.Context) (uuid.UUID, bool) {
    id, err := uuid.Parse(c.Param("id"))
    if err != nil {
        writeError(c, http.StatusBadRequest, "id inválido")
        return uuid.Nil, false
    }
    return id, true
}

// currentUser é o usuário autenticado (rotas atrás de RequireAuth).
func currentUser(c *gin.Context) uuid.UUID {
    id, _ := middleware.UserID(c)
    return id
}

// viewer é o usuário, se houver (rotas atrás de OptionalAuth).
func viewer(c *gin.Context) *uuid.UUID {
    if id, ok := middleware.UserID(c); ok {
        return &id
    }
    return nil
}
```

`internal/handler/listing_handler.go` — `NewListingHandler(*service.ListingService) *ListingHandler` com um método `func (h *ListingHandler) X(c *gin.Context)` por rota. Cada método: lê entrada (`paramID`, `bindJSON`, `c.Query`), chama o service com `c.Request.Context()`, responde com `c.JSON` / `c.Status` ou `writeServiceError`:

| Método | Rota | Entrada | Chamada | Sucesso |
|---|---|---|---|---|
| `Feed` | `GET /listings` | `c.Query("category")`, `c.Query("page")` (`strconv.Atoi`, erro → 1) | `Feed(ctx, domain.ListingCategory(category), page, viewer(c))` | 200 `ListingPage` |
| `Get` | `GET /listings/:id` | `paramID` | `Get(ctx, id, viewer(c))` | 200 |
| `Create` | `POST /listings` | `bindJSON` em `service.ListingInput` | `Create(ctx, currentUser(c), in)` | 201 |
| `Mine` | `GET /me/listings` | — | `Mine(ctx, currentUser(c))` | 200 |
| `Renew` | `PATCH /listings/:id/renew` | `paramID` | `Renew(...)` | 200 |
| `SetStatus` | `PATCH /listings/:id/status` | `paramID` + `bindJSON` de `{"status": "..."}` | `SetStatus(...)` | 200 |
| `Delete` | `DELETE /listings/:id` | `paramID` | `Delete(...)` | 204 (`c.Status(http.StatusNoContent)`) |

- [ ] **Step 14: Registrar rotas**

Em `internal/router/router.go`: `Deps` ganha `Listings *service.ListingService`. Em `New`:
```go
    listH := handler.NewListingHandler(d.Listings)

    // Públicas, mas identificam o usuário se houver token (contato registered_only)
    public := r.Group("", middleware.OptionalAuth(d.Auth))
    public.GET("/listings", listH.Feed)
    public.GET("/listings/:id", listH.Get)
```
e no grupo `authed`:
```go
    authed.GET("/me/listings", listH.Mine)
    authed.POST("/listings", listH.Create)
    authed.PATCH("/listings/:id/renew", listH.Renew)
    authed.PATCH("/listings/:id/status", listH.SetStatus)
    authed.DELETE("/listings/:id", listH.Delete)
```

> No Gin, `GET /listings/:id` (grupo público) e `PATCH /listings/:id/renew` (grupo autenticado) convivem porque cada método HTTP tem sua própria árvore de rotas; grupos com prefixo `""` só servem para aplicar middlewares diferentes.

- [ ] **Step 15: Rodar todos os testes**

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 16: Ligar no `main.go` e smoke test**

```go
    listRepo := repository.NewListingRepo(pool)
    listSvc := service.NewListingService(service.ListingDeps{Listings: listRepo, Users: userRepo, AppURL: cfg.AppURL})
```
e `router.Deps{..., Listings: listSvc}`.

```bash
TOKEN=<access_token da Task 2>
curl -s -X POST localhost:8080/listings -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Geladeira","category":"sale","price":900,"contact_whatsapp":"11999990000","contact_visibility":"registered_only"}'
curl -s localhost:8080/listings        # → item sem contact_whatsapp
curl -s localhost:8080/listings -H "Authorization: Bearer $TOKEN"   # → com contact_whatsapp
```

- [ ] **Step 17: Commit**

```bash
git add backend/
git commit -m "feat: anúncios — CRUD, feed paginado, visibilidade de contato, renovação e status"
```

---
## Task 4: Frontend — vitrine pública (feed + detalhe)

Primeira tela, consumindo o backend real das Tasks 1–3. Sem login ainda: o visitante navega, filtra por categoria, carrega mais e vê o detalhe com a regra de contato.

**Files:**
- Create: `frontend/` (scaffold Vite), `frontend/vite.config.ts`, `frontend/tailwind.config.ts`, `frontend/src/index.css`
- Create: `frontend/src/test/setup.ts`, `server.ts`, `fixtures.ts`, `render.tsx`
- Create: `frontend/src/api/types.ts`, `frontend/src/api/client.ts`, `frontend/src/api/listings.ts`
- Create: `frontend/src/store/authStore.ts`
- Create: `frontend/src/lib/format.ts`
- Create: `frontend/src/components/Layout.tsx`, `ListingCard.tsx`, `VerificationBadge.tsx`, `ContactSection.tsx`
- Create: `frontend/src/pages/HomePage.tsx`, `frontend/src/pages/ListingDetailPage.tsx`
- Create: `frontend/src/App.tsx`, `frontend/src/main.tsx`
- Create: testes em `frontend/src/components/__tests__/` e `frontend/src/pages/__tests__/`
- Create: `backend/scripts/seed-dev.sh`

**Interfaces:**
- Consumes: `GET /listings?category=&page=` → `{items, has_more}`; `GET /listings/{id}` (Task 3)
- Produces:
  - Tipos (`api/types.ts`, todos em snake_case): `Category`, `ListingStatus`, `ContactVisibility`, `VerificationStatus`, `Listing`, `ListingPage`, `Tokens`, `Me`
  - `API_BASE`, `apiClient` (injeta `Authorization: Bearer <access_token>`)
  - `useAuthStore` com `{ user: Me | null, tokens: Tokens | null, setSession(tokens, user), setTokens(tokens), setUser(user), logout() }`; `useIsAuthenticated(): boolean`
  - `listingsApi.feed({category?, page?}): Promise<ListingPage>`, `listingsApi.get(id): Promise<Listing>`
  - `formatPrice(listing): string`, `CATEGORY_LABEL`, `STATUS_LABEL`
  - Componentes: `<Layout>`, `<ListingCard listing>`, `<VerificationBadge/>`, `<ContactSection visibility phone? whatsapp? isAuthenticated/>`
  - Teste: `server` (MSW), `makeListing(overrides)`, `makeMe(overrides)`, `renderAt(ui, {route, path})`

- [ ] **Step 1: Scaffold**

```bash
npm create vite@latest frontend -- --template react-ts
cd frontend
npm install
npm install axios zustand react-router-dom@6
npm install -D tailwindcss@3 postcss autoprefixer
npm install -D vitest jsdom @testing-library/react @testing-library/jest-dom @testing-library/user-event msw
npx tailwindcss init -p --ts
```

Em `package.json`, adicione o script `"test": "vitest"`. Em `tsconfig.app.json`, adicione `"types": ["vitest/globals"]` em `compilerOptions`.

`tailwind.config.ts`:
```ts
import type { Config } from 'tailwindcss'
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: { extend: {} },
  plugins: [],
} satisfies Config
```

`src/index.css` (substitui o conteúdo gerado):
```css
@tailwind base;
@tailwind components;
@tailwind utilities;
```

Apague `src/App.css` e `src/assets/`.

`vite.config.ts`:
```ts
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': { target: 'http://localhost:8080', changeOrigin: true, rewrite: p => p.replace(/^\/api/, '') },
    },
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: './src/test/setup.ts',
  },
})
```

- [ ] **Step 2: Infra de teste**

`src/test/server.ts`:
```ts
import { setupServer } from 'msw/node'
// Cada teste registra seus handlers com server.use(...)
export const server = setupServer()
```

`src/test/setup.ts`:
```ts
import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { server } from './server'
import { useAuthStore } from '../store/authStore'

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
afterEach(() => {
  server.resetHandlers()
  cleanup()
  localStorage.clear()
  useAuthStore.setState({ user: null, tokens: null })
})
afterAll(() => server.close())
```

`src/test/fixtures.ts`:
```ts
import type { Listing, Me } from '../api/types'

export const makeListing = (o: Partial<Listing> = {}): Listing => ({
  id: 'l1', user_id: 'u1', title: 'TV 50"', description: '', price: 800, category: 'sale',
  photos: [], contact_phone: '11999990000', contact_visibility: 'public', status: 'active',
  expires_at: '2026-09-01T12:00:00Z', created_at: '2026-08-01T12:00:00Z',
  owner_verification_status: 'verified', ...o,
})

export const makeMe = (o: Partial<Me> = {}): Me => ({
  id: 'u1', name: 'Ana', email: 'ana@example.com', phone: '11999990000', whatsapp: '',
  verification_status: 'pending', is_admin: false, ...o,
})
```

`src/test/render.tsx`:
```tsx
import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'

// Renderiza `ui` na rota `path`, começando em `route`. Navegações para outras
// rotas mostram "outra página: <pathname+search>" — útil para afirmar redirecionamentos.
export function renderAt(ui: ReactElement, { route = '/', path = '/' } = {}) {
  return render(
    <MemoryRouter initialEntries={[route]}>
      <Routes>
        <Route path={path} element={ui} />
        <Route path="*" element={<OtherPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

function OtherPage() {
  const loc = useLocation()
  return <div>outra página: {loc.pathname + loc.search}</div>
}
```

- [ ] **Step 3: Tipos, cliente HTTP e store de auth**

`src/api/types.ts`:
```ts
export type Category = 'sale' | 'giveaway' | 'service' | 'wanted'
export type ListingStatus = 'active' | 'paused' | 'sold' | 'expired'
export type ContactVisibility = 'public' | 'registered_only'
export type VerificationStatus = 'pending' | 'verified' | 'rejected'

export interface Listing {
  id: string
  user_id: string
  title: string
  description: string
  price?: number
  category: Category
  photos: string[]
  contact_phone?: string
  contact_whatsapp?: string
  contact_visibility: ContactVisibility
  status: ListingStatus
  expires_at: string
  created_at: string
  owner_verification_status: VerificationStatus
}

export interface ListingPage { items: Listing[]; has_more: boolean }
export interface Tokens { access_token: string; refresh_token: string }

export interface Me {
  id: string
  name: string
  email: string
  phone: string
  whatsapp: string
  verification_status: VerificationStatus
  is_admin: boolean
}
```

`src/store/authStore.ts`:
```ts
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { Me, Tokens } from '../api/types'

interface AuthState {
  user: Me | null
  tokens: Tokens | null
  setSession: (tokens: Tokens, user: Me) => void
  setTokens: (tokens: Tokens) => void
  setUser: (user: Me) => void
  logout: () => void
}

export const useAuthStore = create<AuthState>()(
  persist(
    set => ({
      user: null,
      tokens: null,
      setSession: (tokens, user) => set({ tokens, user }),
      setTokens: tokens => set({ tokens }),
      setUser: user => set({ user }),
      logout: () => set({ tokens: null, user: null }),
    }),
    { name: 'cecap-auth' },
  ),
)

export const useIsAuthenticated = () => useAuthStore(s => s.tokens !== null)
```

`src/api/client.ts`:
```ts
import axios from 'axios'
import { useAuthStore } from '../store/authStore'

export const API_BASE = import.meta.env.VITE_API_URL ?? '/api'

export const apiClient = axios.create({ baseURL: API_BASE })

apiClient.interceptors.request.use(config => {
  const token = useAuthStore.getState().tokens?.access_token
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})
```

`src/api/listings.ts`:
```ts
import { apiClient } from './client'
import type { Category, Listing, ListingPage } from './types'

export const listingsApi = {
  feed: (params: { category?: Category; page?: number }) =>
    apiClient.get<ListingPage>('/listings', { params }).then(r => r.data),
  get: (id: string) => apiClient.get<Listing>(`/listings/${id}`).then(r => r.data),
}
```

`src/lib/format.ts`:
```ts
import type { Category, Listing, ListingStatus } from '../api/types'

export const CATEGORY_LABEL: Record<Category, string> = {
  sale: 'Venda', giveaway: 'Desapego', service: 'Serviço', wanted: 'Procuro',
}

export const STATUS_LABEL: Record<ListingStatus, string> = {
  active: 'Ativo', paused: 'Pausado', sold: 'Vendido', expired: 'Expirado',
}

const brl = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })

export function formatPrice(l: Pick<Listing, 'category' | 'price'>): string {
  if (l.category === 'giveaway') return 'Grátis'
  return l.price != null ? brl.format(l.price) : ''
}
```

- [ ] **Step 4: Escrever testes de ListingCard e ContactSection**

`src/components/__tests__/ListingCard.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import ListingCard from '../ListingCard'
import { makeListing } from '../../test/fixtures'
import { renderAt } from '../../test/render'

test('exibe título, categoria e preço em reais', () => {
  renderAt(<ListingCard listing={makeListing()} />)
  expect(screen.getByText('TV 50"')).toBeInTheDocument()
  expect(screen.getByText('Venda')).toBeInTheDocument()
  expect(screen.getByText(/R\$\s*800,00/)).toBeInTheDocument()
})

test('desapego aparece como Grátis', () => {
  renderAt(<ListingCard listing={makeListing({ category: 'giveaway', price: undefined })} />)
  expect(screen.getByText('Grátis')).toBeInTheDocument()
})

test('mostra badge quando o anunciante ainda não foi verificado', () => {
  renderAt(<ListingCard listing={makeListing({ owner_verification_status: 'pending' })} />)
  expect(screen.getByText('Verificação em andamento')).toBeInTheDocument()
})

test('não mostra badge para anunciante verificado', () => {
  renderAt(<ListingCard listing={makeListing()} />)
  expect(screen.queryByText('Verificação em andamento')).not.toBeInTheDocument()
})
```

`src/components/__tests__/ContactSection.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import ContactSection from '../ContactSection'
import { renderAt } from '../../test/render'

test('contato público aparece para visitante, com link do WhatsApp', () => {
  renderAt(<ContactSection visibility="public" whatsapp="(11) 99999-0000" isAuthenticated={false} />)
  expect(screen.getByRole('link', { name: /whatsapp/i })).toHaveAttribute('href', 'https://wa.me/5511999990000')
})

test('registered_only para visitante mostra convite de cadastro', () => {
  renderAt(<ContactSection visibility="registered_only" isAuthenticated={false} />)
  expect(screen.getByText(/cadastre-se/i)).toBeInTheDocument()
  expect(screen.getByRole('link', { name: /criar conta/i })).toHaveAttribute('href', '/register')
})

test('registered_only para usuário logado mostra o telefone', () => {
  renderAt(<ContactSection visibility="registered_only" phone="11999990000" isAuthenticated />)
  expect(screen.getByRole('link', { name: /ligar/i })).toHaveAttribute('href', 'tel:11999990000')
})

test('logado mas sem contato na resposta pede novo login (sessão expirada)', () => {
  renderAt(<ContactSection visibility="registered_only" isAuthenticated />)
  expect(screen.getByText(/entre novamente/i)).toBeInTheDocument()
})
```

- [ ] **Step 5: Rodar para confirmar FAIL**

```bash
npm test -- --run
```

Expected: FAIL — componentes não existem.

- [ ] **Step 6: Implementar componentes**

`src/components/VerificationBadge.tsx`:
```tsx
export default function VerificationBadge() {
  return (
    <span className="text-xs text-amber-700 bg-amber-50 border border-amber-200 px-2 py-0.5 rounded-full">
      Verificação em andamento
    </span>
  )
}
```

`src/components/ListingCard.tsx`:
```tsx
import { Link } from 'react-router-dom'
import type { Listing } from '../api/types'
import { CATEGORY_LABEL, formatPrice } from '../lib/format'
import VerificationBadge from './VerificationBadge'

export default function ListingCard({ listing }: { listing: Listing }) {
  return (
    <Link to={`/listings/${listing.id}`} className="block bg-white rounded-xl shadow-sm hover:shadow-md transition p-3 space-y-2">
      {listing.photos[0] && (
        <img src={listing.photos[0]} alt={listing.title} loading="lazy" className="w-full h-36 object-cover rounded-lg" />
      )}
      <div className="flex flex-wrap items-center gap-1">
        <span className="text-xs font-medium text-indigo-600 bg-indigo-50 px-2 py-0.5 rounded-full">
          {CATEGORY_LABEL[listing.category]}
        </span>
        {listing.owner_verification_status !== 'verified' && <VerificationBadge />}
      </div>
      <h3 className="font-semibold text-gray-900 truncate">{listing.title}</h3>
      <p className="text-lg font-bold text-gray-800">{formatPrice(listing)}</p>
    </Link>
  )
}
```

`src/components/ContactSection.tsx`:
```tsx
import { Link } from 'react-router-dom'
import type { ContactVisibility } from '../api/types'

interface Props {
  visibility: ContactVisibility
  phone?: string
  whatsapp?: string
  isAuthenticated: boolean
}

function waLink(whatsapp: string) {
  const digits = whatsapp.replace(/\D/g, '')
  return `https://wa.me/${digits.startsWith('55') && digits.length >= 12 ? digits : '55' + digits}`
}

export default function ContactSection({ visibility, phone, whatsapp, isAuthenticated }: Props) {
  if (visibility === 'registered_only' && !isAuthenticated) {
    return (
      <div className="bg-indigo-50 border border-indigo-200 rounded-xl p-4 text-center space-y-2">
        <p className="text-sm text-indigo-700">Cadastre-se para ver os dados de contato do anunciante.</p>
        <Link to="/register" className="inline-block bg-indigo-600 text-white text-sm px-4 py-2 rounded-lg">
          Criar conta
        </Link>
      </div>
    )
  }

  if (!phone && !whatsapp) {
    return <p className="text-sm text-gray-500">Contato indisponível. Entre novamente para ver os dados.</p>
  }

  return (
    <div className="space-y-3">
      {whatsapp && (
        <a href={waLink(whatsapp)} target="_blank" rel="noreferrer"
          className="block bg-green-500 text-white rounded-xl px-4 py-3 font-medium text-center">
          WhatsApp: {whatsapp}
        </a>
      )}
      {phone && (
        <a href={`tel:${phone}`} className="block bg-gray-800 text-white rounded-xl px-4 py-3 font-medium text-center">
          Ligar: {phone}
        </a>
      )}
    </div>
  )
}
```

`src/components/Layout.tsx`:
```tsx
import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useIsAuthenticated } from '../store/authStore'

export default function Layout({ children }: { children: ReactNode }) {
  const isAuthenticated = useIsAuthenticated()
  return (
    <div className="min-h-screen bg-gray-50">
      <header className="bg-white shadow-sm sticky top-0 z-10">
        <div className="max-w-lg mx-auto px-4 py-3 flex items-center justify-between gap-2">
          <Link to="/" className="text-xl font-bold text-indigo-700">Cecap Marketplace</Link>
          <nav className="flex items-center gap-3 text-sm">
            {isAuthenticated
              ? <Link to="/listings/new" className="bg-indigo-600 text-white px-3 py-1.5 rounded-lg">+ Anunciar</Link>
              : <Link to="/login" className="text-indigo-600 font-medium">Entrar</Link>}
          </nav>
        </div>
      </header>
      <main className="max-w-lg mx-auto px-4 py-4">{children}</main>
    </div>
  )
}
```

- [ ] **Step 7: Rodar testes dos componentes**

```bash
npm test -- --run
```

Expected: PASS (8 testes).

- [ ] **Step 8: Escrever teste da HomePage**

`src/pages/__tests__/HomePage.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import HomePage from '../HomePage'
import { server } from '../../test/server'
import { makeListing } from '../../test/fixtures'
import { renderAt } from '../../test/render'

test('mostra estado vazio', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  expect(await screen.findByText('Nenhum anúncio encontrado.')).toBeInTheDocument()
})

test('filtra por categoria', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('category'))
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Desapego' }))

  await vi.waitFor(() => expect(seen).toEqual([null, 'giveaway']))
})

test('carrega a próxima página mantendo os anteriores', async () => {
  server.use(http.get('*/api/listings', ({ request }) => {
    const page = new URL(request.url).searchParams.get('page')
    return HttpResponse.json(page === '2'
      ? { items: [makeListing({ id: '2', title: 'Bicicleta' })], has_more: false }
      : { items: [makeListing({ id: '1' })], has_more: true })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: /carregar mais/i }))

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(screen.getByText('TV 50"')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /carregar mais/i })).not.toBeInTheDocument()
})

test('mostra erro quando a API falha', async () => {
  server.use(http.get('*/api/listings', () => new HttpResponse(null, { status: 500 })))
  renderAt(<HomePage />)
  expect(await screen.findByText(/não foi possível carregar/i)).toBeInTheDocument()
})
```

- [ ] **Step 9: Rodar para confirmar FAIL**

```bash
npm test -- --run src/pages
```

Expected: FAIL — `HomePage` não existe.

- [ ] **Step 10: Implementar páginas, App e main**

`src/pages/HomePage.tsx`:
```tsx
import { useEffect, useState } from 'react'
import { listingsApi } from '../api/listings'
import type { Category, Listing } from '../api/types'
import Layout from '../components/Layout'
import ListingCard from '../components/ListingCard'

const CATEGORIES: { value: Category | ''; label: string }[] = [
  { value: '', label: 'Todos' },
  { value: 'sale', label: 'Venda' },
  { value: 'giveaway', label: 'Desapego' },
  { value: 'service', label: 'Serviço' },
  { value: 'wanted', label: 'Procuro' },
]

export default function HomePage() {
  const [category, setCategory] = useState<Category | ''>('')
  const [page, setPage] = useState(1)
  const [items, setItems] = useState<Listing[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(false)
    listingsApi.feed({ category: category || undefined, page })
      .then(data => {
        if (cancelled) return
        setItems(prev => (page === 1 ? data.items : [...prev, ...data.items]))
        setHasMore(data.has_more)
      })
      .catch(() => !cancelled && setError(true))
      .finally(() => !cancelled && setLoading(false))
    return () => { cancelled = true }
  }, [category, page])

  const selectCategory = (c: Category | '') => {
    setCategory(c)
    setPage(1)
  }

  return (
    <Layout>
      <div className="space-y-4">
        <div className="flex gap-2 overflow-x-auto pb-1">
          {CATEGORIES.map(c => (
            <button key={c.value} onClick={() => selectCategory(c.value)}
              className={`flex-shrink-0 text-sm px-3 py-1.5 rounded-full border transition ${
                category === c.value ? 'bg-indigo-600 text-white border-indigo-600' : 'bg-white text-gray-600 border-gray-200'
              }`}>
              {c.label}
            </button>
          ))}
        </div>

        {error && <p className="text-center text-red-500 py-4">Não foi possível carregar os anúncios.</p>}
        {!error && !loading && items.length === 0 && (
          <p className="text-center text-gray-400 py-10">Nenhum anúncio encontrado.</p>
        )}

        <div className="grid grid-cols-2 gap-3">
          {items.map(l => <ListingCard key={l.id} listing={l} />)}
        </div>

        {loading && <p className="text-center text-gray-400 py-4">Carregando...</p>}
        {!loading && hasMore && (
          <button onClick={() => setPage(p => p + 1)}
            className="w-full border border-indigo-200 text-indigo-600 rounded-xl py-2 text-sm font-medium">
            Carregar mais
          </button>
        )}
      </div>
    </Layout>
  )
}
```

`src/pages/ListingDetailPage.tsx`:
```tsx
import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import { listingsApi } from '../api/listings'
import type { Listing } from '../api/types'
import ContactSection from '../components/ContactSection'
import Layout from '../components/Layout'
import VerificationBadge from '../components/VerificationBadge'
import { CATEGORY_LABEL, STATUS_LABEL, formatPrice } from '../lib/format'
import { useIsAuthenticated } from '../store/authStore'

export default function ListingDetailPage() {
  const { id } = useParams<{ id: string }>()
  const isAuthenticated = useIsAuthenticated()
  const [listing, setListing] = useState<Listing | null>(null)
  const [notFound, setNotFound] = useState(false)
  const [photoIdx, setPhotoIdx] = useState(0)

  useEffect(() => {
    if (!id) return
    listingsApi.get(id).then(setListing).catch(() => setNotFound(true))
  }, [id, isAuthenticated])

  if (notFound) return <Layout><p className="text-center text-gray-500 py-10">Anúncio não encontrado.</p></Layout>
  if (!listing) return <Layout><p className="text-center text-gray-400 py-10">Carregando...</p></Layout>

  return (
    <Layout>
      <div className="bg-white rounded-xl shadow-sm overflow-hidden">
        {listing.photos.length > 0 && (
          <div className="relative">
            <img src={listing.photos[photoIdx]} alt={listing.title} className="w-full h-64 object-cover" />
            {listing.photos.length > 1 && (
              <div className="absolute bottom-2 left-0 right-0 flex justify-center gap-1">
                {listing.photos.map((_, i) => (
                  <button key={i} aria-label={`Foto ${i + 1}`} onClick={() => setPhotoIdx(i)}
                    className={`w-2 h-2 rounded-full ${i === photoIdx ? 'bg-white' : 'bg-white/50'}`} />
                ))}
              </div>
            )}
          </div>
        )}

        <div className="p-4 space-y-4">
          <div className="flex flex-wrap gap-1">
            <span className="text-xs text-indigo-600 bg-indigo-50 px-2 py-0.5 rounded-full">{CATEGORY_LABEL[listing.category]}</span>
            {listing.status !== 'active' && (
              <span className="text-xs text-gray-600 bg-gray-100 px-2 py-0.5 rounded-full">{STATUS_LABEL[listing.status]}</span>
            )}
            {listing.owner_verification_status !== 'verified' && <VerificationBadge />}
          </div>
          <div className="flex items-start justify-between gap-2">
            <h1 className="text-xl font-bold text-gray-900">{listing.title}</h1>
            <span className="text-2xl font-bold text-gray-800 whitespace-nowrap">{formatPrice(listing)}</span>
          </div>
          {listing.description && <p className="text-gray-600 text-sm whitespace-pre-line">{listing.description}</p>}
          <ContactSection
            visibility={listing.contact_visibility}
            phone={listing.contact_phone}
            whatsapp={listing.contact_whatsapp}
            isAuthenticated={isAuthenticated}
          />
        </div>
      </div>
    </Layout>
  )
}
```

`src/App.tsx`:
```tsx
import { BrowserRouter, Route, Routes } from 'react-router-dom'
import HomePage from './pages/HomePage'
import ListingDetailPage from './pages/ListingDetailPage'

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/listings/:id" element={<ListingDetailPage />} />
      </Routes>
    </BrowserRouter>
  )
}
```

`src/main.tsx`:
```tsx
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import './index.css'

createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>)
```

- [ ] **Step 11: Rodar testes e build**

```bash
npm test -- --run && npm run build
```

Expected: PASS e build sem erros de TypeScript.

- [ ] **Step 12: Script de dados de exemplo**

`backend/scripts/seed-dev.sh` (cria um usuário e alguns anúncios pela própria API):
```bash
#!/usr/bin/env bash
set -euo pipefail
API=${API:-http://localhost:8080}

TOKEN=$(curl -sf -X POST "$API/auth/register" -H 'Content-Type: application/json' -d '{
  "name":"Morador Exemplo","email":"exemplo@cecap.dev","password":"senha12345","phone":"11999990000",
  "cep":"07190000","street":"Rua Exemplo","number":"10","neighborhood":"Cecap","city":"Guarulhos","state":"SP"}' \
  || curl -sf -X POST "$API/auth/login" -H 'Content-Type: application/json' \
       -d '{"email":"exemplo@cecap.dev","password":"senha12345"}')
TOKEN=$(echo "$TOKEN" | sed -E 's/.*"access_token":"([^"]+)".*/\1/')

post() {
  curl -sf -X POST "$API/listings" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$1" > /dev/null
}
post '{"title":"Sofá 3 lugares","category":"sale","price":350,"contact_whatsapp":"11999990000"}'
post '{"title":"Roupas de bebê","category":"giveaway","contact_phone":"11999990000","contact_visibility":"registered_only"}'
post '{"title":"Aulas de violão","category":"service","price":60,"contact_whatsapp":"11999990000"}'
post '{"title":"Procuro bicicleta infantil","category":"wanted","contact_whatsapp":"11999990000"}'
echo "ok — login: exemplo@cecap.dev / senha12345"
```

```bash
chmod +x backend/scripts/seed-dev.sh
```

- [ ] **Step 13: Verificação manual de ponta a ponta**

```bash
docker compose up -d postgres
(cd backend && go run ./cmd/api) &
./backend/scripts/seed-dev.sh
cd frontend && npm run dev
```

Abra `http://localhost:5173`:
- 4 anúncios aparecem, todos com o badge "Verificação em andamento"
- filtro "Desapego" mostra só "Roupas de bebê"
- detalhe de "Roupas de bebê" mostra "Cadastre-se para ver os dados de contato"
- detalhe de "Sofá" mostra o botão do WhatsApp

- [ ] **Step 14: Commit**

```bash
git add frontend/ backend/scripts/
git commit -m "feat: frontend — vitrine pública com feed paginado, filtros e detalhe"
```

---
## Task 5: Frontend — login, cadastro com CEP e sessão

Login primeiro (simples), depois o cadastro com endereço via ViaCEP — **ainda sem boleto** (entra na Task 8). O cliente HTTP ganha refresh automático com uma única renovação em voo.

**Files:**
- Create: `frontend/src/api/auth.ts`, `frontend/src/api/condominiums.ts`, `frontend/src/api/viacep.ts`
- Modify: `frontend/src/api/client.ts` (interceptor de refresh)
- Create: `frontend/src/lib/apiError.ts`
- Create: `frontend/src/hooks/useCEP.ts`
- Create: `frontend/src/components/AddressForm.tsx`, `frontend/src/components/RequireAuth.tsx`
- Modify: `frontend/src/components/Layout.tsx` (menu do usuário)
- Create: `frontend/src/pages/LoginPage.tsx`, `frontend/src/pages/RegisterPage.tsx`
- Modify: `frontend/src/App.tsx`
- Create: testes `src/api/__tests__/client.test.ts`, `src/hooks/__tests__/useCEP.test.ts`, `src/components/__tests__/RequireAuth.test.tsx`, `src/pages/__tests__/LoginPage.test.tsx`, `src/pages/__tests__/RegisterPage.test.tsx`

**Interfaces:**
- Consumes: `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `GET /me`, `GET /condominiums` (Tasks 1–2); `useAuthStore`, `apiClient`, `API_BASE` (Task 4)
- Produces:
  - `RegisterPayload` (snake_case, igual a `service.RegisterInput`)
  - `authApi.register(p): Promise<Tokens>`, `authApi.login(email, password): Promise<Tokens>`, `authApi.me(): Promise<Me>`
  - `startSession(tokens): Promise<Me>` em `api/auth.ts` — grava tokens, busca `/me`, grava a sessão
  - `condominiumsApi.list(): Promise<Condominium[]>`; `lookupCEP(cep): Promise<CEPData | null>`
  - `apiErrorMessage(err, fallback): string`
  - `useCEP(cep): { data: CEPData | null; loading: boolean }`
  - `<AddressForm values onChange condominiums/>`, `<RequireAuth admin?>`
  - Rotas: `/login`, `/register`

- [ ] **Step 1: APIs de auth, condomínios e ViaCEP**

`src/api/auth.ts`:
```ts
import { apiClient } from './client'
import type { Me, Tokens } from './types'
import { useAuthStore } from '../store/authStore'

export interface RegisterPayload {
  name: string; email: string; password: string; phone: string; whatsapp: string
  cep: string; street: string; number: string; complement: string
  neighborhood: string; city: string; state: string
  condominium_id?: string; block?: string; apartment?: string
}

export const authApi = {
  register: (p: RegisterPayload) => apiClient.post<Tokens>('/auth/register', p).then(r => r.data),
  login: (email: string, password: string) =>
    apiClient.post<Tokens>('/auth/login', { email, password }).then(r => r.data),
  me: () => apiClient.get<Me>('/me').then(r => r.data),
}

// startSession grava os tokens, busca o perfil e completa a sessão.
export async function startSession(tokens: Tokens): Promise<Me> {
  useAuthStore.getState().setTokens(tokens)
  const me = await authApi.me()
  useAuthStore.getState().setSession(tokens, me)
  return me
}
```

`src/api/condominiums.ts`:
```ts
import { apiClient } from './client'
export interface Condominium { id: string; name: string }
export const condominiumsApi = {
  list: () => apiClient.get<Condominium[]>('/condominiums').then(r => r.data),
}
```

`src/api/viacep.ts`:
```ts
export interface CEPData { cep: string; logradouro: string; bairro: string; localidade: string; uf: string }

// Retorna null para CEP mal formatado, inexistente ou se o ViaCEP estiver fora do ar —
// o usuário sempre pode preencher o endereço à mão.
export async function lookupCEP(cep: string): Promise<CEPData | null> {
  const clean = cep.replace(/\D/g, '')
  if (clean.length !== 8) return null
  try {
    const res = await fetch(`https://viacep.com.br/ws/${clean}/json/`)
    if (!res.ok) return null
    const data = await res.json()
    return data.erro ? null : data
  } catch {
    return null
  }
}
```

`src/lib/apiError.ts`:
```ts
import { isAxiosError } from 'axios'

// Mensagem do backend ({"error": "..."}) quando houver; senão o fallback.
export function apiErrorMessage(err: unknown, fallback: string): string {
  if (isAxiosError(err) && typeof err.response?.data?.error === 'string') return err.response.data.error
  return fallback
}
```

- [ ] **Step 2: Escrever testes do refresh automático**

`src/api/__tests__/client.test.ts`:
```ts
import { http, HttpResponse } from 'msw'
import { apiClient } from '../client'
import { useAuthStore } from '../../store/authStore'
import { server } from '../../test/server'
import { makeMe } from '../../test/fixtures'

test('renova o token após 401 e repete a requisição', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  let refreshCalls = 0
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === 'Bearer novo'
        ? HttpResponse.json(makeMe({ name: 'Renovado' }))
        : new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      refreshCalls++
      return HttpResponse.json({ access_token: 'novo', refresh_token: 'r2' })
    }),
  )

  const [a, b] = await Promise.all([apiClient.get('/me'), apiClient.get('/me')])

  expect(a.data.name).toBe('Renovado')
  expect(b.data.name).toBe('Renovado')
  expect(refreshCalls).toBe(1)
  expect(useAuthStore.getState().tokens?.refresh_token).toBe('r2')
})

test('faz logout quando o refresh falha', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'expirado' }, makeMe())
  server.use(
    http.get('*/api/me', () => new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => new HttpResponse(null, { status: 401 })),
  )

  await expect(apiClient.get('/me')).rejects.toThrow()
  expect(useAuthStore.getState().tokens).toBeNull()
})

test('401 no login não tenta refresh', async () => {
  server.use(http.post('*/api/auth/login', () => HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })))
  await expect(apiClient.post('/auth/login', {})).rejects.toThrow()
})
```

- [ ] **Step 3: Rodar para confirmar FAIL**

```bash
npm test -- --run src/api
```

Expected: FAIL — o primeiro teste recebe 401.

- [ ] **Step 4: Implementar o interceptor em `src/api/client.ts`**

Adicionar ao final do arquivo (imports: `type InternalAxiosRequestConfig` de `axios`, `type Tokens`):
```ts
type RetriableConfig = InternalAxiosRequestConfig & { _retry?: boolean }

// Várias requisições podem receber 401 juntas; todas esperam a MESMA renovação.
let refreshing: Promise<Tokens> | null = null

async function refreshTokens(): Promise<Tokens> {
  const refresh_token = useAuthStore.getState().tokens?.refresh_token
  if (!refresh_token) throw new Error('sem refresh token')
  const { data } = await axios.post<Tokens>(`${API_BASE}/auth/refresh`, { refresh_token })
  useAuthStore.getState().setTokens(data)
  return data
}

apiClient.interceptors.response.use(
  res => res,
  async error => {
    const original = error.config as RetriableConfig | undefined
    const isAuthCall = original?.url?.startsWith('/auth/')
    if (error.response?.status !== 401 || !original || original._retry || isAuthCall) {
      return Promise.reject(error)
    }
    original._retry = true
    try {
      refreshing ??= refreshTokens().finally(() => { refreshing = null })
      const tokens = await refreshing
      original.headers.Authorization = `Bearer ${tokens.access_token}`
      return apiClient(original)
    } catch {
      useAuthStore.getState().logout()
      return Promise.reject(error)
    }
  },
)
```

- [ ] **Step 5: Rodar testes do client**

```bash
npm test -- --run src/api
```

Expected: PASS (3 testes).

- [ ] **Step 6: Escrever testes do useCEP**

`src/hooks/__tests__/useCEP.test.ts`:
```ts
import { renderHook, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { useCEP } from '../useCEP'
import { server } from '../../test/server'

test('retorna endereço para CEP válido (com ou sem máscara)', async () => {
  server.use(http.get('https://viacep.com.br/ws/07190000/json/', () =>
    HttpResponse.json({ cep: '07190-000', logradouro: 'Rua A', bairro: 'Cecap', localidade: 'Guarulhos', uf: 'SP' })))

  const { result } = renderHook(() => useCEP('07190-000'))

  await waitFor(() => expect(result.current.data?.bairro).toBe('Cecap'))
})

test('CEP incompleto não consulta o ViaCEP', async () => {
  const { result } = renderHook(() => useCEP('0719'))
  await new Promise(r => setTimeout(r, 500))
  expect(result.current.data).toBeNull() // onUnhandledRequest: 'error' falharia se houvesse fetch
})

test('CEP inexistente retorna null', async () => {
  server.use(http.get('https://viacep.com.br/ws/99999999/json/', () => HttpResponse.json({ erro: true })))
  const { result } = renderHook(() => useCEP('99999999'))
  await waitFor(() => expect(result.current.loading).toBe(false))
  expect(result.current.data).toBeNull()
})
```

- [ ] **Step 7: Implementar `src/hooks/useCEP.ts`**

```ts
import { useEffect, useState } from 'react'
import { lookupCEP, type CEPData } from '../api/viacep'

// Consulta o ViaCEP com debounce de 400 ms; ignora respostas de CEPs antigos.
export function useCEP(cep: string) {
  const [data, setData] = useState<CEPData | null>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    const clean = cep.replace(/\D/g, '')
    if (clean.length !== 8) {
      setData(null)
      return
    }
    let cancelled = false
    setLoading(true)
    const timer = setTimeout(() => {
      lookupCEP(clean)
        .then(d => !cancelled && setData(d))
        .finally(() => !cancelled && setLoading(false))
    }, 400)
    return () => { cancelled = true; clearTimeout(timer) }
  }, [cep])

  return { data, loading }
}
```

- [ ] **Step 8: Rodar testes do hook**

```bash
npm test -- --run src/hooks
```

Expected: PASS.

- [ ] **Step 9: Escrever testes de RequireAuth, LoginPage e RegisterPage**

`src/components/__tests__/RequireAuth.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import RequireAuth from '../RequireAuth'
import { renderAt } from '../../test/render'
import { useAuthStore } from '../../store/authStore'
import { makeMe } from '../../test/fixtures'

test('visitante é mandado para o login com next', () => {
  renderAt(<RequireAuth><p>privado</p></RequireAuth>, { route: '/my-listings', path: '/my-listings' })
  expect(screen.getByText('outra página: /login?next=%2Fmy-listings')).toBeInTheDocument()
})

test('usuário comum não entra em rota de admin', () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  renderAt(<RequireAuth admin><p>admin</p></RequireAuth>, { route: '/admin', path: '/admin' })
  expect(screen.queryByText('admin')).not.toBeInTheDocument()
})

test('usuário logado vê o conteúdo', () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  renderAt(<RequireAuth><p>privado</p></RequireAuth>, { route: '/x', path: '/x' })
  expect(screen.getByText('privado')).toBeInTheDocument()
})
```

`src/pages/__tests__/LoginPage.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import LoginPage from '../LoginPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

async function fillAndSubmit() {
  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.type(screen.getByLabelText('Senha'), 'senha123')
  await userEvent.click(screen.getByRole('button', { name: 'Entrar' }))
}

test('mostra erro com credenciais inválidas', async () => {
  server.use(http.post('*/api/auth/login', () =>
    HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })))
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByText('e-mail ou senha incorretos')).toBeInTheDocument()
})

test('login bem-sucedido grava a sessão e volta para o next', async () => {
  server.use(
    http.post('*/api/auth/login', () => HttpResponse.json({ access_token: 'a', refresh_token: 'r' })),
    http.get('*/api/me', () => HttpResponse.json(makeMe())),
  )
  renderAt(<LoginPage />, { route: '/login?next=%2Fmy-listings', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByText('outra página: /my-listings')).toBeInTheDocument()
  expect(useAuthStore.getState().user?.email).toBe('ana@example.com')
})
```

`src/pages/__tests__/RegisterPage.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import RegisterPage from '../RegisterPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'

beforeEach(() => {
  server.use(
    http.get('*/api/condominiums', () => HttpResponse.json([{ id: 'c1', name: 'Condomínio Cecap I' }])),
    http.get('https://viacep.com.br/ws/07190000/json/', () =>
      HttpResponse.json({ cep: '07190-000', logradouro: 'Rua A', bairro: 'Cecap', localidade: 'Guarulhos', uf: 'SP' })),
  )
})

async function fillForm() {
  await userEvent.type(screen.getByLabelText('Nome'), 'Ana')
  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.type(screen.getByLabelText('Senha'), 'senha123')
  await userEvent.type(screen.getByLabelText('Telefone'), '11999990000')
  await userEvent.type(screen.getByLabelText('CEP'), '07190000')
  expect(await screen.findByDisplayValue('Rua A')).toBeInTheDocument() // preenchido pelo ViaCEP
  await userEvent.type(screen.getByLabelText('Número'), '10')
}

test('envia payload em snake_case e mostra 409 de e-mail duplicado', async () => {
  let payload: Record<string, unknown> = {}
  server.use(http.post('*/api/auth/register', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json({ error: 'e-mail já cadastrado' }, { status: 409 })
  }))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('e-mail já cadastrado')).toBeInTheDocument()
  expect(payload).toMatchObject({ email: 'ana@example.com', cep: '07190000', city: 'Guarulhos', number: '10' })
  expect(payload).not.toHaveProperty('condominium_id')
})

test('bloco e apartamento só aparecem ao escolher condomínio', async () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  expect(screen.queryByLabelText('Bloco')).not.toBeInTheDocument()

  await userEvent.selectOptions(await screen.findByLabelText('Condomínio (opcional)'), 'c1')

  expect(screen.getByLabelText('Bloco')).toBeInTheDocument()
  expect(screen.getByLabelText('Apartamento')).toBeInTheDocument()
})
```

- [ ] **Step 10: Rodar para confirmar FAIL**

```bash
npm test -- --run
```

Expected: FAIL — `RequireAuth`, `LoginPage`, `RegisterPage` não existem.

- [ ] **Step 11: Implementar componentes e páginas**

> Convenção de formulário (vale para todas as telas): cada campo é `<label className="block"><span className="text-sm text-gray-600">Rótulo</span><input .../></label>`. O `<label>` envolvendo o input cria a associação usada por `getByLabelText` e por leitores de tela.

`src/components/RequireAuth.tsx`:
```tsx
import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from '../store/authStore'

export default function RequireAuth({ children, admin = false }: { children: ReactNode; admin?: boolean }) {
  const { tokens, user } = useAuthStore()
  const location = useLocation()
  if (!tokens) return <Navigate to={`/login?next=${encodeURIComponent(location.pathname)}`} replace />
  if (admin && !user?.is_admin) return <Navigate to="/" replace />
  return <>{children}</>
}
```

`src/components/AddressForm.tsx` — reaproveita o original, com chaves snake_case e labels envolventes:
```tsx
import { useEffect } from 'react'
import type { Condominium } from '../api/condominiums'
import { useCEP } from '../hooks/useCEP'

export interface AddressValues {
  cep: string; street: string; number: string; complement: string
  neighborhood: string; city: string; state: string
  condominium_id: string; block: string; apartment: string
}

interface Props {
  values: AddressValues
  onChange: (field: keyof AddressValues, value: string) => void
  condominiums: Condominium[]
}

const inputClass = 'mt-1 w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:ring-2 focus:ring-indigo-300 outline-none'

export default function AddressForm({ values, onChange, condominiums }: Props) {
  const { data, loading } = useCEP(values.cep)

  useEffect(() => {
    if (!data) return
    onChange('street', data.logradouro)
    onChange('neighborhood', data.bairro)
    onChange('city', data.localidade)
    onChange('state', data.uf)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data])

  const field = (label: string, key: keyof AddressValues, placeholder = '', required = true) => (
    <label className="block">
      <span className="text-sm text-gray-600">{label}</span>
      <input value={values[key]} onChange={e => onChange(key, e.target.value)} placeholder={placeholder}
        required={required} className={inputClass} />
    </label>
  )

  return (
    <div className="space-y-3">
      {field('CEP', 'cep', '00000-000')}
      {loading && <p className="text-xs text-gray-400">Buscando endereço...</p>}
      {field('Rua', 'street')}
      <div className="grid grid-cols-2 gap-3">
        {field('Número', 'number')}
        {field('Complemento', 'complement', 'ex: casa 2', false)}
      </div>
      {field('Bairro', 'neighborhood')}
      <div className="grid grid-cols-2 gap-3">
        {field('Cidade', 'city')}
        {field('Estado', 'state')}
      </div>

      <label className="block">
        <span className="text-sm text-gray-600">Condomínio (opcional)</span>
        <select value={values.condominium_id} onChange={e => onChange('condominium_id', e.target.value)} className={inputClass}>
          <option value="">Não moro em condomínio</option>
          {condominiums.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>

      {values.condominium_id && (
        <div className="grid grid-cols-2 gap-3">
          {field('Bloco', 'block')}
          {field('Apartamento', 'apartment')}
        </div>
      )}
    </div>
  )
}
```

`src/pages/LoginPage.tsx` — mesmo layout do original, com:
- campos `E-mail` (type email) e `Senha` (type password) no padrão de label envolvente
- submit: `startSession(await authApi.login(email, password))` e `navigate(searchParams.get('next') ?? '/', { replace: true })`
- erro: `setError(apiErrorMessage(err, 'Não foi possível entrar. Tente novamente.'))`
- link "Cadastrar" para `/register`; envolto em `<Layout>`

`src/pages/RegisterPage.tsx` — reaproveita o original **sem o bloco de boleto** (volta na Task 8), com:
- estado `form` com as chaves de `RegisterPayload` + `condominium_id`, `block`, `apartment` como string
- campos pessoais: `Nome`, `E-mail`, `Senha` (`minLength={8}`), `Telefone`, `WhatsApp (opcional)`; depois `<AddressForm>`
- `useEffect` carrega `condominiumsApi.list()`
- submit monta o payload omitindo vazios: `condominium_id: form.condominium_id || undefined`, idem `block`, `apartment`; chama `startSession(await authApi.register(payload))` e navega para `/`
- erro: `apiErrorMessage(err, 'Erro ao criar conta. Verifique os dados.')`
- botão `Criar conta`; link "Já tem conta? Entrar"

`src/components/Layout.tsx` — quando autenticado, o `<nav>` mostra: `+ Anunciar` (`/listings/new`), `Meus anúncios` (`/my-listings`), `Admin` (`/admin`, só se `user.is_admin`) e botão `Sair` (`logout()` + `navigate('/')`).

`src/App.tsx` — adicionar:
```tsx
<Route path="/login" element={<LoginPage />} />
<Route path="/register" element={<RegisterPage />} />
```

- [ ] **Step 12: Rodar testes e build**

```bash
npm test -- --run && npm run build
```

Expected: PASS.

- [ ] **Step 13: Verificação manual**

Com backend rodando: criar conta pelo `/register` (CEP `07190000` preenche rua/cidade), sair, entrar de novo pelo `/login`. No DevTools, apague `access_token` do `localStorage` (`cecap-auth`) deixando o `refresh_token`, recarregue o detalhe de um anúncio `registered_only`: o contato aparece (refresh funcionou).

- [ ] **Step 14: Commit**

```bash
git add frontend/
git commit -m "feat: login, cadastro com CEP e refresh automático de sessão"
```

---

## Task 6: Frontend — anunciar e gerenciar anúncios (sem fotos)

**Files:**
- Modify: `frontend/src/api/listings.ts`
- Create: `frontend/src/lib/validateListing.ts`
- Create: `frontend/src/components/ListingForm.tsx`
- Create: `frontend/src/pages/CreateListingPage.tsx`, `frontend/src/pages/MyListingsPage.tsx`
- Modify: `frontend/src/App.tsx`
- Create: testes `src/lib/__tests__/validateListing.test.ts`, `src/components/__tests__/ListingForm.test.tsx`, `src/pages/__tests__/MyListingsPage.test.tsx`

**Interfaces:**
- Consumes: `POST /listings`, `GET /me/listings`, `PATCH /listings/{id}/renew`, `PATCH /listings/{id}/status`, `DELETE /listings/{id}` (Task 3); `RequireAuth`, `apiErrorMessage` (Task 5)
- Produces:
  - `ListingInput` (TS, espelha `service.ListingInput`)
  - `listingsApi.create(input): Promise<Listing>`, `mine(): Promise<Listing[]>`, `renew(id): Promise<Listing>`, `setStatus(id, status): Promise<Listing>`, `remove(id): Promise<void>`
  - `ListingFormValues`, `validateListing(values): ListingFormErrors`, `toListingInput(values): ListingInput`
  - `<ListingForm initial onSubmit(values) submitLabel loading extra?: ReactNode serverError?/>` — `extra` é renderizado antes do botão (a Task 7 coloca as fotos ali)
  - Rotas: `/listings/new`, `/my-listings` (ambas dentro de `<RequireAuth>`)

- [ ] **Step 1: Estender `src/api/listings.ts`**

```ts
export interface ListingInput {
  title: string
  description: string
  price?: number
  category: Category
  contact_phone?: string
  contact_whatsapp?: string
  contact_visibility: ContactVisibility
}

// dentro de listingsApi:
  create: (input: ListingInput) => apiClient.post<Listing>('/listings', input).then(r => r.data),
  mine: () => apiClient.get<Listing[]>('/me/listings').then(r => r.data),
  renew: (id: string) => apiClient.patch<Listing>(`/listings/${id}/renew`).then(r => r.data),
  setStatus: (id: string, status: ListingStatus) =>
    apiClient.patch<Listing>(`/listings/${id}/status`, { status }).then(r => r.data),
  remove: (id: string) => apiClient.delete(`/listings/${id}`).then(() => undefined),
```

- [ ] **Step 2: Escrever testes da validação**

`src/lib/__tests__/validateListing.test.ts`:
```ts
import { toListingInput, validateListing, type ListingFormValues } from '../validateListing'

const base: ListingFormValues = {
  title: 'Sofá', description: '', price: '350', category: 'sale',
  contact_phone: '', contact_whatsapp: '11999990000', contact_visibility: 'public',
}

test('formulário válido não tem erros', () => {
  expect(validateListing(base)).toEqual({})
})

test.each([
  ['venda sem preço', { price: '' }, 'price'],
  ['venda com preço zero', { price: '0' }, 'price'],
  ['título curto', { title: 'ab' }, 'title'],
  ['sem contato', { contact_whatsapp: ' ' }, 'contact'],
] as const)('%s', (_, patch, field) => {
  expect(validateListing({ ...base, ...patch })).toHaveProperty(field)
})

test('desapego ignora preço; serviço aceita sem preço', () => {
  expect(validateListing({ ...base, category: 'giveaway', price: '' })).toEqual({})
  expect(toListingInput({ ...base, category: 'giveaway' }).price).toBeUndefined()
  expect(validateListing({ ...base, category: 'service', price: '' })).toEqual({})
})

test('toListingInput converte preço e omite contatos vazios', () => {
  expect(toListingInput({ ...base, price: '1234.5' })).toEqual({
    title: 'Sofá', description: '', price: 1234.5, category: 'sale',
    contact_whatsapp: '11999990000', contact_visibility: 'public',
  })
})
```

- [ ] **Step 3: Rodar para confirmar FAIL**

```bash
npm test -- --run src/lib
```

Expected: FAIL.

- [ ] **Step 4: Implementar `src/lib/validateListing.ts`**

Regras idênticas às do `normalizeListing` do backend (Task 3), para o usuário ver o erro antes de enviar:
```ts
import type { Category, ContactVisibility } from '../api/types'
import type { ListingInput } from '../api/listings'

export interface ListingFormValues {
  title: string; description: string; price: string; category: Category
  contact_phone: string; contact_whatsapp: string; contact_visibility: ContactVisibility
}

export type ListingFormErrors = Partial<Record<'title' | 'price' | 'contact', string>>

export function validateListing(v: ListingFormValues): ListingFormErrors {
  const errors: ListingFormErrors = {}
  const title = v.title.trim()
  if (title.length < 3 || title.length > 100) errors.title = 'O título deve ter entre 3 e 100 caracteres.'

  const price = v.price.trim() === '' ? undefined : Number(v.price)
  if (v.category === 'sale' && !(price !== undefined && price > 0)) errors.price = 'Informe o preço da venda.'
  if (v.category !== 'sale' && v.category !== 'giveaway' && price !== undefined && (isNaN(price) || price < 0)) {
    errors.price = 'Preço inválido.'
  }

  if (!v.contact_phone.trim() && !v.contact_whatsapp.trim()) errors.contact = 'Informe telefone ou WhatsApp.'
  return errors
}

export function toListingInput(v: ListingFormValues): ListingInput {
  const price = v.category === 'giveaway' || v.price.trim() === '' ? undefined : Number(v.price)
  const input: ListingInput = {
    title: v.title.trim(), description: v.description.trim(), category: v.category,
    contact_visibility: v.contact_visibility,
  }
  if (price !== undefined) input.price = price
  if (v.contact_phone.trim()) input.contact_phone = v.contact_phone.trim()
  if (v.contact_whatsapp.trim()) input.contact_whatsapp = v.contact_whatsapp.trim()
  return input
}
```

- [ ] **Step 5: Escrever testes do ListingForm e da MyListingsPage**

`src/components/__tests__/ListingForm.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import ListingForm from '../ListingForm'
import type { ListingFormValues } from '../../lib/validateListing'

const initial: ListingFormValues = {
  title: '', description: '', price: '', category: 'sale',
  contact_phone: '11999990000', contact_whatsapp: '', contact_visibility: 'public',
}

test('campo de preço some no desapego', async () => {
  render(<ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} />)
  expect(screen.getByLabelText('Preço (R$)')).toBeInTheDocument()

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'giveaway')

  expect(screen.queryByLabelText('Preço (R$)')).not.toBeInTheDocument()
})

test('não envia venda sem preço e mostra o erro', async () => {
  const onSubmit = vi.fn()
  render(<ListingForm initial={initial} onSubmit={onSubmit} submitLabel="Publicar" loading={false} />)

  await userEvent.type(screen.getByLabelText('Título'), 'Geladeira')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByText('Informe o preço da venda.')).toBeInTheDocument()
  expect(onSubmit).not.toHaveBeenCalled()
})
```

`src/pages/__tests__/MyListingsPage.test.tsx`:
```tsx
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import MyListingsPage from '../MyListingsPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeListing } from '../../test/fixtures'

test('anúncio expirado tem botão Renovar que reativa', async () => {
  let listing = makeListing({ id: 'e1', title: 'Cadeira', status: 'expired' })
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json([listing])),
    http.patch('*/api/listings/e1/renew', () => {
      listing = { ...listing, status: 'active' }
      return HttpResponse.json(listing)
    }),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = (await screen.findByText('Cadeira')).closest('li')!
  expect(within(card).getByText(/Expirado/)).toBeInTheDocument()
  await userEvent.click(within(card).getByRole('button', { name: 'Renovar' }))

  expect(await within(card).findByText(/Ativo/)).toBeInTheDocument()
})

test('vendido não tem Renovar nem Pausar', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json([makeListing({ status: 'sold' })])))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  await screen.findByText('TV 50"')
  expect(screen.queryByRole('button', { name: 'Renovar' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Pausar' })).not.toBeInTheDocument()
})
```

- [ ] **Step 6: Rodar para confirmar FAIL**

```bash
npm test -- --run
```

Expected: FAIL — `ListingForm` e `MyListingsPage` não existem.

- [ ] **Step 7: Implementar `ListingForm`, `CreateListingPage` e `MyListingsPage`**

`src/components/ListingForm.tsx` — reaproveita o formulário original, controlado internamente:
- props: `initial: ListingFormValues`, `onSubmit: (v: ListingFormValues) => void`, `submitLabel`, `loading`, `extra?: ReactNode`, `serverError?: string`
- campos (labels exatos): `Título`, `Descrição` (textarea), `Categoria` (select com 4 opções: "Venda" `sale`, "Desapego / Doação" `giveaway`, "Serviço" `service`, "Procuro" `wanted`), `Preço (R$)` (`type="number" step="0.01" min="0"`, **oculto** quando `giveaway`; rótulo `Preço (R$, opcional)` para `service`/`wanted` — o teste usa o rótulo exato só no caso `sale`), `Telefone de contato`, `WhatsApp de contato`, `Visibilidade do contato` (select: "Público (todos veem)" / "Só quem tem conta")
- no submit: `const errs = validateListing(values)`; se houver erros, mostra cada mensagem abaixo do campo (`contact` abaixo do WhatsApp) e não chama `onSubmit`
- `{extra}` antes do botão; `serverError` acima do botão em vermelho

`src/pages/CreateListingPage.tsx`:
- `initial` preenche `contact_phone` e `contact_whatsapp` com `user.phone` e `user.whatsapp` do store
- `onSubmit`: `const l = await listingsApi.create(toListingInput(v))` → `navigate(`/listings/${l.id}`)`; erro → `serverError = apiErrorMessage(err, 'Não foi possível publicar.')`
- dentro de `<Layout>`, título "Novo anúncio"

`src/pages/MyListingsPage.tsx` — reaproveita o original, com:
- `listingsApi.mine()` em vez de `myListings(user.id)`
- lista em `<ul>`/`<li>`; cada item mostra título (link para o detalhe), `STATUS_LABEL[status]` e "expira em dd/mm/aaaa"
- botões por status: `Renovar` (active, paused, expired), `Pausar` (active), `Reativar` (paused → `setStatus('active')`), `Vendido` (≠ sold), `Remover` (sempre, com `confirm`)
- cada ação substitui o item pelo retorno da API (`setItems(items.map(...))`), sem recarregar a lista; `Remover` filtra o item
- estado vazio: "Você ainda não tem anúncios." + link para `/listings/new`

`src/App.tsx` — adicionar (a rota estática `/listings/new` vence `/listings/:id` no React Router v6):
```tsx
<Route path="/listings/new" element={<RequireAuth><CreateListingPage /></RequireAuth>} />
<Route path="/my-listings" element={<RequireAuth><MyListingsPage /></RequireAuth>} />
```

- [ ] **Step 8: Rodar testes e build**

```bash
npm test -- --run && npm run build
```

Expected: PASS.

- [ ] **Step 9: Verificação manual**

Logado: publicar um anúncio de venda sem preço (erro na tela), corrigir e publicar; em "Meus anúncios", pausar (some do feed), reativar, marcar como vendido, remover. Visitante anônimo continua vendo o feed.

- [ ] **Step 10: Commit**

```bash
git add frontend/
git commit -m "feat: criar anúncio com validação e gerenciar meus anúncios"
```

---
## Task 7: Fotos — MinIO/S3 + compressão no navegador

Primeira dependência externa, com substituto local (MinIO). Fotos sobem **depois** de o anúncio existir (`POST /listings/{id}/photos`): a criação nunca falha por causa de upload, e o upload pode ser repetido.

**Files:**
- Modify: `docker-compose.yml` (MinIO + criação do bucket)
- Modify: `backend/.env.example`
- Modify: `backend/internal/service/ports.go` (definir `FileStore`)
- Create: `backend/internal/service/upload.go` (`sniff`)
- Modify: `backend/internal/service/listing_service.go` (`AddPhotos`), `backend/internal/service/listing_service_test.go`
- Create: `backend/internal/service/memstore/files.go`
- Create: `backend/internal/storage/s3.go`
- Modify: `backend/internal/handler/listing_handler.go`, `backend/internal/router/router.go`, `backend/internal/router/api_test.go`, `backend/internal/router/listing_test.go`
- Modify: `backend/cmd/api/main.go`
- Create: `frontend/src/lib/imageCompressor.ts`, `frontend/src/lib/retry.ts`, `frontend/src/components/ImageUploader.tsx`
- Modify: `frontend/src/api/listings.ts`, `frontend/src/pages/CreateListingPage.tsx`, `frontend/src/test/setup.ts`
- Create: testes `src/lib/__tests__/imageCompressor.test.ts`, `src/lib/__tests__/retry.test.ts`, `src/components/__tests__/ImageUploader.test.tsx`

**Interfaces:**
- Consumes: `ListingService.owned`, `ListingDeps.Files`, `MaxPhotos`, `ErrStorageUnavailable` (Tasks 2–3); `<ListingForm extra>` (Task 6)
- Produces:
  - `service.FileStore`: `Put(ctx, key string, body io.Reader, contentType string) error`, `PublicURL(key string) string`, `PresignGet(ctx, key string, ttl time.Duration) (string, error)`
  - `service.sniff(r io.Reader) (io.Reader, string, error)` — detecta o tipo pelo conteúdo
  - `service.PhotoUpload{Body io.Reader; Size int64}`, `service.MaxPhotoBytes = 2 << 20`
  - `(*ListingService).AddPhotos(ctx, ownerID, id uuid.UUID, photos []PhotoUpload) (domain.Listing, error)`
  - `memstore.NewFiles() *memstore.Files` + `Has(key) bool`, `ContentType(key) string`, `Keys() []string`
  - `storage.NewS3Store(ctx, config.Config) (*storage.S3Store, error)`
  - Rota: `POST /listings/:id/photos` (multipart, campo `photos`, repetível)
  - Teste: `(*testAPI).upload(t, path, field string, files [][]byte, token) *httptest.ResponseRecorder`
  - Frontend: `fitWithin(w, h, max)`, `compressImage(file): Promise<File>`, `withRetry(fn, {attempts, delayMs})`, `listingsApi.uploadPhotos(id, files): Promise<Listing>`, `<ImageUploader files onChange max?/>`

- [ ] **Step 1: MinIO no compose**

Adicionar a `docker-compose.yml`:
```yaml
  minio:
    image: minio/minio:latest
    command: server /data --console-address ":9001"
    environment:
      MINIO_ROOT_USER: cecap
      MINIO_ROOT_PASSWORD: cecap12345
    ports: ["9000:9000", "9001:9001"]
    volumes: [miniodata:/data]

  minio-init:
    image: minio/mc:latest
    depends_on: [minio]
    entrypoint: >
      /bin/sh -c "
      until mc alias set local http://minio:9000 cecap cecap12345; do sleep 1; done;
      mc mb --ignore-existing local/cecap-uploads;
      mc anonymous set download local/cecap-uploads/listings;
      "
```
e `miniodata:` em `volumes`. Só o prefixo `listings/` é público; `verifications/` (Task 8) fica privado.

Adicionar a `.env.example`:
```
S3_BUCKET=cecap-uploads
S3_REGION=us-east-1
S3_ENDPOINT=http://localhost:9000
S3_PUBLIC_URL=http://localhost:9000/cecap-uploads
AWS_ACCESS_KEY_ID=cecap
AWS_SECRET_ACCESS_KEY=cecap12345
```

```bash
docker compose up -d minio minio-init
cd backend && go get github.com/aws/aws-sdk-go-v2/aws github.com/aws/aws-sdk-go-v2/config \
  github.com/aws/aws-sdk-go-v2/credentials github.com/aws/aws-sdk-go-v2/service/s3
```

- [ ] **Step 2: Interface `FileStore`, `sniff` e store em memória**

Em `internal/service/ports.go`, substituir o placeholder `type FileStore interface{}` por (imports `io`, `time`):
```go
type FileStore interface {
    Put(ctx context.Context, key string, body io.Reader, contentType string) error
    PublicURL(key string) string
    PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}
```

`internal/service/upload.go`:
```go
package service

import (
    "bufio"
    "errors"
    "io"
    "net/http"
)

// sniff lê até 512 bytes para descobrir o tipo real do arquivo (o Content-Type
// enviado pelo cliente não é confiável) e devolve um reader que ainda contém esses bytes.
func sniff(r io.Reader) (io.Reader, string, error) {
    br := bufio.NewReaderSize(r, 512)
    head, err := br.Peek(512)
    if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
        return nil, "", err
    }
    return br, http.DetectContentType(head), nil
}
```

`internal/service/memstore/files.go`:
- `Files` guarda `map[string]struct{ data []byte; contentType string }` com mutex
- `Put` lê o corpo inteiro (`io.ReadAll`) e grava
- `PublicURL(key)` → `"http://files.test/" + key`
- `PresignGet(ctx, key, ttl)` → `"http://files.test/" + key + "?signed=1"` (erro `repository.ErrNotFound` se a chave não existir)
- helpers de teste: `Has(key) bool`, `ContentType(key) string`, `Keys() []string`

- [ ] **Step 3: Escrever testes do AddPhotos**

Adicionar a `internal/service/listing_service_test.go`. Em `newListingFixture`, crie `files := memstore.NewFiles()`, passe `Files: files` no `ListingDeps` e guarde em `listingFixture.files`. Depois:
```go
var (
    pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
    jpegBytes = append([]byte("\xFF\xD8\xFF\xE0"), make([]byte, 100)...)
)

func photo(b []byte) service.PhotoUpload {
    return service.PhotoUpload{Body: bytes.NewReader(b), Size: int64(len(b))}
}

func TestAddPhotos_StoresPublicURLsByContent(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())

    got, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})

    require.NoError(t, err)
    require.Len(t, got.Photos, 2)
    assert.Regexp(t, `^http://files\.test/listings/`+l.ID.String()+`/.+\.png$`, got.Photos[0])
    assert.Regexp(t, `\.jpg$`, got.Photos[1])
    reloaded, _ := f.svc.Get(ctx, l.ID, &owner)
    assert.Len(t, reloaded.Photos, 2)
}

func TestAddPhotos_RejectsMoreThanSixInTotal(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())
    four := []service.PhotoUpload{photo(pngBytes), photo(pngBytes), photo(pngBytes), photo(pngBytes)}
    _, err := f.svc.AddPhotos(ctx, owner, l.ID, four)
    require.NoError(t, err)

    _, err = f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(pngBytes), photo(pngBytes)})

    var verr *service.ValidationError
    require.ErrorAs(t, err, &verr)
    assert.Equal(t, "photos", verr.Field)
    assert.Len(t, f.files.Keys(), 4, "nada é enviado se o lote é inválido")
}

func TestAddPhotos_RejectsNonImageEvenWithImageExtension(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())

    _, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo([]byte("<html>não sou foto</html>"))})

    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr)
    assert.Empty(t, f.files.Keys())
}

func TestAddPhotos_RejectsOversizedAndForeignListing(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner, intruder := f.user(t), f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())

    big := service.PhotoUpload{Body: bytes.NewReader(pngBytes), Size: service.MaxPhotoBytes + 1}
    _, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{big})
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr)

    _, err = f.svc.AddPhotos(ctx, intruder, l.ID, []service.PhotoUpload{photo(pngBytes)})
    assert.ErrorIs(t, err, service.ErrForbidden)
}

func TestAddPhotos_WithoutStorageIsUnavailable(t *testing.T) {
    users := memstore.NewUsers()
    svc := service.NewListingService(service.ListingDeps{Listings: memstore.NewListings(users), Users: users})
    _, err := svc.AddPhotos(context.Background(), uuid.New(), uuid.New(), []service.PhotoUpload{photo(pngBytes)})
    assert.ErrorIs(t, err, service.ErrStorageUnavailable)
}
```
(import `bytes`)

- [ ] **Step 4: Rodar para confirmar FAIL**

```bash
go test ./internal/service/... -run TestAddPhotos -v
```

Expected: FAIL — `AddPhotos` não existe.

- [ ] **Step 5: Implementar `AddPhotos` em `listing_service.go`**

```go
const MaxPhotoBytes = 2 << 20 // o frontend comprime para < 1 MB; 2 MB dá margem

var photoExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

type PhotoUpload struct {
    Body io.Reader
    Size int64
}

// AddPhotos valida o lote inteiro antes de enviar qualquer arquivo, para não deixar
// o anúncio com metade das fotos.
func (s *ListingService) AddPhotos(ctx context.Context, ownerID, id uuid.UUID, photos []PhotoUpload) (domain.Listing, error) {
    if s.d.Files == nil {
        return domain.Listing{}, ErrStorageUnavailable
    }
    l, err := s.owned(ctx, ownerID, id)
    if err != nil {
        return domain.Listing{}, err
    }
    if len(photos) == 0 {
        return domain.Listing{}, invalid("photos", "envie ao menos uma foto")
    }
    if len(l.Photos)+len(photos) > MaxPhotos {
        return domain.Listing{}, invalid("photos", fmt.Sprintf("máximo de %d fotos por anúncio", MaxPhotos))
    }

    type checked struct {
        body io.Reader
        ct   string
    }
    var ok []checked
    for _, p := range photos {
        if p.Size > MaxPhotoBytes {
            return domain.Listing{}, invalid("photos", "cada foto deve ter no máximo 2 MB")
        }
        body, ct, err := sniff(p.Body)
        if err != nil {
            return domain.Listing{}, err
        }
        if _, known := photoExt[ct]; !known {
            return domain.Listing{}, invalid("photos", "formato de foto não suportado (use JPEG, PNG ou WebP)")
        }
        ok = append(ok, checked{body, ct})
    }

    for _, c := range ok {
        key := fmt.Sprintf("listings/%s/%s%s", l.ID, uuid.NewString(), photoExt[c.ct])
        if err := s.d.Files.Put(ctx, key, c.body, c.ct); err != nil {
            return domain.Listing{}, err
        }
        l.Photos = append(l.Photos, s.d.Files.PublicURL(key))
    }
    return l, s.d.Listings.Update(ctx, l)
}
```
(imports `fmt`, `io`)

- [ ] **Step 6: Rodar testes do service**

```bash
go test ./internal/service/... -v
```

Expected: PASS.

- [ ] **Step 7: Escrever teste de rota de upload**

Em `internal/router/api_test.go`: `testAPI` ganha `files *memstore.Files`, criado em `newTestAPI` e passado em `ListingDeps{..., Files: a.files}`. Helper:
```go
// upload envia multipart com um arquivo por item de files, todos no campo `field`.
func (a *testAPI) upload(t *testing.T, path, field string, files [][]byte, token string) *httptest.ResponseRecorder {
    t.Helper()
    var buf bytes.Buffer
    mw := multipart.NewWriter(&buf)
    for i, f := range files {
        part, err := mw.CreateFormFile(field, fmt.Sprintf("arquivo%d", i))
        require.NoError(t, err)
        _, _ = part.Write(f)
    }
    require.NoError(t, mw.Close())
    req := httptest.NewRequest(http.MethodPost, path, &buf)
    req.Header.Set("Content-Type", mw.FormDataContentType())
    if token != "" {
        req.Header.Set("Authorization", "Bearer "+token)
    }
    rec := httptest.NewRecorder()
    a.h.ServeHTTP(rec, req)
    return rec
}
```

Adicionar a `internal/router/listing_test.go`:
```go
func TestListingRoutes_UploadPhotos(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "foto@example.com")
    l := api.createListing(t, token, validListingBody())
    png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)

    rec := api.upload(t, "/listings/"+l.ID.String()+"/photos", "photos", [][]byte{png, png}, token)

    require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
    assert.Len(t, decodeBody[domain.Listing](t, rec).Photos, 2)

    rec = api.upload(t, "/listings/"+l.ID.String()+"/photos", "photos", [][]byte{[]byte("texto")}, token)
    assert.Equal(t, http.StatusBadRequest, rec.Code)
}
```

- [ ] **Step 8: Rodar para confirmar FAIL**

```bash
go test ./internal/router/... -run UploadPhotos
```

Expected: FAIL — 404/405 (rota inexistente).

- [ ] **Step 9: Handler, rota e S3**

Em `listing_handler.go`, método `AddPhotos(c *gin.Context)` para `POST /listings/:id/photos`:
- `paramID`; `c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPhotos*service.MaxPhotoBytes + 1<<20)`
- `form, err := c.MultipartForm()`; erro → 400 "envio de fotos inválido (máximo 2 MB por foto)"; `defer form.RemoveAll()`
- para cada `fh` em `form.File["photos"]`: `fh.Open()` (fechar no fim) → `service.PhotoUpload{Body: f, Size: fh.Size}`
- `AddPhotos(c.Request.Context(), currentUser(c), id, uploads)` → `c.JSON(200, listing)`

Em `router.go`, no grupo `authed`: `authed.POST("/listings/:id/photos", listH.AddPhotos)`.

`internal/storage/s3.go`:
```go
package storage

import (
    "bytes"
    "context"
    "fmt"
    "io"
    "strings"
    "time"

    "github.com/aws/aws-sdk-go-v2/aws"
    awsconfig "github.com/aws/aws-sdk-go-v2/config"
    "github.com/aws/aws-sdk-go-v2/credentials"
    "github.com/aws/aws-sdk-go-v2/service/s3"
    "example.com/cecap-marketplace/internal/config"
)

type S3Store struct {
    client     *s3.Client
    presign    *s3.PresignClient
    bucket     string
    publicBase string
}

func NewS3Store(ctx context.Context, cfg config.Config) (*S3Store, error) {
    awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
        awsconfig.WithRegion(cfg.S3Region),
        awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AWSKeyID, cfg.AWSSecret, "")),
    )
    if err != nil {
        return nil, err
    }
    client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
        if cfg.S3Endpoint != "" { // MinIO e outros S3-compatíveis
            o.BaseEndpoint = aws.String(cfg.S3Endpoint)
            o.UsePathStyle = true
        }
    })
    base := cfg.S3PublicURL
    if base == "" {
        base = fmt.Sprintf("https://%s.s3.%s.amazonaws.com", cfg.S3Bucket, cfg.S3Region)
    }
    return &S3Store{client: client, presign: s3.NewPresignClient(client), bucket: cfg.S3Bucket,
        publicBase: strings.TrimRight(base, "/")}, nil
}

// Put lê o corpo em memória: o SDK exige corpo seekable para assinar o payload
// em endpoints HTTP (MinIO local). Os arquivos têm no máximo 10 MB.
func (s *S3Store) Put(ctx context.Context, key string, body io.Reader, contentType string) error {
    data, err := io.ReadAll(body)
    if err != nil {
        return err
    }
    _, err = s.client.PutObject(ctx, &s3.PutObjectInput{
        Bucket: aws.String(s.bucket), Key: aws.String(key),
        Body: bytes.NewReader(data), ContentLength: aws.Int64(int64(len(data))),
        ContentType: aws.String(contentType),
    })
    return err
}

func (s *S3Store) PublicURL(key string) string { return s.publicBase + "/" + key }

func (s *S3Store) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
    req, err := s.presign.PresignGetObject(ctx,
        &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)},
        s3.WithPresignExpires(ttl))
    if err != nil {
        return "", err
    }
    return req.URL, nil
}
```

Em `main.go`, antes dos services:
```go
    var files service.FileStore // nil = uploads desabilitados (503)
    if cfg.S3Enabled() {
        s3Store, err := storage.NewS3Store(ctx, cfg)
        if err != nil {
            log.Fatalf("s3: %v", err)
        }
        files = s3Store
    } else {
        log.Println("S3 não configurado: uploads desabilitados")
    }
```
e `ListingDeps{..., Files: files}`. (Atribua só quando não-nil: um `*S3Store` nil dentro da interface não seria `== nil`.)

- [ ] **Step 10: Rodar todos os testes do backend**

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 11: Escrever testes do frontend**

No `src/test/setup.ts`, adicionar (jsdom não implementa object URLs):
```ts
URL.createObjectURL = vi.fn(() => 'blob:preview')
URL.revokeObjectURL = vi.fn()
```

`src/lib/__tests__/imageCompressor.test.ts`:
```ts
import { fitWithin } from '../imageCompressor'

test('mantém dimensões dentro do limite', () => {
  expect(fitWithin(800, 600, 1600)).toEqual({ width: 800, height: 600 })
})

test('reduz proporcionalmente pelo lado maior', () => {
  expect(fitWithin(4000, 3000, 1600)).toEqual({ width: 1600, height: 1200 })
  expect(fitWithin(3000, 4000, 1600)).toEqual({ width: 1200, height: 1600 })
})
```

`src/lib/__tests__/retry.test.ts`:
```ts
import { AxiosError, AxiosHeaders } from 'axios'
import { withRetry } from '../retry'

const httpError = (status: number) =>
  new AxiosError('x', 'ERR', undefined, undefined,
    { status, statusText: '', data: {}, headers: {}, config: { headers: new AxiosHeaders() } })

test('tenta de novo em erro 5xx/rede e devolve o resultado', async () => {
  const fn = vi.fn().mockRejectedValueOnce(httpError(503)).mockResolvedValueOnce('ok')
  await expect(withRetry(fn, { attempts: 3, delayMs: 0 })).resolves.toBe('ok')
  expect(fn).toHaveBeenCalledTimes(2)
})

test('não repete erro 4xx (validação)', async () => {
  const fn = vi.fn().mockRejectedValue(httpError(400))
  await expect(withRetry(fn, { attempts: 3, delayMs: 0 })).rejects.toBeInstanceOf(AxiosError)
  expect(fn).toHaveBeenCalledTimes(1)
})

test('desiste após o número de tentativas', async () => {
  const fn = vi.fn().mockRejectedValue(new Error('rede'))
  await expect(withRetry(fn, { attempts: 3, delayMs: 0 })).rejects.toThrow('rede')
  expect(fn).toHaveBeenCalledTimes(3)
})
```

`src/components/__tests__/ImageUploader.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import ImageUploader from '../ImageUploader'

vi.mock('../../lib/imageCompressor', () => ({ compressImage: vi.fn(async (f: File) => f) }))

const img = (name: string) => new File(['x'], name, { type: 'image/png' })

test('limita a 6 fotos no total e avisa', async () => {
  const onChange = vi.fn()
  render(<ImageUploader files={[img('a.png'), img('b.png')]} onChange={onChange} />)

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'),
    ['1', '2', '3', '4', '5', '6'].map(n => img(`${n}.png`)))

  expect(onChange).toHaveBeenCalledWith(expect.any(Array))
  expect(onChange.mock.calls[0][0]).toHaveLength(6)
  expect(screen.getByText('Máximo de 6 fotos.')).toBeInTheDocument()
})

test('remove uma foto', async () => {
  const onChange = vi.fn()
  render(<ImageUploader files={[img('a.png'), img('b.png')]} onChange={onChange} />)

  await userEvent.click(screen.getAllByRole('button', { name: 'Remover foto' })[0])

  expect(onChange.mock.calls[0][0].map((f: File) => f.name)).toEqual(['b.png'])
})
```

- [ ] **Step 12: Rodar para confirmar FAIL**

```bash
npm test -- --run
```

Expected: FAIL.

- [ ] **Step 13: Implementar compressão, retry, uploader e integração**

`src/lib/imageCompressor.ts`:
```ts
export const MAX_PHOTO_BYTES = 1024 * 1024
export const MAX_DIMENSION = 1600

export function fitWithin(width: number, height: number, max: number) {
  if (width <= max && height <= max) return { width, height }
  const ratio = Math.min(max / width, max / height)
  return { width: Math.round(width * ratio), height: Math.round(height * ratio) }
}

// Redimensiona para no máximo 1600 px e baixa a qualidade JPEG até ficar < 1 MB.
export async function compressImage(file: File): Promise<File> {
  const bitmap = await createImageBitmap(file)
  const { width, height } = fitWithin(bitmap.width, bitmap.height, MAX_DIMENSION)
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  canvas.getContext('2d')!.drawImage(bitmap, 0, 0, width, height)

  for (const quality of [0.85, 0.75, 0.65, 0.5, 0.4]) {
    const blob = await new Promise<Blob | null>(res => canvas.toBlob(res, 'image/jpeg', quality))
    if (blob && blob.size < MAX_PHOTO_BYTES) {
      return new File([blob], file.name.replace(/\.\w+$/, '') + '.jpg', { type: 'image/jpeg' })
    }
  }
  throw new Error('Não foi possível reduzir a foto para menos de 1 MB.')
}
```

`src/lib/retry.ts`:
```ts
import { isAxiosError } from 'axios'

// Repete falhas de rede/5xx com espera crescente. Erros 4xx são definitivos.
export async function withRetry<T>(fn: () => Promise<T>, { attempts = 3, delayMs = 1000 } = {}): Promise<T> {
  let lastError: unknown
  for (let i = 0; i < attempts; i++) {
    try {
      return await fn()
    } catch (err) {
      lastError = err
      const status = isAxiosError(err) ? err.response?.status : undefined
      if (status !== undefined && status < 500) throw err
      if (i < attempts - 1) await new Promise(r => setTimeout(r, delayMs * (i + 1)))
    }
  }
  throw lastError
}
```

`src/components/ImageUploader.tsx` — reaproveita o original, controlado pelo pai:
- props `files: File[]`, `onChange(files)`, `max = 6`
- input `type="file" accept="image/*" multiple` **com** `aria-label="Adicionar fotos"` e `className="sr-only"`, acionado pelo botão "+"
- ao escolher: `const room = max - files.length`; pega os `room` primeiros, comprime com `compressImage` (em `Promise.all`), chama `onChange([...files, ...compressed])`; se escolheu mais que `room`, mostra "Máximo de 6 fotos."; se a compressão falhar, mostra a mensagem do erro
- miniaturas com `URL.createObjectURL` e botão `aria-label="Remover foto"` em cada uma
- o botão "+" some quando `files.length >= max`

`src/api/listings.ts`:
```ts
  uploadPhotos: (id: string, files: File[]) => {
    const fd = new FormData()
    files.forEach(f => fd.append('photos', f))
    return apiClient.post<Listing>(`/listings/${id}/photos`, fd).then(r => r.data)
  },
```

`src/pages/CreateListingPage.tsx`:
- estado `photos: File[]` e `createdId: string | null`
- passa `extra={<label className="block"><span className="text-sm text-gray-600">Fotos</span><ImageUploader files={photos} onChange={setPhotos} /></label>}` ao `ListingForm`
- submit: cria o anúncio (se ainda não criado nesta tela), guarda `createdId`; se houver fotos, `await withRetry(() => listingsApi.uploadPhotos(id, photos))`; sucesso → navega para o detalhe
- falha só no upload → `serverError = 'Anúncio publicado, mas as fotos não foram enviadas. Toque em "Publicar anúncio" para tentar de novo.'` — o próximo submit pula a criação e só repete o upload

- [ ] **Step 14: Rodar testes e build**

```bash
npm test -- --run && npm run build
```

Expected: PASS.

- [ ] **Step 15: Verificação manual**

Com `.env` contendo as variáveis S3 do Step 1: publicar anúncio com 3 fotos de celular (vários MB cada). Conferir no console do MinIO (`http://localhost:9001`, cecap/cecap12345) que os objetos têm < 1 MB, e que a foto aparece no card e no detalhe. Tentar selecionar 8 fotos → aviso de máximo.

- [ ] **Step 16: Commit**

```bash
git add docker-compose.yml backend/ frontend/
git commit -m "feat: fotos de anúncio — upload para S3/MinIO com compressão no navegador"
```

---
## Task 8: Verificação por boleto + painel admin + e-mails

Segunda dependência externa (SMTP), com substituto local (Mailpit). O morador envia o boleto (no cadastro ou depois, em `/account`), o admin aprova ou rejeita com motivo, o morador recebe e-mail e pode reenviar. O boleto nunca fica público.

**Files:**
- Modify: `docker-compose.yml` (Mailpit), `backend/.env.example`
- Create: `backend/internal/database/migrations/000004_create_verification_requests.up.sql` / `.down.sql`
- Create: `backend/internal/domain/verification.go`
- Create: `backend/internal/repository/verification_repo.go`, `backend/internal/repository/verification_repo_test.go`
- Modify: `backend/internal/service/ports.go` (`VerificationStore`, `Notifier`)
- Create: `backend/internal/service/notify.go`
- Create: `backend/internal/service/verification_service.go`, `backend/internal/service/verification_service_test.go`
- Create: `backend/internal/service/memstore/verifications.go`, `backend/internal/service/memstore/notifier.go`
- Create: `backend/internal/email/email.go`
- Create: `backend/internal/handler/verification_handler.go`
- Modify: `backend/internal/router/router.go`, `backend/internal/router/api_test.go`
- Create: `backend/internal/router/verification_test.go`
- Modify: `backend/cmd/api/main.go`
- Create: `frontend/src/api/verifications.ts`, `frontend/src/components/DocumentUploader.tsx`, `frontend/src/components/admin/VerificationQueue.tsx`
- Create: `frontend/src/pages/AccountPage.tsx`, `frontend/src/pages/AdminPage.tsx`
- Modify: `frontend/src/pages/RegisterPage.tsx`, `frontend/src/components/Layout.tsx`, `frontend/src/App.tsx`
- Create: testes `src/components/__tests__/DocumentUploader.test.tsx`, `src/pages/__tests__/AccountPage.test.tsx`, `src/components/admin/__tests__/VerificationQueue.test.tsx`

**Interfaces:**
- Consumes: `UserStore.UpdateVerificationStatus` (Task 2), `FileStore`, `sniff`, `ErrStorageUnavailable` (Task 7), `middleware.RequireAdmin` (Task 2), `withRetry` (Task 7), `RequireAuth admin` (Task 5)
- Produces:
  - `domain.VerificationRequest{ID, UserID, DocumentKey (json "-"), Status, ReviewerNotes, ReviewedAt, CreatedAt}`
  - `repository.PendingVerification{ID, UserID, UserName, UserEmail, CondominiumName, Block, Apartment *string, DocumentKey (json "-"), DocumentURL, CreatedAt}`
  - `service.VerificationStore`: `Create(ctx, VerificationRequest) error`, `GetByID(ctx, id) (VerificationRequest, error)`, `GetLatestByUserID(ctx, userID) (VerificationRequest, error)`, `ListPending(ctx) ([]repository.PendingVerification, error)`, `UpdateStatus(ctx, id, status, notes *string, reviewedAt time.Time) error`
  - `service.Notifier`: `VerificationApproved(to string) error`, `VerificationRejected(to, reason string) error`, `ListingRemoved(to, title, reason string) error`, `ListingExpiringSoon(to, title, renewURL string) error`
  - `service.logNotify(err error, what string)` (interno) — falha de e-mail não derruba a operação
  - `service.NewVerificationService(VerificationDeps{Verifications, Users, Files, Notifier}) *VerificationService` — campo `Now`
  - Métodos: `Submit(ctx, userID, file io.Reader, size int64) error`, `Mine(ctx, userID) (MyVerification, error)`, `ListPending(ctx) ([]repository.PendingVerification, error)`, `Approve(ctx, id) error`, `Reject(ctx, id, reason string) error`
  - `service.MyVerification{Status "status"; Submitted "submitted"; RejectionReason *string "rejection_reason,omitempty"}`; `service.MaxDocumentBytes = 10 << 20`
  - `memstore.NewVerifications(users *Users)`, `memstore.NewNotifier()` com campo `Sent []memstore.SentEmail{To, Kind, Detail string}`
  - `email.New(config.Config) service.Notifier` (SMTP, ou log quando `SMTP_HOST` vazio)
  - Rotas: `POST /me/verification` (multipart `document`), `GET /me/verification`; `GET /admin/verifications`, `PATCH /admin/verifications/:id/approve`, `PATCH /admin/verifications/:id/reject` (`{"reason": "..."}`) — as de admin atrás de `RequireAuth` + `RequireAdmin()`
  - Teste: `(*testAPI).signUpAdmin(t, email) string` (cadastra, promove, faz refresh e devolve o token de admin)
  - Frontend: `verificationsApi.submit(file)`, `mine()`; `adminApi.pendingVerifications()`, `approve(id)`, `reject(id, reason)`; `<DocumentUploader onFile/>`, `MAX_DOCUMENT_BYTES`; `<VerificationQueue/>`; rotas `/account`, `/admin`

- [ ] **Step 1: Mailpit, migration e domínio**

Adicionar a `docker-compose.yml`:
```yaml
  mailpit:
    image: axllent/mailpit:latest
    ports: ["1025:1025", "8025:8025"]   # SMTP / interface web
```

Adicionar a `.env.example`:
```
SMTP_HOST=localhost
SMTP_PORT=1025
SMTP_USER=
SMTP_PASS=
FROM_EMAIL=noreply@cecap.example
```

`migrations/000004_create_verification_requests.up.sql`:
```sql
CREATE TYPE verification_request_status AS ENUM ('pending', 'approved', 'rejected');

CREATE TABLE verification_requests (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    document_key   TEXT NOT NULL,          -- chave privada no bucket (spec: document_url)
    status         verification_request_status NOT NULL DEFAULT 'pending',
    reviewer_notes TEXT,
    reviewed_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_verification_requests_pending ON verification_requests (created_at) WHERE status = 'pending';
CREATE INDEX idx_verification_requests_user ON verification_requests (user_id, created_at DESC);
```

`migrations/000004_create_verification_requests.down.sql`:
```sql
DROP TABLE verification_requests;
DROP TYPE verification_request_status;
```

`internal/domain/verification.go`:
```go
package domain

import (
    "time"

    "github.com/google/uuid"
)

type VerificationRequestStatus string

const (
    VReqPending  VerificationRequestStatus = "pending"
    VReqApproved VerificationRequestStatus = "approved"
    VReqRejected VerificationRequestStatus = "rejected"
)

type VerificationRequest struct {
    ID            uuid.UUID                 `json:"id"`
    UserID        uuid.UUID                 `json:"user_id"`
    DocumentKey   string                    `json:"-"` // nunca sai na API: o boleto é privado
    Status        VerificationRequestStatus `json:"status"`
    ReviewerNotes *string                   `json:"reviewer_notes,omitempty"`
    ReviewedAt    *time.Time                `json:"reviewed_at,omitempty"`
    CreatedAt     time.Time                 `json:"created_at"`
}
```

```bash
docker compose up -d mailpit
```

- [ ] **Step 2: Escrever testes do VerificationRepo**

`internal/repository/verification_repo_test.go`:
```go
package repository_test

import (
    "context"
    "testing"
    "time"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/testutil"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func newRequest(userID uuid.UUID, at time.Time) domain.VerificationRequest {
    return domain.VerificationRequest{ID: uuid.New(), UserID: userID, DocumentKey: "verifications/" + userID.String() + "/doc.pdf",
        Status: domain.VReqPending, CreatedAt: at}
}

func TestVerificationRepo_ListPendingJoinsUser(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewVerificationRepo(pool)
    ctx := context.Background()
    userID := testutil.SeedUser(t, pool)
    req := newRequest(userID, time.Now())
    require.NoError(t, repo.Create(ctx, req))

    pending, err := repo.ListPending(ctx)
    require.NoError(t, err)

    var found *repository.PendingVerification
    for i := range pending {
        if pending[i].ID == req.ID {
            found = &pending[i]
        }
    }
    require.NotNil(t, found)
    assert.Equal(t, "Usuário Teste", found.UserName)
    assert.Equal(t, req.DocumentKey, found.DocumentKey)
}

func TestVerificationRepo_UpdateStatusAndLatest(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewVerificationRepo(pool)
    ctx := context.Background()
    userID := testutil.SeedUser(t, pool)
    first := newRequest(userID, time.Now().Add(-time.Hour))
    require.NoError(t, repo.Create(ctx, first))

    notes := "boleto ilegível"
    require.NoError(t, repo.UpdateStatus(ctx, first.ID, domain.VReqRejected, &notes, time.Now()))
    second := newRequest(userID, time.Now())
    require.NoError(t, repo.Create(ctx, second))

    latest, err := repo.GetLatestByUserID(ctx, userID)
    require.NoError(t, err)
    assert.Equal(t, second.ID, latest.ID)

    got, err := repo.GetByID(ctx, first.ID)
    require.NoError(t, err)
    assert.Equal(t, domain.VReqRejected, got.Status)
    assert.Equal(t, "boleto ilegível", *got.ReviewerNotes)
    assert.NotNil(t, got.ReviewedAt)

    _, err = repo.GetLatestByUserID(ctx, uuid.New())
    assert.ErrorIs(t, err, repository.ErrNotFound)
}
```

- [ ] **Step 3: Rodar para confirmar FAIL**

```bash
go test ./internal/repository/... -run TestVerificationRepo -v
```

Expected: FAIL.

- [ ] **Step 4: Implementar `internal/repository/verification_repo.go`**

```go
package repository

import (
    "context"
    "errors"
    "time"

    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
    "example.com/cecap-marketplace/internal/domain"
)

// PendingVerification é a linha que o admin vê: pedido + dados do morador.
type PendingVerification struct {
    ID              uuid.UUID `json:"id"`
    UserID          uuid.UUID `json:"user_id"`
    UserName        string    `json:"user_name"`
    UserEmail       string    `json:"user_email"`
    CondominiumName *string   `json:"condominium_name,omitempty"`
    Block           *string   `json:"block,omitempty"`
    Apartment       *string   `json:"apartment,omitempty"`
    DocumentKey     string    `json:"-"`
    DocumentURL     string    `json:"document_url"` // preenchido pelo service (URL pré-assinada)
    CreatedAt       time.Time `json:"created_at"`
}

type VerificationRepo struct{ db *pgxpool.Pool }

func NewVerificationRepo(db *pgxpool.Pool) *VerificationRepo { return &VerificationRepo{db: db} }

const verificationColumns = `id, user_id, document_key, status, reviewer_notes, reviewed_at, created_at`

func (r *VerificationRepo) Create(ctx context.Context, v domain.VerificationRequest) error {
    _, err := r.db.Exec(ctx,
        `INSERT INTO verification_requests (id, user_id, document_key, status, created_at) VALUES ($1,$2,$3,$4,$5)`,
        v.ID, v.UserID, v.DocumentKey, v.Status, v.CreatedAt)
    return mapPgError(err)
}

func (r *VerificationRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.VerificationRequest, error) {
    return scanVerification(r.db.QueryRow(ctx,
        `SELECT `+verificationColumns+` FROM verification_requests WHERE id = $1`, id))
}

func (r *VerificationRepo) GetLatestByUserID(ctx context.Context, userID uuid.UUID) (domain.VerificationRequest, error) {
    return scanVerification(r.db.QueryRow(ctx,
        `SELECT `+verificationColumns+` FROM verification_requests
         WHERE user_id = $1 ORDER BY created_at DESC LIMIT 1`, userID))
}

func (r *VerificationRepo) ListPending(ctx context.Context) ([]PendingVerification, error) {
    rows, err := r.db.Query(ctx, `
        SELECT v.id, v.user_id, u.name, u.email, c.name, u.block, u.apartment, v.document_key, v.created_at
        FROM verification_requests v
        JOIN users u ON u.id = v.user_id
        LEFT JOIN condominiums c ON c.id = u.condominium_id
        WHERE v.status = 'pending'
        ORDER BY v.created_at`)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    result := []PendingVerification{}
    for rows.Next() {
        var p PendingVerification
        if err := rows.Scan(&p.ID, &p.UserID, &p.UserName, &p.UserEmail, &p.CondominiumName,
            &p.Block, &p.Apartment, &p.DocumentKey, &p.CreatedAt); err != nil {
            return nil, err
        }
        result = append(result, p)
    }
    return result, rows.Err()
}

func (r *VerificationRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.VerificationRequestStatus, notes *string, reviewedAt time.Time) error {
    tag, err := r.db.Exec(ctx,
        `UPDATE verification_requests SET status = $1, reviewer_notes = $2, reviewed_at = $3 WHERE id = $4`,
        status, notes, reviewedAt, id)
    if err != nil {
        return err
    }
    if tag.RowsAffected() == 0 {
        return ErrNotFound
    }
    return nil
}

func scanVerification(row pgx.Row) (domain.VerificationRequest, error) {
    var v domain.VerificationRequest
    err := row.Scan(&v.ID, &v.UserID, &v.DocumentKey, &v.Status, &v.ReviewerNotes, &v.ReviewedAt, &v.CreatedAt)
    if errors.Is(err, pgx.ErrNoRows) {
        return domain.VerificationRequest{}, ErrNotFound
    }
    return v, err
}
```

- [ ] **Step 5: Rodar testes do repo**

```bash
go test ./internal/repository/... -v
```

Expected: PASS.

- [ ] **Step 6: Interfaces, notificação e stores em memória**

Em `internal/service/ports.go`, adicionar `VerificationStore` (assinaturas no bloco **Interfaces** acima) e substituir o placeholder de `Notifier` pela interface completa com os 4 métodos.

`internal/service/notify.go`:
```go
package service

import "log"

// logNotify registra falha de e-mail sem interromper a operação principal:
// aprovar uma verificação não pode falhar porque o SMTP caiu.
func logNotify(err error, what string) {
    if err != nil {
        log.Printf("falha ao enviar e-mail (%s): %v", what, err)
    }
}
```

`internal/service/memstore/notifier.go`:
```go
package memstore

import "sync"

type SentEmail struct{ To, Kind, Detail string }

type Notifier struct {
    mu   sync.Mutex
    Sent []SentEmail
}

func NewNotifier() *Notifier { return &Notifier{} }

func (n *Notifier) record(to, kind, detail string) error {
    n.mu.Lock()
    defer n.mu.Unlock()
    n.Sent = append(n.Sent, SentEmail{To: to, Kind: kind, Detail: detail})
    return nil
}

func (n *Notifier) VerificationApproved(to string) error { return n.record(to, "verification_approved", "") }
func (n *Notifier) VerificationRejected(to, reason string) error {
    return n.record(to, "verification_rejected", reason)
}
func (n *Notifier) ListingRemoved(to, title, reason string) error {
    return n.record(to, "listing_removed", title+" | "+reason)
}
func (n *Notifier) ListingExpiringSoon(to, title, renewURL string) error {
    return n.record(to, "listing_expiring", title+" | "+renewURL)
}
```

`internal/service/memstore/verifications.go` — implementa `service.VerificationStore` em memória: `NewVerifications(users *Users)`; `GetLatestByUserID` escolhe o `CreatedAt` mais recente; `ListPending` filtra `pending`, ordena por `CreatedAt` e preenche `UserName`/`UserEmail`/`Block`/`Apartment` a partir de `users` (`CondominiumName` fica `nil`); `UpdateStatus` grava `Status`, `ReviewerNotes`, `ReviewedAt`; `ErrNotFound` quando não existe.

- [ ] **Step 7: Escrever testes do VerificationService**

`internal/service/verification_service_test.go`:
```go
package service_test

import (
    "bytes"
    "context"
    "testing"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/service"
    "example.com/cecap-marketplace/internal/service/memstore"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

var pdfBytes = append([]byte("%PDF-1.4\n"), make([]byte, 100)...)

type verifFixture struct {
    svc    *service.VerificationService
    users  *memstore.Users
    files  *memstore.Files
    mailer *memstore.Notifier
}

func newVerifFixture() *verifFixture {
    users := memstore.NewUsers()
    f := &verifFixture{users: users, files: memstore.NewFiles(), mailer: memstore.NewNotifier()}
    f.svc = service.NewVerificationService(service.VerificationDeps{
        Verifications: memstore.NewVerifications(users), Users: users, Files: f.files, Notifier: f.mailer,
    })
    return f
}

func (f *verifFixture) user(t *testing.T) uuid.UUID {
    id := uuid.New()
    require.NoError(t, f.users.Create(context.Background(), domain.User{
        ID: id, Name: "Ana", Email: "ana-" + id.String() + "@x.com", VerificationStatus: domain.VerificationPending,
    }))
    return id
}

func (f *verifFixture) submitAndGetPending(t *testing.T, userID uuid.UUID) uuid.UUID {
    require.NoError(t, f.svc.Submit(context.Background(), userID, bytes.NewReader(pdfBytes), int64(len(pdfBytes))))
    pending, err := f.svc.ListPending(context.Background())
    require.NoError(t, err)
    return pending[len(pending)-1].ID
}

func TestSubmit_StoresDocumentPrivately(t *testing.T) {
    f := newVerifFixture()
    userID := f.user(t)

    require.NoError(t, f.svc.Submit(context.Background(), userID, bytes.NewReader(pdfBytes), int64(len(pdfBytes))))

    keys := f.files.Keys()
    require.Len(t, keys, 1)
    assert.Regexp(t, `^verifications/`+userID.String()+`/.+\.pdf$`, keys[0])
    assert.Equal(t, "application/pdf", f.files.ContentType(keys[0]))
    mine, _ := f.svc.Mine(context.Background(), userID)
    assert.True(t, mine.Submitted)
    assert.Equal(t, domain.VerificationPending, mine.Status)
}

func TestSubmit_RejectsWrongTypeAndOversize(t *testing.T) {
    f := newVerifFixture()
    userID := f.user(t)
    ctx := context.Background()

    err := f.svc.Submit(ctx, userID, bytes.NewReader([]byte("só texto")), 8)
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr)

    err = f.svc.Submit(ctx, userID, bytes.NewReader(pdfBytes), service.MaxDocumentBytes+1)
    assert.ErrorAs(t, err, &verr)
    assert.Empty(t, f.files.Keys())
}

func TestListPending_ReturnsPresignedURL(t *testing.T) {
    f := newVerifFixture()
    f.submitAndGetPending(t, f.user(t))

    pending, err := f.svc.ListPending(context.Background())

    require.NoError(t, err)
    require.Len(t, pending, 1)
    assert.Contains(t, pending[0].DocumentURL, "?signed=1")
    assert.Equal(t, "Ana", pending[0].UserName)
}

func TestApprove_VerifiesUserAndEmails(t *testing.T) {
    f := newVerifFixture()
    userID := f.user(t)
    reqID := f.submitAndGetPending(t, userID)

    require.NoError(t, f.svc.Approve(context.Background(), reqID))

    u, _ := f.users.GetByID(context.Background(), userID)
    assert.Equal(t, domain.VerificationVerified, u.VerificationStatus)
    require.Len(t, f.mailer.Sent, 1)
    assert.Equal(t, "verification_approved", f.mailer.Sent[0].Kind)
    assert.Equal(t, u.Email, f.mailer.Sent[0].To)

    err := f.svc.Approve(context.Background(), reqID)
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr, "pedido já analisado não pode ser aprovado de novo")
}

func TestReject_RequiresReasonThenAllowsResubmit(t *testing.T) {
    f := newVerifFixture()
    ctx := context.Background()
    userID := f.user(t)
    reqID := f.submitAndGetPending(t, userID)

    var verr *service.ValidationError
    assert.ErrorAs(t, f.svc.Reject(ctx, reqID, "   "), &verr)

    require.NoError(t, f.svc.Reject(ctx, reqID, "Boleto de outro endereço"))

    mine, _ := f.svc.Mine(ctx, userID)
    assert.Equal(t, domain.VerificationRejected, mine.Status)
    assert.Equal(t, "Boleto de outro endereço", *mine.RejectionReason)
    assert.Equal(t, "Boleto de outro endereço", f.mailer.Sent[0].Detail)

    f.submitAndGetPending(t, userID) // reenvio
    mine, _ = f.svc.Mine(ctx, userID)
    assert.Equal(t, domain.VerificationPending, mine.Status)
    assert.Nil(t, mine.RejectionReason)
}

func TestSubmit_AlreadyVerifiedFails(t *testing.T) {
    f := newVerifFixture()
    userID := f.user(t)
    require.NoError(t, f.svc.Approve(context.Background(), f.submitAndGetPending(t, userID)))

    err := f.svc.Submit(context.Background(), userID, bytes.NewReader(pdfBytes), int64(len(pdfBytes)))
    var verr *service.ValidationError
    assert.ErrorAs(t, err, &verr)
}
```

- [ ] **Step 8: Rodar para confirmar FAIL**

```bash
go test ./internal/service/... -run 'TestSubmit|TestListPending|TestApprove|TestReject' -v
```

Expected: FAIL.

- [ ] **Step 9: Implementar `internal/service/verification_service.go`**

```go
package service

import (
    "context"
    "errors"
    "fmt"
    "io"
    "strings"
    "time"

    "github.com/google/uuid"
    "example.com/cecap-marketplace/internal/domain"
    "example.com/cecap-marketplace/internal/repository"
)

const (
    MaxDocumentBytes = 10 << 20
    documentURLTTL   = 15 * time.Minute
)

var documentExt = map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png"}

type VerificationDeps struct {
    Verifications VerificationStore
    Users         UserStore
    Files         FileStore
    Notifier      Notifier
}

type VerificationService struct {
    d   VerificationDeps
    Now func() time.Time
}

func NewVerificationService(d VerificationDeps) *VerificationService {
    return &VerificationService{d: d, Now: time.Now}
}

type MyVerification struct {
    Status          domain.VerificationStatus `json:"status"`
    Submitted       bool                      `json:"submitted"`
    RejectionReason *string                   `json:"rejection_reason,omitempty"`
}

func (s *VerificationService) Submit(ctx context.Context, userID uuid.UUID, file io.Reader, size int64) error {
    if s.d.Files == nil {
        return ErrStorageUnavailable
    }
    if size > MaxDocumentBytes {
        return invalid("document", "o arquivo deve ter no máximo 10 MB")
    }
    u, err := s.d.Users.GetByID(ctx, userID)
    if err != nil {
        return err
    }
    if u.VerificationStatus == domain.VerificationVerified {
        return invalid("document", "sua conta já está verificada")
    }
    body, ct, err := sniff(file)
    if err != nil {
        return err
    }
    ext, ok := documentExt[ct]
    if !ok {
        return invalid("document", "envie um PDF, JPEG ou PNG")
    }
    key := fmt.Sprintf("verifications/%s/%s%s", userID, uuid.NewString(), ext)
    if err := s.d.Files.Put(ctx, key, body, ct); err != nil {
        return err
    }
    if err := s.d.Verifications.Create(ctx, domain.VerificationRequest{
        ID: uuid.New(), UserID: userID, DocumentKey: key, Status: domain.VReqPending, CreatedAt: s.Now(),
    }); err != nil {
        return err
    }
    // Reenvio após rejeição volta o usuário para "em andamento".
    return s.d.Users.UpdateVerificationStatus(ctx, userID, domain.VerificationPending)
}

func (s *VerificationService) Mine(ctx context.Context, userID uuid.UUID) (MyVerification, error) {
    u, err := s.d.Users.GetByID(ctx, userID)
    if err != nil {
        return MyVerification{}, err
    }
    out := MyVerification{Status: u.VerificationStatus}
    latest, err := s.d.Verifications.GetLatestByUserID(ctx, userID)
    if errors.Is(err, repository.ErrNotFound) {
        return out, nil
    }
    if err != nil {
        return MyVerification{}, err
    }
    out.Submitted = true
    if latest.Status == domain.VReqRejected {
        out.RejectionReason = latest.ReviewerNotes
    }
    return out, nil
}

func (s *VerificationService) ListPending(ctx context.Context) ([]repository.PendingVerification, error) {
    if s.d.Files == nil {
        return nil, ErrStorageUnavailable
    }
    pending, err := s.d.Verifications.ListPending(ctx)
    if err != nil {
        return nil, err
    }
    for i := range pending {
        url, err := s.d.Files.PresignGet(ctx, pending[i].DocumentKey, documentURLTTL)
        if err != nil {
            return nil, err
        }
        pending[i].DocumentURL = url
    }
    return pending, nil
}

func (s *VerificationService) Approve(ctx context.Context, id uuid.UUID) error {
    u, err := s.review(ctx, id, domain.VReqApproved, nil, domain.VerificationVerified)
    if err != nil {
        return err
    }
    logNotify(s.d.Notifier.VerificationApproved(u.Email), "verificação aprovada")
    return nil
}

func (s *VerificationService) Reject(ctx context.Context, id uuid.UUID, reason string) error {
    reason = strings.TrimSpace(reason)
    if reason == "" {
        return invalid("reason", "informe o motivo da rejeição")
    }
    u, err := s.review(ctx, id, domain.VReqRejected, &reason, domain.VerificationRejected)
    if err != nil {
        return err
    }
    logNotify(s.d.Notifier.VerificationRejected(u.Email, reason), "verificação rejeitada")
    return nil
}

// review fecha um pedido pendente e atualiza o status do usuário. Devolve o usuário para o e-mail.
func (s *VerificationService) review(ctx context.Context, id uuid.UUID, reqStatus domain.VerificationRequestStatus,
    notes *string, userStatus domain.VerificationStatus) (domain.User, error) {
    req, err := s.d.Verifications.GetByID(ctx, id)
    if err != nil {
        return domain.User{}, err
    }
    if req.Status != domain.VReqPending {
        return domain.User{}, invalid("status", "esta verificação já foi analisada")
    }
    if err := s.d.Verifications.UpdateStatus(ctx, id, reqStatus, notes, s.Now()); err != nil {
        return domain.User{}, err
    }
    if err := s.d.Users.UpdateVerificationStatus(ctx, req.UserID, userStatus); err != nil {
        return domain.User{}, err
    }
    return s.d.Users.GetByID(ctx, req.UserID)
}
```

> As duas escritas de `review` não estão numa transação. Se a segunda falhar, o pedido fica analisado e o usuário não muda — o admin vê o erro e o usuário pode reenviar. Aceitável no MVP; se incomodar, passe uma `pgx.Tx` pelos stores.

- [ ] **Step 10: Rodar testes do service**

```bash
go test ./internal/service/... -v
```

Expected: PASS.

- [ ] **Step 11: Escrever testes de rota**

Em `internal/router/api_test.go`: `testAPI` ganha `mailer *memstore.Notifier` e `verifSvc *service.VerificationService`; em `newTestAPI`:
```go
    a.mailer = memstore.NewNotifier()
    a.verifSvc = service.NewVerificationService(service.VerificationDeps{
        Verifications: memstore.NewVerifications(a.users), Users: a.users, Files: a.files, Notifier: a.mailer,
    })
```
e `router.Deps{..., Verifications: a.verifSvc}`. Helper:
```go
// signUpAdmin cadastra, promove a admin e renova o token (o claim adm vem do refresh).
func (a *testAPI) signUpAdmin(t *testing.T, email string) string {
    t.Helper()
    rec := a.do(t, http.MethodPost, "/auth/register", validRegisterBody(email), "")
    tokens := decodeBody[service.TokenPair](t, rec)
    claims, _ := a.auth.ValidateAccessToken(tokens.AccessToken)
    a.users.SetAdmin(claims.UserID, true)
    refreshed, err := a.auth.Refresh(context.Background(), tokens.RefreshToken)
    require.NoError(t, err)
    return refreshed.AccessToken
}
```

`internal/router/verification_test.go`:
```go
package router_test

import (
    "net/http"
    "testing"

    "example.com/cecap-marketplace/internal/repository"
    "example.com/cecap-marketplace/internal/service"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

var pdf = append([]byte("%PDF-1.4\n"), make([]byte, 64)...)

func TestVerificationRoutes_AdminOnly(t *testing.T) {
    api := newTestAPI(t)
    token, _ := api.signUp(t, "comum@example.com")

    assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/verifications", nil, token).Code)
    assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, "/admin/verifications", nil, "").Code)
}

func TestVerificationRoutes_FullFlow(t *testing.T) {
    api := newTestAPI(t)
    userToken, _ := api.signUp(t, "morador@example.com")
    adminToken := api.signUpAdmin(t, "admin@example.com")

    rec := api.upload(t, "/me/verification", "document", [][]byte{pdf}, userToken)
    require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())

    pending := decodeBody[[]repository.PendingVerification](t, api.do(t, http.MethodGet, "/admin/verifications", nil, adminToken))
    require.Len(t, pending, 1)
    assert.NotEmpty(t, pending[0].DocumentURL)

    rec = api.do(t, http.MethodPatch, "/admin/verifications/"+pending[0].ID.String()+"/reject",
        map[string]string{"reason": "Boleto ilegível"}, adminToken)
    require.Equal(t, http.StatusNoContent, rec.Code)

    mine := decodeBody[service.MyVerification](t, api.do(t, http.MethodGet, "/me/verification", nil, userToken))
    assert.Equal(t, "Boleto ilegível", *mine.RejectionReason)
    assert.Equal(t, "verification_rejected", api.mailer.Sent[0].Kind)
}
```

- [ ] **Step 12: Rodar para confirmar FAIL**

```bash
go test ./internal/router/... -run Verification
```

Expected: FAIL.

- [ ] **Step 13: Handler, rotas, e-mail e main**

`internal/handler/verification_handler.go` — `NewVerificationHandler(*service.VerificationService)`, métodos `func (h *VerificationHandler) X(c *gin.Context)`:

| Método | Rota | Detalhe | Sucesso |
|---|---|---|---|
| `Submit` | `POST /me/verification` | `c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxDocumentBytes + 1<<20)`; `header, err := c.FormFile("document")` (erro → 400 "envie o arquivo no campo document (máximo 10 MB)"); `header.Open()`; `Submit(ctx, currentUser(c), file, header.Size)` | 202 (`c.Status(http.StatusAccepted)`) |
| `Mine` | `GET /me/verification` | — | 200 `MyVerification` |
| `ListPending` | `GET /admin/verifications` | — | 200 lista |
| `Approve` | `PATCH /admin/verifications/:id/approve` | `paramID` | 204 |
| `Reject` | `PATCH /admin/verifications/:id/reject` | `paramID` + `bindJSON` de `{"reason": "..."}` — **lendo o corpo** (o original não lia) | 204 |

Em `router.go`: `Deps` ganha `Verifications *service.VerificationService`; no grupo `authed`, `authed.POST("/me/verification", verifH.Submit)` e `authed.GET("/me/verification", verifH.Mine)`; novo grupo aninhado (herda o `RequireAuth`):
```go
    admin := authed.Group("/admin", middleware.RequireAdmin())
    admin.GET("/verifications", verifH.ListPending)
    admin.PATCH("/verifications/:id/approve", verifH.Approve)
    admin.PATCH("/verifications/:id/reject", verifH.Reject)
```

`internal/email/email.go` — reaproveita o `Mailer` original, agora implementando `service.Notifier`:
- `func New(cfg config.Config) service.Notifier` → `logNotifier{}` quando `cfg.SMTPHost == ""` (imprime destinatário, assunto e corpo), senão `*smtpNotifier{cfg}`
- `send(to, subject, body)`: cabeçalhos `From`, `To`, `Subject` (codificado com `mime.QEncoding.Encode("utf-8", subject)` — o assunto tem acentos), `MIME-Version: 1.0`, `Content-Type: text/plain; charset=UTF-8`; `smtp.SendMail(host:port, auth, from, []string{to}, msg)` com `auth = nil` quando `SMTPUser == ""` (Mailpit), senão `smtp.PlainAuth`
- textos (assunto — corpo):
  - `VerificationApproved`: "Verificação aprovada — Cecap Marketplace" — "Sua conta foi verificada! Seus anúncios agora aparecem sem o aviso de verificação."
  - `VerificationRejected`: "Verificação não aprovada — Cecap Marketplace" — "Não foi possível verificar sua conta. Motivo: {reason}\n\nVocê pode enviar um novo documento em {AppURL}/account"
  - `ListingRemoved`: "Anúncio removido — Cecap Marketplace" — "Seu anúncio \"{title}\" foi removido pela moderação. Motivo: {reason}"
  - `ListingExpiringSoon`: "Seu anúncio expira em 3 dias — Cecap Marketplace" — "O anúncio \"{title}\" expira em 3 dias. Renove com 1 clique em {renewURL}"

Em `main.go`:
```go
    mailer := email.New(cfg)
    verifRepo := repository.NewVerificationRepo(pool)
    verifSvc := service.NewVerificationService(service.VerificationDeps{
        Verifications: verifRepo, Users: userRepo, Files: files, Notifier: mailer,
    })
```
e `router.Deps{..., Verifications: verifSvc}`. Passe também `Notifier: mailer` no `ListingDeps` (usado na Task 9).

- [ ] **Step 14: Rodar todos os testes do backend**

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 15: Escrever testes do frontend**

`src/components/__tests__/DocumentUploader.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import DocumentUploader from '../DocumentUploader'

test('recusa arquivo maior que 10 MB', async () => {
  const onFile = vi.fn()
  render(<DocumentUploader onFile={onFile} />)
  const big = new File(['x'], 'boleto.pdf', { type: 'application/pdf' })
  Object.defineProperty(big, 'size', { value: 11 * 1024 * 1024 })

  await userEvent.upload(screen.getByLabelText('Selecionar boleto'), big)

  expect(screen.getByText('O arquivo deve ter no máximo 10 MB.')).toBeInTheDocument()
  expect(onFile).toHaveBeenLastCalledWith(null)
})

test('aceita PDF válido', async () => {
  const onFile = vi.fn()
  render(<DocumentUploader onFile={onFile} />)
  const pdf = new File(['%PDF'], 'boleto.pdf', { type: 'application/pdf' })

  await userEvent.upload(screen.getByLabelText('Selecionar boleto'), pdf)

  expect(onFile).toHaveBeenLastCalledWith(pdf)
  expect(screen.getByText('boleto.pdf')).toBeInTheDocument()
})
```

`src/pages/__tests__/AccountPage.test.tsx`:
```tsx
import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import AccountPage from '../AccountPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'

test('verificação rejeitada mostra o motivo e permite reenviar', async () => {
  server.use(http.get('*/api/me/verification', () =>
    HttpResponse.json({ status: 'rejected', submitted: true, rejection_reason: 'Boleto ilegível' })))
  renderAt(<AccountPage />, { route: '/account', path: '/account' })

  expect(await screen.findByText(/Boleto ilegível/)).toBeInTheDocument()
  expect(screen.getByLabelText('Selecionar boleto')).toBeInTheDocument()
})

test('em análise não mostra o envio', async () => {
  server.use(http.get('*/api/me/verification', () => HttpResponse.json({ status: 'pending', submitted: true })))
  renderAt(<AccountPage />, { route: '/account', path: '/account' })

  expect(await screen.findByText('Verificação em andamento')).toBeInTheDocument()
  expect(screen.queryByLabelText('Selecionar boleto')).not.toBeInTheDocument()
})
```

`src/components/admin/__tests__/VerificationQueue.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import VerificationQueue from '../VerificationQueue'
import { server } from '../../../test/server'

const pending = [{ id: 'v1', user_id: 'u1', user_name: 'Ana', user_email: 'ana@x.com',
  condominium_name: 'Condomínio Cecap I', block: 'B', apartment: '12',
  document_url: 'http://files/doc?signed=1', created_at: '2026-08-01T12:00:00Z' }]

test('rejeitar exige motivo; aprovar tira da fila', async () => {
  let approved = false
  server.use(
    http.get('*/api/admin/verifications', () => HttpResponse.json(approved ? [] : pending)),
    http.patch('*/api/admin/verifications/v1/approve', () => { approved = true; return new HttpResponse(null, { status: 204 }) }),
  )
  render(<VerificationQueue />)

  expect(await screen.findByText('Ana')).toBeInTheDocument()
  expect(screen.getByText(/Cecap I · Bloco B · Apto 12/)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Rejeitar' })).toBeDisabled()

  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))

  expect(await screen.findByText('Nenhuma verificação pendente.')).toBeInTheDocument()
})
```

- [ ] **Step 16: Rodar para confirmar FAIL**

```bash
npm test -- --run
```

Expected: FAIL.

- [ ] **Step 17: Implementar frontend**

`src/api/verifications.ts`:
```ts
import { apiClient } from './client'
import type { VerificationStatus } from './types'

export interface MyVerification { status: VerificationStatus; submitted: boolean; rejection_reason?: string }

export const verificationsApi = {
  submit: (file: File) => {
    const fd = new FormData()
    fd.append('document', file)
    return apiClient.post('/me/verification', fd).then(() => undefined)
  },
  mine: () => apiClient.get<MyVerification>('/me/verification').then(r => r.data),
}
```

`src/api/admin.ts`:
```ts
import { apiClient } from './client'

export interface PendingVerification {
  id: string; user_id: string; user_name: string; user_email: string
  condominium_name?: string; block?: string; apartment?: string
  document_url: string; created_at: string
}

export const adminApi = {
  pendingVerifications: () => apiClient.get<PendingVerification[]>('/admin/verifications').then(r => r.data),
  approve: (id: string) => apiClient.patch(`/admin/verifications/${id}/approve`).then(() => undefined),
  reject: (id: string, reason: string) =>
    apiClient.patch(`/admin/verifications/${id}/reject`, { reason }).then(() => undefined),
}
```

`src/components/DocumentUploader.tsx` — reaproveita o original, com validação:
- `export const MAX_DOCUMENT_BYTES = 10 * 1024 * 1024`; tipos aceitos `application/pdf`, `image/jpeg`, `image/png`
- input `type="file" accept=".pdf,image/jpeg,image/png" aria-label="Selecionar boleto" className="sr-only"` acionado pelo botão
- na escolha: tipo fora da lista → erro "Envie um PDF, JPEG ou PNG." e `onFile(null)`; maior que o limite → "O arquivo deve ter no máximo 10 MB." e `onFile(null)`; senão mostra o nome do arquivo e `onFile(file)`
- texto auxiliar "PDF, JPEG ou PNG — máximo 10 MB"

`src/pages/AccountPage.tsx` (rota `/account`, dentro de `<RequireAuth>`):
- carrega `verificationsApi.mine()`
- textos por estado: `verified` → "Conta verificada ✓"; `pending` + `submitted` → "Verificação em andamento"; `pending` sem envio → "Envie a foto ou PDF de um boleto (água, luz, condomínio) no seu endereço para verificar a conta."; `rejected` → "Verificação não aprovada. Motivo: {rejection_reason}"
- mostra `<DocumentUploader>` + botão "Enviar documento" quando `rejected` ou (`pending` e não enviado)
- envio: `await withRetry(() => verificationsApi.submit(file))`; sucesso → recarrega o estado e `useAuthStore.getState().setUser(await authApi.me())`; falha → `apiErrorMessage(err, 'Não foi possível enviar. Verifique sua conexão e tente de novo.')`

`src/components/admin/VerificationQueue.tsx`:
- carrega `adminApi.pendingVerifications()`; vazio → "Nenhuma verificação pendente."
- por item: nome (destaque), e-mail, linha "{condominium_name sem 'Condomínio '} · Bloco {block} · Apto {apartment}" quando houver condomínio, link "Ver documento" (`target="_blank"`, URL expira em 15 min — recarregue a lista se expirar), campo "Motivo da rejeição", botões `Aprovar` e `Rejeitar` (desabilitado com motivo vazio)
- após aprovar/rejeitar, recarrega a lista

`src/pages/AdminPage.tsx`:
```tsx
import Layout from '../components/Layout'
import VerificationQueue from '../components/admin/VerificationQueue'

export default function AdminPage() {
  return (
    <Layout>
      <h1 className="text-xl font-bold text-gray-900 mb-4">Painel admin</h1>
      <section className="space-y-3">
        <h2 className="font-semibold text-gray-700">Verificações pendentes</h2>
        <VerificationQueue />
      </section>
    </Layout>
  )
}
```

`src/pages/RegisterPage.tsx` — volta o bloco do original: seção "Comprovante de residência (boleto)" com texto "Opcional agora — você já pode anunciar enquanto a verificação estiver em andamento." e `<DocumentUploader onFile={setDoc} />`. Depois do `startSession`, se houver `doc`: `withRetry(() => verificationsApi.submit(doc))`; se falhar, navegar para `/account` (onde é possível reenviar) em vez de `/`.

`src/components/Layout.tsx` — adicionar link `Minha conta` (`/account`) no menu autenticado.

`src/App.tsx`:
```tsx
<Route path="/account" element={<RequireAuth><AccountPage /></RequireAuth>} />
<Route path="/admin" element={<RequireAuth admin><AdminPage /></RequireAuth>} />
```

- [ ] **Step 18: Rodar testes e build**

```bash
npm test -- --run && npm run build
```

Expected: PASS.

- [ ] **Step 19: Verificação manual (fluxo completo)**

```bash
docker compose up -d
docker compose exec postgres psql -U cecap -d cecap -c "UPDATE users SET is_admin = true WHERE email = 'exemplo@cecap.dev'"
```
1. Criar conta nova enviando um PDF no cadastro → anúncio dessa conta mostra o badge.
2. Entrar como `exemplo@cecap.dev` (o refresh já traz o claim de admin; se preciso, saia e entre) → `/admin` → "Ver documento" abre o PDF → rejeitar com motivo.
3. Mailpit (`http://localhost:8025`) mostra o e-mail com o motivo e o link `/account`.
4. Na conta nova, `/account` mostra o motivo; reenviar; aprovar no admin → badge some do anúncio e chega o e-mail de aprovação.
5. Abrir a `document_url` depois de 15 min → acesso negado (URL expirada); abrir `http://localhost:9000/cecap-uploads/verifications/...` sem assinatura → negado.

- [ ] **Step 20: Commit**

```bash
git add docker-compose.yml backend/ frontend/
git commit -m "feat: verificação por boleto, painel admin e e-mails de aprovação/rejeição"
```

---
## Task 9: Moderação de anúncios + expiração automática + aviso por e-mail

A parte que depende de tempo. O job recebe o relógio do service (`Now`), então tudo é testável sem esperar 30 dias.

**Files:**
- Modify: `backend/internal/service/ports.go` (`ListingStore` ganha 3 métodos)
- Modify: `backend/internal/repository/listing_repo.go`, `backend/internal/repository/listing_repo_test.go`
- Modify: `backend/internal/service/memstore/listings.go`
- Modify: `backend/internal/service/listing_service.go`, `backend/internal/service/listing_service_test.go`
- Modify: `backend/internal/handler/listing_handler.go`, `backend/internal/router/router.go`, `backend/internal/router/api_test.go`
- Create: `backend/internal/router/admin_listing_test.go`
- Modify: `backend/cmd/api/main.go` (job de hora em hora)
- Modify: `frontend/src/api/admin.ts`, `frontend/src/pages/AdminPage.tsx`
- Create: `frontend/src/components/admin/ListingModeration.tsx`, `frontend/src/components/admin/__tests__/ListingModeration.test.tsx`

**Interfaces:**
- Consumes: `ListingDeps.Users`, `Notifier`, `AppURL`; `logNotify`; `memstore.Notifier` (Task 8); `RequireAdmin` (Task 2)
- Produces:
  - `ListingStore` + `ExpireOld(ctx, now time.Time) (int64, error)`, `ExpiringBetween(ctx, from, to time.Time) ([]domain.Listing, error)` (só ativos ainda não avisados), `MarkExpiryNotified(ctx, id uuid.UUID, at time.Time) error`
  - `service.ExpiryWarning = 3 * 24 * time.Hour`
  - `(*ListingService).AdminRemove(ctx, id uuid.UUID, reason string) error`, `RunExpiryJob(ctx) error`
  - Rota: `POST /admin/listings/:id/remove` (`{"reason": "..."}`) → 204
  - Frontend: `adminApi.removeListing(id, reason)`; `<ListingModeration/>`

- [ ] **Step 1: Escrever testes do repo**

Adicionar a `internal/repository/listing_repo_test.go`:
```go
func TestListingRepo_ExpireOldAndExpiringBetween(t *testing.T) {
    pool := testutil.Pool(t)
    repo := repository.NewListingRepo(pool)
    ctx := context.Background()
    owner := testutil.SeedUser(t, pool)
    now := time.Now().Truncate(time.Microsecond)

    past := testutil.NewListing(owner, "vencido")
    past.ExpiresAt = now.Add(-time.Hour)
    soon := testutil.NewListing(owner, "vence em 2 dias")
    soon.ExpiresAt = now.Add(48 * time.Hour)
    warned := testutil.NewListing(owner, "já avisado")
    warned.ExpiresAt = now.Add(24 * time.Hour)
    later := testutil.NewListing(owner, "vence em 10 dias")
    later.ExpiresAt = now.Add(240 * time.Hour)
    for _, l := range []domain.Listing{past, soon, warned, later} {
        require.NoError(t, repo.Create(ctx, l))
    }
    require.NoError(t, repo.MarkExpiryNotified(ctx, warned.ID, now))

    n, err := repo.ExpireOld(ctx, now)
    require.NoError(t, err)
    assert.GreaterOrEqual(t, n, int64(1))
    got, _ := repo.GetByID(ctx, past.ID)
    assert.Equal(t, domain.ListingExpired, got.Status)

    expiring, err := repo.ExpiringBetween(ctx, now, now.Add(72*time.Hour))
    require.NoError(t, err)
    ids := map[uuid.UUID]bool{}
    for _, l := range expiring {
        ids[l.ID] = true
    }
    assert.True(t, ids[soon.ID])
    assert.False(t, ids[warned.ID], "não avisa duas vezes")
    assert.False(t, ids[later.ID])
    assert.False(t, ids[past.ID])
}
```

- [ ] **Step 2: Rodar para confirmar FAIL**

```bash
go test ./internal/repository/... -run ExpireOld -v
```

Expected: FAIL — métodos não existem.

- [ ] **Step 3: Implementar no repo, na interface e no memstore**

Em `listing_repo.go`:
```go
// ExpireOld marca como expirados os anúncios ativos vencidos.
func (r *ListingRepo) ExpireOld(ctx context.Context, now time.Time) (int64, error) {
    tag, err := r.db.Exec(ctx,
        `UPDATE listings SET status = 'expired' WHERE status = 'active' AND expires_at < $1`, now)
    return tag.RowsAffected(), err
}

// ExpiringBetween lista ativos que vencem em (from, to] e ainda não receberam aviso.
func (r *ListingRepo) ExpiringBetween(ctx context.Context, from, to time.Time) ([]domain.Listing, error) {
    return r.query(ctx, listingSelect+`
        WHERE l.status = 'active' AND l.expiry_notified_at IS NULL
          AND l.expires_at > $1 AND l.expires_at <= $2
        ORDER BY l.expires_at`, from, to)
}

func (r *ListingRepo) MarkExpiryNotified(ctx context.Context, id uuid.UUID, at time.Time) error {
    _, err := r.db.Exec(ctx, `UPDATE listings SET expiry_notified_at = $2 WHERE id = $1`, id, at)
    return err
}
```
(import `time`)

Adicionar as três assinaturas a `service.ListingStore` e implementá-las em `memstore.Listings` com a mesma semântica.

- [ ] **Step 4: Rodar testes do repo**

```bash
go test ./internal/repository/... -v
```

Expected: PASS.

- [ ] **Step 5: Escrever testes do service**

Em `newListingFixture` (Task 3), adicionar `mailer := memstore.NewNotifier()` e passar `Notifier: mailer, AppURL: "http://app.test"` no `ListingDeps`; guardar em `listingFixture.mailer`. Depois:
```go
func TestAdminRemove_RequiresReasonDeletesAndEmailsOwner(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput())

    var verr *service.ValidationError
    assert.ErrorAs(t, f.svc.AdminRemove(ctx, l.ID, " "), &verr)

    require.NoError(t, f.svc.AdminRemove(ctx, l.ID, "Produto proibido"))

    _, err := f.listings.GetByID(ctx, l.ID)
    assert.ErrorIs(t, err, repository.ErrNotFound)
    require.Len(t, f.mailer.Sent, 1)
    assert.Equal(t, "listing_removed", f.mailer.Sent[0].Kind)
    assert.Contains(t, f.mailer.Sent[0].Detail, "Produto proibido")
    assert.Equal(t, owner.String()+"@x.com", f.mailer.Sent[0].To)
}

func TestRunExpiryJob_ExpiresAndWarnsOnce(t *testing.T) {
    f := newListingFixture(t)
    ctx := context.Background()
    owner := f.user(t)
    l, _ := f.svc.Create(ctx, owner, saleInput()) // expira em t0 + 30d

    *f.clock = t0.Add(26 * 24 * time.Hour) // faltam 4 dias
    require.NoError(t, f.svc.RunExpiryJob(ctx))
    assert.Empty(t, f.mailer.Sent)

    *f.clock = t0.Add(28 * 24 * time.Hour) // faltam 2 dias
    require.NoError(t, f.svc.RunExpiryJob(ctx))
    require.NoError(t, f.svc.RunExpiryJob(ctx)) // job roda de hora em hora
    require.Len(t, f.mailer.Sent, 1, "um aviso por ciclo")
    assert.Contains(t, f.mailer.Sent[0].Detail, "http://app.test/my-listings")

    *f.clock = t0.Add(31 * 24 * time.Hour)
    require.NoError(t, f.svc.RunExpiryJob(ctx))
    got, _ := f.svc.Get(ctx, l.ID, &owner)
    assert.Equal(t, domain.ListingExpired, got.Status)

    _, err := f.svc.Renew(ctx, owner, l.ID) // novo ciclo
    require.NoError(t, err)
    *f.clock = f.clock.Add(28 * 24 * time.Hour)
    require.NoError(t, f.svc.RunExpiryJob(ctx))
    assert.Len(t, f.mailer.Sent, 2, "depois de renovar, o aviso volta a valer")
}
```

- [ ] **Step 6: Rodar para confirmar FAIL**

```bash
go test ./internal/service/... -run 'TestAdminRemove|TestRunExpiryJob' -v
```

Expected: FAIL.

- [ ] **Step 7: Implementar `AdminRemove` e `RunExpiryJob`**

Em `listing_service.go` (import `log`):
```go
const ExpiryWarning = 3 * 24 * time.Hour

// AdminRemove apaga o anúncio de qualquer usuário e avisa o dono com o motivo.
func (s *ListingService) AdminRemove(ctx context.Context, id uuid.UUID, reason string) error {
    reason = strings.TrimSpace(reason)
    if reason == "" {
        return invalid("reason", "informe o motivo da remoção")
    }
    l, err := s.d.Listings.GetByID(ctx, id)
    if err != nil {
        return err
    }
    if err := s.d.Listings.Delete(ctx, id); err != nil {
        return err
    }
    if owner, err := s.d.Users.GetByID(ctx, l.UserID); err == nil && s.d.Notifier != nil {
        logNotify(s.d.Notifier.ListingRemoved(owner.Email, l.Title, reason), "anúncio removido")
    }
    return nil
}

// RunExpiryJob expira anúncios vencidos e avisa, uma vez por ciclo, os que vencem em até 3 dias.
// Se o e-mail falhar, o anúncio não é marcado e o aviso é tentado de novo na próxima execução.
func (s *ListingService) RunExpiryJob(ctx context.Context) error {
    now := s.Now()
    if n, err := s.d.Listings.ExpireOld(ctx, now); err != nil {
        return err
    } else if n > 0 {
        log.Printf("expiry job: %d anúncio(s) expirado(s)", n)
    }
    if s.d.Notifier == nil {
        return nil
    }
    soon, err := s.d.Listings.ExpiringBetween(ctx, now, now.Add(ExpiryWarning))
    if err != nil {
        return err
    }
    for _, l := range soon {
        owner, err := s.d.Users.GetByID(ctx, l.UserID)
        if err != nil {
            log.Printf("expiry job: dono do anúncio %s: %v", l.ID, err)
            continue
        }
        if err := s.d.Notifier.ListingExpiringSoon(owner.Email, l.Title, s.d.AppURL+"/my-listings"); err != nil {
            log.Printf("expiry job: e-mail para %s: %v", owner.Email, err)
            continue
        }
        if err := s.d.Listings.MarkExpiryNotified(ctx, l.ID, now); err != nil {
            return err
        }
    }
    return nil
}
```

- [ ] **Step 8: Rodar testes do service**

```bash
go test ./internal/service/... -v
```

Expected: PASS.

- [ ] **Step 9: Escrever teste de rota**

Em `internal/router/api_test.go`, passar `Notifier: a.mailer` também no `ListingDeps` (o `mailer` já existe desde a Task 8 — crie-o antes do `listingSvc`).

`internal/router/admin_listing_test.go`:
```go
package router_test

import (
    "net/http"
    "testing"

    "github.com/stretchr/testify/assert"
)

func TestAdminListingRoutes_Remove(t *testing.T) {
    api := newTestAPI(t)
    owner, _ := api.signUp(t, "dono@example.com")
    admin := api.signUpAdmin(t, "admin@example.com")
    l := api.createListing(t, owner, validListingBody())
    path := "/admin/listings/" + l.ID.String() + "/remove"

    assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, path, map[string]string{"reason": "x"}, owner).Code)
    assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, path, map[string]string{"reason": ""}, admin).Code)
    assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, path, map[string]string{"reason": "Golpe"}, admin).Code)
    assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, "").Code)
}
```

- [ ] **Step 10: Handler, rota e job no main**

`listing_handler.go`: método `AdminRemove(c *gin.Context)` — `paramID`, `bindJSON` de `{"reason": "..."}`, `h.svc.AdminRemove(...)` → `c.Status(http.StatusNoContent)`.

`router.go`, no grupo `admin`: `admin.POST("/listings/:id/remove", listH.AdminRemove)`.

`main.go`, depois de montar os services (usa o `ctx` do `signal.NotifyContext` da Task 1):
```go
    go func() {
        ticker := time.NewTicker(time.Hour)
        defer ticker.Stop()
        for {
            if err := listSvc.RunExpiryJob(ctx); err != nil {
                log.Printf("expiry job: %v", err)
            }
            select {
            case <-ctx.Done():
                return
            case <-ticker.C:
            }
        }
    }()
```

> Com mais de uma instância do backend, o job roda em todas e pode mandar e-mail duplicado. No MVP (uma instância no Railway/Render) não acontece; ao escalar, proteja com `pg_try_advisory_lock`.

- [ ] **Step 11: Rodar todos os testes do backend**

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 12: Escrever teste do frontend**

`src/components/admin/__tests__/ListingModeration.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import ListingModeration from '../ListingModeration'
import { server } from '../../../test/server'
import { makeListing } from '../../../test/fixtures'
import { MemoryRouter } from 'react-router-dom'

test('remover exige motivo e tira o anúncio da lista', async () => {
  let body: unknown
  server.use(
    http.get('*/api/listings', () => HttpResponse.json({ items: [makeListing({ id: 'x1', title: 'Golpe do Pix' })], has_more: false })),
    http.post('*/api/admin/listings/x1/remove', async ({ request }) => {
      body = await request.json()
      return new HttpResponse(null, { status: 204 })
    }),
  )
  render(<MemoryRouter><ListingModeration /></MemoryRouter>)

  await screen.findByText('Golpe do Pix')
  expect(screen.getByRole('button', { name: 'Remover' })).toBeDisabled()

  await userEvent.type(screen.getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Remover' }))

  await vi.waitFor(() => expect(screen.queryByText('Golpe do Pix')).not.toBeInTheDocument())
  expect(body).toEqual({ reason: 'Golpe' })
})
```

- [ ] **Step 13: Implementar a moderação no frontend**

`src/api/admin.ts`:
```ts
  removeListing: (id: string, reason: string) =>
    apiClient.post(`/admin/listings/${id}/remove`, { reason }).then(() => undefined),
```

`src/components/admin/ListingModeration.tsx`:
- percorre o feed (`listingsApi.feed({ page })`) com botão "Carregar mais"
- cada item: título (link para o detalhe), categoria, campo `Motivo da remoção` (label envolvente), botão `Remover` desabilitado sem motivo
- ao remover: `adminApi.removeListing(id, reason)` e tira o item da lista; erro → `apiErrorMessage`

`src/pages/AdminPage.tsx` — segunda seção "Anúncios ativos" com `<ListingModeration />`.

- [ ] **Step 14: Rodar testes e build**

```bash
npm test -- --run && npm run build
```

Expected: PASS.

- [ ] **Step 15: Verificação manual**

1. Como admin, remover um anúncio com motivo → some do feed; Mailpit mostra o e-mail ao dono com o motivo.
2. Forçar expiração:
```bash
docker compose exec postgres psql -U cecap -d cecap -c \
  "UPDATE listings SET expires_at = NOW() + interval '2 days' WHERE title = 'Sofá 3 lugares'"
```
Reinicie o backend (o job roda na subida) → Mailpit mostra "Seu anúncio expira em 3 dias" com o link. Reiniciar de novo não manda outro e-mail.
3. `UPDATE ... SET expires_at = NOW() - interval '1 hour'`, reinicie → o anúncio some do feed e aparece como "Expirado" em Meus anúncios; "Renovar" o traz de volta.

- [ ] **Step 16: Commit**

```bash
git add backend/ frontend/
git commit -m "feat: moderação de anúncios pelo admin, expiração automática e aviso por e-mail"
```

---

## Task 10: PWA, Dockerfile e roteiro final

**Files:**
- Create: `frontend/public/manifest.json`, `frontend/public/sw.js`, `frontend/public/icon-192.png`, `frontend/public/icon-512.png`
- Modify: `frontend/index.html`, `frontend/src/main.tsx`
- Create: `backend/Dockerfile`, `backend/.dockerignore`
- Create: `README.md`

**Interfaces:**
- Consumes: tudo das tasks anteriores
- Produces: app instalável; imagem Docker do backend; instruções de execução e deploy

- [ ] **Step 1: Manifest, ícones e meta tags**

`public/manifest.json` (igual ao original):
```json
{
  "name": "Cecap Marketplace",
  "short_name": "Cecap",
  "description": "Marketplace do bairro Cecap — Guarulhos",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#f9fafb",
  "theme_color": "#4f46e5",
  "icons": [
    { "src": "/icon-192.png", "sizes": "192x192", "type": "image/png" },
    { "src": "/icon-512.png", "sizes": "512x512", "type": "image/png" }
  ]
}
```

Criar `icon-192.png` e `icon-512.png` (placeholder: quadrado `#4f46e5` com "C" branco — qualquer editor de imagem serve).

Em `index.html`, dentro de `<head>`:
```html
<link rel="manifest" href="/manifest.json" />
<link rel="apple-touch-icon" href="/icon-192.png" />
<meta name="theme-color" content="#4f46e5" />
<meta name="mobile-web-app-capable" content="yes" />
<meta name="apple-mobile-web-app-capable" content="yes" />
```
e troque `<title>` para `Cecap Marketplace` e `lang="pt-BR"` no `<html>`.

- [ ] **Step 2: Service worker**

`public/sw.js` — o original cacheava tudo, inclusive respostas da API; este só cacheia o próprio app:
```js
const CACHE = 'cecap-v1'
const SHELL = ['/', '/index.html', '/manifest.json']

self.addEventListener('install', e => {
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(SHELL)))
  self.skipWaiting()
})

self.addEventListener('activate', e => {
  e.waitUntil(caches.keys().then(keys => Promise.all(keys.filter(k => k !== CACHE).map(k => caches.delete(k)))))
  self.clients.claim()
})

self.addEventListener('fetch', e => {
  const { request } = e
  const url = new URL(request.url)
  // Só GETs do próprio app. API (/api ou outro domínio) e uploads passam direto pela rede.
  if (request.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api')) return

  if (request.mode === 'navigate') {
    e.respondWith(fetch(request).catch(() => caches.match('/index.html')))
    return
  }
  e.respondWith(
    fetch(request)
      .then(res => {
        const copy = res.clone()
        caches.open(CACHE).then(c => c.put(request, copy))
        return res
      })
      .catch(() => caches.match(request)),
  )
})
```

Em `src/main.tsx` (só em produção, para não atrapalhar o hot reload):
```ts
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  window.addEventListener('load', () => navigator.serviceWorker.register('/sw.js'))
}
```

- [ ] **Step 3: Build e smoke test do PWA**

```bash
cd frontend && npm run build && npm run preview
```

Abrir `http://localhost:4173` → DevTools → Application → Manifest: sem erros, ícones carregam, "Install" disponível. Em Application → Service Workers: `sw.js` ativo. Com o backend parado, recarregar a home: o app abre e mostra "Não foi possível carregar os anúncios" (em vez de tela do navegador offline).

- [ ] **Step 4: Dockerfile do backend**

`backend/Dockerfile` (as migrations já estão embutidas no binário):
```dockerfile
# Use a mesma versão do `go` declarada no go.mod
ARG GO_VERSION=1.23
FROM golang:${GO_VERSION}-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/api

FROM alpine:3.20
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/server .
EXPOSE 8080
CMD ["./server"]
```

`backend/.dockerignore`:
```
.env
*.test
```

```bash
cd backend && docker build --build-arg GO_VERSION=$(go mod edit -json | sed -nE 's/.*"Go": "([0-9]+\.[0-9]+).*/\1/p') -t cecap-api .
docker run --rm --network host --env-file .env cecap-api   # Linux; no macOS use -p 8080:8080 e DATABASE_URL com host.docker.internal
curl -s localhost:8080/health
```

Expected: `ok`.

- [ ] **Step 5: README**

`README.md` na raiz, com as seções:
- **Rodar localmente:** `docker compose up -d`; `cp backend/.env.example backend/.env`; `cd backend && set -a && source .env && set +a && go run ./cmd/api`; `./backend/scripts/seed-dev.sh`; `cd frontend && npm install && npm run dev`
- **Serviços locais:** app `:5173`, API `:8080`, MinIO console `:9001` (cecap/cecap12345), Mailpit `:8025`
- **Testes:** os dois blocos de "Como rodar os testes" deste plano
- **Tornar alguém admin:** `UPDATE users SET is_admin = true WHERE email = '...'` (vale no próximo refresh de token, até 15 min, ou ao entrar de novo)
- **Deploy (Railway ou Render):** backend pelo `Dockerfile` com as variáveis de `.env.example` apontando para Postgres gerenciado, bucket S3 (ou R2/B2 compatível; `S3_ENDPOINT`/`S3_PUBLIC_URL`) com leitura pública **só** no prefixo `listings/`, e SMTP real; frontend como site estático (`npm run build`, publicar `dist/`, `VITE_API_URL=https://<api>`) com rewrite de todas as rotas para `/index.html`

- [ ] **Step 6: Roteiro E2E manual (uma passada completa antes de divulgar)**

| # | Fluxo do spec | Passos | Esperado |
|---|---|---|---|
| 1 | Navegar sem login | abrir a home anônimo | feed com anúncios ativos, mais novos primeiro |
| 2 | Contato público × restrito | abrir um anúncio de cada tipo | público mostra WhatsApp; restrito mostra "Cadastre-se" |
| 3 | Cadastro + CEP | `/register` com CEP real | endereço preenchido; conta criada |
| 4 | Boleto no cadastro | anexar PDF | `/account` mostra "Verificação em andamento" |
| 5 | Anunciar pendente | criar anúncio com 3 fotos | aparece no feed com badge "Verificação em andamento" |
| 6 | Contato restrito logado | abrir anúncio restrito logado | contato visível |
| 7 | Rejeição | admin rejeita com motivo | e-mail com motivo + link; `/account` mostra motivo e permite reenviar |
| 8 | Aprovação | reenviar, admin aprova | e-mail de aprovação; badge some |
| 9 | Moderação | admin remove anúncio com motivo | some do feed; dono recebe e-mail |
| 10 | Expiração | forçar `expires_at` (Task 9, Step 15) | aviso 3 dias antes (uma vez); depois "Expirado"; "Renovar" reativa por 30 dias |
| 11 | Sessão longa | esperar 15+ min com a aba aberta e navegar | continua logado (refresh) |
| 12 | Instalar | "Adicionar à tela inicial" no celular | abre em tela cheia com ícone |

- [ ] **Step 7: Commit**

```bash
git add frontend/ backend/Dockerfile backend/.dockerignore README.md
git commit -m "feat: PWA instalável, Dockerfile do backend e README"
```

---

## Self-Review — Cobertura do Spec

| Requisito do spec | Task |
|---|---|
| Vitrine pública sem login, ordenada por data | 3 (`Feed`), 4 (`HomePage`, `ListingDetailPage`) |
| Categorias sale/giveaway/service/wanted; preço obrigatório/oculto/opcional | 3 (`normalizeListing`), 6 (`validateListing`, `ListingForm`) |
| Contato WhatsApp/telefone, sem chat | 3, 4 (`ContactSection`) |
| `contact_visibility` público × só cadastrados (sem exigir verificação) | 3 (`redactContact` no feed e no detalhe), 4 |
| Cadastro com endereço completo + condomínio/bloco/apto | 2 (`RegisterInput`), 5 (`RegisterPage`, `AddressForm`) |
| CEP validado em tempo real via ViaCEP | 5 (`useCEP`, `lookupCEP`) |
| Upload de boleto; anunciar com verificação pendente + badge | 8 (`Submit`, `DocumentUploader`), 3 (`OwnerVerificationStatus`), 4 (`VerificationBadge`) |
| Admin aprova/rejeita com nota; e-mail com motivo + link de reenvio | 8 (`Approve`, `Reject`, `VerificationQueue`, `email`) |
| Reenvio após rejeição | 8 (`AccountPage`) |
| Até 6 fotos, compressão automática no frontend | 7 (`AddPhotos`, `compressImage`, `ImageUploader`) |
| Expiração em 30 dias; e-mail 3 dias antes; renovação em 1 clique | 3 (`ListingTTL`, `Renew`), 9 (`RunExpiryJob`), 6 (`MyListingsPage`) |
| Admin remove anúncio com motivo + e-mail | 9 (`AdminRemove`, `ListingModeration`) |
| Retry automático no upload com mensagem clara | 7 (`withRetry`), 8 (`AccountPage`, `RegisterPage`) |
| JWT access + refresh | 2 (`AuthService`), 5 (interceptor) |
| Lista dos 10 condomínios | 1 (seed + `GET /condominiums`), 5 |
| PWA mobile-first | 4–9 (layout `max-w-lg`), 10 (manifest + SW) |
| Testes: unitários de handler/service + integração com banco real | todas as tasks de backend (`router/*_test.go`, `service/*_test.go`, `repository/*_test.go`) |
| Testes de componente com Vitest + Testing Library | Tasks 4–9 |
| Stack: Go + React + PostgreSQL + S3 | 1–10 |

**Fora do escopo (decisões conscientes, não lacunas):** editar título/descrição de um anúncio já publicado e remover fotos individuais (o dono pode apagar e recriar); editar perfil (`PATCH /me`); recuperação de senha — **o spec não menciona, mas moradores vão esquecer a senha**: vale uma task logo após o MVP; transação única em `VerificationService.review`; trava distribuída do job de expiração.
