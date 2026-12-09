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

func newHighlight(owner, hood uuid.UUID, title string) domain.Highlight {
	now := time.Now().Truncate(time.Microsecond)
	return domain.Highlight{
		ID: uuid.New(), UserID: owner, Kind: domain.HighlightEvent, Status: domain.HighlightDraft,
		Title: title, Location: "Clube", LinkURL: "https://ingressos.example.com",
		StartsAt: now.Add(48 * time.Hour), NeighborhoodID: hood, Photos: []string{},
		CreatedAt: now, UpdatedAt: now,
	}
}

func approve(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `UPDATE highlights SET status = 'approved', approved_at = NOW() WHERE id = $1`, id)
	require.NoError(t, err)
}

func TestHighlightRepo_CreateAndGetByID(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	hood := newHood(t, pool)
	h := newHighlight(testutil.SeedUser(t, pool), hood, "Show")
	end := h.StartsAt.Add(3 * time.Hour)
	h.EndsAt = &end

	require.NoError(t, repo.Create(ctx, h))
	got, err := repo.GetByID(ctx, h.ID)

	require.NoError(t, err)
	assert.Equal(t, "Show", got.Title)
	assert.Equal(t, domain.HighlightEvent, got.Kind)
	assert.Equal(t, hood, got.NeighborhoodID)
	require.NotNil(t, got.NeighborhoodName)
	assert.Equal(t, "Bairro Teste", *got.NeighborhoodName)
	assert.True(t, got.StartsAt.Equal(h.StartsAt))
	require.NotNil(t, got.EndsAt)
	assert.Equal(t, []string{}, got.Photos)
	assert.Nil(t, got.Revision)
	assert.Nil(t, got.RulesAcceptedAt)

	_, err = repo.GetByID(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestHighlightRepo_ConstraintsMirrorTheRules(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)

	h := newHighlight(owner, hood, "Sem https")
	h.LinkURL = "http://x.example.com"
	assert.Error(t, repo.Create(ctx, h), "o link é https:// também no banco")

	h = newHighlight(owner, hood, "Divulgação sem fim")
	h.Kind = domain.HighlightPromo
	assert.Error(t, repo.Create(ctx, h), "divulgação exige o fim")
	end := h.StartsAt
	h.EndsAt = &end
	assert.Error(t, repo.Create(ctx, h), "e o fim é depois do início")

	h = newHighlight(owner, hood, "Evento com fim antes")
	before := h.StartsAt.Add(-time.Hour)
	h.EndsAt = &before
	assert.Error(t, repo.Create(ctx, h))

	h = newHighlight(uuid.New(), hood, "Conta que não existe")
	assert.ErrorIs(t, repo.Create(ctx, h), repository.ErrInvalidReference)
}

func TestHighlightRepo_OneRevisionPerApproved(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	ap := newHighlight(owner, hood, "Aprovado")
	require.NoError(t, repo.Create(ctx, ap))
	approve(t, pool, ap.ID)

	rev := newHighlight(owner, hood, "Revisão")
	rev.RevisionOf, rev.Status = &ap.ID, domain.HighlightPending
	require.NoError(t, repo.Create(ctx, rev))
	second := newHighlight(owner, hood, "Outra revisão")
	second.RevisionOf = &ap.ID
	assert.ErrorIs(t, repo.Create(ctx, second), repository.ErrDuplicate)

	got, err := repo.GetByID(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	require.NotNil(t, got.Revision)
	assert.Equal(t, "Revisão", got.Revision.Title)
	assert.Nil(t, got.Revision.Revision)

	mine, err := repo.ListByOwner(ctx, owner)
	require.NoError(t, err)
	require.Len(t, mine, 1, "a revisão vem dentro do aprovado")
	require.NotNil(t, mine[0].Revision)
	assert.Equal(t, rev.ID, mine[0].Revision.ID)

	// o aprovado apagado leva a revisão (ON DELETE CASCADE)
	_, err = pool.Exec(ctx, `DELETE FROM highlights WHERE id = $1`, ap.ID)
	require.NoError(t, err)
	_, err = repo.GetByID(ctx, rev.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// A revisão só entra se o pai ainda está aprovado: um End que fez commit antes do INSERT
// não deixa revisão presa a um encerrado.
func TestHighlightRepo_RevisionOnlyOfApproved(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	ap := newHighlight(owner, hood, "Aprovado")
	require.NoError(t, repo.Create(ctx, ap))
	approve(t, pool, ap.ID)
	require.NoError(t, repo.End(ctx, ap.ID, time.Now()))

	rev := newHighlight(owner, hood, "Revisão")
	rev.RevisionOf, rev.Status = &ap.ID, domain.HighlightPending
	assert.ErrorIs(t, repo.Create(ctx, rev), repository.ErrStatusChanged, "pai encerrado")

	draft := newHighlight(owner, hood, "Rascunho")
	require.NoError(t, repo.Create(ctx, draft))
	rev.RevisionOf = &draft.ID
	assert.ErrorIs(t, repo.Create(ctx, rev), repository.ErrStatusChanged, "pai que não está no ar")

	missing := uuid.New()
	rev.RevisionOf = &missing
	assert.ErrorIs(t, repo.Create(ctx, rev), repository.ErrInvalidReference)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM highlights WHERE id = $1`, rev.ID).Scan(&n))
	assert.Zero(t, n, "nada gravado")
}

func TestHighlightRepo_ListByOwnerNewestFirstAndOnlyOwn(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, other, hood := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool), newHood(t, pool)
	old, recent, foreign := newHighlight(owner, hood, "Antigo"), newHighlight(owner, hood, "Novo"), newHighlight(other, hood, "De outro")
	old.CreatedAt = old.CreatedAt.Add(-time.Hour)
	for _, h := range []domain.Highlight{old, recent, foreign} {
		require.NoError(t, repo.Create(ctx, h))
	}

	got, err := repo.ListByOwner(ctx, owner)

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Novo", got[0].Title)
	assert.Equal(t, "Antigo", got[1].Title)
}

func TestHighlightRepo_UpdateGuardedByStatusAndKeepsPhotos(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	h := newHighlight(owner, hood, "Show")
	require.NoError(t, repo.Create(ctx, h))
	require.NoError(t, repo.SetBanner(ctx, h.ID, "http://x/banner.png"))

	now := time.Now().Truncate(time.Microsecond)
	version := "2026-11-25"
	h.Title, h.Status, h.RulesAcceptedAt, h.RulesVersion, h.SubmittedAt, h.UpdatedAt = "Show 2", domain.HighlightPending, &now, &version, &now, now
	require.NoError(t, repo.Update(ctx, h, domain.HighlightDraft))

	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, "Show 2", got.Title)
	assert.Equal(t, domain.HighlightPending, got.Status)
	assert.Equal(t, "2026-11-25", *got.RulesVersion)
	require.NotNil(t, got.BannerPhoto)
	assert.Equal(t, "http://x/banner.png", *got.BannerPhoto, "a edição não desfaz a foto")

	assert.ErrorIs(t, repo.Update(ctx, h, domain.HighlightDraft), repository.ErrStatusChanged, "o status já não é o lido")
	h.ID = uuid.New()
	assert.ErrorIs(t, repo.Update(ctx, h, domain.HighlightDraft), repository.ErrNotFound)
	assert.ErrorIs(t, repo.SetBanner(ctx, uuid.New(), "x"), repository.ErrNotFound)
}

func TestHighlightRepo_Photos(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	h := newHighlight(testutil.SeedUser(t, pool), newHood(t, pool), "Show")
	require.NoError(t, repo.Create(ctx, h))

	ok, err := repo.AppendPhotos(ctx, h.ID, []string{"a", "b"}, 3)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = repo.AppendPhotos(ctx, h.ID, []string{"c", "d"}, 3)
	require.NoError(t, err)
	assert.False(t, ok, "passaria do limite")
	ok, err = repo.RemovePhoto(ctx, h.ID, "a")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = repo.RemovePhoto(ctx, h.ID, "a")
	require.NoError(t, err)
	assert.False(t, ok)

	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"b"}, got.Photos)
}

// As fotos só mudam enquanto a situação deixa (rascunho, aguardando, recusado), conferido
// no próprio UPDATE.
func TestHighlightRepo_PhotosGuardedByStatus(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	ended := newHighlight(owner, hood, "Encerrado")
	require.NoError(t, repo.Create(ctx, ended))
	_, err := repo.AppendPhotos(ctx, ended.ID, []string{"a"}, 3)
	require.NoError(t, err)
	require.NoError(t, repo.End(ctx, ended.ID, time.Now()))
	live := newHighlight(owner, hood, "No ar")
	require.NoError(t, repo.Create(ctx, live))
	_, err = repo.AppendPhotos(ctx, live.ID, []string{"a"}, 3)
	require.NoError(t, err)
	approve(t, pool, live.ID)

	for _, id := range []uuid.UUID{ended.ID, live.ID} {
		assert.ErrorIs(t, repo.SetBanner(ctx, id, "http://x/b.png"), repository.ErrStatusChanged)
		ok, err := repo.AppendPhotos(ctx, id, []string{"b"}, 3)
		assert.ErrorIs(t, err, repository.ErrStatusChanged)
		assert.False(t, ok)
		ok, err = repo.RemovePhoto(ctx, id, "a")
		assert.ErrorIs(t, err, repository.ErrStatusChanged)
		assert.False(t, ok)

		got, err := repo.GetByID(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, []string{"a"}, got.Photos)
		assert.Nil(t, got.BannerPhoto)
	}

	for _, st := range []domain.HighlightStatus{domain.HighlightPending, domain.HighlightRejected} {
		h := newHighlight(owner, hood, "Editável")
		h.Status = st
		require.NoError(t, repo.Create(ctx, h))
		require.NoError(t, repo.SetBanner(ctx, h.ID, "http://x/b.png"), st)
		ok, err := repo.AppendPhotos(ctx, h.ID, []string{"b"}, 3)
		require.NoError(t, err)
		assert.True(t, ok, st)
		ok, err = repo.RemovePhoto(ctx, h.ID, "b")
		require.NoError(t, err)
		assert.True(t, ok, st)
	}

	_, err = repo.AppendPhotos(ctx, uuid.New(), []string{"b"}, 3)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = repo.RemovePhoto(ctx, uuid.New(), "b")
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestHighlightRepo_EndIsFinalAndDropsRevision(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	ap := newHighlight(owner, hood, "Aprovado")
	require.NoError(t, repo.Create(ctx, ap))
	approve(t, pool, ap.ID)
	rev := newHighlight(owner, hood, "Revisão")
	rev.RevisionOf = &ap.ID
	require.NoError(t, repo.Create(ctx, rev))
	at := time.Now().Truncate(time.Microsecond)

	require.NoError(t, repo.End(ctx, ap.ID, at))

	got, err := repo.GetByID(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightEnded, got.Status)
	require.NotNil(t, got.EndedAt)
	assert.Nil(t, got.Revision)
	_, err = repo.GetByID(ctx, rev.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.ErrorIs(t, repo.End(ctx, ap.ID, at), repository.ErrStatusChanged)
	assert.ErrorIs(t, repo.End(ctx, uuid.New(), at), repository.ErrNotFound)
}

func TestHighlightRepo_DeleteOnlyIfNeverLive(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	draft, live := newHighlight(owner, hood, "Rascunho"), newHighlight(owner, hood, "No ar")
	require.NoError(t, repo.Create(ctx, draft))
	require.NoError(t, repo.Create(ctx, live))
	approve(t, pool, live.ID)

	require.NoError(t, repo.Delete(ctx, draft.ID))
	_, err := repo.GetByID(ctx, draft.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.ErrorIs(t, repo.Delete(ctx, live.ID), repository.ErrConflict)
	assert.ErrorIs(t, repo.Delete(ctx, uuid.New()), repository.ErrNotFound)
	_, err = repo.GetByID(ctx, live.ID)
	assert.NoError(t, err)
}

// A conta apagada leva os destaques, e a junção de bairros leva os destaques junto com os
// anúncios (a FK não pode travar a junção).
func TestHighlightRepo_AccountDeletionAndNeighborhoodMerge(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	hoods := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	ids := newHoods(t, hoods, "Keep", "Out")
	keep, out := ids[0], ids[1]
	admin, owner := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
	h := newHighlight(owner, out, "Show")
	require.NoError(t, repo.Create(ctx, h))

	_, err := hoods.MergeByAdmin(ctx, mergeAction(admin, keep, ""), out)
	require.NoError(t, err)
	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, keep, got.NeighborhoodID)

	_, err = repository.NewUserRepo(pool).Delete(ctx, owner)
	require.NoError(t, err)
	_, err = repo.GetByID(ctx, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}
