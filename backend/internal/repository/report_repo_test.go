package repository_test

import (
	"context"
	"errors"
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

func newReport(listing, reporter uuid.UUID, reason domain.ReportReason, at time.Time) domain.Report {
	return domain.Report{
		ID: uuid.New(), ListingID: &listing, ReporterID: reporter, Reason: reason,
		Status: domain.ReportOpen, CreatedAt: at,
	}
}

func seedListing(t *testing.T, pool *pgxpool.Pool, title string) domain.Listing {
	t.Helper()
	l := testutil.NewListing(testutil.SeedUser(t, pool), title)
	require.NoError(t, repository.NewListingRepo(pool).Create(context.Background(), l))
	return l
}

// groupOf acha o grupo do anúncio na fila inteira (o banco de teste é compartilhado).
func groupOf(t *testing.T, repo *repository.ReportRepo, id uuid.UUID) (domain.ReportGroup, int, bool) {
	t.Helper()
	groups, err := repo.OpenGroups(context.Background(), 0, 0)
	require.NoError(t, err)
	for i, g := range groups {
		if g.Listing.ID == id {
			return g, i, true
		}
	}
	return domain.ReportGroup{}, -1, false
}

// A denúncia é gravada com o título como retrato e aparece na fila com o dono e quem
// denunciou (nome e e-mail).
func TestReportRepo_CreateAndOpenGroup(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	l := seedListing(t, pool, "Celular novo lacrado")
	reporter := testutil.SeedUser(t, pool)
	at := time.Now().Truncate(time.Microsecond)
	r := newReport(l.ID, reporter, domain.ReasonOther, at)
	r.Details = "preço bom demais"

	require.NoError(t, repo.Create(ctx, r))

	g, _, ok := groupOf(t, repo, l.ID)
	require.True(t, ok)
	assert.Equal(t, "Celular novo lacrado", g.Listing.Title)
	assert.Equal(t, domain.ListingActive, g.Listing.Status)
	assert.Equal(t, domain.ReportPerson{ID: l.UserID, Name: "Usuário Teste", Email: "test_" + l.UserID.String() + "@test.com"}, g.Listing.Owner)
	assert.Equal(t, 1, g.Count)
	assert.Equal(t, map[domain.ReportReason]int{domain.ReasonOther: 1}, g.ByReason)
	assert.True(t, at.Equal(g.OldestAt))
	require.Len(t, g.Reports, 1)
	assert.Equal(t, r.ID, g.Reports[0].ID)
	assert.Equal(t, "preço bom demais", g.Reports[0].Details)
	assert.Equal(t, reporter, g.Reports[0].Reporter.ID)
	assert.Equal(t, "test_"+reporter.String()+"@test.com", g.Reports[0].Reporter.Email)

	assert.ErrorIs(t, repo.Create(ctx, newReport(uuid.New(), reporter, domain.ReasonScam, at)), repository.ErrNotFound)
}

// Cuidado da #72: duas denúncias da mesma pessoa no mesmo anúncio ao mesmo tempo gravam
// uma só; a outra é ErrDuplicate (o índice único parcial).
func TestReportRepo_ConcurrentDuplicatesKeepOne(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	l := seedListing(t, pool, "Tênis usado")
	reporter := testutil.SeedUser(t, pool)

	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = repo.Create(ctx, newReport(l.ID, reporter, domain.ReasonScam, time.Now()))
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
		assert.ErrorIs(t, err, repository.ErrDuplicate)
	}
	assert.Equal(t, 1, ok)
	var count int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT count(*) FROM listing_reports WHERE listing_id = $1`, l.ID).Scan(&count))
	assert.Equal(t, 1, count)
}

// A fila ordena por contagem e, no empate, pela denúncia mais antiga.
func TestReportRepo_OpenGroupsOrder(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	base := time.Now().Truncate(time.Microsecond)
	older, newer, many := seedListing(t, pool, "A"), seedListing(t, pool, "B"), seedListing(t, pool, "C")
	report := func(l domain.Listing, reason domain.ReportReason, at time.Time) {
		require.NoError(t, repo.Create(ctx, newReport(l.ID, testutil.SeedUser(t, pool), reason, at)))
	}
	report(newer, domain.ReasonScam, base.Add(time.Hour))
	report(newer, domain.ReasonScam, base.Add(2*time.Hour))
	report(older, domain.ReasonSpam, base.Add(3*time.Hour))
	report(older, domain.ReasonScam, base)
	for i := range 3 {
		report(many, domain.ReasonOffensive, base.Add(time.Duration(10+i)*time.Hour))
	}

	gMany, iMany, _ := groupOf(t, repo, many.ID)
	gOld, iOld, _ := groupOf(t, repo, older.ID)
	gNew, iNew, _ := groupOf(t, repo, newer.ID)
	assert.Less(t, iMany, iOld, "mais denúncias primeiro")
	assert.Less(t, iOld, iNew, "no empate, a de denúncia mais antiga")
	assert.Equal(t, 3, gMany.Count)
	assert.Equal(t, map[domain.ReportReason]int{domain.ReasonScam: 1, domain.ReasonSpam: 1}, gOld.ByReason)
	assert.True(t, base.Equal(gOld.OldestAt))
	require.Len(t, gOld.Reports, 2)
	assert.Equal(t, domain.ReasonScam, gOld.Reports[0].Reason, "da mais antiga para a mais nova")
	assert.Equal(t, 2, gNew.Count)

	// Paginação por grupo: limit 1 traz um grupo inteiro.
	first, err := repo.OpenGroups(ctx, 1, iMany)
	require.NoError(t, err)
	require.Len(t, first, 1)
	assert.Equal(t, many.ID, first[0].Listing.ID)
	assert.Len(t, first[0].Reports, 3)
}

// Arquivar resolve as abertas do anúncio como improcedentes e grava o histórico juntos;
// sem abertas é ErrNotFound; admin que não existe é ErrInvalidReference e nada muda.
func TestReportRepo_ArchiveOpen(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	actions := repository.NewAdminActionRepo(pool)
	ctx := context.Background()
	title := "Geladeira " + uuid.NewString() // o banco de teste é compartilhado
	l := seedListing(t, pool, title)
	reporter := testutil.SeedUser(t, pool)
	require.NoError(t, repo.Create(ctx, newReport(l.ID, reporter, domain.ReasonScam, time.Now())))
	require.NoError(t, repo.Create(ctx, newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonSpam, time.Now())))
	admin := testutil.SeedUser(t, pool)
	at := time.Now().Truncate(time.Microsecond)
	archive := func(adminID uuid.UUID) domain.AdminAction {
		return domain.AdminAction{
			ID: uuid.New(), AdminID: &adminID, Action: domain.ActionArchiveReports,
			TargetType: domain.TargetListing, TargetID: &l.ID, Reason: "Sem problema", CreatedAt: at,
		}
	}

	assert.ErrorIs(t, repo.ArchiveOpen(ctx, archive(uuid.New())), repository.ErrInvalidReference)
	_, _, ok := groupOf(t, repo, l.ID)
	assert.True(t, ok, "sem o admin, nada muda")

	require.NoError(t, repo.ArchiveOpen(ctx, archive(admin)))

	_, _, ok = groupOf(t, repo, l.ID)
	assert.False(t, ok)
	got, err := actions.List(ctx, repository.AdminActionFilter{AdminID: &admin})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.ActionArchiveReports, got[0].Action)
	assert.Equal(t, domain.TargetListing, got[0].TargetType)
	assert.Equal(t, "Sem problema", got[0].Reason)
	assert.Equal(t, title, got[0].TargetLabel)
	require.NotNil(t, got[0].TargetID)
	assert.Equal(t, l.ID, *got[0].TargetID)

	resolved := resolvedOf(t, repo, domain.ReportDismissed, l.Title)
	require.Len(t, resolved, 2)
	for _, r := range resolved {
		assert.Equal(t, domain.ReportDismissed, r.Status)
		assert.Equal(t, "Sem problema", r.ResolutionNote)
		assert.True(t, at.Equal(r.ResolvedAt))
		require.NotNil(t, r.ResolvedBy)
		assert.Equal(t, admin, r.ResolvedBy.ID)
		require.NotNil(t, r.ListingID)
	}

	assert.ErrorIs(t, repo.ArchiveOpen(ctx, archive(admin)), repository.ErrNotFound, "já não há abertas")
	assert.Equal(t, 1, countActions(t, pool, admin))
	// Depois de arquivada, a mesma pessoa pode denunciar de novo.
	assert.NoError(t, repo.Create(ctx, newReport(l.ID, reporter, domain.ReasonScam, time.Now())))
}

// resolvedOf filtra as resolvidas pelo título (o banco de teste é compartilhado).
func resolvedOf(t *testing.T, repo *repository.ReportRepo, status domain.ReportStatus, title string) []domain.ResolvedReport {
	t.Helper()
	all, err := repo.Resolved(context.Background(), status, 0, 0)
	require.NoError(t, err)
	var out []domain.ResolvedReport
	for _, r := range all {
		if r.ListingTitle == title {
			out = append(out, r)
		}
	}
	return out
}

// Remover pelo admin resolve as abertas como procedentes antes de apagar: elas ficam, sem
// o vínculo, com o título como retrato. Se a remoção falha, continuam abertas.
func TestListingRepo_RemoveByAdmin_UpholdsReports(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	title := "Removido " + uuid.NewString()
	l := seedListing(t, pool, title)
	require.NoError(t, repo.Create(ctx, newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonScam, time.Now())))
	admin := testutil.SeedUser(t, pool)
	at := time.Now().Truncate(time.Microsecond)

	require.ErrorIs(t, listings.RemoveByAdmin(ctx, removal(uuid.New(), l.ID, "Golpe", at)), repository.ErrInvalidReference)
	_, _, ok := groupOf(t, repo, l.ID)
	require.True(t, ok, "a remoção falhou: a denúncia continua aberta")

	require.NoError(t, listings.RemoveByAdmin(ctx, removal(admin, l.ID, "Golpe", at)))

	_, _, ok = groupOf(t, repo, l.ID)
	assert.False(t, ok)
	resolved := resolvedOf(t, repo, domain.ReportUpheld, title)
	require.Len(t, resolved, 1)
	r := resolved[0]
	assert.Nil(t, r.ListingID, "o anúncio foi apagado")
	assert.Equal(t, "Golpe", r.ResolutionNote)
	assert.True(t, at.Equal(r.ResolvedAt))
	require.NotNil(t, r.ResolvedBy)
	assert.Equal(t, admin, r.ResolvedBy.ID)
	assert.Empty(t, resolvedOf(t, repo, domain.ReportDismissed, title))
}

// As resolvidas vêm das resolvidas mais recentemente; quem resolveu some (nil) quando a
// conta do admin é apagada; a denúncia some com a conta de quem denunciou (regra 7.2).
func TestReportRepo_ResolvedAndAccountDeletion(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	title := "Resolvidas " + uuid.NewString()
	a, b := seedListing(t, pool, title), seedListing(t, pool, title)
	reporterA, reporterB := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
	require.NoError(t, repo.Create(ctx, newReport(a.ID, reporterA, domain.ReasonScam, time.Now())))
	require.NoError(t, repo.Create(ctx, newReport(b.ID, reporterB, domain.ReasonScam, time.Now())))
	admin := testutil.SeedUser(t, pool)
	at := time.Now().Truncate(time.Microsecond)
	arch := func(l uuid.UUID, when time.Time) {
		require.NoError(t, repo.ArchiveOpen(ctx, domain.AdminAction{
			ID: uuid.New(), AdminID: &admin, Action: domain.ActionArchiveReports,
			TargetType: domain.TargetListing, TargetID: &l, CreatedAt: when,
		}))
	}
	arch(a.ID, at)
	arch(b.ID, at.Add(time.Minute))

	got := resolvedOf(t, repo, "", title)
	require.Len(t, got, 2)
	assert.Equal(t, reporterB, got[0].Reporter.ID, "a resolvida mais recente primeiro")

	_, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, admin)
	require.NoError(t, err)
	got = resolvedOf(t, repo, "", title)
	require.Len(t, got, 2)
	assert.Nil(t, got[0].ResolvedBy, "a conta do admin foi apagada; a resolução fica")

	_, err = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, reporterA)
	require.NoError(t, err)
	got = resolvedOf(t, repo, "", title)
	require.Len(t, got, 1)
	assert.Equal(t, reporterB, got[0].Reporter.ID)
}

// O contador só vê as abertas: denunciar soma, arquivar tira.
func TestReportRepo_CountOpen(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	overview := repository.NewAdminOverviewRepo(pool)
	ctx := context.Background()
	before, err := repo.CountOpen(ctx)
	require.NoError(t, err)
	l := seedListing(t, pool, "Contador")
	require.NoError(t, repo.Create(ctx, newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonScam, time.Now())))
	require.NoError(t, repo.Create(ctx, newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonScam, time.Now())))

	after, err := repo.CountOpen(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, after-before)
	o, err := overview.Overview(ctx, time.Now(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, after, o.Reports.Open, "a visão geral conta igual ao menu")

	admin := testutil.SeedUser(t, pool)
	require.NoError(t, repo.ArchiveOpen(ctx, domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: domain.ActionArchiveReports,
		TargetType: domain.TargetListing, TargetID: &l.ID, CreatedAt: time.Now(),
	}))
	final, err := repo.CountOpen(ctx)
	require.NoError(t, err)
	assert.Equal(t, before, final)
}

// A CHECK do banco recusa motivo desconhecido e texto acima de 500 caracteres, mesmo se o
// service deixasse passar.
func TestReportRepo_ChecksMirrorService(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	l := seedListing(t, pool, "Checks")
	bad := newReport(l.ID, testutil.SeedUser(t, pool), "feio", time.Now())
	assert.Error(t, repo.Create(ctx, bad))
	long := newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonOther, time.Now())
	long.Details = strings.Repeat("é", 501)
	err := repo.Create(ctx, long)
	assert.Error(t, err)
	assert.False(t, errors.Is(err, repository.ErrDuplicate))
}

// O dono apagar o anúncio não apaga denúncia: a aberta sai da fila e do contador como
// apagado_pelo_dono, e todas ficam soltas do anúncio, com o título e o dono como retrato.
func TestReportRepo_OwnerDeletionKeepsHistory(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	before, err := repo.CountOpen(ctx)
	require.NoError(t, err)
	l := seedListing(t, pool, "Apagado pelo dono")
	open := newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonScam, time.Now())
	resolved := newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonSpam, time.Now())
	require.NoError(t, repo.Create(ctx, open))
	require.NoError(t, repo.Create(ctx, resolved))
	_, err = pool.Exec(ctx, `UPDATE listing_reports SET status = 'improcedente', resolved_at = NOW() WHERE id = $1`, resolved.ID)
	require.NoError(t, err)

	require.NoError(t, repository.NewListingRepo(pool).Delete(ctx, l.ID))

	after, err := repo.CountOpen(ctx)
	require.NoError(t, err)
	assert.Equal(t, before, after, "a aberta saiu do contador")
	got, err := repo.Resolved(ctx, domain.ReportOwnerDeleted, 0, 0)
	require.NoError(t, err)
	var mine *domain.ResolvedReport
	for i := range got {
		if got[i].ID == open.ID {
			mine = &got[i]
		}
	}
	require.NotNil(t, mine, "a aberta ficou no histórico")
	assert.Nil(t, mine.ListingID)
	assert.Equal(t, "Apagado pelo dono", mine.ListingTitle)
	assert.Nil(t, mine.ResolvedBy, "ninguém do admin resolveu")
	require.NotNil(t, mine.ListingOwner)
	assert.Equal(t, l.UserID, mine.ListingOwner.ID)
	// A resolvida antes continua como estava, solta do anúncio.
	var listingID *uuid.UUID
	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT listing_id, status FROM listing_reports WHERE id = $1`, resolved.ID).Scan(&listingID, &status))
	assert.Nil(t, listingID)
	assert.Equal(t, "improcedente", status)
}

// Uma denúncia gravada enquanto o dono apaga o anúncio não fica aberta sem anúncio: o
// Delete espera a transação dela terminar e a resolve como apagado_pelo_dono.
func TestReportRepo_OwnerDeletionWaitsForConcurrentReport(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	l := seedListing(t, pool, "Apagado durante a denúncia")
	rep := newReport(l.ID, testutil.SeedUser(t, pool), domain.ReasonScam, time.Now())

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx) //nolint:errcheck
	_, err = tx.Exec(ctx, `
		INSERT INTO listing_reports (id, listing_id, listing_title, reporter_id, reason, status, created_at)
		VALUES ($1, $2, 'x', $3, 'golpe', 'open', NOW())`, rep.ID, l.ID, rep.ReporterID)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- repository.NewListingRepo(pool).Delete(ctx, l.ID) }()
	select {
	case err := <-done:
		t.Fatalf("Delete não esperou a denúncia em andamento: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, tx.Commit(ctx))
	require.NoError(t, <-done)

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM listing_reports WHERE id = $1`, rep.ID).Scan(&status))
	assert.Equal(t, "apagado_pelo_dono", status, "a denúncia aberta ficou sem anúncio")
}

// A fila traz só a URL da primeira foto do anúncio (vazia sem foto), nunca contato.
func TestReportRepo_OpenGroupPhoto(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	ctx := context.Background()
	at := time.Now().Truncate(time.Microsecond)
	with := testutil.NewListing(testutil.SeedUser(t, pool), "Com foto")
	with.Photos = []string{"http://x/a.jpg", "http://x/b.jpg"}
	require.NoError(t, repository.NewListingRepo(pool).Create(ctx, with))
	without := seedListing(t, pool, "Sem foto")
	require.NoError(t, repo.Create(ctx, newReport(with.ID, testutil.SeedUser(t, pool), domain.ReasonSpam, at)))
	require.NoError(t, repo.Create(ctx, newReport(without.ID, testutil.SeedUser(t, pool), domain.ReasonSpam, at)))

	g, _, ok := groupOf(t, repo, with.ID)
	require.True(t, ok)
	assert.Equal(t, "http://x/a.jpg", g.Listing.Photo)
	g, _, ok = groupOf(t, repo, without.ID)
	require.True(t, ok)
	assert.Equal(t, "", g.Listing.Photo)
}

// MadeBy traz só as da pessoa (inclusive de anúncio apagado); UpheldAgainst traz só as
// procedentes sobre anúncios do dono, e o tipo não tem quem denunciou nem detalhes.
func TestReportRepo_MadeByAndUpheldAgainst(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewReportRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	upheld := seedListing(t, pool, "Procedente "+uuid.NewString())
	kept := seedListing(t, pool, "Aberto "+uuid.NewString())
	dismissed := seedListing(t, pool, "Improcedente "+uuid.NewString())
	deleted := seedListing(t, pool, "Apagado "+uuid.NewString())
	me, other := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)
	at := time.Now().Truncate(time.Microsecond)
	for _, r := range []domain.Report{
		newReport(upheld.ID, me, domain.ReasonScam, at),
		newReport(kept.ID, me, domain.ReasonSpam, at),
		newReport(dismissed.ID, me, domain.ReasonSpam, at),
		newReport(deleted.ID, me, domain.ReasonSpam, at),
		newReport(upheld.ID, other, domain.ReasonOffensive, at),
	} {
		r.Details = "detalhes " + r.ID.String()
		require.NoError(t, repo.Create(ctx, r))
	}
	admin := testutil.SeedUser(t, pool)
	require.NoError(t, listings.RemoveByAdmin(ctx, removal(admin, upheld.ID, "Golpe", at)))
	require.NoError(t, repo.ArchiveOpen(ctx, domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: domain.ActionArchiveReports,
		TargetType: domain.TargetListing, TargetID: &dismissed.ID, Reason: "Sem problema", CreatedAt: at,
	}))
	require.NoError(t, listings.Delete(ctx, deleted.ID))

	made, err := repo.MadeBy(ctx, me, 0, 0)
	require.NoError(t, err)
	require.Len(t, made, 4)
	for _, m := range made {
		assert.Contains(t, m.Details, "detalhes ")
		switch m.ListingTitle {
		case upheld.Title:
			assert.Nil(t, m.ListingID, "anúncio apagado continua na lista")
			assert.Equal(t, domain.ReportUpheld, m.Status)
			require.NotNil(t, m.ResolvedAt)
		case dismissed.Title:
			assert.Equal(t, domain.ReportDismissed, m.Status)
			require.NotNil(t, m.ResolvedAt)
		case deleted.Title:
			assert.Nil(t, m.ListingID)
			assert.Equal(t, domain.ReportOwnerDeleted, m.Status)
			require.NotNil(t, m.ResolvedAt)
		default:
			assert.Equal(t, domain.ReportOpen, m.Status)
			assert.Nil(t, m.ResolvedAt)
		}
	}
	none, err := repo.MadeBy(ctx, uuid.New(), 0, 0)
	require.NoError(t, err)
	assert.Empty(t, none)

	got, err := repo.UpheldAgainst(ctx, upheld.UserID, 0, 0)
	require.NoError(t, err)
	require.Len(t, got, 2, "as duas procedentes sobre o anúncio removido")
	assert.Equal(t, domain.ReportUpheld, got[0].Result)
	assert.Equal(t, upheld.Title, got[0].ListingTitle)
	none2, err := repo.UpheldAgainst(ctx, kept.UserID, 0, 0)
	require.NoError(t, err)
	assert.Empty(t, none2, "a aberta não aparece para o dono")
	for _, l := range []domain.Listing{dismissed, deleted} {
		fora, err := repo.UpheldAgainst(ctx, l.UserID, 0, 0)
		require.NoError(t, err)
		assert.Empty(t, fora, "improcedente e apagado_pelo_dono não aparecem para o dono")
	}
	none3, err := repo.UpheldAgainst(ctx, me, 0, 0)
	require.NoError(t, err)
	assert.Empty(t, none3)
}
