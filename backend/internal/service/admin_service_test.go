package service_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Critério 4: a remoção gera o registro com admin, data, motivo e título do anúncio.
func TestAdminRemove_RecordsAction(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l, err := f.svc.Create(ctx, f.user(t), saleInput())
	require.NoError(t, err)
	admin := f.adminUser(t)

	require.NoError(t, f.svc.AdminRemove(ctx, admin, l.ID, "  Produto proibido "))

	page, err := f.admin.History(ctx, service.HistoryQuery{})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	got := page.Items[0]
	require.NotNil(t, got.AdminID)
	assert.Equal(t, admin, *got.AdminID)
	require.NotNil(t, got.AdminEmail)
	assert.Equal(t, admin.String()+"@x.com", *got.AdminEmail)
	require.NotNil(t, got.AdminName)
	assert.Equal(t, "Maria", *got.AdminName)
	assert.Equal(t, domain.ActionRemoveListing, got.Action)
	assert.Equal(t, domain.TargetListing, got.TargetType)
	require.NotNil(t, got.TargetID)
	assert.Equal(t, l.ID, *got.TargetID)
	assert.Equal(t, "Produto proibido", got.Reason)
	assert.Equal(t, l.Title, got.TargetLabel)
	assert.True(t, t0.Equal(got.CreatedAt), "data do relógio do service")
}

// Sem motivo, nada é removido nem registrado.
func TestAdminRemove_WithoutReasonRecordsNothing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l, _ := f.svc.Create(ctx, f.user(t), saleInput())

	var verr *service.ValidationError
	require.ErrorAs(t, f.svc.AdminRemove(ctx, f.adminUser(t), l.ID, ""), &verr)
	assert.Equal(t, "reason", verr.Field)

	_, err := f.listings.GetByID(ctx, l.ID)
	assert.NoError(t, err)
	assert.Empty(t, f.actions.All())
}

// Registro e remoção acontecem juntos: se o registro falha, o anúncio, as fotos e o dono
// (sem e-mail) ficam como estavam.
func TestAdminRemove_FailedRecordKeepsListing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)

	err = f.svc.AdminRemove(ctx, uuid.New(), l.ID, "Golpe") // admin que não existe

	require.ErrorIs(t, err, service.ErrForbidden, "admin que não existe mais: 403, não 500")
	_, err = f.listings.GetByID(ctx, l.ID)
	assert.NoError(t, err, "o anúncio continua")
	assert.Len(t, f.files.Keys(), 1, "as fotos continuam")
	assert.Empty(t, f.mailer.Sent, "o dono não é avisado")
	assert.Empty(t, f.actions.All())
}

func TestAdminRemove_MissingListingRecordsNothing(t *testing.T) {
	f := newListingFixture(t)
	err := f.svc.AdminRemove(context.Background(), f.adminUser(t), uuid.New(), "Golpe")
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Empty(t, f.actions.All())
}

// A permissão vem do banco, não do token: CheckAccount lê is_admin a cada chamada.
func TestAuthService_CheckAccountReadsAdminFromStore(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	auth := f.authFor()
	admin := f.adminUser(t)
	common := f.user(t)

	st, err := auth.CheckAccount(ctx, admin)
	require.NoError(t, err)
	assert.True(t, st.IsAdmin)

	st, err = auth.CheckAccount(ctx, common)
	require.NoError(t, err)
	assert.False(t, st.IsAdmin)

	f.users.SetAdmin(admin, false)
	st, err = auth.CheckAccount(ctx, admin)
	require.NoError(t, err)
	assert.False(t, st.IsAdmin, "rebaixado vale na hora")

	f.users.SetAdmin(common, true)
	st, err = auth.CheckAccount(ctx, common)
	require.NoError(t, err)
	assert.True(t, st.IsAdmin, "promovido vale na hora")

	_, err = auth.CheckAccount(ctx, uuid.New())
	assert.ErrorIs(t, err, service.ErrInvalidToken, "conta apagada não é admin")
}

// removeAt remove um anúncio novo pelo admin com o relógio em at e devolve o anúncio.
func (f *listingFixture) removeAt(t *testing.T, admin uuid.UUID, at time.Time) domain.Listing {
	t.Helper()
	ctx := context.Background()
	*f.clock = at
	l, err := f.svc.Create(ctx, f.user(t), saleInput())
	require.NoError(t, err)
	require.NoError(t, f.svc.AdminRemove(ctx, admin, l.ID, "motivo"))
	return l
}

func historyTargets(t *testing.T, f *listingFixture, q service.HistoryQuery) []uuid.UUID {
	t.Helper()
	page, err := f.admin.History(context.Background(), q)
	require.NoError(t, err)
	out := []uuid.UUID{}
	for _, a := range page.Items {
		out = append(out, *a.TargetID)
	}
	return out
}

// Critério 5: filtros por admin, ação e período (dias no horário de Brasília).
func TestAdminService_HistoryFilters(t *testing.T) {
	f := newListingFixture(t)
	ana, bia := f.adminUser(t), f.adminUser(t)
	// 01/08 09:00 e 01/08 23:00 em Brasília (UTC-3); 02/08 09:00.
	first := f.removeAt(t, ana, time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC))
	late := f.removeAt(t, bia, time.Date(2026, 8, 2, 2, 0, 0, 0, time.UTC))
	next := f.removeAt(t, ana, time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC))

	assert.Equal(t, []uuid.UUID{next.ID, late.ID, first.ID}, historyTargets(t, f, service.HistoryQuery{}),
		"mais novos primeiro")
	assert.Equal(t, []uuid.UUID{next.ID, first.ID}, historyTargets(t, f, service.HistoryQuery{AdminID: ana.String()}))
	assert.Equal(t, []uuid.UUID{next.ID, late.ID, first.ID},
		historyTargets(t, f, service.HistoryQuery{Action: "remove_listing"}))
	assert.Equal(t, []uuid.UUID{late.ID, first.ID},
		historyTargets(t, f, service.HistoryQuery{From: "2026-08-01", To: "2026-08-01"}),
		"23:00 de Brasília ainda é dia 01")
	assert.Equal(t, []uuid.UUID{next.ID}, historyTargets(t, f, service.HistoryQuery{From: "2026-08-02"}))
	assert.Equal(t, []uuid.UUID{first.ID},
		historyTargets(t, f, service.HistoryQuery{AdminID: ana.String(), To: "2026-08-01"}))
}

func TestAdminService_HistoryPaginates(t *testing.T) {
	f := newListingFixture(t)
	admin := f.adminUser(t)
	for i := 0; i < service.PageSize+1; i++ {
		f.removeAt(t, admin, t0.Add(time.Duration(i)*time.Minute))
	}

	p1, err := f.admin.History(context.Background(), service.HistoryQuery{Page: 1})
	require.NoError(t, err)
	assert.Len(t, p1.Items, service.PageSize)
	assert.True(t, p1.HasMore)
	assert.Equal(t, service.PageSize, p1.PageSize)

	p2, err := f.admin.History(context.Background(), service.HistoryQuery{Page: 2})
	require.NoError(t, err)
	assert.Len(t, p2.Items, 1)
	assert.False(t, p2.HasMore)

	empty, err := f.admin.History(context.Background(), service.HistoryQuery{Page: service.MaxPage + 1})
	require.NoError(t, err)
	assert.NotNil(t, empty.Items, "lista vazia, não null")
	assert.Empty(t, empty.Items)
}

func TestAdminService_HistoryInvalidFilters(t *testing.T) {
	f := newListingFixture(t)
	cases := []struct {
		name  string
		q     service.HistoryQuery
		field string
	}{
		{"admin malformado", service.HistoryQuery{AdminID: "abc"}, "admin_id"},
		{"ação desconhecida", service.HistoryQuery{Action: "apagar_tudo"}, "action"},
		{"data inicial malformada", service.HistoryQuery{From: "01/08/2026"}, "from"},
		{"data final malformada", service.HistoryQuery{To: "2026-13-01"}, "to"},
		{"período invertido", service.HistoryQuery{From: "2026-08-02", To: "2026-08-01"}, "to"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := f.admin.History(context.Background(), c.q)
			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, c.field, verr.Field)
		})
	}
}

// Critério 6: os "novos" são os criados nos últimos 7 dias, contados do relógio do service
// (o limite de 7 dias exatos entra).
func TestAdminOverview_LastSevenDaysUsesServiceClock(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := service.NewAdminService(service.AdminDeps{
		Users: f.users, Overview: memstore.NewAdminOverview(f.users, f.listings),
	})
	now := t0.Add(30 * 24 * time.Hour)
	admin.Now = func() time.Time { return now }

	edge, old := f.user(t), f.user(t)
	f.users.Edit(edge, func(u *domain.User) { u.CreatedAt = now.Add(-service.OverviewWindow) })
	f.users.Edit(old, func(u *domain.User) { u.CreatedAt = now.Add(-service.OverviewWindow - time.Second) })

	*f.clock = now.Add(-service.OverviewWindow - time.Second)
	_, err := f.svc.Create(ctx, edge, saleInput()) // antigo: fica de fora
	require.NoError(t, err)
	*f.clock = now.Add(-service.OverviewWindow)
	l, err := f.svc.Create(ctx, edge, saleInput()) // no limite: entra
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, edge, l.ID, domain.ListingSold)
	require.NoError(t, err)

	got, err := admin.Overview(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.OverviewUsers{Total: 2, Confirmed: 2, ConfirmedPercent: 100}, got.Users)
	assert.Equal(t, 1, got.Last7Days.NewUsers)
	assert.Equal(t, 1, got.Last7Days.NewListings)
	assert.Equal(t, map[domain.ListingStatus]int{
		domain.ListingActive: 1, domain.ListingPaused: 0, domain.ListingSold: 1, domain.ListingExpired: 0,
	}, got.Listings.ByStatus)
	assert.Equal(t, 1, got.NeighborhoodsWithActiveListings)
}

// O admin vê o anúncio de outro bairro sem o contato "só do bairro", como no feed, e o
// dono só com nome e e-mail.
func TestAdminList_RedactsContactLikeFeed(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userIn(t, hoodBarros)
	in := saleInput()
	in.ContactVisibility = domain.ContactNeighborhoodOnly
	l, err := f.svc.Create(ctx, owner, in)
	require.NoError(t, err)
	admin := f.adminUser(t) // Parque Cecap

	page, err := f.svc.AdminList(ctx, admin, service.AdminListingQuery{})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	got := page.Items[0]
	assert.Equal(t, l.ID, got.ID)
	assert.Nil(t, got.ContactPhone)
	assert.Nil(t, got.ContactWhatsApp)
	assert.Equal(t, domain.HiddenNeighborhoodOnly, got.ContactHiddenReason)
	assert.Equal(t, domain.ListingOwner{Name: "Maria", Email: owner.String() + "@x.com"}, got.Owner)

	feed, err := f.svc.Feed(ctx, "", "", "", 1, &admin)
	require.NoError(t, err)
	require.Len(t, feed.Items, 1)
	assert.Equal(t, feed.Items[0], got.Listing, "mesma regra de contato do feed")
}

// A lista do admin nunca traz telefone nem WhatsApp, nem de anúncio "Todos" (registered),
// que o admin com e-mail confirmado enxerga no detalhe; o motivo do redactContact fica.
func TestAdminList_NeverCarriesContact(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userIn(t, hoodBarros)
	open := saleInput()
	open.ContactVisibility = domain.ContactRegistered
	lOpen, err := f.svc.Create(ctx, owner, open)
	require.NoError(t, err)
	closed := saleInput()
	closed.Title = "Bicicleta aro 26"
	closed.ContactVisibility = domain.ContactNeighborhoodOnly
	lClosed, err := f.svc.Create(ctx, owner, closed)
	require.NoError(t, err)
	admin := f.adminUser(t) // Parque Cecap

	page, err := f.svc.AdminList(ctx, admin, service.AdminListingQuery{})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	for _, it := range page.Items {
		assert.Nil(t, it.ContactPhone)
		assert.Nil(t, it.ContactWhatsApp)
		switch it.ID {
		case lOpen.ID:
			assert.Empty(t, it.ContactHiddenReason)
		case lClosed.ID:
			assert.Equal(t, domain.HiddenNeighborhoodOnly, it.ContactHiddenReason)
		default:
			t.Fatalf("anúncio inesperado %s", it.ID)
		}
	}

	// O detalhe pedido pelo admin continua trazendo o contato do anúncio "Todos".
	detail, err := f.svc.Get(ctx, lOpen.ID, &admin)
	require.NoError(t, err)
	assert.NotNil(t, detail.ContactWhatsApp)
}

// Critérios 1 e 6: a série tem 30 dias terminando hoje em Brasília, com zero nos dias vazios,
// e um evento às 23:30 de Brasília (já o dia seguinte em UTC) conta no dia de Brasília.
func TestAdminOverview_DailySeriesBrasiliaDay(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := service.NewAdminService(service.AdminDeps{
		Users: f.users, Overview: memstore.NewAdminOverview(f.users, f.listings),
	})
	now := time.Date(2031, 5, 10, 15, 0, 0, 0, time.UTC) // 10/05 em Brasília
	admin.Now = func() time.Time { return now }

	u := f.user(t)
	f.users.Edit(u, func(x *domain.User) { x.CreatedAt = time.Date(2031, 5, 10, 2, 30, 0, 0, time.UTC) }) // 23:30 de 09/05
	*f.clock = time.Date(2031, 5, 10, 3, 0, 0, 0, time.UTC)                                               // 00:00 de 10/05
	l, err := f.svc.Create(ctx, u, saleInput())
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, u, l.ID, domain.ListingSold) // qualquer situação conta
	require.NoError(t, err)
	*f.clock = time.Date(2031, 4, 11, 2, 59, 0, 0, time.UTC) // 23:59 de 10/04: fora
	_, err = f.svc.Create(ctx, u, saleInput())
	require.NoError(t, err)

	got, err := admin.Overview(ctx)
	require.NoError(t, err)
	require.Len(t, got.Activity30Days, 30)
	assert.Equal(t, domain.OverviewDay{Date: "2031-04-11"}, got.Activity30Days[0])
	assert.Equal(t, domain.OverviewDay{Date: "2031-05-09", NewUsers: 1}, got.Activity30Days[28])
	assert.Equal(t, domain.OverviewDay{Date: "2031-05-10", NewListings: 1}, got.Activity30Days[29])
	assert.Equal(t, 2, got.Listings.Total)
}

func TestConfirmedPercent_NoUsersIsZero(t *testing.T) {
	assert.Equal(t, 0.0, domain.ConfirmedPercent(0, 0))
	assert.Equal(t, 33.3, domain.ConfirmedPercent(1, 3))
	assert.Equal(t, 100.0, domain.ConfirmedPercent(3, 3))
	assert.Equal(t, 99.9, domain.ConfirmedPercent(1999, 2000), "100 só com todas confirmadas")
	assert.Equal(t, 0.1, domain.ConfirmedPercent(1, 2001), "0 só sem nenhuma confirmada")
	assert.Equal(t, 0.0, domain.ConfirmedPercent(0, 2000))
	assert.Equal(t, 100.0, domain.ConfirmedPercent(2000, 2000))
}

// Critério 1: ranking por anúncios ativos, desempate por nome, 5 primeiros e "Outros".
func TestRankNeighborhoods_TopFiveAndOthers(t *testing.T) {
	mk := func(name string, n int) domain.OverviewRanked {
		return domain.OverviewRanked{ID: uuid.New(), Name: name, City: "X", State: "SP", ActiveListings: n}
	}
	all := []domain.OverviewRanked{mk("G", 1), mk("B", 3), mk("A", 3), mk("C", 2), mk("D", 2), mk("E", 1), mk("F", 1), mk("Z", 0)}
	r := domain.RankNeighborhoods(all, 14) // 13 em bairros + 1 sem bairro
	names := []string{}
	for _, n := range r.Items {
		names = append(names, n.Name)
	}
	assert.Equal(t, []string{"A", "B", "C", "D", "E"}, names)
	assert.Equal(t, 14-3-3-2-2-1, r.Others)

	empty := domain.RankNeighborhoods(nil, 0)
	assert.NotNil(t, empty.Items)
	assert.Equal(t, 0, empty.Others)
}
