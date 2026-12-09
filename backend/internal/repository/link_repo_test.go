package repository_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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

func newLink(userID uuid.UUID, created time.Time) domain.OneTimeLink {
	return domain.OneTimeLink{
		ID: uuid.New(), UserID: userID, Kind: domain.LinkEmailConfirmation,
		TokenHash: "hash_" + uuid.NewString(),
		ExpiresAt: created.Add(24 * time.Hour), CreatedAt: created,
	}
}

func emailConfirmed(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) bool {
	t.Helper()
	var ok bool
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT email_confirmed_at IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&ok))
	return ok
}

func validLinks(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM one_time_links WHERE user_id = $1 AND used_at IS NULL`, userID).Scan(&n))
	return n
}

// confirmationLinks conta as linhas de confirmação do usuário, usadas ou não.
func confirmationLinks(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM one_time_links WHERE user_id = $1 AND kind = $2`,
		userID, domain.LinkEmailConfirmation).Scan(&n))
	return n
}

func TestLinkRepo_ConsumeEmailConfirmation_OnceAndBeforeExpiry(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	userID := testutil.SeedUser(t, pool)
	l := newLink(userID, now)
	require.NoError(t, repo.Replace(ctx, l, 0))

	err := repo.ConsumeEmailConfirmation(ctx, l.TokenHash, now.Add(25*time.Hour))
	assert.ErrorIs(t, err, repository.ErrNotFound, "expirado")
	assert.False(t, emailConfirmed(t, pool, userID))

	require.NoError(t, repo.ConsumeEmailConfirmation(ctx, l.TokenHash, now))
	assert.True(t, emailConfirmed(t, pool, userID))
	assert.Zero(t, confirmationLinks(t, pool, userID), "confirmar apaga os links do usuário")

	assert.ErrorIs(t, repo.ConsumeEmailConfirmation(ctx, l.TokenHash, now), repository.ErrNotFound, "já usado")
	assert.ErrorIs(t, repo.ConsumeEmailConfirmation(ctx, "nao-existe", now), repository.ErrNotFound)
}

func TestLinkRepo_ReplaceInvalidatesPreviousAndEnforcesGap(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	first := newLink(userID, now)
	require.NoError(t, repo.Replace(ctx, first, time.Minute), "sem link anterior, não há intervalo a respeitar")

	tooSoon := newLink(userID, now.Add(59*time.Second))
	assert.ErrorIs(t, repo.Replace(ctx, tooSoon, time.Minute), repository.ErrConflict)

	second := newLink(userID, now.Add(time.Minute))
	require.NoError(t, repo.Replace(ctx, second, time.Minute))
	assert.Equal(t, 1, validLinks(t, pool, userID))

	assert.ErrorIs(t, repo.ConsumeEmailConfirmation(ctx, first.TokenHash, now), repository.ErrNotFound, "o link anterior foi invalidado")
	assert.NoError(t, repo.ConsumeEmailConfirmation(ctx, second.TokenHash, now))

	assert.ErrorIs(t, repo.Replace(ctx, newLink(uuid.New(), now), 0), repository.ErrNotFound, "usuário inexistente")
}

// Reenvios simultâneos: a checagem do intervalo e a troca acontecem sob trava no usuário,
// então só um passa e sobra um único link válido.
func TestLinkRepo_ConcurrentReplaceLeavesOneValidLink(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	userID := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	warmPool(t, pool)
	n := int(pool.Config().MaxConns)

	var wg sync.WaitGroup
	errs := make([]error, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = repo.Replace(context.Background(), newLink(userID, now), time.Minute)
		}()
	}
	close(start)
	wg.Wait()

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		assert.ErrorIs(t, err, repository.ErrConflict)
	}
	assert.Equal(t, 1, ok, "só um reenvio passa")
	assert.Equal(t, 1, validLinks(t, pool, userID), "sobra um único link válido")
}

// Se confirmar a conta falhar, o link não fica gasto: as duas escritas são uma transação.
// O gatilho faz o UPDATE em users falhar só para este usuário.
func TestLinkRepo_ConsumeEmailConfirmation_RollsBackWhenUserUpdateFails(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)
	l := newLink(userID, now)
	require.NoError(t, repo.Replace(ctx, l, 0))

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	fn, trg := "falha_confirmacao_"+suffix, "falha_confirmacao_"+suffix
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS
        $$ BEGIN RAISE EXCEPTION 'falha simulada'; END $$`, fn))
	require.NoError(t, err)
	_, err = pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON users FOR EACH ROW
        WHEN (OLD.id = '%s') EXECUTE FUNCTION %s()`, trg, userID, fn))
	require.NoError(t, err)
	dropTrigger := func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON users`, trg))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP FUNCTION IF EXISTS %s()`, fn))
	}
	t.Cleanup(dropTrigger)

	err = repo.ConsumeEmailConfirmation(ctx, l.TokenHash, now)
	require.Error(t, err)
	assert.False(t, errors.Is(err, repository.ErrNotFound))
	assert.False(t, emailConfirmed(t, pool, userID))
	assert.Equal(t, 1, validLinks(t, pool, userID), "o link continua válido")

	dropTrigger()
	require.NoError(t, repo.ConsumeEmailConfirmation(ctx, l.TokenHash, now), "o mesmo link funciona depois")
	assert.True(t, emailConfirmed(t, pool, userID))
}

func TestUserRepo_ConfirmEmail(t *testing.T) {
	repo := repository.NewUserRepo(testutil.Pool(t))
	ctx := context.Background()
	u := newUser()
	require.NoError(t, repo.Create(ctx, u))

	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Nil(t, got.EmailConfirmedAt, "conta nova começa sem confirmação")

	at := time.Now().Truncate(time.Microsecond)
	require.NoError(t, repo.ConfirmEmail(ctx, u.ID, at))
	require.NoError(t, repo.ConfirmEmail(ctx, u.ID, at.Add(time.Hour)), "confirmar de novo não falha")

	got, err = repo.GetByEmail(ctx, u.Email)
	require.NoError(t, err)
	require.NotNil(t, got.EmailConfirmedAt)
	assert.True(t, at.Equal(*got.EmailConfirmedAt), "guarda a primeira confirmação")

	assert.ErrorIs(t, repo.ConfirmEmail(ctx, uuid.New(), at), repository.ErrNotFound)
}

// Links usados ou vencidos que sobraram de antes também saem ao confirmar; os de
// outro usuário ficam.
func TestLinkRepo_ConsumeEmailConfirmation_DeletesLeftoverLinks(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	userID := testutil.SeedUser(t, pool)
	other := testutil.SeedUser(t, pool)

	valid := newLink(userID, now)
	require.NoError(t, repo.Replace(ctx, valid, 0))
	require.NoError(t, repo.Replace(ctx, newLink(other, now), 0))
	// Gravados direto: o Replace apagaria o vencido ainda não usado.
	expired := newLink(userID, now.Add(-48*time.Hour))
	used := newLink(userID, now.Add(-time.Hour))
	used.UsedAt = &now
	for _, l := range []domain.OneTimeLink{expired, used} {
		_, err := pool.Exec(ctx, `INSERT INTO one_time_links
            (id,user_id,kind,token_hash,expires_at,used_at,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			l.ID, l.UserID, l.Kind, l.TokenHash, l.ExpiresAt, l.UsedAt, l.CreatedAt)
		require.NoError(t, err)
	}
	require.Equal(t, 3, confirmationLinks(t, pool, userID))

	require.NoError(t, repo.ConsumeEmailConfirmation(ctx, valid.TokenHash, now))

	assert.Zero(t, confirmationLinks(t, pool, userID))
	assert.Equal(t, 1, confirmationLinks(t, pool, other), "links de outro usuário ficam")
	assert.ErrorIs(t, repo.ConsumeEmailConfirmation(ctx, valid.TokenHash, now), repository.ErrNotFound, "reuso")
}

func TestLinkRepo_ReplaceRefusesConfirmedUser(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	userID := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)
	l := newLink(userID, now)
	require.NoError(t, repo.Replace(ctx, l, 0))
	require.NoError(t, repo.ConsumeEmailConfirmation(ctx, l.TokenHash, now))

	err := repo.Replace(ctx, newLink(userID, now.Add(time.Hour)), time.Minute)
	assert.ErrorIs(t, err, repository.ErrAlreadyConfirmed)
	assert.Equal(t, 0, validLinks(t, pool, userID))
}

// warmPool abre todas as conexões do pool antes de um teste de concorrência: sem isso, a
// abertura (lenta) de cada conexão serializa os pedidos e a corrida nunca acontece.
func warmPool(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	conns := make([]*pgxpool.Conn, pool.Config().MaxConns)
	for i := range conns {
		c, err := pool.Acquire(context.Background())
		require.NoError(t, err)
		conns[i] = c
	}
	for _, c := range conns {
		c.Release()
	}
}

// Confirmar e reenviar ao mesmo tempo: os dois caminhos travam o usuário antes do link,
// então não há deadlock. Exatamente um vence: ou confirma (e o reenvio vê "já confirmado"),
// ou o reenvio troca o link antes (e a confirmação com o link antigo dá ErrNotFound).
func TestLinkRepo_ConcurrentConfirmAndResendNoDeadlock(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	warmPool(t, pool)

	for iter := range 30 {
		userID := testutil.SeedUser(t, pool)
		now := time.Now().Truncate(time.Microsecond)
		old := newLink(userID, now.Add(-2*time.Minute))
		require.NoError(t, repo.Replace(context.Background(), old, 0))

		var wg sync.WaitGroup
		var confirmErr, resendErr error
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			confirmErr = repo.ConsumeEmailConfirmation(context.Background(), old.TokenHash, now)
		}()
		go func() {
			defer wg.Done()
			<-start
			resendErr = repo.Replace(context.Background(), newLink(userID, now), time.Minute)
		}()
		close(start)
		wg.Wait()

		if confirmErr != nil {
			require.ErrorIs(t, confirmErr, repository.ErrNotFound, "iteração %d", iter)
		}
		if resendErr != nil {
			require.ErrorIs(t, resendErr, repository.ErrAlreadyConfirmed, "iteração %d", iter)
		}
		require.True(t, (confirmErr == nil) != (resendErr == nil),
			"iteração %d: exatamente um vence (confirmar=%v, reenviar=%v)", iter, confirmErr, resendErr)
		require.Equal(t, confirmErr == nil, emailConfirmed(t, pool, userID), "iteração %d", iter)
	}
}

func emailOf(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()
	var e string
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, userID).Scan(&e))
	return e
}

func changeLink(userID uuid.UUID, created time.Time, newEmail string) domain.OneTimeLink {
	l := newLink(userID, created)
	l.Kind, l.NewEmail = domain.LinkEmailChange, newEmail
	return l
}

// Critério 8: o link troca o e-mail (já confirmado), uma vez só, antes de vencer; os links
// de confirmação e de redefinição do e-mail antigo caem junto; Replace guarda o e-mail novo
// e invalida o pedido anterior sem tocar nos links de outro tipo.
func TestLinkRepo_ConsumeEmailChange(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	userID := testutil.SeedUser(t, pool)
	newEmail := "novo_" + uuid.NewString() + "@test.com"
	_, err := pool.Exec(ctx, `UPDATE users SET email_confirmed_at = NULL WHERE id = $1`, userID)
	require.NoError(t, err)

	confirmation := newLink(userID, now)
	require.NoError(t, repo.Replace(ctx, confirmation, 0))
	first := changeLink(userID, now, "primeiro_"+uuid.NewString()+"@test.com")
	require.NoError(t, repo.Replace(ctx, first, time.Minute))
	l := changeLink(userID, now.Add(2*time.Minute), newEmail)
	require.NoError(t, repo.Replace(ctx, l, time.Minute))
	assert.ErrorIs(t, repo.Replace(ctx, changeLink(userID, now.Add(2*time.Minute+time.Second), "x@test.com"), time.Minute), repository.ErrConflict)

	assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, first.TokenHash, now.Add(3*time.Minute)), repository.ErrNotFound, "substituído")
	assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, l.TokenHash, now.Add(26*time.Hour)), repository.ErrNotFound, "vencido")
	assert.NotEqual(t, newEmail, emailOf(t, pool, userID))
	assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, confirmation.TokenHash, now), repository.ErrNotFound, "outro tipo de link")

	require.NoError(t, repo.ConsumeEmailChange(ctx, l.TokenHash, now.Add(3*time.Minute)))
	assert.Equal(t, newEmail, emailOf(t, pool, userID))
	assert.True(t, emailConfirmed(t, pool, userID))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM one_time_links WHERE user_id = $1`, userID).Scan(&n))
	assert.Zero(t, n, "os links do e-mail antigo caem")
	assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, l.TokenHash, now.Add(3*time.Minute)), repository.ErrNotFound, "uso único")
}

// Critério 8: e-mail que outra conta tomou antes da confirmação: ErrDuplicate, nada muda e
// o link continua guardado.
func TestLinkRepo_ConsumeEmailChange_TakenEmail(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	userID, other := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
	before := emailOf(t, pool, userID)
	l := changeLink(userID, now, emailOf(t, pool, other))
	require.NoError(t, repo.Replace(ctx, l, 0))

	assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, l.TokenHash, now), repository.ErrDuplicate)
	assert.Equal(t, before, emailOf(t, pool, userID))
	assert.Equal(t, 1, validLinks(t, pool, userID))
}

// Trocar a senha (logado) ou redefini-la pelo link apaga o pedido de troca de e-mail
// pendente, na mesma transação.
func TestLinkRepo_PasswordChangeCancelsEmailChange(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)

	t.Run("troca logada", func(t *testing.T) {
		userID := testutil.SeedUser(t, pool)
		l := changeLink(userID, now, "novo_"+uuid.NewString()+"@test.com")
		require.NoError(t, repo.Replace(ctx, l, 0))
		require.NoError(t, users.ChangePassword(ctx, userID, "hash2", now))
		assert.Zero(t, validLinks(t, pool, userID))
		assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, l.TokenHash, now), repository.ErrNotFound)
	})
	t.Run("redefinição pelo link", func(t *testing.T) {
		userID := testutil.SeedUser(t, pool)
		change := changeLink(userID, now, "novo_"+uuid.NewString()+"@test.com")
		reset := newLink(userID, now)
		reset.Kind = domain.LinkPasswordReset
		require.NoError(t, repo.Replace(ctx, change, 0))
		require.NoError(t, repo.Replace(ctx, reset, 0))
		require.NoError(t, repo.ConsumePasswordReset(ctx, reset.TokenHash, "hash2", now))
		assert.Zero(t, validLinks(t, pool, userID))
		assert.ErrorIs(t, repo.ConsumeEmailChange(ctx, change.TokenHash, now), repository.ErrNotFound)
	})
}

func TestLinkRepo_DeleteExpired_SoVencidos(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewLinkRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	userID := testutil.SeedUser(t, pool)
	outro := testutil.SeedUser(t, pool)

	insert := func(user uuid.UUID, kind domain.LinkKind, expires time.Time, used bool) string {
		hash := "hash_" + uuid.NewString()
		var usedAt *time.Time
		if used {
			usedAt = &now
		}
		newEmail := ""
		if kind == domain.LinkEmailChange {
			newEmail = "novo_" + uuid.NewString() + "@test.com"
		}
		_, err := pool.Exec(ctx, `INSERT INTO one_time_links
            (id,user_id,kind,token_hash,expires_at,used_at,created_at,new_email) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''))`,
			uuid.New(), user, kind, hash, expires, usedAt, now.Add(-48*time.Hour), newEmail)
		require.NoError(t, err)
		return hash
	}
	exists := func(hash string) bool {
		var n int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM one_time_links WHERE token_hash = $1`, hash).Scan(&n))
		return n == 1
	}
	past, future := now.Add(-time.Minute), now.Add(time.Hour)
	vencidos := []string{
		insert(userID, domain.LinkEmailConfirmation, past, false),
		insert(userID, domain.LinkPasswordReset, past, false),
		insert(userID, domain.LinkEmailChange, past, false),
		insert(userID, domain.LinkEmailConfirmation, past, true),
		insert(outro, domain.LinkPasswordReset, past, false),
		insert(outro, domain.LinkEmailConfirmation, now, false), // no limite: vence (<=)
	}
	validos := []string{
		insert(userID, domain.LinkPasswordReset, future, false),
		insert(outro, domain.LinkEmailChange, future, true),
		insert(userID, domain.LinkEmailChange, now.Add(time.Microsecond), false),
	}

	n, err := repo.DeleteExpired(ctx, now)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, int64(len(vencidos)))
	for _, h := range vencidos {
		assert.False(t, exists(h), "link vencido deveria sumir")
	}
	for _, h := range validos {
		assert.True(t, exists(h), "link válido deveria ficar")
	}
}
