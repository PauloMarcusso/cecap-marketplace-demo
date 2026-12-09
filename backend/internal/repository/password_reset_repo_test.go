package repository_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newResetLink(userID uuid.UUID, created time.Time) domain.OneTimeLink {
	l := newLink(userID, created)
	l.Kind = domain.LinkPasswordReset
	l.ExpiresAt = created.Add(time.Hour)
	return l
}

func linksOfKind(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, kind domain.LinkKind) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM one_time_links WHERE user_id = $1 AND kind = $2`, userID, kind).Scan(&n))
	return n
}

func passwordOf(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) (hash string, changedAt *time.Time) {
	t.Helper()
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT password_hash, password_changed_at FROM users WHERE id = $1`, userID).Scan(&hash, &changedAt))
	return hash, changedAt
}

func TestLinkRepo_ConsumePasswordReset_OnceAndBeforeExpiry(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	userID := testutil.SeedUser(t, pool)
	other := testutil.SeedUser(t, pool)

	l := newResetLink(userID, now)
	require.NoError(t, repo.Replace(ctx, l, time.Minute), "o CHECK aceita o tipo password_reset")
	require.NoError(t, repo.Replace(ctx, newLink(userID, now), 0)) // confirmação do mesmo usuário
	require.NoError(t, repo.Replace(ctx, newResetLink(other, now), 0))

	err := repo.ConsumePasswordReset(ctx, l.TokenHash, "novo-hash", now.Add(time.Hour+time.Second))
	assert.ErrorIs(t, err, repository.ErrNotFound, "expirado")
	hash, changed := passwordOf(t, pool, userID)
	assert.Equal(t, "hash", hash)
	assert.Nil(t, changed)

	assert.ErrorIs(t, repo.ConsumePasswordReset(ctx, "nao-existe", "x", now), repository.ErrNotFound)
	// Um link de confirmação não serve para trocar a senha.
	confirm := newLink(other, now)
	require.NoError(t, repo.Replace(ctx, confirm, 0))
	assert.ErrorIs(t, repo.ConsumePasswordReset(ctx, confirm.TokenHash, "x", now), repository.ErrNotFound)

	require.NoError(t, repo.ConsumePasswordReset(ctx, l.TokenHash, "novo-hash", now))
	hash, changed = passwordOf(t, pool, userID)
	assert.Equal(t, "novo-hash", hash)
	require.NotNil(t, changed)
	assert.True(t, now.Equal(*changed))

	got, err := users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, got.PasswordChangedAt, "GetByID lê a data da troca")
	assert.True(t, now.Equal(*got.PasswordChangedAt))

	assert.Zero(t, linksOfKind(t, pool, userID, domain.LinkPasswordReset), "a troca apaga os links de redefinição")
	assert.Equal(t, 1, linksOfKind(t, pool, userID, domain.LinkEmailConfirmation), "os de confirmação ficam")
	assert.Equal(t, 1, linksOfKind(t, pool, other, domain.LinkPasswordReset), "os de outro usuário ficam")
	assert.ErrorIs(t, repo.ConsumePasswordReset(ctx, l.TokenHash, "outro", now), repository.ErrNotFound, "já usado")
}

func TestLinkRepo_ReplacePasswordResetInvalidatesPreviousAndEnforcesGap(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	// Confirmação recente não conta no intervalo da redefinição: cada tipo tem o seu.
	require.NoError(t, repo.Replace(ctx, newLink(userID, now), 0))
	first := newResetLink(userID, now)
	require.NoError(t, repo.Replace(ctx, first, time.Minute))
	assert.ErrorIs(t, repo.Replace(ctx, newResetLink(userID, now.Add(59*time.Second)), time.Minute), repository.ErrConflict)

	second := newResetLink(userID, now.Add(time.Minute))
	require.NoError(t, repo.Replace(ctx, second, time.Minute))
	assert.Equal(t, 1, linksOfKind(t, pool, userID, domain.LinkPasswordReset))
	assert.ErrorIs(t, repo.ConsumePasswordReset(ctx, first.TokenHash, "x", now), repository.ErrNotFound, "o anterior foi invalidado")
	assert.NoError(t, repo.ConsumePasswordReset(ctx, second.TokenHash, "x", now))
}

// Se trocar a senha falhar, o link não fica gasto: as escritas são uma transação.
func TestLinkRepo_ConsumePasswordReset_RollsBackWhenUserUpdateFails(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)
	l := newResetLink(userID, now)
	require.NoError(t, repo.Replace(ctx, l, 0))

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	fn := "falha_senha_" + suffix
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS
        $$ BEGIN RAISE EXCEPTION 'falha simulada'; END $$`, fn))
	require.NoError(t, err)
	_, err = pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON users FOR EACH ROW
        WHEN (OLD.id = '%s') EXECUTE FUNCTION %s()`, fn, userID, fn))
	require.NoError(t, err)
	dropTrigger := func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON users`, fn))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP FUNCTION IF EXISTS %s()`, fn))
	}
	t.Cleanup(dropTrigger)

	err = repo.ConsumePasswordReset(ctx, l.TokenHash, "novo-hash", now)
	require.Error(t, err)
	assert.False(t, errors.Is(err, repository.ErrNotFound))
	hash, _ := passwordOf(t, pool, userID)
	assert.Equal(t, "hash", hash)
	assert.Equal(t, 1, validLinks(t, pool, userID), "o link continua válido")

	dropTrigger()
	require.NoError(t, repo.ConsumePasswordReset(ctx, l.TokenHash, "novo-hash", now), "o mesmo link funciona depois")
}
