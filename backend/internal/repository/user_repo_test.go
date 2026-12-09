package repository_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUser() domain.User {
	return domain.User{
		ID: uuid.New(), Name: "João Silva", Email: "joao_" + uuid.NewString() + "@test.com",
		PasswordHash: "hash", Phone: "11999990000",
		CEP: "07111000", Street: "Rua A", Number: "1", Neighborhood: "Cecap", City: "Guarulhos", State: "SP",
		CreatedAt: time.Now(),
	}
}

func TestUserRepo_TermsAcceptance(t *testing.T) {
	repo := repository.NewUserRepo(testutil.Pool(t))
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Microsecond)
	u := newUser()
	u.TermsAcceptedAt, u.TermsVersion = &at, "2026-11-16"
	old := newUser() // conta antiga: aceite vazio
	require.NoError(t, repo.Create(ctx, u))
	require.NoError(t, repo.Create(ctx, old))

	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	require.NotNil(t, got.TermsAcceptedAt)
	assert.True(t, at.Equal(*got.TermsAcceptedAt))
	assert.Equal(t, "2026-11-16", got.TermsVersion)

	got, err = repo.GetByID(ctx, old.ID)
	require.NoError(t, err)
	assert.Nil(t, got.TermsAcceptedAt)
	assert.Empty(t, got.TermsVersion)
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

func TestUserRepo_StoresNeighborhood(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewUserRepo(pool)
	ctx := context.Background()

	var barrosID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT id FROM neighborhoods WHERE name = 'Vila Barros' AND city = 'Guarulhos' AND state = 'SP'`).Scan(&barrosID))

	u := newUser()
	u.NeighborhoodID = &barrosID
	require.NoError(t, repo.Create(ctx, u))
	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	require.NotNil(t, got.NeighborhoodID)
	assert.Equal(t, barrosID, *got.NeighborhoodID)
}

func TestUserRepo_ReadsNeighborhoodNameAndKind(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewUserRepo(pool)
	ctx := context.Background()

	var barrosID, cidadeID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT id FROM neighborhoods WHERE name = 'Vila Barros' AND city = 'Guarulhos' AND state = 'SP'`).Scan(&barrosID))
	cidade := "Cidade " + uuid.NewString()
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO neighborhoods (name, city, state, kind) VALUES ($1, $1, 'SP', 'cidade') RETURNING id`, cidade).Scan(&cidadeID))

	for _, tc := range []struct {
		id         *uuid.UUID
		name, kind string
	}{{&barrosID, "Vila Barros", "bairro"}, {&cidadeID, cidade, "cidade"}} {
		u := newUser()
		u.NeighborhoodID = tc.id
		require.NoError(t, repo.Create(ctx, u))
		got, err := repo.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.NotNil(t, got.NeighborhoodName)
		assert.Equal(t, tc.name, *got.NeighborhoodName)
		require.NotNil(t, got.NeighborhoodKind)
		assert.Equal(t, domain.NeighborhoodKind(tc.kind), *got.NeighborhoodKind)
	}

	u := newUser()
	require.NoError(t, repo.Create(ctx, u))
	got, err := repo.GetByEmail(ctx, u.Email)
	require.NoError(t, err)
	assert.Nil(t, got.NeighborhoodName)
	assert.Nil(t, got.NeighborhoodKind)
}

// UpdateProfile muda só nome, telefone, WhatsApp e complemento, mesmo que o domain.User
// traga outros campos diferentes.
func TestUserRepo_UpdateProfile_OnlyEditableFields(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewUserRepo(pool)
	ctx := context.Background()

	var barrosID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT id FROM neighborhoods WHERE name = 'Vila Barros' AND city = 'Guarulhos' AND state = 'SP'`).Scan(&barrosID))
	u := newUser()
	u.WhatsApp = "11977770000"
	u.Complement = "Casa 1"
	u.NeighborhoodID = &barrosID
	require.NoError(t, repo.Create(ctx, u))
	before, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)

	edit := domain.User{
		ID: u.ID, Name: "Maria Souza", Phone: "", WhatsApp: "11966660000", Complement: "Bloco 3",
		// Nada disto pode mudar:
		Email: "outro_" + uuid.NewString() + "@test.com", PasswordHash: "outro-hash", CEP: "01001000",
		Street: "Praça da Sé", Number: "100", Neighborhood: "Sé", City: "São Paulo", State: "RJ",
		IsAdmin: true, CreatedAt: time.Now().Add(-time.Hour),
	}
	require.NoError(t, repo.UpdateProfile(ctx, edit))

	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "Maria Souza", got.Name)
	assert.Equal(t, "", got.Phone)
	assert.Equal(t, "11966660000", got.WhatsApp)
	assert.Equal(t, "Bloco 3", got.Complement)

	want := before
	want.Name, want.Phone, want.WhatsApp, want.Complement = got.Name, got.Phone, got.WhatsApp, got.Complement
	assert.Equal(t, want, got, "o resto da linha não muda")
}

func TestUserRepo_UpdateProfile_NotFound(t *testing.T) {
	repo := repository.NewUserRepo(testutil.Pool(t))
	err := repo.UpdateProfile(context.Background(), domain.User{ID: uuid.New(), Name: "Ninguém", Phone: "11999990000"})
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestUserRepo_ChangePassword(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewUserRepo(pool)
	ctx := context.Background()
	u := newUser()
	require.NoError(t, repo.Create(ctx, u))
	at := time.Now().Truncate(time.Microsecond) // precisão do TIMESTAMPTZ

	require.NoError(t, repo.ChangePassword(ctx, u.ID, "novo-hash", at))

	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "novo-hash", got.PasswordHash)
	require.NotNil(t, got.PasswordChangedAt)
	assert.True(t, at.Equal(*got.PasswordChangedAt))
	assert.Equal(t, u.Name, got.Name)
	assert.Equal(t, u.Email, got.Email)

	assert.ErrorIs(t, repo.ChangePassword(ctx, uuid.New(), "hash", at), repository.ErrNotFound)
}

// A troca logada apaga os links de redefinição ainda não usados (o de confirmação de
// e-mail fica): um link pedido antes da troca não a desfaz.
func TestUserRepo_ChangePassword_DropsPendingResetLinks(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	links := repository.NewLinkRepo(pool)
	ctx := context.Background()
	u := newUser()
	require.NoError(t, users.Create(ctx, u))
	now := time.Now().Truncate(time.Microsecond)
	reset := newLink(u.ID, now)
	reset.Kind = domain.LinkPasswordReset
	require.NoError(t, links.Replace(ctx, reset, 0))
	require.NoError(t, links.Replace(ctx, newLink(u.ID, now), 0)) // confirmação de e-mail

	require.NoError(t, users.ChangePassword(ctx, u.ID, "novo-hash", now))

	assert.ErrorIs(t, links.ConsumePasswordReset(ctx, reset.TokenHash, "outro-hash", now), repository.ErrNotFound)
	got, err := users.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "novo-hash", got.PasswordHash, "o link antigo não trocou a senha")
	assert.Equal(t, 1, validLinks(t, pool, u.ID), "o link de confirmação continua")
}
