// Package testutil reúne helpers para testes de integração com Postgres.
package testutil

import (
	"context"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/database"
	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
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

// FreshPool cria um banco vazio só para o teste, com o schema atualizado, e o apaga no
// fim. Serve às regras que olham o banco inteiro (por exemplo, "sempre existe um admin"),
// que o banco compartilhado pelos outros testes, rodando em paralelo, não deixaria testar.
// Sem TEST_DATABASE_URL, o teste é pulado.
func FreshPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, base)
	require.NoError(t, err)
	t.Cleanup(admin.Close)

	name := "cecap_fresh_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	u, err := url.Parse(base)
	require.NoError(t, err)
	u.Path = "/" + name
	require.NoError(t, database.RunMigrations(u.String()))
	pool, err := database.NewPool(u.String())
	require.NoError(t, err)
	t.Cleanup(pool.Close) // roda antes do DROP (as limpezas vão na ordem inversa)
	return pool
}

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

// NewListing monta um anúncio ativo válido do usuário (não persiste).
func NewListing(userID uuid.UUID, title string) domain.Listing {
	now := time.Now().Truncate(time.Microsecond) // precisão do TIMESTAMPTZ
	phone := "11999990000"
	return domain.Listing{
		ID: uuid.New(), UserID: userID, Title: title, Category: domain.CategoryGiveaway,
		Photos: []string{}, ContactPhone: &phone, ContactVisibility: domain.ContactRegistered,
		Status: domain.ListingActive, ExpiresAt: now.Add(30 * 24 * time.Hour), CreatedAt: now,
	}
}
