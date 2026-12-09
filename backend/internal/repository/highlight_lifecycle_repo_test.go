package repository_test

import (
	"context"
	"fmt"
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

// liveHighlight grava um aprovado no ar de from a until (instantes absolutos).
func liveHighlight(t *testing.T, pool *pgxpool.Pool, repo *repository.HighlightRepo, owner, hood uuid.UUID, title string, from, until time.Time) domain.Highlight {
	t.Helper()
	h := pendingPromo(t, repo, owner, hood, title)
	_, err := pool.Exec(context.Background(), `UPDATE highlights SET status = 'approved', approved_at = NOW(),
		live_from = $2, live_until = $3 WHERE id = $1`, h.ID, from, until)
	require.NoError(t, err)
	got, err := repo.GetByID(context.Background(), h.ID)
	require.NoError(t, err)
	return got
}

func statusOf(t *testing.T, repo *repository.HighlightRepo, id uuid.UUID) domain.Highlight {
	t.Helper()
	h, err := repo.GetByID(context.Background(), id)
	require.NoError(t, err)
	return h
}

// O job encerra o aprovado cujo período já acabou (live_until <= agora), com ended_at, e só ele:
// o que ainda está no ar, o que aguarda e o já encerrado ficam como estavam.
func TestHighlightRepo_EndExpiredEndsOnlyApprovedPastTheirPeriod(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	past := liveHighlight(t, pool, repo, owner, hood, "Venceu", now.Add(-48*time.Hour), now.Add(-time.Hour))
	exactly := liveHighlight(t, pool, repo, owner, hood, "Vence agora", now.Add(-48*time.Hour), now)
	future := liveHighlight(t, pool, repo, owner, hood, "No ar", now.Add(-time.Hour), now.Add(time.Hour))
	notYet := liveHighlight(t, pool, repo, owner, hood, "Ainda não começou", now.Add(time.Hour), now.Add(2*time.Hour))
	pending := pendingPromo(t, repo, owner, hood, "Aguardando")
	_, err := pool.Exec(ctx, `UPDATE highlights SET live_until = $2 WHERE id = $1`, pending.ID, now.Add(-time.Hour))
	require.NoError(t, err)
	removed := liveHighlight(t, pool, repo, owner, hood, "Tirado", now.Add(-48*time.Hour), now.Add(-time.Hour))
	_, err = pool.Exec(ctx, `UPDATE highlights SET status = 'removed', ended_at = $2 WHERE id = $1`, removed.ID, now.Add(-30*time.Minute))
	require.NoError(t, err)

	n, files, err := repo.EndExpired(ctx, now)

	require.NoError(t, err)
	// O banco de teste é compartilhado: outros testes podem deixar aprovados vencidos, que o job
	// também encerra. Por isso a contagem é "pelo menos os dois daqui" e os arquivos são só conferidos
	// quanto aos destaques deste teste (nenhum tem revisão, então nenhum arquivo deles volta).
	assert.GreaterOrEqual(t, n, int64(2))
	mine := []uuid.UUID{past.ID, exactly.ID, future.ID, notYet.ID, pending.ID, removed.ID}
	for _, f := range files {
		for _, id := range mine {
			assert.NotContains(t, f, id.String())
		}
	}
	for _, id := range []uuid.UUID{past.ID, exactly.ID} {
		h := statusOf(t, repo, id)
		assert.Equal(t, domain.HighlightEnded, h.Status)
		require.NotNil(t, h.EndedAt)
		assert.True(t, h.EndedAt.Equal(now))
	}
	assert.Equal(t, domain.HighlightApproved, statusOf(t, repo, future.ID).Status)
	assert.Equal(t, domain.HighlightApproved, statusOf(t, repo, notYet.ID).Status)
	assert.Equal(t, domain.HighlightPending, statusOf(t, repo, pending.ID).Status)
	r := statusOf(t, repo, removed.ID)
	assert.Equal(t, domain.HighlightRemoved, r.Status, "o tirado do ar não vira encerrado")
	assert.True(t, r.EndedAt.Equal(now.Add(-30*time.Minute)))

	n, _, err = repo.EndExpired(ctx, now)
	require.NoError(t, err)
	assert.Zero(t, n, "rodar de novo não encerra nada")
}

// Ao encerrar o aprovado, a revisão dele é descartada (como no End do dono) e os arquivos
// que só a revisão usava voltam para o service apagar; os que o aprovado usa ficam.
func TestHighlightRepo_EndExpiredDropsTheRevisionAndReturnsItsOwnFiles(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	ap := liveHighlight(t, pool, repo, owner, hood, "Venceu", now.Add(-48*time.Hour), now.Add(-time.Hour))
	_, err := pool.Exec(ctx, `UPDATE highlights SET banner_photo = 'http://f/highlights/a/banner.jpg',
		photos = ARRAY['http://f/highlights/a/1.jpg'] WHERE id = $1`, ap.ID)
	require.NoError(t, err)
	ap = statusOf(t, repo, ap.ID)
	rev := pendingRevision(t, repo, ap, "Nova versão")
	_, err = pool.Exec(ctx, `UPDATE highlights SET banner_photo = 'http://f/highlights/b/banner.jpg',
		photos = ARRAY['http://f/highlights/a/1.jpg', 'http://f/highlights/b/2.jpg'] WHERE id = $1`, rev.ID)
	require.NoError(t, err)

	n, files, err := repo.EndExpired(ctx, now)

	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assert.ElementsMatch(t, []string{"http://f/highlights/b/banner.jpg", "http://f/highlights/b/2.jpg"}, files)
	_, err = repo.GetByID(ctx, rev.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Equal(t, domain.HighlightEnded, statusOf(t, repo, ap.ID).Status)
}

// Apagar a conta leva os destaques (e as revisões) e devolve os arquivos; as linhas do
// histórico do admin sobre eles perdem o target_id e guardam o título; as dos destaques
// dos outros não mudam.
func TestUserRepo_DeleteTakesTheHighlightsAlong(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	target, other, admin := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
	hood := newHood(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	ap := liveHighlight(t, pool, repo, target, hood, "Show do Zeca", now.Add(-time.Hour), now.Add(time.Hour))
	_, err := pool.Exec(ctx, `UPDATE highlights SET banner_photo = 'http://f/highlights/a/banner.jpg',
		photos = ARRAY['http://f/highlights/a/1.jpg'] WHERE id = $1`, ap.ID)
	require.NoError(t, err)
	ap = statusOf(t, repo, ap.ID)
	rev := pendingRevision(t, repo, ap, "Show do Zeca 2")
	// A revisão usa a mesma foto de página do aprovado: o arquivo volta uma vez só.
	_, err = pool.Exec(ctx, `UPDATE highlights SET banner_photo = 'http://f/highlights/b/banner.jpg',
		photos = ARRAY['http://f/highlights/a/1.jpg'] WHERE id = $1`, rev.ID)
	require.NoError(t, err)
	draft := newHighlight(target, hood, "Rascunho")
	require.NoError(t, repo.Create(ctx, draft))
	others := liveHighlight(t, pool, repo, other, hood, "Do outro", now.Add(-time.Hour), now.Add(time.Hour))

	approveAct := insertAction(t, pool, &admin, "approve_highlight", "highlight", ap.ID, "Show do Zeca")
	rejectRevAct := insertAction(t, pool, &admin, "reject_highlight", "highlight", rev.ID, "Show do Zeca 2")
	otherAct := insertAction(t, pool, &admin, "approve_highlight", "highlight", others.ID, "Do outro")

	photos, err := users.Delete(ctx, target)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		"http://f/highlights/a/banner.jpg", "http://f/highlights/a/1.jpg", "http://f/highlights/b/banner.jpg",
	}, photos)
	assert.Zero(t, countWhere(t, pool, `SELECT count(*) FROM highlights WHERE user_id = $1`, target))
	_, err = repo.GetByID(ctx, others.ID)
	assert.NoError(t, err, "o destaque dos outros fica")

	for id, title := range map[uuid.UUID]string{approveAct: "Show do Zeca", rejectRevAct: "Show do Zeca 2"} {
		var tid *uuid.UUID
		var label string
		require.NoError(t, pool.QueryRow(ctx, `SELECT target_id, target_label FROM admin_actions WHERE id = $1`, id).Scan(&tid, &label))
		assert.Nil(t, tid)
		assert.Equal(t, title, label, "a linha guarda o título")
	}
	var tid *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT target_id FROM admin_actions WHERE id = $1`, otherAct).Scan(&tid))
	require.NotNil(t, tid)
	assert.Equal(t, others.ID, *tid)
}

// Apagar a conta trava o aprovado antes da revisão, como as demais rotas (Create, End, ações
// do admin), mesmo quando o id da revisão é menor: com o aprovado nas mãos de outra
// transação, a exclusão espera nele sem ter travado a revisão.
func TestUserRepo_DeleteLocksTheApprovedBeforeItsRevision(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	target := testutil.SeedUser(t, pool)
	hood := newHood(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	ap := liveHighlight(t, pool, repo, target, hood, "Show do Zeca", now.Add(-time.Hour), now.Add(time.Hour))
	rev := ap
	for rev.ID = uuid.New(); rev.ID.String() >= ap.ID.String(); rev.ID = uuid.New() {
	}
	rev.RevisionOf, rev.Revision, rev.Title, rev.Status = &ap.ID, nil, "Show do Zeca 2", domain.HighlightPending
	rev.ApprovedAt, rev.ApprovedBy, rev.LiveFrom, rev.LiveUntil = nil, nil, nil, nil
	require.NoError(t, repo.Create(ctx, rev))

	holder, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer holder.Rollback(ctx)
	_, err = holder.Exec(ctx, `SELECT 1 FROM highlights WHERE id = $1 FOR UPDATE`, ap.ID)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { _, err := users.Delete(ctx, target); done <- err }()

	require.Eventually(t, func() bool {
		return countWhere(t, pool, `SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype = 'transactionid'`) > 0
	}, 5*time.Second, 20*time.Millisecond, "a exclusão devia esperar no aprovado")

	probe, err := pool.Begin(ctx)
	require.NoError(t, err)
	_, err = probe.Exec(ctx, `SELECT 1 FROM highlights WHERE id = $1 FOR UPDATE NOWAIT`, rev.ID)
	assert.NoError(t, err, "a revisão não pode estar travada enquanto a exclusão espera no aprovado")
	require.NoError(t, probe.Rollback(ctx))

	require.NoError(t, holder.Commit(ctx))
	require.NoError(t, <-done)
}

// ListLive devolve só o que a página pública também mostra: aprovado, linha principal, no
// período (fim exclusivo) e de dono não suspenso; hoods restringe ao bairro, nil quer todos.
func TestHighlightRepo_ListLiveHasTheSameRuleAsThePublicPage(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood, other := testutil.SeedUser(t, pool), newHood(t, pool), newHood(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	live := liveHighlight(t, pool, repo, owner, hood, "No ar", now.Add(-time.Hour), now.Add(time.Hour))
	elsewhere := liveHighlight(t, pool, repo, owner, other, "Outro bairro", now.Add(-time.Hour), now.Add(time.Hour))
	notYet := liveHighlight(t, pool, repo, owner, hood, "Ainda não", now.Add(time.Minute), now.Add(time.Hour))
	over := liveHighlight(t, pool, repo, owner, hood, "Acabou agora", now.Add(-time.Hour), now)
	pending := pendingPromo(t, repo, owner, hood, "Aguardando")
	ended := liveHighlight(t, pool, repo, owner, hood, "Encerrado", now.Add(-time.Hour), now.Add(time.Hour))
	_, err := pool.Exec(ctx, `UPDATE highlights SET status = 'ended', ended_at = $2 WHERE id = $1`, ended.ID, now)
	require.NoError(t, err)
	revision := pendingRevision(t, repo, live, "Revisão")
	_, err = pool.Exec(ctx, `UPDATE highlights SET status = 'approved', live_from = $2, live_until = $3 WHERE id = $1`,
		revision.ID, now.Add(-time.Hour), now.Add(time.Hour)) // mesmo aprovada, a revisão não é linha principal
	require.NoError(t, err)
	badOwner := testutil.SeedUser(t, pool)
	hidden := liveHighlight(t, pool, repo, badOwner, hood, "Dono suspenso", now.Add(-time.Hour), now.Add(time.Hour))
	_, err = pool.Exec(ctx, `UPDATE users SET suspended_at = NOW() WHERE id = $1`, badOwner)
	require.NoError(t, err)

	idsOf := func(hs []domain.Highlight) []uuid.UUID {
		out := []uuid.UUID{}
		for _, h := range hs {
			out = append(out, h.ID)
		}
		return out
	}
	got, err := repo.ListLive(ctx, now, []uuid.UUID{hood}, 5)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{live.ID}, idsOf(got))
	require.NotNil(t, got[0].NeighborhoodName, "traz o bairro")

	both, err := repo.ListLive(ctx, now, []uuid.UUID{hood, other}, 5)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{live.ID, elsewhere.ID}, idsOf(both))

	all, err := repo.ListLive(ctx, now, nil, 1000) // banco compartilhado: só confere o que é daqui
	require.NoError(t, err)
	assert.Contains(t, idsOf(all), live.ID)
	assert.Contains(t, idsOf(all), elsewhere.ID)
	for _, id := range []uuid.UUID{notYet.ID, over.ID, pending.ID, ended.ID, revision.ID, hidden.ID} {
		assert.NotContains(t, idsOf(all), id)
	}
}

// ListLive corta no limite, no banco, e sorteia entre os que estão no ar.
func TestHighlightRepo_ListLiveCapsAtLimit(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	now := time.Now().Truncate(time.Microsecond)
	for i := 0; i < 4; i++ {
		liveHighlight(t, pool, repo, owner, hood, fmt.Sprintf("No ar %d", i), now.Add(-time.Hour), now.Add(time.Hour))
	}
	ctx := context.Background()
	got, err := repo.ListLive(ctx, now, []uuid.UUID{hood}, 3)
	require.NoError(t, err)
	assert.Len(t, got, 3)
	none, err := repo.ListLive(ctx, now, []uuid.UUID{hood}, 0)
	require.NoError(t, err)
	assert.Empty(t, none)
	seen := map[uuid.UUID]bool{}
	for i := 0; i < 40; i++ {
		one, err := repo.ListLive(ctx, now, []uuid.UUID{hood}, 1)
		require.NoError(t, err)
		require.Len(t, one, 1)
		seen[one[0].ID] = true
	}
	assert.Greater(t, len(seen), 1, "o sorteio não devolve sempre o mesmo")
}
