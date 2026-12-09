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

// O banco de teste é compartilhado e não é limpo entre testes, então o teste compara a
// visão geral antes e depois de inserir os próprios dados (os testes do pacote não rodam
// em paralelo).
func TestAdminOverviewRepo_Counts(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewAdminOverviewRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	since := now.Add(-7 * 24 * time.Hour)

	before, err := repo.Overview(ctx, since, now)
	require.NoError(t, err)
	for _, s := range []domain.ListingStatus{domain.ListingActive, domain.ListingPaused, domain.ListingSold, domain.ListingExpired} {
		assert.Contains(t, before.Listings.ByStatus, s, "toda situação aparece, mesmo com 0")
	}

	// Usuários: um novo e confirmado, um novo sem confirmar e um antigo (8 dias) confirmado.
	confirmedNew := testutil.SeedUser(t, pool)
	testutil.SeedUser(t, pool)
	old := testutil.SeedUser(t, pool)
	_, err = pool.Exec(ctx, `UPDATE users SET email_confirmed_at = $2 WHERE id = $1`, confirmedNew, now)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE users SET created_at = $2, email_confirmed_at = $2 WHERE id = $1`,
		old, now.Add(-8*24*time.Hour))
	require.NoError(t, err)

	// Anúncios: dois ativos no mesmo bairro, um pausado em outro bairro, um vendido antigo
	// (8 dias) num terceiro e um expirado sem bairro.
	hood, pausedHood, soldHood := newHood(t, pool), newHood(t, pool), newHood(t, pool)
	mk := func(h *uuid.UUID, status domain.ListingStatus, created time.Time) {
		l := testutil.NewListing(confirmedNew, "Anúncio da visão geral")
		l.NeighborhoodID, l.Status, l.CreatedAt = h, status, created
		require.NoError(t, listings.Create(ctx, l))
	}
	mk(&hood, domain.ListingActive, now)
	mk(&hood, domain.ListingActive, now)
	mk(&pausedHood, domain.ListingPaused, now)
	mk(&soldHood, domain.ListingSold, now.Add(-8*24*time.Hour))
	mk(nil, domain.ListingExpired, now)

	after, err := repo.Overview(ctx, since, now)
	require.NoError(t, err)

	assert.Equal(t, 3, after.Users.Total-before.Users.Total)
	assert.Equal(t, 2, after.Users.Confirmed-before.Users.Confirmed)
	assert.Equal(t, 2, after.Last7Days.NewUsers-before.Last7Days.NewUsers, "o de 8 dias não conta")
	assert.Equal(t, 2, after.Listings.ByStatus[domain.ListingActive]-before.Listings.ByStatus[domain.ListingActive])
	assert.Equal(t, 1, after.Listings.ByStatus[domain.ListingPaused]-before.Listings.ByStatus[domain.ListingPaused])
	assert.Equal(t, 1, after.Listings.ByStatus[domain.ListingSold]-before.Listings.ByStatus[domain.ListingSold])
	assert.Equal(t, 1, after.Listings.ByStatus[domain.ListingExpired]-before.Listings.ByStatus[domain.ListingExpired])
	assert.Equal(t, 4, after.Last7Days.NewListings-before.Last7Days.NewListings, "o vendido de 8 dias não conta")
	assert.Equal(t, 1, after.NeighborhoodsWithActiveListings-before.NeighborhoodsWithActiveListings,
		"só o bairro com anúncio ativo, contado uma vez")
}

// Critério 1 e 6 da história: 30 dias terminando hoje em Brasília, com a virada do dia
// (23:30 de Brasília já é o dia seguinte em UTC). O banco é compartilhado, então o teste
// usa um mês futuro e compara antes e depois.
func TestAdminOverviewRepo_DailySeriesBrasiliaDay(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewAdminOverviewRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	now := time.Date(2031, 5, 10, 15, 0, 0, 0, time.UTC) // 12:00 de 10/05 em Brasília
	since := now.Add(-7 * 24 * time.Hour)

	before, err := repo.Overview(ctx, since, now)
	require.NoError(t, err)
	require.Len(t, before.Activity30Days, 30)
	assert.Equal(t, "2031-04-11", before.Activity30Days[0].Date)
	assert.Equal(t, "2031-05-10", before.Activity30Days[29].Date, "termina hoje, em Brasília")

	owner := testutil.SeedUser(t, pool)
	at := func(day, hour, min int, month time.Month) time.Time {
		return time.Date(2031, month, day, hour, min, 0, 0, time.UTC)
	}
	// Criados em UTC: 02:30 de 10/05 é 23:30 de 09/05 em Brasília; 03:00 já é 10/05.
	times := []time.Time{
		at(10, 2, 30, time.May), at(10, 3, 0, time.May), at(10, 14, 59, time.May),
		at(11, 2, 59, time.April), // 23:59 de 10/04: fora da janela
		at(11, 3, 0, time.April),  // 00:00 de 11/04: primeiro dia
		at(11, 4, 0, time.May),    // amanhã: fora
	}
	for _, c := range times {
		id := testutil.SeedUser(t, pool)
		_, err := pool.Exec(ctx, `UPDATE users SET created_at = $2 WHERE id = $1`, id, c)
		require.NoError(t, err)
		l := testutil.NewListing(owner, "Anúncio da série")
		l.CreatedAt = c
		l.Status = domain.ListingPaused // qualquer situação conta
		require.NoError(t, listings.Create(ctx, l))
	}

	after, err := repo.Overview(ctx, since, now)
	require.NoError(t, err)
	require.Len(t, after.Activity30Days, 30)
	delta := map[string][2]int{}
	for i, d := range after.Activity30Days {
		assert.Equal(t, before.Activity30Days[i].Date, d.Date)
		delta[d.Date] = [2]int{d.NewListings - before.Activity30Days[i].NewListings, d.NewUsers - before.Activity30Days[i].NewUsers}
	}
	assert.Equal(t, [2]int{1, 1}, delta["2031-05-09"], "23:30 de Brasília conta no dia de Brasília")
	assert.Equal(t, [2]int{2, 2}, delta["2031-05-10"])
	assert.Equal(t, [2]int{1, 1}, delta["2031-04-11"])
	assert.Equal(t, [2]int{0, 0}, delta["2031-05-08"], "dia sem atividade fica com 0")
}

// Critério 3: os números batem com o que as listas do admin mostram, e o ranking soma os
// anúncios ativos.
func TestAdminOverviewRepo_PendingAndRanking(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewAdminOverviewRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	now := time.Now()

	before, err := repo.Overview(ctx, now.Add(-7*24*time.Hour), now)
	require.NoError(t, err)

	// Todas as contas do teste nascem sem confirmar; a suspensa não entra (a lista nao_confirmado a exclui).
	testutil.SeedUser(t, pool)
	susp := testutil.SeedUser(t, pool)
	_, err = pool.Exec(ctx, `UPDATE users SET suspended_at = now() WHERE id = $1`, susp)
	require.NoError(t, err)

	owner := testutil.SeedUser(t, pool)
	hood := newHood(t, pool)
	var first uuid.UUID
	for i := 0; i < 2; i++ {
		l := testutil.NewListing(owner, "Com denúncia")
		l.NeighborhoodID = &hood
		require.NoError(t, listings.Create(ctx, l))
		first = l.ID
	}
	// Duas denúncias abertas no mesmo anúncio: 2 denúncias, 1 linha da fila.
	for i := 0; i < 2; i++ {
		rep := testutil.SeedUser(t, pool)
		_, err = pool.Exec(ctx, `INSERT INTO listing_reports (id, listing_id, reporter_id, listing_owner_id, listing_title, reason)
			VALUES (gen_random_uuid(), $1, $2, $3, 'Com denúncia', 'spam')`, first, rep, owner)
		require.NoError(t, err)
	}

	after, err := repo.Overview(ctx, now.Add(-7*24*time.Hour), now)
	require.NoError(t, err)
	assert.Equal(t, 4, after.Pending.UnconfirmedAccounts-before.Pending.UnconfirmedAccounts,
		"5 contas novas sem confirmar, mas a suspensa fica de fora")
	assert.Equal(t, 2, after.Pending.OpenReports-before.Pending.OpenReports)
	assert.Equal(t, 1, after.Pending.ListingsWithOpenReports-before.Pending.ListingsWithOpenReports)

	assert.Equal(t, after.Listings.ByStatus[domain.ListingActive]+after.Listings.ByStatus[domain.ListingPaused]+
		after.Listings.ByStatus[domain.ListingSold]+after.Listings.ByStatus[domain.ListingExpired], after.Listings.Total)
	r := after.TopNeighborhoods
	assert.LessOrEqual(t, len(r.Items), 5)
	sum := r.Others
	for i, n := range r.Items {
		sum += n.ActiveListings
		if i > 0 {
			assert.GreaterOrEqual(t, r.Items[i-1].ActiveListings, n.ActiveListings)
		}
	}
	assert.Equal(t, after.Listings.ByStatus[domain.ListingActive], sum, "ranking e Outros cobrem os ativos")
}

// O corte em 5 acontece no SQL, com a ordem de domain.RankNeighborhoods: empate de
// anúncios decidido pelo nome, com mais de 5 bairros empatados. O banco é compartilhado,
// então o resultado é comparado com a ordem do domínio sobre todos os bairros.
func TestAdminOverviewRepo_RankingLimitAndTieBreak(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewAdminOverviewRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	now := time.Now()
	owner := testutil.SeedUser(t, pool)

	// 7 bairros empatados com 40 anúncios ativos cada; nomes fora de ordem de inserção.
	names := []string{"Zeta", "alfa", "Gama", "Beta", "Épsilon", "Delta", "Capa"}
	const each = 40
	for _, name := range names {
		var id uuid.UUID
		require.NoError(t, pool.QueryRow(ctx, `INSERT INTO neighborhoods (id, name, city, state)
			VALUES (gen_random_uuid(), $1, 'Cidade Ranking', 'SP') RETURNING id`, name+" "+uuid.NewString()[:8]).Scan(&id))
		for i := 0; i < each; i++ {
			l := testutil.NewListing(owner, "Ranking")
			l.NeighborhoodID = &id
			require.NoError(t, listings.Create(ctx, l))
		}
	}

	o, err := repo.Overview(ctx, now.Add(-7*24*time.Hour), now)
	require.NoError(t, err)
	require.Len(t, o.TopNeighborhoods.Items, domain.OverviewTopSize)
	rows, err := pool.Query(ctx, `SELECT n.id, n.name, n.city, n.state, n.kind, count(*)
		FROM listings l JOIN neighborhoods n ON n.id = l.neighborhood_id WHERE l.status = 'active' GROUP BY n.id`)
	require.NoError(t, err)
	defer rows.Close()
	var all []domain.OverviewRanked
	for rows.Next() {
		var n domain.OverviewRanked
		require.NoError(t, rows.Scan(&n.ID, &n.Name, &n.City, &n.State, &n.Kind, &n.ActiveListings))
		all = append(all, n)
	}
	want := domain.RankNeighborhoods(all, o.Listings.ByStatus[domain.ListingActive])
	assert.Equal(t, want, o.TopNeighborhoods, "mesma ordem e mesmo corte do domínio")
}
