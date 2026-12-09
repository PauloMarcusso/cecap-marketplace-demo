package service_test

import (
	"context"
	"encoding/json"
	"strings"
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

// reported cria um anúncio de um dono novo e devolve o anúncio.
func (f *listingFixture) reported(t *testing.T) domain.Listing {
	t.Helper()
	l, err := f.svc.Create(context.Background(), f.user(t), saleInput())
	require.NoError(t, err)
	return l
}

func reportIn(reason domain.ReportReason, details string) service.ReportInput {
	return service.ReportInput{Reason: reason, Details: details}
}

func openGroups(t *testing.T, f *listingFixture) []domain.ReportGroup {
	t.Helper()
	page, err := f.report.OpenQueue(context.Background(), 1)
	require.NoError(t, err)
	return page.Items
}

// Critério 1: conta sem e-mail confirmado não denuncia (lido do banco) e o dono não
// denuncia o próprio anúncio.
func TestReport_WhoCannotReport(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)

	err := f.report.Report(ctx, f.unconfirmedIn(t, hoodCecap), l.ID, reportIn(domain.ReasonScam, "detalhes"))
	assert.ErrorIs(t, err, service.ErrReportNeedsConfirmedEmail)
	assert.Equal(t, "Confirme seu e-mail para denunciar", err.Error())

	err = f.report.Report(ctx, l.UserID, l.ID, reportIn(domain.ReasonScam, "detalhes"))
	assert.ErrorIs(t, err, service.ErrReportOwnListing)

	err = f.report.Report(ctx, f.user(t), uuid.New(), reportIn(domain.ReasonScam, "detalhes"))
	assert.ErrorIs(t, err, repository.ErrNotFound, "anúncio que não existe")

	assert.Empty(t, openGroups(t, f))
}

// Anúncio fora do ar só é visível para o dono (como o GET): para os outros, 404.
func TestReport_InactiveListingIsNotFound(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	_, err := f.svc.SetStatus(ctx, l.UserID, l.ID, domain.ListingPaused)
	require.NoError(t, err)

	err = f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonScam, "detalhes"))
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// Critério 2: motivo válido registra; motivo inválido, "outro" sem texto e texto acima de
// 500 caracteres são recusados com o campo.
func TestReport_Validation(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	cases := []struct {
		name  string
		in    service.ReportInput
		field string
	}{
		{"motivo vazio", reportIn("", "x"), "reason"},
		{"motivo desconhecido", reportIn("feio", ""), "reason"},
		{"outro sem texto", reportIn(domain.ReasonOther, "   "), "details"},
		{"golpe sem texto", reportIn(domain.ReasonScam, ""), "details"},
		{"spam só espaços", reportIn(domain.ReasonSpam, "  \t "), "details"},
		{"texto longo", reportIn(domain.ReasonScam, strings.Repeat("a", 501)), "details"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var verr *service.ValidationError
			require.ErrorAs(t, f.report.Report(ctx, f.user(t), l.ID, c.in), &verr)
			assert.Equal(t, c.field, verr.Field)
		})
	}
	assert.Empty(t, openGroups(t, f))

	// 500 caracteres acentuados passam: conta caracteres, não bytes.
	require.NoError(t, f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonOther, strings.Repeat("é", 500))))
}

// Critério 2: a denúncia é gravada com motivo, texto (sem espaços nas pontas), quem
// denunciou e a data do relógio; ninguém é avisado.
func TestReport_Records(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	reporter := f.user(t)

	require.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonOther, "  vende animal silvestre ")))

	groups := openGroups(t, f)
	require.Len(t, groups, 1)
	g := groups[0]
	assert.Equal(t, l.ID, g.Listing.ID)
	assert.Equal(t, l.Title, g.Listing.Title)
	assert.Equal(t, domain.ListingActive, g.Listing.Status)
	assert.Equal(t, domain.ReportPerson{ID: l.UserID, Name: "Maria", Email: l.UserID.String() + "@x.com"}, g.Listing.Owner)
	assert.Equal(t, 1, g.Count)
	assert.Equal(t, map[domain.ReportReason]int{domain.ReasonOther: 1}, g.ByReason)
	require.Len(t, g.Reports, 1)
	r := g.Reports[0]
	assert.Equal(t, domain.ReasonOther, r.Reason)
	assert.Equal(t, "vende animal silvestre", r.Details)
	assert.True(t, t0.Equal(r.CreatedAt))
	assert.Equal(t, domain.ReportPerson{ID: reporter, Name: "Maria", Email: reporter.String() + "@x.com"}, r.Reporter)
	assert.Empty(t, f.mailer.Sent, "nem o dono nem quem denunciou recebem e-mail")
}

// Critério 3: com uma denúncia aberta, a mesma pessoa não duplica; outra pessoa, sim.
func TestReport_OneOpenPerPersonPerListing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	reporter := f.user(t)
	require.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonScam, "detalhes")))

	err := f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonSpam, "detalhes"))
	assert.ErrorIs(t, err, service.ErrAlreadyReported)
	assert.Equal(t, "Você já denunciou este anúncio. Vamos analisar.", err.Error())

	require.NoError(t, f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonSpam, "detalhes")))
	groups := openGroups(t, f)
	require.Len(t, groups, 1)
	assert.Equal(t, 2, groups[0].Count)
}

// Depois de arquivada, a mesma pessoa pode denunciar de novo (só a aberta é única).
func TestReport_AgainAfterArchive(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	reporter := f.user(t)
	require.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonScam, "detalhes")))
	require.NoError(t, f.report.Archive(ctx, f.adminUser(t), l.ID, ""))

	assert.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonScam, "detalhes")))
}

// Critério 4: a fila agrupa por anúncio, ordena por contagem e, no empate, pela denúncia
// mais antiga, e conta por motivo.
func TestOpenQueue_OrderAndCounts(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	one, twoOld, twoNew, three := f.reported(t), f.reported(t), f.reported(t), f.reported(t)
	at := func(d time.Duration) { *f.clock = t0.Add(d) }

	at(0)
	require.NoError(t, f.report.Report(ctx, f.user(t), one.ID, reportIn(domain.ReasonScam, "detalhes")))
	at(time.Minute)
	require.NoError(t, f.report.Report(ctx, f.user(t), twoNew.ID, reportIn(domain.ReasonScam, "detalhes")))
	at(2 * time.Minute)
	require.NoError(t, f.report.Report(ctx, f.user(t), twoOld.ID, reportIn(domain.ReasonSpam, "detalhes")))
	at(-time.Minute) // a mais antiga de twoOld
	require.NoError(t, f.report.Report(ctx, f.user(t), twoOld.ID, reportIn(domain.ReasonScam, "detalhes")))
	at(3 * time.Minute)
	require.NoError(t, f.report.Report(ctx, f.user(t), twoNew.ID, reportIn(domain.ReasonOther, "repetido")))
	for i := range 3 {
		at(time.Hour + time.Duration(i)*time.Minute)
		require.NoError(t, f.report.Report(ctx, f.user(t), three.ID, reportIn(domain.ReasonOffensive, "detalhes")))
	}

	groups := openGroups(t, f)
	require.Len(t, groups, 4)
	ids := []uuid.UUID{groups[0].Listing.ID, groups[1].Listing.ID, groups[2].Listing.ID, groups[3].Listing.ID}
	assert.Equal(t, []uuid.UUID{three.ID, twoOld.ID, twoNew.ID, one.ID}, ids)
	assert.Equal(t, []int{3, 2, 2, 1}, []int{groups[0].Count, groups[1].Count, groups[2].Count, groups[3].Count})
	assert.Equal(t, map[domain.ReportReason]int{domain.ReasonScam: 1, domain.ReasonSpam: 1}, groups[1].ByReason)
	assert.True(t, t0.Add(-time.Minute).Equal(groups[1].OldestAt))
	require.Len(t, groups[1].Reports, 2)
	assert.Equal(t, domain.ReasonScam, groups[1].Reports[0].Reason, "da mais antiga para a mais nova")

	n, err := f.report.OpenCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, 8, n)
}

// A fila pagina por anúncio (PageSize grupos por página).
func TestOpenQueue_Paginates(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	for range service.PageSize + 1 {
		require.NoError(t, f.report.Report(ctx, f.user(t), f.reported(t).ID, reportIn(domain.ReasonSpam, "detalhes")))
	}
	first, err := f.report.OpenQueue(ctx, 1)
	require.NoError(t, err)
	assert.Len(t, first.Items, service.PageSize)
	assert.True(t, first.HasMore)
	second, err := f.report.OpenQueue(ctx, 2)
	require.NoError(t, err)
	assert.Len(t, second.Items, 1)
	assert.False(t, second.HasMore)
}

// Critério 5: arquivar resolve todas as abertas do anúncio como improcedentes, com a nota,
// e grava no histórico; as de outro anúncio continuam abertas.
func TestArchive_ResolvesAsDismissedAndRecords(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l, other := f.reported(t), f.reported(t)
	r1, r2 := f.user(t), f.user(t)
	require.NoError(t, f.report.Report(ctx, r1, l.ID, reportIn(domain.ReasonScam, "detalhes")))
	require.NoError(t, f.report.Report(ctx, r2, l.ID, reportIn(domain.ReasonSpam, "detalhes")))
	require.NoError(t, f.report.Report(ctx, r1, other.ID, reportIn(domain.ReasonSpam, "detalhes")))
	admin := f.adminUser(t)
	*f.clock = t0.Add(time.Hour)

	require.NoError(t, f.report.Archive(ctx, admin, l.ID, "  Preço normal, não é golpe "))

	groups := openGroups(t, f)
	require.Len(t, groups, 1)
	assert.Equal(t, other.ID, groups[0].Listing.ID)
	_, err := f.listings.GetByID(ctx, l.ID)
	assert.NoError(t, err, "arquivar não mexe no anúncio")

	res, err := f.report.ResolvedReports(ctx, "", 1)
	require.NoError(t, err)
	require.Len(t, res.Items, 2)
	for _, r := range res.Items {
		assert.Equal(t, domain.ReportDismissed, r.Status)
		assert.Equal(t, "Preço normal, não é golpe", r.ResolutionNote)
		assert.True(t, t0.Add(time.Hour).Equal(r.ResolvedAt))
		require.NotNil(t, r.ResolvedBy)
		assert.Equal(t, admin, r.ResolvedBy.ID)
		require.NotNil(t, r.ListingID)
		assert.Equal(t, l.ID, *r.ListingID)
		assert.Equal(t, l.Title, r.ListingTitle)
	}

	history, err := f.admin.History(ctx, service.HistoryQuery{})
	require.NoError(t, err)
	require.Len(t, history.Items, 1)
	a := history.Items[0]
	assert.Equal(t, domain.ActionArchiveReports, a.Action)
	assert.Equal(t, domain.TargetListing, a.TargetType)
	require.NotNil(t, a.TargetID)
	assert.Equal(t, l.ID, *a.TargetID)
	assert.Equal(t, "Preço normal, não é golpe", a.Reason)
	assert.Equal(t, l.Title, a.TargetLabel)
	assert.True(t, t0.Add(time.Hour).Equal(a.CreatedAt))
	assert.Empty(t, f.mailer.Sent, "ninguém é avisado do resultado")
}

// Sem denúncias abertas, arquivar é recusado e nada é registrado; admin que sumiu é 403.
func TestArchive_Refusals(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	admin := f.adminUser(t)

	assert.ErrorIs(t, f.report.Archive(ctx, admin, l.ID, ""), service.ErrNoOpenReports)
	assert.ErrorIs(t, f.report.Archive(ctx, admin, uuid.New(), ""), service.ErrNoOpenReports)

	require.NoError(t, f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonScam, "detalhes")))
	assert.ErrorIs(t, f.report.Archive(ctx, uuid.New(), l.ID, ""), service.ErrForbidden)

	var verr *service.ValidationError
	require.ErrorAs(t, f.report.Archive(ctx, admin, l.ID, strings.Repeat("a", 501)), &verr)
	assert.Equal(t, "note", verr.Field)

	assert.Len(t, openGroups(t, f), 1, "a denúncia continua aberta")
	assert.Empty(t, f.actions.All())
}

// Critério 5: remover o anúncio resolve as denúncias abertas dele como procedentes, com o
// motivo como nota; as resolvidas continuam consultáveis sem o anúncio.
func TestAdminRemove_UpholdsOpenReports(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	reporter := f.user(t)
	require.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonScam, "pede Pix adiantado")))
	require.NoError(t, f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonSpam, "detalhes")))
	admin := f.adminUser(t)
	*f.clock = t0.Add(time.Hour)

	require.NoError(t, f.svc.AdminRemove(ctx, admin, l.ID, "Golpe confirmado"))

	assert.Empty(t, openGroups(t, f))
	n, err := f.report.OpenCount(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)
	res, err := f.report.ResolvedReports(ctx, string(domain.ReportUpheld), 1)
	require.NoError(t, err)
	require.Len(t, res.Items, 2)
	for _, r := range res.Items {
		assert.Equal(t, domain.ReportUpheld, r.Status)
		assert.Nil(t, r.ListingID, "o anúncio foi apagado")
		assert.Equal(t, l.Title, r.ListingTitle, "o retrato continua")
		assert.Equal(t, "Golpe confirmado", r.ResolutionNote)
		assert.True(t, t0.Add(time.Hour).Equal(r.ResolvedAt))
		require.NotNil(t, r.ResolvedBy)
		assert.Equal(t, admin, r.ResolvedBy.ID)
	}
	dismissed, err := f.report.ResolvedReports(ctx, string(domain.ReportDismissed), 1)
	require.NoError(t, err)
	assert.Empty(t, dismissed.Items)
}

// Se a remoção falha (admin sumiu), as denúncias continuam abertas.
func TestAdminRemove_FailedKeepsReportsOpen(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	require.NoError(t, f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonScam, "detalhes")))

	require.ErrorIs(t, f.svc.AdminRemove(ctx, uuid.New(), l.ID, "Golpe"), service.ErrForbidden)

	assert.Len(t, openGroups(t, f), 1)
}

// Critério 6: a lista resolvida vem das resolvidas mais recentemente; o filtro de situação
// aceita open, resolved, procedente e improcedente; o resto é 400.
func TestReportList_StatusFilter(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	a, b := f.reported(t), f.reported(t)
	require.NoError(t, f.report.Report(ctx, f.user(t), a.ID, reportIn(domain.ReasonScam, "detalhes")))
	require.NoError(t, f.report.Report(ctx, f.user(t), b.ID, reportIn(domain.ReasonScam, "detalhes")))
	admin := f.adminUser(t)
	*f.clock = t0.Add(time.Hour)
	require.NoError(t, f.report.Archive(ctx, admin, a.ID, ""))
	*f.clock = t0.Add(2 * time.Hour)
	require.NoError(t, f.svc.AdminRemove(ctx, admin, b.ID, "Golpe"))

	res, err := f.report.ResolvedReports(ctx, "", 1)
	require.NoError(t, err)
	require.Len(t, res.Items, 2)
	assert.Equal(t, domain.ReportUpheld, res.Items[0].Status, "a resolvida mais recente primeiro")
	assert.Equal(t, domain.ReportDismissed, res.Items[1].Status)

	for _, s := range []string{"", "open", "resolved", "procedente", "improcedente"} {
		_, err := f.report.List(ctx, service.ReportQuery{Status: s})
		assert.NoError(t, err, s)
	}
	var verr *service.ValidationError
	_, err = f.report.List(ctx, service.ReportQuery{Status: "fechada"})
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "status", verr.Field)
}

// Critério 6: a visão geral conta as denúncias abertas.
func TestAdminOverview_CountsOpenReports(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := service.NewAdminService(service.AdminDeps{Users: f.users, Overview: memstore.NewAdminOverview(f.users, f.listings)})
	a, b := f.reported(t), f.reported(t)
	require.NoError(t, f.report.Report(ctx, f.user(t), a.ID, reportIn(domain.ReasonScam, "detalhes")))
	require.NoError(t, f.report.Report(ctx, f.user(t), a.ID, reportIn(domain.ReasonScam, "detalhes")))
	require.NoError(t, f.report.Report(ctx, f.user(t), b.ID, reportIn(domain.ReasonScam, "detalhes")))
	require.NoError(t, f.report.Archive(ctx, f.adminUser(t), b.ID, ""))

	got, err := admin.Overview(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, got.Reports.Open)
}

// O dono apagar o anúncio resolve as denúncias abertas como apagado_pelo_dono: nenhuma
// fica aberta para sempre, e o admin vê no histórico contra quem eram.
func TestReport_OwnerDeletionKeepsHistory(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := f.reported(t)
	require.NoError(t, f.report.Report(ctx, f.user(t), l.ID, reportIn(domain.ReasonScam, "detalhes")))

	require.NoError(t, f.svc.Delete(ctx, l.UserID, l.ID))

	assert.Empty(t, openGroups(t, f))
	n, err := f.report.OpenCount(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)
	assert.ErrorIs(t, f.report.Archive(ctx, f.adminUser(t), l.ID, ""), service.ErrNoOpenReports)

	page, err := f.report.ResolvedReports(ctx, string(domain.ReportOwnerDeleted), 1)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	got := page.Items[0]
	assert.Nil(t, got.ListingID)
	assert.Nil(t, got.ResolvedBy)
	require.NotNil(t, got.ListingOwner)
	assert.Equal(t, l.UserID, got.ListingOwner.ID)
}

// "Denúncias que fiz": só as da pessoa, com retrato, motivo, detalhes e situação; as de
// anúncios apagados continuam; ninguém mais as vê.
func TestMade_OnlyMineAndSurvivesDeletion(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l, other := f.reported(t), f.reported(t)
	me, someone := f.user(t), f.user(t)
	require.NoError(t, f.report.Report(ctx, me, l.ID, reportIn(domain.ReasonScam, "pede Pix")))
	require.NoError(t, f.report.Report(ctx, me, other.ID, reportIn(domain.ReasonSpam, "repetido")))
	require.NoError(t, f.report.Report(ctx, someone, l.ID, reportIn(domain.ReasonSpam, "de outra pessoa")))
	require.NoError(t, f.svc.AdminRemove(ctx, f.adminUser(t), l.ID, "Golpe"))

	page, err := f.report.Made(ctx, me, 1)
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	byTitle := map[string]domain.MadeReport{}
	for _, m := range page.Items {
		key := "aberta"
		if m.ListingID == nil {
			key = "removida"
		}
		byTitle[key] = m
	}
	removed := byTitle["removida"]
	assert.Equal(t, domain.ReportUpheld, removed.Status)
	assert.Nil(t, removed.ListingID)
	assert.Equal(t, "pede Pix", removed.Details)
	assert.Equal(t, domain.ReasonScam, removed.Reason)
	assert.NotNil(t, removed.ResolvedAt)
	assert.Equal(t, domain.ReportOpen, byTitle["aberta"].Status)
	assert.Nil(t, byTitle["aberta"].ResolvedAt)

	none, err := f.report.Made(ctx, f.user(t), 1)
	require.NoError(t, err)
	assert.NotNil(t, none.Items)
	assert.Empty(t, none.Items)
}

// "Denúncias que recebi": só as procedentes sobre anúncios da pessoa; abertas e
// improcedentes não aparecem, e o retrato não tem quem denunciou nem os detalhes.
func TestReceived_OnlyUpheldOfMyListings(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	upheld, dismissed, open, deleted := f.reported(t), f.reported(t), f.reported(t), f.reported(t)
	reporter := f.user(t)
	for _, l := range []domain.Listing{upheld, dismissed, open, deleted} {
		require.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonScam, "segredo do denunciante")))
	}
	require.NoError(t, f.svc.AdminRemove(ctx, admin, upheld.ID, "Golpe"))
	require.NoError(t, f.report.Archive(ctx, admin, dismissed.ID, ""))
	require.NoError(t, f.svc.Delete(ctx, deleted.UserID, deleted.ID))

	page, err := f.report.Received(ctx, upheld.UserID, 1)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, upheld.Title, page.Items[0].ListingTitle)
	assert.Equal(t, domain.ReasonScam, page.Items[0].Reason)
	assert.Equal(t, domain.ReportUpheld, page.Items[0].Result)
	b, err := json.Marshal(page)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "segredo do denunciante")
	assert.NotContains(t, string(b), reporter.String())
	assert.NotContains(t, string(b), "reporter")
	assert.NotContains(t, string(b), "details")

	for _, id := range []uuid.UUID{dismissed.UserID, open.UserID, deleted.UserID, reporter} {
		p, err := f.report.Received(ctx, id, 1)
		require.NoError(t, err)
		assert.Empty(t, p.Items)
	}
}
