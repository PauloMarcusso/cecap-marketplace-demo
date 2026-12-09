package repository_test

import (
	"context"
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

func countWhere(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func insertReport(t *testing.T, pool *pgxpool.Pool, listing, reporter uuid.UUID, title string, owner uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO listing_reports (id, listing_id, listing_title, listing_owner_id, reporter_id, reason)
		VALUES ($1, $2, $3, $4, $5, 'golpe')`, id, listing, title, owner, reporter)
	require.NoError(t, err)
	return id
}

func insertAction(t *testing.T, pool *pgxpool.Pool, admin *uuid.UUID, kind, targetType string, target uuid.UUID, label string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO admin_actions (id, admin_id, action, target_type, target_id, target_label)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, admin, kind, targetType, target, label)
	require.NoError(t, err)
	return id
}

// Critérios 1, 3 e 4: apagar a conta remove o usuário, os anúncios e os links, e devolve
// as fotos para o service apagar do armazenamento; as denúncias que a pessoa fez somem;
// as que outros fizeram sobre os anúncios dela ficam, soltas, e as abertas viram
// apagado_pelo_dono; o histórico do admin fica com o retrato e sem o vínculo.
func TestUserRepo_Delete(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	target := testutil.SeedUser(t, pool)
	other := testutil.SeedUser(t, pool)
	admin := testutil.SeedUser(t, pool)

	l1 := testutil.NewListing(target, "Bicicleta")
	l1.Photos = []string{"http://files/listings/a/1.jpg", "http://files/listings/a/2.jpg"}
	l2 := testutil.NewListing(target, "Sofá")
	l2.Photos = []string{"http://files/listings/b/1.jpg"}
	otherListing := testutil.NewListing(other, "Mesa")
	for _, l := range []domain.Listing{l1, l2, otherListing} {
		require.NoError(t, listings.Create(ctx, l))
	}
	_, err := pool.Exec(ctx, `INSERT INTO one_time_links (user_id, kind, token_hash, expires_at) VALUES ($1, 'email_confirmation', $2, NOW() + interval '1 day')`, target, uuid.NewString())
	require.NoError(t, err)

	byTarget := insertReport(t, pool, otherListing.ID, target, "Mesa", other)
	byOtherOpen := insertReport(t, pool, l1.ID, other, "Bicicleta", target)
	byOtherDone := insertReport(t, pool, l2.ID, other, "Sofá", target)
	_, err = pool.Exec(ctx, `UPDATE listing_reports SET status='improcedente', resolved_at=NOW(), resolved_by=$2 WHERE id=$1`, byOtherDone, admin)
	require.NoError(t, err)

	marker := uuid.NewString() + "@apagada.test"
	userAct := insertAction(t, pool, &admin, "suspend_user", "user", target, "Fulana ("+marker+")")
	listAct := insertAction(t, pool, &admin, "remove_listing", "listing", l1.ID, "Bicicleta")
	otherAct := insertAction(t, pool, &admin, "remove_listing", "listing", otherListing.ID, "Mesa")

	photos, err := users.Delete(ctx, target)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		"http://files/listings/a/1.jpg", "http://files/listings/a/2.jpg", "http://files/listings/b/1.jpg",
	}, photos)

	_, err = users.GetByID(ctx, target)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Zero(t, countWhere(t, pool, `SELECT count(*) FROM listings WHERE user_id = $1`, target))
	assert.Zero(t, countWhere(t, pool, `SELECT count(*) FROM one_time_links WHERE user_id = $1`, target))
	_, err = listings.GetByID(ctx, otherListing.ID)
	assert.NoError(t, err, "o anúncio dos outros fica")

	assert.Zero(t, countWhere(t, pool, `SELECT count(*) FROM listing_reports WHERE id = $1`, byTarget), "a denúncia que ela fez some")
	var status string
	var listingID, ownerID *uuid.UUID
	var title string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status, listing_id, listing_owner_id, listing_title FROM listing_reports WHERE id = $1`, byOtherOpen).
		Scan(&status, &listingID, &ownerID, &title))
	assert.Equal(t, "apagado_pelo_dono", status)
	assert.Nil(t, listingID)
	assert.Nil(t, ownerID)
	assert.Equal(t, "Bicicleta", title)
	require.NoError(t, pool.QueryRow(ctx, `SELECT status, listing_id, listing_owner_id FROM listing_reports WHERE id = $1`, byOtherDone).
		Scan(&status, &listingID, &ownerID))
	assert.Equal(t, "improcedente", status, "a já resolvida segue como estava")
	assert.Nil(t, listingID)
	assert.Nil(t, ownerID)
	assert.Equal(t, 1, countWhere(t, pool, `SELECT count(*) FROM listing_reports WHERE resolved_at IS NOT NULL AND id = $1 AND resolved_by IS NOT NULL`, byOtherDone))

	for _, id := range []uuid.UUID{userAct, listAct} {
		var target *uuid.UUID
		var label string
		require.NoError(t, pool.QueryRow(ctx, `SELECT target_id, target_label FROM admin_actions WHERE id = $1`, id).Scan(&target, &label))
		assert.Nil(t, target)
		assert.NotEmpty(t, label)
	}
	var label, action string
	var adminID *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT target_label, action, admin_id FROM admin_actions WHERE id = $1`, userAct).Scan(&label, &action, &adminID))
	assert.Equal(t, "Conta apagada", label, "a linha sobre a conta perde o nome e o e-mail")
	assert.Equal(t, "suspend_user", action)
	require.NotNil(t, adminID)
	assert.Equal(t, admin, *adminID)
	assert.Zero(t, countWhere(t, pool, `SELECT count(*) FROM admin_actions WHERE target_label LIKE '%' || $1 || '%'`, marker))
	require.NoError(t, pool.QueryRow(ctx, `SELECT target_label FROM admin_actions WHERE id = $1`, listAct).Scan(&label))
	assert.Equal(t, "Bicicleta", label, "a linha sobre o anúncio mantém o título")
	require.NoError(t, pool.QueryRow(ctx, `SELECT target_label FROM admin_actions WHERE id = $1`, otherAct).Scan(&label))
	assert.Equal(t, "Mesa", label)
	var otherTarget *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT target_id FROM admin_actions WHERE id = $1`, otherAct).Scan(&otherTarget))
	require.NotNil(t, otherTarget, "o histórico de outros anúncios não muda")
	assert.Equal(t, otherListing.ID, *otherTarget)
}

// A conta que agiu como admin: os registros dela ficam, sem o admin_id.
func TestUserRepo_Delete_KeepsAdminActionsItDid(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	makeAdmin(t, pool, admin)
	second := testutil.SeedUser(t, pool) // outro admin, para o app não ficar sem
	makeAdmin(t, pool, second)
	victim := testutil.SeedUser(t, pool)
	act := insertAction(t, pool, &admin, "suspend_user", "user", victim, "Fulano (f@x.com)")

	_, err := users.Delete(ctx, admin)
	require.NoError(t, err)

	var adminID *uuid.UUID
	var label string
	require.NoError(t, pool.QueryRow(ctx, `SELECT admin_id, target_label FROM admin_actions WHERE id = $1`, act).Scan(&adminID, &label))
	assert.Nil(t, adminID)
	assert.Equal(t, "Fulano (f@x.com)", label)
}

func TestUserRepo_Delete_MissingUser(t *testing.T) {
	pool := testutil.Pool(t)
	_, err := repository.NewUserRepo(pool).Delete(context.Background(), uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// Critério 5: o último admin não se apaga e nada muda; com outro admin, apaga. Num banco
// só do teste, porque a regra olha todos os admins.
func TestUserRepo_Delete_LastAdmin(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	first := testutil.SeedUser(t, pool)
	makeAdmin(t, pool, first)
	l := testutil.NewListing(first, "Do admin")
	require.NoError(t, repository.NewListingRepo(pool).Create(ctx, l))

	_, err := users.Delete(ctx, first)
	assert.ErrorIs(t, err, repository.ErrLastAdmin)
	_, err = users.GetByID(ctx, first)
	assert.NoError(t, err)
	_, err = repository.NewListingRepo(pool).GetByID(ctx, l.ID)
	assert.NoError(t, err, "nada foi apagado")

	second := testutil.SeedUser(t, pool)
	makeAdmin(t, pool, second)
	_, err = users.Delete(ctx, first)
	require.NoError(t, err)
	assert.Equal(t, 1, adminCount(t, pool))

	_, err = users.Delete(ctx, second)
	assert.ErrorIs(t, err, repository.ErrLastAdmin, "agora o segundo é o último")
}

// Dois admins se apagando ao mesmo tempo: um deles sempre fica.
func TestUserRepo_Delete_TwoAdminsAtOnceLeaveOne(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	a, b := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
	makeAdmin(t, pool, a)
	makeAdmin(t, pool, b)

	errs := make(chan error, 2)
	for _, id := range []uuid.UUID{a, b} {
		go func() { _, err := users.Delete(context.Background(), id); errs <- err }()
	}
	e1, e2 := <-errs, <-errs
	assert.Equal(t, 1, adminCount(t, pool))
	assert.True(t, (e1 == nil) != (e2 == nil), "um apaga, o outro é recusado: %v / %v", e1, e2)
}

// Critério 7: conta suspensa se apaga, e o mesmo e-mail cadastra de novo.
func TestUserRepo_Delete_SuspendedAndEmailReusable(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	u := newUser()
	require.NoError(t, users.Create(ctx, u))
	_, err := pool.Exec(ctx, `UPDATE users SET suspended_at = $2, suspension_reason = 'x' WHERE id = $1`, u.ID, time.Now())
	require.NoError(t, err)

	photos, err := users.Delete(ctx, u.ID)
	require.NoError(t, err)
	assert.Empty(t, photos)

	again := newUser()
	again.Email = u.Email
	require.NoError(t, users.Create(ctx, again), "o e-mail volta a ficar livre")
}

// Uma denúncia gravada ao mesmo tempo trava o anúncio (FK listing_id) e depois a conta
// (FK listing_owner_id). O Delete trava na mesma ordem, então os dois não se travam: a
// "denúncia" abaixo pega a conta depois que o Delete já está esperando pelo anúncio, e as
// duas terminam sem deadlock (40P01).
func TestUserRepo_Delete_NoDeadlockWithConcurrentReport(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	l := testutil.NewListing(owner, "Corrida")
	require.NoError(t, listings.Create(ctx, l))

	report, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer report.Rollback(ctx)
	_, err = report.Exec(ctx, `SELECT 1 FROM listings WHERE id = $1 FOR KEY SHARE`, l.ID)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		_, err := users.Delete(ctx, owner)
		done <- err
	}()
	// Dá tempo de o Delete chegar à trava do anúncio e ficar esperando.
	time.Sleep(300 * time.Millisecond)
	_, err = report.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR KEY SHARE`, owner)
	require.NoError(t, err, "a denúncia pega a conta sem deadlock")
	require.NoError(t, report.Commit(ctx))

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("o Delete não terminou")
	}
	assert.Zero(t, countWhere(t, pool, `SELECT count(*) FROM users WHERE id = $1`, owner))
}
