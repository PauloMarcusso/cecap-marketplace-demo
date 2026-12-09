package repository_test

import (
	"context"
	"errors"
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

// seedAccount grava uma conta completa (com telefone e WhatsApp, para conferir que não
// saem) criada em at.
func seedAccount(t *testing.T, pool *pgxpool.Pool, name, email string, hood *uuid.UUID, at time.Time, confirmed bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	u := newUser()
	u.Name, u.Email, u.WhatsApp, u.NeighborhoodID, u.CreatedAt = name, email, "11977770000", hood, at
	require.NoError(t, repository.NewUserRepo(pool).Create(ctx, u))
	if confirmed {
		require.NoError(t, repository.NewUserRepo(pool).ConfirmEmail(ctx, u.ID, at))
	}
	return u.ID
}

func makeAdmin(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `UPDATE users SET is_admin = true WHERE id = $1`, id)
	require.NoError(t, err)
}

func adminCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE is_admin`).Scan(&n))
	return n
}

// Critério 1: a lista busca no nome e no e-mail sem acento nem maiúscula, filtra por bairro
// e situação, vem das mais novas para as mais velhas e pagina. Num banco só do teste, para
// os números não dependerem dos outros testes.
func TestUserRepo_AdminList(t *testing.T) {
	pool := testutil.FreshPool(t)
	repo := repository.NewUserRepo(pool)
	ctx := context.Background()
	hood := newHood(t, pool)
	base := time.Now().Truncate(time.Microsecond)

	admin := seedAccount(t, pool, "Ana Admin", "ana@example.com", nil, base, true)
	makeAdmin(t, pool, admin)
	jose := seedAccount(t, pool, "José da Silva", "jose@example.com", &hood, base.Add(time.Minute), true)
	pending := seedAccount(t, pool, "Bruno", "bruno@exemplo.com", &hood, base.Add(2*time.Minute), false)
	suspended := seedAccount(t, pool, "Carla", "carla@example.com", nil, base.Add(3*time.Minute), true)
	require.NoError(t, repo.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, suspended, "Golpe", base)))

	ids := func(f repository.AdminUserFilter) []uuid.UUID {
		t.Helper()
		got, err := repo.AdminList(ctx, f)
		require.NoError(t, err)
		out := []uuid.UUID{}
		for _, u := range got {
			out = append(out, u.ID)
		}
		return out
	}
	assert.Equal(t, []uuid.UUID{suspended, pending, jose, admin}, ids(repository.AdminUserFilter{}))
	assert.Equal(t, []uuid.UUID{jose}, ids(repository.AdminUserFilter{Words: []string{"JOSE", "silva"}}), "sem acento, todas as palavras")
	assert.Equal(t, []uuid.UUID{pending}, ids(repository.AdminUserFilter{Words: []string{"exemplo.com"}}), "e-mail")
	assert.Equal(t, []uuid.UUID{}, ids(repository.AdminUserFilter{Words: []string{"%"}}), "% não é curinga")
	assert.Equal(t, []uuid.UUID{jose, admin}, ids(repository.AdminUserFilter{Status: domain.UserStatusActive}))
	assert.Equal(t, []uuid.UUID{pending}, ids(repository.AdminUserFilter{Status: domain.UserStatusUnconfirmed}))
	assert.Equal(t, []uuid.UUID{suspended}, ids(repository.AdminUserFilter{Status: domain.UserStatusSuspended}))
	assert.Equal(t, []uuid.UUID{admin}, ids(repository.AdminUserFilter{Status: domain.UserStatusAdmin}))
	assert.Equal(t, []uuid.UUID{pending, jose}, ids(repository.AdminUserFilter{NeighborhoodID: &hood}))
	assert.Equal(t, []uuid.UUID{jose}, ids(repository.AdminUserFilter{NeighborhoodID: &hood, Status: domain.UserStatusActive}))
	assert.Equal(t, []uuid.UUID{pending, jose}, ids(repository.AdminUserFilter{Limit: 2, Offset: 1}))

	got, err := repo.AdminList(ctx, repository.AdminUserFilter{Words: []string{"jose"}})
	require.NoError(t, err)
	require.Len(t, got, 1)
	u := got[0]
	assert.Equal(t, "José da Silva", u.Name)
	assert.Equal(t, "jose@example.com", u.Email)
	assert.True(t, u.EmailConfirmed)
	assert.Equal(t, "07111000", u.CEP)
	require.NotNil(t, u.NeighborhoodID)
	assert.Equal(t, hood, *u.NeighborhoodID)
	require.NotNil(t, u.NeighborhoodName)
	assert.Equal(t, "Bairro Teste", *u.NeighborhoodName)
	require.NotNil(t, u.NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodBairro, *u.NeighborhoodKind)
	assert.True(t, base.Add(time.Minute).Equal(u.CreatedAt))

	all, err := repo.AdminList(ctx, repository.AdminUserFilter{Status: domain.UserStatusSuspended})
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.NotNil(t, all[0].SuspendedAt)
}

// Critério 2: o detalhe conta anúncios por situação, denúncias feitas e recebidas (as
// recebidas pelo dono guardado, mesmo com o anúncio apagado) e lista as suspensões do
// histórico, mais novas primeiro, com o motivo atual.
func TestUserRepo_AdminDetail(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	listings := repository.NewListingRepo(pool)
	reports := repository.NewReportRepo(pool)
	ctx := context.Background()
	base := time.Now().Truncate(time.Microsecond)
	admin := seedAccount(t, pool, "Ana Admin", "ana_"+uuid.NewString()+"@example.com", nil, base, true)
	target := seedAccount(t, pool, "José", "jose_"+uuid.NewString()+"@example.com", nil, base, true)
	other := testutil.SeedUser(t, pool)

	mk := func(owner uuid.UUID, status domain.ListingStatus) domain.Listing {
		l := testutil.NewListing(owner, "Bicicleta")
		l.Status = status
		require.NoError(t, listings.Create(ctx, l))
		return l
	}
	active := mk(target, domain.ListingActive)
	mk(target, domain.ListingActive)
	mk(target, domain.ListingSold)
	theirs := mk(other, domain.ListingActive)
	require.NoError(t, reports.Create(ctx, newReport(active.ID, other, domain.ReasonSpam, base)))
	require.NoError(t, reports.Create(ctx, newReport(theirs.ID, target, domain.ReasonScam, base)))
	require.NoError(t, listings.Delete(ctx, active.ID), "a denúncia recebida fica com o dono guardado")

	require.NoError(t, users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, target, "Spam", base)))
	require.NoError(t, users.Reactivate(ctx, userAction(domain.ActionReactivateUser, admin, target, "", base.Add(time.Minute))))
	require.NoError(t, users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, target, "Golpe", base.Add(time.Hour))))

	d, err := users.AdminDetail(ctx, target)
	require.NoError(t, err)
	assert.Equal(t, target, d.ID)
	assert.Equal(t, "José", d.Name)
	assert.True(t, d.EmailConfirmed)
	require.NotNil(t, d.SuspendedAt)
	assert.True(t, base.Add(time.Hour).Equal(*d.SuspendedAt))
	assert.Equal(t, "Golpe", d.SuspensionReason)
	assert.Equal(t, map[domain.ListingStatus]int{
		domain.ListingActive: 1, domain.ListingPaused: 0, domain.ListingSold: 1, domain.ListingExpired: 0,
	}, d.Listings)
	assert.Equal(t, 1, d.ReportsMade)
	assert.Equal(t, 1, d.ReportsReceived)
	require.Len(t, d.Suspensions, 2)
	assert.Equal(t, "Golpe", d.Suspensions[0].Reason)
	assert.True(t, base.Add(time.Hour).Equal(d.Suspensions[0].At))
	assert.Equal(t, "Spam", d.Suspensions[1].Reason)
	require.NotNil(t, d.Suspensions[1].AdminName)
	assert.Equal(t, "Ana Admin", *d.Suspensions[1].AdminName)

	fresh, err := users.AdminDetail(ctx, other)
	require.NoError(t, err)
	assert.Equal(t, []domain.UserSuspension{}, fresh.Suspensions, "sai [] e não null")
	assert.Empty(t, fresh.SuspensionReason)

	_, err = users.AdminDetail(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// Critérios 5 e 7: promover e rebaixar mudam is_admin e gravam o registro com o retrato,
// juntos; as recusas não mudam nada. Num banco só do teste: "o último admin" conta o
// banco inteiro.
func TestUserRepo_PromoteAndDemote(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	actions := repository.NewAdminActionRepo(pool)
	ctx := context.Background()
	at := time.Now().Truncate(time.Microsecond)
	admin := testutil.SeedUser(t, pool)
	makeAdmin(t, pool, admin)
	target := testutil.SeedUser(t, pool)
	suspended := testutil.SeedUser(t, pool)
	require.NoError(t, users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, suspended, "x", at.Add(-time.Minute))))

	require.NoError(t, users.Promote(ctx, userAction(domain.ActionPromoteUser, admin, target, "Moderação", at)))
	u, err := users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.True(t, u.IsAdmin)
	assert.ErrorIs(t, users.Promote(ctx, userAction(domain.ActionPromoteUser, admin, target, "", at)), repository.ErrConflict)
	assert.ErrorIs(t, users.Promote(ctx, userAction(domain.ActionPromoteUser, admin, suspended, "", at)), repository.ErrTargetSuspended)
	assert.ErrorIs(t, users.Promote(ctx, userAction(domain.ActionPromoteUser, admin, uuid.New(), "", at)), repository.ErrNotFound)
	other := testutil.SeedUser(t, pool)
	assert.ErrorIs(t, users.Promote(ctx, userAction(domain.ActionPromoteUser, uuid.New(), other, "", at)), repository.ErrInvalidReference)
	u, err = users.GetByID(ctx, other)
	require.NoError(t, err)
	assert.False(t, u.IsAdmin, "o registro falhou: a promoção foi desfeita")

	require.NoError(t, users.Demote(ctx, userAction(domain.ActionDemoteUser, admin, target, "", at.Add(time.Minute))))
	u, err = users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.False(t, u.IsAdmin)
	assert.ErrorIs(t, users.Demote(ctx, userAction(domain.ActionDemoteUser, admin, target, "", at)), repository.ErrConflict)
	assert.ErrorIs(t, users.Demote(ctx, userAction(domain.ActionDemoteUser, admin, uuid.New(), "", at)), repository.ErrNotFound)
	assert.ErrorIs(t, users.Demote(ctx, userAction(domain.ActionDemoteUser, admin, admin, "", at)), repository.ErrLastAdmin)
	assert.Equal(t, 1, adminCount(t, pool))

	got, err := actions.List(ctx, repository.AdminActionFilter{AdminID: &admin})
	require.NoError(t, err)
	require.Len(t, got, 3, "suspensão, promoção e rebaixamento; as recusas não gravam")
	assert.Equal(t, domain.ActionDemoteUser, got[0].Action)
	assert.Equal(t, domain.ActionPromoteUser, got[1].Action)
	assert.Equal(t, "Moderação", got[1].Reason)
	assert.Equal(t, "Usuário Teste (test_"+target.String()+"@test.com)", got[1].TargetLabel)
	require.NotNil(t, got[1].TargetID)
	assert.Equal(t, target, *got[1].TargetID)
}

// Critério 5: com dois admins rebaixando um ao outro ao mesmo tempo, as linhas dos admins
// travadas na transação fazem um esperar o outro: um passa, o outro é recusado como último
// admin, e o app nunca fica sem admin.
func TestUserRepo_DemoteConcurrentKeepsOneAdmin(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	for round := 0; round < 15; round++ {
		a, b := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
		_, err := pool.Exec(ctx, `UPDATE users SET is_admin = (id = ANY($1))`, []uuid.UUID{a, b})
		require.NoError(t, err)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		for i, pair := range [][2]uuid.UUID{{a, b}, {b, a}} {
			wg.Add(1)
			go func(i int, actor, target uuid.UUID) {
				defer wg.Done()
				<-start
				errs[i] = users.Demote(ctx, userAction(domain.ActionDemoteUser, actor, target, "", time.Now()))
			}(i, pair[0], pair[1])
		}
		close(start)
		wg.Wait()

		ok, last := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, repository.ErrLastAdmin), errors.Is(err, repository.ErrInvalidReference):
				last++ // recusado: já sem admin para rebaixar, ou quem age já foi rebaixado
			default:
				t.Fatalf("rodada %d: erro inesperado %v", round, err)
			}
		}
		assert.Equal(t, 1, ok, "rodada %d", round)
		assert.Equal(t, 1, last, "rodada %d", round)
		assert.Equal(t, 1, adminCount(t, pool), "rodada %d: sempre um admin", round)
	}
}

// Promover e suspender a mesma conta ao mesmo tempo nunca deixa um admin suspenso: a linha
// travada serializa os dois, e o segundo vê o que o primeiro fez.
func TestUserRepo_PromoteAndSuspendConcurrent(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	for round := 0; round < 15; round++ {
		target := testutil.SeedUser(t, pool)
		var wg sync.WaitGroup
		var promoteErr, suspendErr error
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			promoteErr = users.Promote(ctx, userAction(domain.ActionPromoteUser, admin, target, "", time.Now()))
		}()
		go func() {
			defer wg.Done()
			<-start
			suspendErr = users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, target, "x", time.Now()))
		}()
		close(start)
		wg.Wait()

		u, err := users.GetByID(ctx, target)
		require.NoError(t, err)
		assert.False(t, u.IsAdmin && u.SuspendedAt != nil, "rodada %d: admin suspenso", round)
		assert.True(t, (promoteErr == nil) != (suspendErr == nil), "rodada %d: só um passa (%v, %v)", round, promoteErr, suspendErr)
		if promoteErr != nil {
			assert.ErrorIs(t, promoteErr, repository.ErrTargetSuspended)
		} else {
			assert.ErrorIs(t, suspendErr, repository.ErrTargetIsAdmin)
		}
	}
}

// Critérios 6 e 7: o reenvio pelo admin troca o link e grava o registro juntos; nas
// recusas (já confirmou, intervalo mínimo, admin que não existe) nada muda.
func TestLinkRepo_ReplaceByAdmin(t *testing.T) {
	pool := testutil.Pool(t)
	links := repository.NewLinkRepo(pool)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	admin := testutil.SeedUser(t, pool)
	target := testutil.SeedUser(t, pool)
	resend := func(actor uuid.UUID, at time.Time) (domain.OneTimeLink, error) {
		l := newLink(target, at)
		return l, links.ReplaceByAdmin(ctx, l, time.Minute, userAction(domain.ActionResendConfirmation, actor, target, "pediu", at))
	}
	countLinks := func() int {
		var n int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM one_time_links WHERE user_id = $1`, target).Scan(&n))
		return n
	}

	first, err := resend(admin, now)
	require.NoError(t, err)
	assert.Equal(t, 1, countLinks())
	var hash string
	require.NoError(t, pool.QueryRow(ctx, `SELECT token_hash FROM one_time_links WHERE user_id = $1`, target).Scan(&hash))
	assert.Equal(t, first.TokenHash, hash)

	_, err = resend(admin, now.Add(30*time.Second))
	assert.ErrorIs(t, err, repository.ErrConflict, "intervalo mínimo")
	_, err = resend(uuid.New(), now.Add(time.Minute))
	assert.ErrorIs(t, err, repository.ErrInvalidReference)
	require.NoError(t, pool.QueryRow(ctx, `SELECT token_hash FROM one_time_links WHERE user_id = $1`, target).Scan(&hash))
	assert.Equal(t, first.TokenHash, hash, "o registro falhou: o link novo foi desfeito")

	require.NoError(t, users.ConfirmEmail(ctx, target, now))
	_, err = resend(admin, now.Add(time.Hour))
	assert.ErrorIs(t, err, repository.ErrAlreadyConfirmed)

	got, err := repository.NewAdminActionRepo(pool).List(ctx, repository.AdminActionFilter{AdminID: &admin})
	require.NoError(t, err)
	require.Len(t, got, 1, "as recusas não gravam")
	assert.Equal(t, domain.ActionResendConfirmation, got[0].Action)
	assert.Equal(t, "pediu", got[0].Reason)
	assert.Equal(t, "Usuário Teste (test_"+target.String()+"@test.com)", got[0].TargetLabel)
}

// Quem age deixou de ser admin depois do RequireAdmin: o rebaixamento é recusado sob a trava.
func TestUserRepo_DemoteRefusesActorWhoIsNoLongerAdmin(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	actor := testutil.SeedUser(t, pool) // não é mais admin
	other := testutil.SeedUser(t, pool)
	target := testutil.SeedUser(t, pool)
	makeAdmin(t, pool, other)
	makeAdmin(t, pool, target)

	err := users.Demote(ctx, userAction(domain.ActionDemoteUser, actor, target, "", time.Now()))
	assert.ErrorIs(t, err, repository.ErrInvalidReference)
	assert.Equal(t, 0, countActions(t, pool, actor))
}

// O reenvio não saiu: o link novo some e a linha da falha entra, juntos; sem o registro
// (admin inexistente) o link continua.
func TestLinkRepo_DiscardAdminResend(t *testing.T) {
	pool := testutil.Pool(t)
	links := repository.NewLinkRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	admin := testutil.SeedUser(t, pool)
	target := testutil.SeedUser(t, pool)
	l := newLink(target, now)
	require.NoError(t, links.ReplaceByAdmin(ctx, l, time.Minute, userAction(domain.ActionResendConfirmation, admin, target, "pediu", now)))
	count := func() (n int) {
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM one_time_links WHERE user_id = $1`, target).Scan(&n))
		return
	}

	err := links.DiscardAdminResend(ctx, l.ID, userAction(domain.ActionResendConfirmationFailed, uuid.New(), target, "pediu", now))
	assert.ErrorIs(t, err, repository.ErrInvalidReference)
	assert.Equal(t, 1, count(), "o registro falhou: o link volta")

	require.NoError(t, links.DiscardAdminResend(ctx, l.ID, userAction(domain.ActionResendConfirmationFailed, admin, target, "pediu", now)))
	assert.Equal(t, 0, count())
	got, err := repository.NewAdminActionRepo(pool).List(ctx, repository.AdminActionFilter{AdminID: &admin})
	require.NoError(t, err)
	require.Len(t, got, 2)
	// mesmo now nas duas: a falha ainda vem primeiro (a listagem é do mais novo ao mais antigo)
	assert.Equal(t, domain.ActionResendConfirmationFailed, got[0].Action)
	assert.Equal(t, domain.ActionResendConfirmation, got[1].Action)
	assert.True(t, got[0].CreatedAt.After(got[1].CreatedAt))
	assert.Equal(t, "Usuário Teste (test_"+target.String()+"@test.com)", got[0].TargetLabel)

	require.NoError(t, links.ReplaceByAdmin(ctx, newLink(target, now.Add(time.Minute)), time.Minute, userAction(domain.ActionResendConfirmation, admin, target, "", now)), "reenvio imediato")
}
