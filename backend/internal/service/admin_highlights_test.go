package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hoodID devolve o ID do bairro (criado se ainda não existe, como no cadastro).
func (f *highlightFixture) hoodID(t *testing.T, name string) uuid.UUID {
	t.Helper()
	h, err := f.hoods.Ensure(context.Background(), domain.Neighborhood{Name: name, City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	return h.ID
}

func (f *highlightFixture) border(t *testing.T, a, b string) {
	t.Helper()
	require.NoError(t, f.hoods.AddBorder(context.Background(), f.hoodID(t, a), f.hoodID(t, b)))
}

// pendingIn envia para aprovação um pedido de alguém do bairro hood.
func (f *highlightFixture) pendingIn(t *testing.T, hood string, in service.HighlightInput) domain.Highlight {
	t.Helper()
	ctx := context.Background()
	owner := f.userIn(t, hood)
	h, err := f.svc.Create(ctx, owner, in)
	require.NoError(t, err)
	_, err = f.svc.SetBanner(ctx, owner, h.ID, upload(encodeTestImage("jpeg", 8, 6)))
	require.NoError(t, err)
	h, err = f.svc.Submit(ctx, owner, h.ID, true)
	require.NoError(t, err)
	return h
}

func (f *highlightFixture) approvedIn(t *testing.T, admin uuid.UUID, hood string, in service.HighlightInput) domain.Highlight {
	t.Helper()
	h := f.pendingIn(t, hood, in)
	got, err := f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))
	require.NoError(t, err)
	return got.Highlight
}

// seen é o updated_at que o painel mostra do destaque id (o do AdminGet), o que aprovar e
// recusar levam.
func (f *highlightFixture) seen(t *testing.T, id uuid.UUID) time.Time {
	t.Helper()
	h, err := f.svc.AdminGet(context.Background(), id)
	require.NoError(t, err)
	return h.UpdatedAt
}

// promoDays é uma divulgação de t0+from a t0+until dias.
func promoDays(from, until int) service.HighlightInput {
	in := promoInput()
	s, e := t0.AddDate(0, 0, from), t0.AddDate(0, 0, until)
	in.StartsAt, in.EndsAt = &s, &e
	return in
}

func lastAction(t *testing.T, f *highlightFixture) domain.AdminAction {
	t.Helper()
	all := f.actions.All()
	require.NotEmpty(t, all)
	return all[len(all)-1]
}

func TestAdminHighlight_ApproveGoesLiveAndIsLogged(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	h := f.pendingIn(t, hoodCecap, eventInput())

	got, err := f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	require.NotNil(t, got.ApprovedAt)
	require.NotNil(t, got.LiveFrom)
	require.NotNil(t, got.LiveUntil)
	assert.True(t, got.LiveFrom.Equal(t0), "sem \"mostrar a partir de\", entra no ar na aprovação")
	// o evento fica no ar até o fim do dia dele (Brasília)
	y, m, d := h.StartsAt.In(time.FixedZone("BRT", -3*3600)).Date()
	assert.True(t, got.LiveUntil.Equal(time.Date(y, m, d+1, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600))), got.LiveUntil)
	assert.Equal(t, "Maria", got.Owner.Name)

	a := lastAction(t, f)
	assert.Equal(t, domain.ActionApproveHighlight, a.Action)
	assert.Equal(t, domain.TargetHighlight, a.TargetType)
	assert.Equal(t, h.ID, *a.TargetID)
	assert.Equal(t, "Show do Zeca Pagodinho", a.TargetLabel)
	assert.Equal(t, admin, *a.AdminID)

	_, err = f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))
	assert.ErrorIs(t, err, service.ErrHighlightNotPending, "aprovar de novo")
}

func TestAdminHighlight_PromoPeriodAndShowFrom(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	p := f.approvedIn(t, admin, hoodCecap, promoDays(2, 9))
	assert.True(t, p.LiveFrom.Equal(t0.AddDate(0, 0, 2)))
	assert.True(t, p.LiveUntil.Equal(t0.AddDate(0, 0, 9)))

	in := eventInput()
	show := t0.AddDate(0, 0, 10)
	in.ShowFrom = &show
	e := f.approvedIn(t, admin, hoodCecap, in)
	assert.True(t, e.LiveFrom.Equal(show), "o evento entra no ar no \"mostrar a partir de\"")
}

func TestAdminHighlight_OnlyPendingCanBeApproved(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	draft := f.readyDraft(t, owner)

	_, err := f.svc.Approve(context.Background(), admin, draft.ID, f.seen(t, draft.ID))
	assert.ErrorIs(t, err, service.ErrHighlightNotPending)
	_, err = f.svc.Reject(context.Background(), admin, draft.ID, f.seen(t, draft.ID), "motivo")
	assert.ErrorIs(t, err, service.ErrHighlightNotPending)
	_, err = f.svc.Approve(context.Background(), admin, uuid.New(), t0)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Empty(t, f.actions.All())
}

func TestAdminHighlight_ApproveRefusesWhenThePeriodIsOver(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	h := f.pendingIn(t, hoodCecap, promoDays(1, 3))
	*f.clock = t0.AddDate(0, 0, 4)

	_, err := f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))

	assert.ErrorIs(t, err, service.ErrHighlightExpired)
	assert.Empty(t, f.actions.All())
}

// A vaga: o bairro do destaque e cada vizinho, no máximo 5 aprovados ao mesmo tempo.
func TestAdminHighlight_SlotLimitInTheNeighborhoodAndNeighbors(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	for i := 0; i < domain.MaxHighlightsPerNeighborhood; i++ {
		f.approvedIn(t, admin, hoodCecap, promoDays(1, 10))
	}

	sixth := f.pendingIn(t, hoodCecap, promoDays(5, 6))
	_, err := f.svc.Approve(context.Background(), admin, sixth.ID, f.seen(t, sixth.ID))
	var slot *service.HighlightSlotError
	require.ErrorAs(t, err, &slot)
	assert.Equal(t, hoodCecap, slot.Neighborhood)
	assert.Contains(t, err.Error(), "Parque Cecap")
	got, err := f.svc.AdminGet(context.Background(), sixth.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, got.Status, "recusado por vaga, o pedido segue aguardando")

	// Vila Barros é vizinho do Parque Cecap: o carrossel de Barros já mostra os 5.
	barros := f.pendingIn(t, hoodBarros, promoDays(5, 6))
	_, err = f.svc.Approve(context.Background(), admin, barros.ID, f.seen(t, barros.ID))
	require.ErrorAs(t, err, &slot)
	assert.Equal(t, hoodBarros, slot.Neighborhood)

	// Depois que os 5 saem do ar (dia 10), cabe.
	later := f.pendingIn(t, hoodCecap, promoDays(10, 12))
	_, err = f.svc.Approve(context.Background(), admin, later.ID, f.seen(t, later.ID))
	assert.NoError(t, err)
}

// Fronteira não é transitiva: o vizinho do vizinho não conta.
func TestAdminHighlight_SlotIsNotTransitive(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	f.border(t, hoodBarros, hoodMiriam)
	f.border(t, hoodMiriam, "Jardim Dourado")
	for i := 0; i < domain.MaxHighlightsPerNeighborhood; i++ {
		f.approvedIn(t, admin, hoodCecap, promoDays(1, 10))
	}

	// Jardim Dourado alcança Jardim Dourado e Vila Miriam; nenhum dos dois mostra o Cecap.
	far := f.pendingIn(t, "Jardim Dourado", promoDays(2, 5))
	_, err := f.svc.Approve(context.Background(), admin, far.ID, f.seen(t, far.ID))
	assert.NoError(t, err)

	// Vila Miriam alcança Vila Barros, que mostra o Cecap.
	near := f.pendingIn(t, hoodMiriam, promoDays(2, 5))
	_, err = f.svc.Approve(context.Background(), admin, near.ID, f.seen(t, near.ID))
	var slot *service.HighlightSlotError
	require.ErrorAs(t, err, &slot)
	assert.Equal(t, hoodBarros, slot.Neighborhood)
}

// O limite é ao mesmo tempo: aprovados em sequência no período não somam.
func TestAdminHighlight_SlotCountsSimultaneousOnly(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	for i := 0; i < 4; i++ {
		f.approvedIn(t, admin, hoodCecap, promoDays(1, 10))
	}
	f.approvedIn(t, admin, hoodCecap, promoDays(1, 3))
	f.approvedIn(t, admin, hoodCecap, promoDays(3, 6))

	h := f.pendingIn(t, hoodCecap, promoDays(6, 9))
	_, err := f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))
	assert.NoError(t, err, "no dia 6 são só 4 no ar")

	h = f.pendingIn(t, hoodCecap, promoDays(2, 4))
	_, err = f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))
	var slot *service.HighlightSlotError
	assert.ErrorAs(t, err, &slot, "entre os dias 2 e 4 já são 5")
}

func TestAdminHighlight_PendingDoNotHoldSlots(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	for i := 0; i < 2*domain.MaxHighlightsPerNeighborhood; i++ {
		f.pendingIn(t, hoodCecap, promoDays(1, 10))
	}
	h := f.pendingIn(t, hoodCecap, promoDays(1, 10))

	_, err := f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))

	assert.NoError(t, err)
	queue, err := f.svc.AdminQueue(context.Background())
	require.NoError(t, err)
	assert.Len(t, queue, 2*domain.MaxHighlightsPerNeighborhood)
}

// O que já passou do período não segura vaga: a conferência começa agora.
func TestAdminHighlight_SlotIgnoresThePast(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	for i := 0; i < domain.MaxHighlightsPerNeighborhood; i++ {
		f.approvedIn(t, admin, hoodCecap, promoDays(1, 5))
	}
	h := f.pendingIn(t, hoodCecap, promoDays(2, 20))
	*f.clock = t0.AddDate(0, 0, 6)

	_, err := f.svc.Approve(context.Background(), admin, h.ID, f.seen(t, h.ID))

	assert.NoError(t, err)
}

// editApproved cria a versão em revisão do aprovado ap com o título dado.
func (f *highlightFixture) editApproved(t *testing.T, owner uuid.UUID, ap domain.Highlight, title string) domain.Highlight {
	t.Helper()
	in := eventInput()
	in.Title, in.AcceptRules = title, true
	rev, err := f.svc.Update(context.Background(), owner, ap.ID, in)
	require.NoError(t, err)
	return rev
}

func TestAdminHighlight_ApprovingTheRevisionReplacesTheApproved(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	oldBanner := mustKey(t, f, *ap.BannerPhoto)
	rev := f.editApproved(t, owner, ap, "Show novo")
	rev, err := f.svc.SetBanner(ctx, owner, rev.ID, upload(encodeTestImage("png", 8, 6)))
	require.NoError(t, err)
	_, err = f.svc.AddPhotos(ctx, owner, rev.ID, []service.PhotoUpload{upload(encodeTestImage("jpeg", 8, 6))})
	require.NoError(t, err)

	detail, err := f.svc.AdminGet(ctx, rev.ID)
	require.NoError(t, err)
	require.NotNil(t, detail.Approved, "o admin vê a versão aprovada ao lado da revisão")
	assert.Equal(t, "Show do Zeca Pagodinho", detail.Approved.Title)

	got, err := f.svc.Approve(ctx, admin, rev.ID, f.seen(t, rev.ID))

	require.NoError(t, err)
	assert.Equal(t, ap.ID, got.ID, "o aprovado continua o mesmo destaque")
	assert.Equal(t, domain.HighlightApproved, got.Status)
	assert.Equal(t, "Show novo", got.Title)
	assert.Equal(t, rev.BannerPhoto, got.BannerPhoto)
	assert.Len(t, got.Photos, 1)
	assert.Nil(t, got.Revision, "a revisão vira a aprovada")
	_, err = f.svc.AdminGet(ctx, rev.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.False(t, f.files.Has(oldBanner), "a foto que a versão nova não usa é apagada")
	assert.True(t, f.files.Has(mustKey(t, f, *got.BannerPhoto)))
	assert.True(t, f.files.Has(mustKey(t, f, got.Photos[0])))

	a := lastAction(t, f)
	assert.Equal(t, domain.ActionApproveHighlight, a.Action)
	assert.Equal(t, ap.ID, *a.TargetID, "o registro aponta para o destaque no ar")
	assert.Equal(t, "Show novo", a.TargetLabel)

	// Uma revisão depois dela começa com as fotos enviadas pela revisão aprovada e,
	// descartada, não apaga nada que o aprovado usa.
	rev2 := f.editApproved(t, owner, got.Highlight, "Show de novo")
	require.NoError(t, f.svc.Delete(ctx, owner, rev2.ID))
	assert.True(t, f.files.Has(mustKey(t, f, *got.BannerPhoto)))
}

// Trocar a revisão pela aprovada não conta a aprovada duas vezes.
func TestAdminHighlight_RevisionDoesNotCountTheApprovedItReplaces(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	for i := 0; i < domain.MaxHighlightsPerNeighborhood-1; i++ {
		f.approvedIn(t, admin, hoodCecap, eventInput())
	}
	rev := f.editApproved(t, owner, ap, "Show novo")

	_, err := f.svc.Approve(context.Background(), admin, rev.ID, f.seen(t, rev.ID))

	assert.NoError(t, err)
}

func TestAdminHighlight_RejectingTheRevisionKeepsTheApproved(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	rev := f.editApproved(t, owner, ap, "Show novo")

	got, err := f.svc.Reject(ctx, admin, rev.ID, f.seen(t, rev.ID), "  Link quebrado  ")

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightRejected, got.Status)
	assert.Equal(t, "Link quebrado", got.RejectionReason)
	live, err := f.svc.Get(ctx, owner, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, live.Status, "a aprovada segue no ar")
	assert.Equal(t, "Show do Zeca Pagodinho", live.Title)
	require.NotNil(t, live.Revision)
	assert.Equal(t, "Link quebrado", live.Revision.RejectionReason, "quem pediu vê o motivo")

	a := lastAction(t, f)
	assert.Equal(t, domain.ActionRejectHighlight, a.Action)
	assert.Equal(t, "Link quebrado", a.Reason)
	assert.Equal(t, "Show novo", a.TargetLabel)
	assert.Equal(t, ap.ID, *a.TargetID)

	// quem pediu corrige e reenvia; a nova versão pode ser aprovada
	again := f.editApproved(t, owner, ap, "Show corrigido")
	assert.Equal(t, domain.HighlightPending, again.Status)
	got, err = f.svc.Approve(ctx, admin, again.ID, f.seen(t, again.ID))
	require.NoError(t, err)
	assert.Equal(t, "Show corrigido", got.Title)
}

func TestAdminHighlight_RejectAndRemoveNeedAReason(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	h := f.pendingIn(t, hoodCecap, eventInput())
	ap := f.approvedIn(t, admin, hoodCecap, eventInput())
	before := len(f.actions.All())

	for _, reason := range []string{"", "   ", strings.Repeat("a", service.MaxHighlightReason+1)} {
		_, err := f.svc.Reject(context.Background(), admin, h.ID, f.seen(t, h.ID), reason)
		assert.Equal(t, "reason", fieldOf(t, err))
		_, err = f.svc.Remove(context.Background(), admin, ap.ID, reason)
		assert.Equal(t, "reason", fieldOf(t, err))
	}
	assert.Len(t, f.actions.All(), before)
}

func TestAdminHighlight_RejectedMainRequestShowsTheReason(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	h := f.pendingIn(t, hoodCecap, eventInput())

	got, err := f.svc.Reject(ctx, admin, h.ID, f.seen(t, h.ID), "Conteúdo proibido")

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightRejected, got.Status)
	assert.Equal(t, "Conteúdo proibido", got.RejectionReason)
	assert.Equal(t, h.ID, *lastAction(t, f).TargetID)
	_, err = f.svc.Approve(ctx, admin, h.ID, f.seen(t, h.ID))
	assert.ErrorIs(t, err, service.ErrHighlightNotPending, "recusado só volta reenviado")
}

func TestAdminHighlight_RemoveIsFinal(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	rev := f.editApproved(t, owner, ap, "Show novo")
	rev, err := f.svc.SetBanner(ctx, owner, rev.ID, upload(encodeTestImage("png", 8, 6)))
	require.NoError(t, err)
	revBanner := mustKey(t, f, *rev.BannerPhoto)

	got, err := f.svc.Remove(ctx, admin, ap.ID, "Golpe")

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightRemoved, got.Status)
	assert.NotNil(t, got.EndedAt)
	assert.Nil(t, got.Revision, "a revisão é descartada")
	assert.False(t, f.files.Has(revBanner), "com os arquivos só dela")
	assert.True(t, f.files.Has(mustKey(t, f, *ap.BannerPhoto)), "os do destaque ficam")
	a := lastAction(t, f)
	assert.Equal(t, domain.ActionRemoveHighlight, a.Action)
	assert.Equal(t, "Golpe", a.Reason)
	assert.Equal(t, "Show do Zeca Pagodinho", a.TargetLabel)

	_, err = f.svc.Remove(ctx, admin, ap.ID, "de novo")
	assert.ErrorIs(t, err, service.ErrHighlightNotLive)
	_, err = f.svc.Update(ctx, owner, ap.ID, eventInput())
	assert.ErrorIs(t, err, service.ErrHighlightFinal, "tirado do ar não volta")
	_, err = f.svc.Submit(ctx, owner, ap.ID, true)
	assert.ErrorIs(t, err, service.ErrHighlightFinal)
	_, err = f.svc.Approve(ctx, admin, ap.ID, f.seen(t, ap.ID))
	assert.ErrorIs(t, err, service.ErrHighlightNotPending)
}

func TestAdminHighlight_OnlyApprovedCanBeRemoved(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	h := f.pendingIn(t, hoodCecap, eventInput())
	ap := f.approved(t, owner)
	rev := f.editApproved(t, owner, ap, "Show novo")

	_, err := f.svc.Remove(context.Background(), admin, h.ID, "motivo")
	assert.ErrorIs(t, err, service.ErrHighlightNotLive)
	_, err = f.svc.Remove(context.Background(), admin, rev.ID, "motivo")
	assert.ErrorIs(t, err, service.ErrHighlightNotLive, "a revisão não está no ar")
}

// Falha ao gravar o histórico (o admin sumiu) desfaz a ação inteira.
func TestAdminHighlight_FailedLogUndoesTheAction(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	h := f.pendingIn(t, hoodCecap, eventInput())
	ap := f.approvedIn(t, admin, hoodCecap, eventInput())
	before := len(f.actions.All())
	gone := uuid.New()

	_, err := f.svc.Approve(ctx, gone, h.ID, f.seen(t, h.ID))
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.Reject(ctx, gone, h.ID, f.seen(t, h.ID), "motivo")
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.Remove(ctx, gone, ap.ID, "motivo")
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.SetPriceNotice(ctx, gone, service.PriceNoticeInput{Mode: domain.PriceNegotiable, Text: "Combine comigo"})
	assert.ErrorIs(t, err, service.ErrForbidden)

	assert.Len(t, f.actions.All(), before)
	got, err := f.svc.AdminGet(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, got.Status)
	got, err = f.svc.AdminGet(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	n, err := f.svc.PriceNotice(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.PriceFree, n.Mode)
}

func TestAdminHighlight_QueueHasPendingAndRevisionsOldestFirst(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	*f.clock = t0.Add(time.Hour)
	first := f.pendingIn(t, hoodBarros, eventInput())
	*f.clock = t0.Add(2 * time.Hour)
	rev := f.editApproved(t, owner, ap, "Show novo")
	f.readyDraft(t, owner) // rascunho não entra

	queue, err := f.svc.AdminQueue(ctx)

	require.NoError(t, err)
	require.Len(t, queue, 2)
	assert.Equal(t, first.ID, queue[0].ID)
	assert.Equal(t, rev.ID, queue[1].ID)
	require.NotNil(t, queue[1].RevisionOf)
	assert.Equal(t, ap.ID, *queue[1].RevisionOf)
	assert.NotEmpty(t, queue[0].Owner.Email)
	body, err := jsonOf(queue)
	require.NoError(t, err)
	assert.NotContains(t, strings.ToLower(body), "phone")
	assert.NotContains(t, strings.ToLower(body), "whatsapp")
}

func TestAdminHighlight_PriceNotice(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)

	n, err := f.svc.PriceNotice(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.PriceFree, n.Mode)
	assert.NotEmpty(t, n.Text)

	got, err := f.svc.SetPriceNotice(ctx, admin, service.PriceNoticeInput{Mode: domain.PriceNegotiable, Text: "  Fale comigo pelo e-mail  "})
	require.NoError(t, err)
	assert.Equal(t, domain.PriceNegotiable, got.Mode)
	assert.Equal(t, "Fale comigo pelo e-mail", got.Text)
	n, err = f.svc.PriceNotice(ctx)
	require.NoError(t, err)
	assert.Equal(t, got.Text, n.Text, "a leitura pública mostra o que o dono gravou")
	assert.Equal(t, domain.PriceNegotiable, n.Mode)

	a := lastAction(t, f)
	assert.Equal(t, domain.ActionSetHighlightPriceNotice, a.Action)
	assert.Equal(t, domain.TargetSetting, a.TargetType)
	assert.Nil(t, a.TargetID)
	assert.Equal(t, service.PriceNoticeLabel, a.TargetLabel)
	assert.Equal(t, "Valor a combinar comigo: Fale comigo pelo e-mail", a.Reason)

	before := len(f.actions.All())
	for name, c := range map[string]struct {
		in    service.PriceNoticeInput
		field string
	}{
		"texto vazio":       {service.PriceNoticeInput{Mode: domain.PriceFree, Text: "   "}, "text"},
		"texto longo":       {service.PriceNoticeInput{Mode: domain.PriceFree, Text: strings.Repeat("a", service.MaxPriceNoticeText+1)}, "text"},
		"modo desconhecido": {service.PriceNoticeInput{Mode: "paid", Text: "x"}, "mode"},
		"sem modo":          {service.PriceNoticeInput{Text: "x"}, "mode"},
	} {
		_, err := f.svc.SetPriceNotice(ctx, admin, c.in)
		assert.Equal(t, c.field, fieldOf(t, err), name)
	}
	_, err = f.svc.SetPriceNotice(ctx, admin, service.PriceNoticeInput{Mode: domain.PriceFree, Text: strings.Repeat("é", service.MaxPriceNoticeText)})
	assert.NoError(t, err, "o limite é em caracteres, não em bytes")
	assert.Len(t, f.actions.All(), before+1)
}

// Aprovar e recusar exigem o updated_at da versão que o painel mostrou.
func TestAdminHighlight_ApproveAndRejectNeedTheSeenVersion(t *testing.T) {
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	h := f.pendingIn(t, hoodCecap, eventInput())

	_, err := f.svc.Approve(context.Background(), admin, h.ID, time.Time{})
	assert.Equal(t, "updated_at", fieldOf(t, err))
	_, err = f.svc.Reject(context.Background(), admin, h.ID, time.Time{}, "motivo")
	assert.Equal(t, "updated_at", fieldOf(t, err))
	assert.Empty(t, f.actions.All())
}

// Quem pediu edita (campos ou fotos) depois que o admin abriu o pedido: aprovar ou recusar
// a versão vista devolve ErrHighlightChanged e nada muda; aberto de novo, vale a nova.
func TestAdminHighlight_EditAfterTheAdminOpenedIsNotApprovedUnseen(t *testing.T) {
	edits := map[string]func(t *testing.T, f *highlightFixture, owner, id uuid.UUID){
		"campos": func(t *testing.T, f *highlightFixture, owner, id uuid.UUID) {
			in := eventInput()
			in.Title = "Trocado depois"
			_, err := f.svc.Update(context.Background(), owner, id, in)
			require.NoError(t, err)
		},
		"foto": func(t *testing.T, f *highlightFixture, owner, id uuid.UUID) {
			_, err := f.svc.AddPhotos(context.Background(), owner, id, []service.PhotoUpload{upload(encodeTestImage("jpeg", 8, 6))})
			require.NoError(t, err)
		},
	}
	for name, edit := range edits {
		for _, act := range []string{"aprovar", "recusar"} {
			t.Run(name+"/"+act, func(t *testing.T) {
				ctx := context.Background()
				f := newHighlightFixture(t)
				admin := f.adminUser(t)
				owner := f.user(t)
				h := f.readyDraft(t, owner)
				_, err := f.svc.Submit(ctx, owner, h.ID, true)
				require.NoError(t, err)
				stale := f.seen(t, h.ID)
				*f.clock = t0.Add(time.Minute)
				edit(t, f, owner, h.ID)

				if act == "aprovar" {
					_, err = f.svc.Approve(ctx, admin, h.ID, stale)
				} else {
					_, err = f.svc.Reject(ctx, admin, h.ID, stale, "motivo")
				}
				assert.ErrorIs(t, err, service.ErrHighlightChanged)
				got, err := f.svc.AdminGet(ctx, h.ID)
				require.NoError(t, err)
				assert.Equal(t, domain.HighlightPending, got.Status)
				assert.Empty(t, f.actions.All())

				if act == "aprovar" {
					_, err = f.svc.Approve(ctx, admin, h.ID, got.UpdatedAt)
				} else {
					_, err = f.svc.Reject(ctx, admin, h.ID, got.UpdatedAt, "motivo")
				}
				require.NoError(t, err)
				assert.Equal(t, got.Title, lastAction(t, f).TargetLabel)
			})
		}
	}
}

func TestAdminHighlight_EditedRevisionIsNotApprovedUnseen(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	rev := f.editApproved(t, owner, ap, "Show novo")
	stale := f.seen(t, rev.ID)
	before := len(f.actions.All())
	*f.clock = t0.Add(time.Minute)
	f.editApproved(t, owner, ap, "Show trocado depois")

	_, err := f.svc.Approve(ctx, admin, rev.ID, stale)

	assert.ErrorIs(t, err, service.ErrHighlightChanged)
	live, err := f.svc.AdminGet(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, "Show do Zeca Pagodinho", live.Title, "a aprovada segue como estava")
	assert.Len(t, f.actions.All(), before)
}

func TestAdminHighlight_LiveListsApprovedEndingFirstWithRevision(t *testing.T) {
	ctx := context.Background()
	f := newHighlightFixture(t)
	admin := f.adminUser(t)
	late := f.approvedIn(t, admin, hoodCecap, eventInput())
	soon := f.approvedIn(t, admin, hoodCecap, promoDays(1, 3))
	f.pendingIn(t, hoodCecap, promoDays(1, 5)) // aguardando não entra
	f.editApproved(t, late.UserID, late, "Novo título")

	live, err := f.svc.AdminLive(ctx)

	require.NoError(t, err)
	require.Len(t, live, 2)
	assert.Equal(t, soon.ID, live[0].ID)
	assert.Equal(t, late.ID, live[1].ID)
	assert.Nil(t, live[0].Revision)
	require.NotNil(t, live[1].Revision)
	assert.NotEmpty(t, live[0].Owner.Email)
	body, err := jsonOf(live)
	require.NoError(t, err)
	assert.NotContains(t, strings.ToLower(body), "phone")
	assert.NotContains(t, strings.ToLower(body), "whatsapp")
}
