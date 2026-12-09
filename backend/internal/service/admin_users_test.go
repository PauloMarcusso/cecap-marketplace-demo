package service_test

import (
	"context"
	"encoding/json"
	"errors"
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

// named cria um usuário confirmado no bairro, com o nome e o e-mail pedidos.
func (f *listingFixture) named(t *testing.T, hood, name, email string) uuid.UUID {
	t.Helper()
	id := f.userWith(t, hood, func(u *domain.User) {
		u.Name, u.Email, u.WhatsApp, u.CEP = name, email, "11977770000", "07190050"
	})
	require.NoError(t, f.users.ConfirmEmail(context.Background(), id, t0))
	return id
}

func userIDs(items []domain.AdminUser) []uuid.UUID {
	ids := []uuid.UUID{}
	for _, u := range items {
		ids = append(ids, u.ID)
	}
	return ids
}

// Critério 1: a lista busca por nome ou e-mail (sem acento nem maiúscula) e filtra por
// bairro e situação; mais novos primeiro.
func TestListUsers_SearchAndFilters(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.named(t, hoodCecap, "Ana Admin", "ana@example.com")
	f.users.SetAdmin(admin, true)
	*f.clock = t0.Add(time.Minute)
	jose := f.named(t, hoodCecap, "José da Silva", "jose@example.com")
	f.users.Edit(jose, func(u *domain.User) { u.CreatedAt = t0.Add(time.Minute) })
	pending := f.userWith(t, hoodBarros, func(u *domain.User) {
		u.Name, u.Email, u.CreatedAt = "Bruno Pendente", "bruno@exemplo.com", t0.Add(2*time.Minute)
	})
	suspended := f.named(t, hoodBarros, "Carla Suspensa", "carla@example.com")
	f.users.Edit(suspended, func(u *domain.User) { u.CreatedAt = t0.Add(3 * time.Minute) })
	require.NoError(t, f.admin.SuspendUser(ctx, admin, suspended, "Golpe"))

	list := func(q service.AdminUserQuery) []uuid.UUID {
		t.Helper()
		page, err := f.admin.ListUsers(ctx, q)
		require.NoError(t, err)
		assert.Equal(t, service.PageSize, page.PageSize)
		return userIDs(page.Items)
	}

	assert.Equal(t, []uuid.UUID{suspended, pending, jose, admin}, list(service.AdminUserQuery{}), "mais novos primeiro")
	assert.Equal(t, []uuid.UUID{jose}, list(service.AdminUserQuery{Q: "JOSE silva"}), "nome sem acento")
	assert.Equal(t, []uuid.UUID{pending}, list(service.AdminUserQuery{Q: "exemplo"}), "e-mail")
	assert.Equal(t, []uuid.UUID{jose, admin}, list(service.AdminUserQuery{Status: "ativo"}))
	assert.Equal(t, []uuid.UUID{pending}, list(service.AdminUserQuery{Status: "nao_confirmado"}))
	assert.Equal(t, []uuid.UUID{suspended}, list(service.AdminUserQuery{Status: "suspenso"}))
	assert.Equal(t, []uuid.UUID{admin}, list(service.AdminUserQuery{Status: "admin"}))

	barros, err := f.hoods.Ensure(ctx, domain.Neighborhood{Name: hoodBarros, City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{suspended, pending}, list(service.AdminUserQuery{NeighborhoodID: barros.ID.String()}))
	assert.Equal(t, []uuid.UUID{pending}, list(service.AdminUserQuery{NeighborhoodID: barros.ID.String(), Status: "nao_confirmado"}))

	page, err := f.admin.ListUsers(ctx, service.AdminUserQuery{Q: "jose"})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	got := page.Items[0]
	assert.Equal(t, "José da Silva", got.Name)
	assert.Equal(t, "jose@example.com", got.Email)
	assert.True(t, got.EmailConfirmed)
	assert.Equal(t, "07190050", got.CEP)
	require.NotNil(t, got.NeighborhoodName)
	assert.Equal(t, hoodCecap, *got.NeighborhoodName)
	assert.False(t, got.IsAdmin)
	assert.Nil(t, got.SuspendedAt)
}

func TestListUsers_InvalidFilters(t *testing.T) {
	f := newListingFixture(t)
	for field, q := range map[string]service.AdminUserQuery{
		"status":          {Status: "bloqueado"},
		"neighborhood_id": {NeighborhoodID: "bairro"},
		"q":               {Q: "a"},
	} {
		_, err := f.admin.ListUsers(context.Background(), q)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, field)
		assert.Equal(t, field, verr.Field)
	}
}

func TestListUsers_Paginates(t *testing.T) {
	f := newListingFixture(t)
	for i := 0; i < service.PageSize+1; i++ {
		f.user(t)
	}
	first, err := f.admin.ListUsers(context.Background(), service.AdminUserQuery{Page: 1})
	require.NoError(t, err)
	assert.Len(t, first.Items, service.PageSize)
	assert.True(t, first.HasMore)
	second, err := f.admin.ListUsers(context.Background(), service.AdminUserQuery{Page: 2})
	require.NoError(t, err)
	assert.Len(t, second.Items, 1)
	assert.False(t, second.HasMore)
}

// Critério 2: o detalhe traz anúncios por situação, denúncias feitas e recebidas e as
// suspensões (a atual com motivo), e nunca telefone nem WhatsApp.
func TestUserDetail_CountsAndSuspensions(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.named(t, hoodCecap, "Ana Admin", "ana@example.com")
	f.users.SetAdmin(admin, true)
	target := f.named(t, hoodCecap, "José", "jose@example.com")
	other := f.user(t)

	mine, err := f.svc.Create(ctx, target, saleInput())
	require.NoError(t, err)
	paused, err := f.svc.Create(ctx, target, saleInput())
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, target, paused.ID, domain.ListingPaused)
	require.NoError(t, err)
	theirs, err := f.svc.Create(ctx, other, saleInput())
	require.NoError(t, err)
	require.NoError(t, f.report.Report(ctx, other, mine.ID, service.ReportInput{Reason: domain.ReasonSpam, Details: "detalhes"}))
	require.NoError(t, f.report.Report(ctx, target, theirs.ID, service.ReportInput{Reason: domain.ReasonScam, Details: "detalhes"}))

	require.NoError(t, f.admin.SuspendUser(ctx, admin, target, "Spam"))
	require.NoError(t, f.admin.ReactivateUser(ctx, admin, target, ""))
	*f.clock = t0.Add(time.Hour)
	require.NoError(t, f.admin.SuspendUser(ctx, admin, target, "Golpe"))

	d, err := f.admin.UserDetail(ctx, target)
	require.NoError(t, err)
	assert.Equal(t, target, d.ID)
	assert.Equal(t, "José", d.Name)
	assert.Equal(t, "jose@example.com", d.Email)
	assert.True(t, d.EmailConfirmed)
	require.NotNil(t, d.SuspendedAt)
	assert.True(t, t0.Add(time.Hour).Equal(*d.SuspendedAt))
	assert.Equal(t, "Golpe", d.SuspensionReason)
	assert.Equal(t, map[domain.ListingStatus]int{
		domain.ListingActive: 1, domain.ListingPaused: 1, domain.ListingSold: 0, domain.ListingExpired: 0,
	}, d.Listings)
	assert.Equal(t, 1, d.ReportsMade)
	assert.Equal(t, 1, d.ReportsReceived)
	require.Len(t, d.Suspensions, 2, "a atual e a anterior; a reativação não conta")
	assert.Equal(t, "Golpe", d.Suspensions[0].Reason)
	assert.True(t, t0.Add(time.Hour).Equal(d.Suspensions[0].At))
	assert.Equal(t, "Spam", d.Suspensions[1].Reason)
	require.NotNil(t, d.Suspensions[1].AdminName)
	assert.Equal(t, "Ana Admin", *d.Suspensions[1].AdminName)

	raw, err := json.Marshal(d)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(raw, &fields))
	assert.NotContains(t, fields, "phone")
	assert.NotContains(t, fields, "whatsapp")
	assert.NotContains(t, string(raw), "11988880000", "telefone")
	assert.NotContains(t, string(raw), "11977770000", "WhatsApp")

	_, err = f.admin.UserDetail(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// Critério 5 e 7: promover e rebaixar gravam o registro com o retrato "Nome (e-mail)" e a
// nota; as recusas não gravam nada.
func TestPromoteAndDemote(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	target := f.named(t, hoodCecap, "José", "jose@example.com")

	require.NoError(t, f.admin.PromoteUser(ctx, admin, target, " Ajuda na moderação "))
	auth := f.authFor()
	st, err := auth.CheckAccount(ctx, target)
	require.NoError(t, err)
	assert.True(t, st.IsAdmin, "vale na requisição seguinte: o RequireAdmin lê o banco")
	assert.ErrorIs(t, f.admin.PromoteUser(ctx, admin, target, ""), service.ErrAlreadyAdmin)

	require.NoError(t, f.admin.DemoteUser(ctx, admin, target, ""))
	st, err = auth.CheckAccount(ctx, target)
	require.NoError(t, err)
	assert.False(t, st.IsAdmin)
	assert.ErrorIs(t, f.admin.DemoteUser(ctx, admin, target, ""), service.ErrNotAdmin)

	all := f.actions.All()
	require.Len(t, all, 2)
	assert.Equal(t, domain.ActionPromoteUser, all[0].Action)
	assert.Equal(t, "Ajuda na moderação", all[0].Reason)
	assert.Equal(t, domain.TargetUser, all[0].TargetType)
	require.NotNil(t, all[0].TargetID)
	assert.Equal(t, target, *all[0].TargetID)
	require.NotNil(t, all[0].AdminID)
	assert.Equal(t, admin, *all[0].AdminID)
	assert.Equal(t, "José (jose@example.com)", all[0].TargetLabel)
	assert.True(t, t0.Equal(all[0].CreatedAt))
	assert.Equal(t, domain.ActionDemoteUser, all[1].Action)
	assert.Empty(t, all[1].Reason)
}

func TestPromoteAndDemote_Refusals(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	suspended := f.user(t)
	require.NoError(t, f.admin.SuspendUser(ctx, admin, suspended, "Golpe"))
	before := len(f.actions.All())

	assert.ErrorIs(t, f.admin.DemoteUser(ctx, admin, admin, ""), service.ErrDemoteSelf)
	assert.ErrorIs(t, f.admin.PromoteUser(ctx, admin, suspended, ""), service.ErrPromoteSuspended)
	assert.ErrorIs(t, f.admin.PromoteUser(ctx, admin, uuid.New(), ""), repository.ErrNotFound)
	assert.ErrorIs(t, f.admin.DemoteUser(ctx, admin, uuid.New(), ""), repository.ErrNotFound)
	assert.ErrorIs(t, f.admin.PromoteUser(ctx, uuid.New(), f.user(t), ""), service.ErrForbidden, "admin que sumiu")

	// O último admin: só chega aqui por quem perdeu a permissão no meio do caminho (duas
	// requisições ao mesmo tempo); o store recusa sob a trava.
	exAdmin := f.user(t)
	assert.ErrorIs(t, f.admin.DemoteUser(ctx, exAdmin, admin, ""), service.ErrLastAdmin)
	st, err := f.authFor().CheckAccount(ctx, admin)
	require.NoError(t, err)
	assert.True(t, st.IsAdmin)

	assert.Len(t, f.actions.All(), before, "recusa não grava histórico")
}

// Promover quem não confirmou o e-mail é permitido (a spec não exige).
func TestPromote_UnconfirmedAllowed(t *testing.T) {
	f := newListingFixture(t)
	admin := f.adminUser(t)
	target := f.unconfirmedIn(t, hoodCecap)
	assert.NoError(t, f.admin.PromoteUser(context.Background(), admin, target, ""))
}

// authWithLinks monta o AuthService da fixture com links e e-mail, como na API.
func (f *listingFixture) authWithLinks() (*service.AuthService, *memstore.Links) {
	auth := f.authFor()
	links := memstore.NewLinks(f.users)
	auth.Links, auth.Notifier, auth.AppURL = links, f.mailer, "http://app.test"
	return auth, links
}

// Critério 6 e 7: o admin reenvia a confirmação (o mesmo link do reenvio da pessoa), com
// registro no histórico; o intervalo mínimo entre links vale também para ele.
func TestAdminResendConfirmation(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	auth, links := f.authWithLinks()
	admin := f.adminUser(t)
	target := f.userWith(t, hoodCecap, func(u *domain.User) { u.Name, u.Email = "José", "jose@example.com" })

	require.NoError(t, auth.AdminResendConfirmation(ctx, admin, target, " pediu no suporte "))

	require.Len(t, f.mailer.Sent, 1)
	sent := f.mailer.Sent[0]
	assert.Equal(t, "jose@example.com", sent.To)
	assert.Equal(t, "email_confirmation", sent.Kind)
	assert.Contains(t, sent.Detail, "http://app.test/confirm-email?token=")
	require.Len(t, links.All(), 1)
	assert.Equal(t, target, links.All()[0].UserID)

	all := f.actions.All()
	require.Len(t, all, 1)
	assert.Equal(t, domain.ActionResendConfirmation, all[0].Action)
	assert.Equal(t, "pediu no suporte", all[0].Reason)
	assert.Equal(t, "José (jose@example.com)", all[0].TargetLabel)
	require.NotNil(t, all[0].TargetID)
	assert.Equal(t, target, *all[0].TargetID)

	assert.ErrorIs(t, auth.AdminResendConfirmation(ctx, admin, target, ""), service.ErrResendTooSoon)
	assert.ErrorIs(t, auth.ResendConfirmation(ctx, target), service.ErrResendTooSoon, "o intervalo é o mesmo da pessoa")
	*f.clock = t0.Add(service.ConfirmResendDelay)
	require.NoError(t, auth.AdminResendConfirmation(ctx, admin, target, ""))

	confirmed := f.user(t)
	assert.ErrorIs(t, auth.AdminResendConfirmation(ctx, admin, confirmed, ""), service.ErrEmailAlreadyConfirmed)
	assert.ErrorIs(t, auth.AdminResendConfirmation(ctx, admin, uuid.New(), ""), repository.ErrNotFound)
	assert.ErrorIs(t, auth.AdminResendConfirmation(ctx, uuid.New(), f.unconfirmedIn(t, hoodCecap), ""), service.ErrForbidden)
	assert.Len(t, f.actions.All(), 2, "recusa não grava histórico")
	assert.Len(t, f.mailer.Sent, 2, "recusa não manda e-mail")
}

// Reenvio pelo admin cujo e-mail não saiu: 503 (ErrConfirmationSendFailed), link apagado,
// histórico com resend_confirmation e resend_confirmation_failed, reenvio logo em seguida.
func TestAdminResendConfirmation_EmailFalha(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	auth, links := f.authWithLinks()
	admin := f.adminUser(t)
	target := f.userWith(t, hoodCecap, func(u *domain.User) { u.Name, u.Email = "José", "jose@example.com" })

	f.mailer.FailEmailConfirmation = errors.New("smtp fora do ar")
	assert.ErrorIs(t, auth.AdminResendConfirmation(ctx, admin, target, "pediu"), service.ErrConfirmationSendFailed)
	assert.Empty(t, links.All(), "o link não enviado foi apagado")
	assert.Empty(t, f.mailer.Sent)

	got := map[domain.AdminActionKind]domain.AdminAction{}
	for _, a := range f.actions.All() {
		got[a.Action] = a
	}
	require.Len(t, f.actions.All(), 2)
	for _, k := range []domain.AdminActionKind{domain.ActionResendConfirmation, domain.ActionResendConfirmationFailed} {
		a := got[k]
		require.NotNil(t, a.AdminID, k)
		assert.Equal(t, admin, *a.AdminID)
		assert.Equal(t, target, *a.TargetID)
		assert.Equal(t, "pediu", a.Reason)
		assert.Equal(t, "José (jose@example.com)", a.TargetLabel)
	}

	f.mailer.FailEmailConfirmation = nil
	require.NoError(t, auth.AdminResendConfirmation(ctx, admin, target, "pediu"), "sem esperar o intervalo")
	assert.Len(t, links.All(), 1)
	assert.Len(t, f.actions.All(), 3, "o sucesso grava só resend_confirmation")
}

// linksSemDescarte falha ao desfazer o reenvio, como um banco fora do ar.
type linksSemDescarte struct{ service.LinkStore }

func (linksSemDescarte) DiscardAdminResend(context.Context, uuid.UUID, domain.AdminAction) error {
	return errors.New("banco fora do ar")
}

// Se nem o descarte do link funciona, o admin ainda recebe o 503 do e-mail que não saiu.
func TestAdminResendConfirmation_DescarteFalha(t *testing.T) {
	f := newListingFixture(t)
	auth, links := f.authWithLinks()
	auth.Links = linksSemDescarte{links}
	admin := f.adminUser(t)
	target := f.unconfirmedIn(t, hoodCecap)

	f.mailer.FailEmailConfirmation = errors.New("smtp fora do ar")
	assert.ErrorIs(t, auth.AdminResendConfirmation(context.Background(), admin, target, "pediu"), service.ErrConfirmationSendFailed)
}

// linksCtxVivo recusa o descarte se o contexto já veio cancelado, como o banco faria.
type linksCtxVivo struct{ service.LinkStore }

func (l linksCtxVivo) DiscardAdminResend(ctx context.Context, id uuid.UUID, a domain.AdminAction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return l.LinkStore.DiscardAdminResend(ctx, id, a)
}

// cancelaNoEnvio cancela o contexto da requisição durante o envio, que falha (o cliente
// desistiu enquanto o SMTP demorava).
type cancelaNoEnvio struct {
	service.Notifier
	cancel context.CancelFunc
}

func (n cancelaNoEnvio) EmailConfirmation(string, string, string) error {
	n.cancel()
	return errors.New("smtp fora do ar")
}

// O cliente desconectar durante o envio não impede de desfazer o link nem de gravar a falha.
func TestAdminResendConfirmation_ClienteDesisteNoEnvio(t *testing.T) {
	f := newListingFixture(t)
	auth, links := f.authWithLinks()
	auth.Links = linksCtxVivo{links}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	auth.Notifier = cancelaNoEnvio{Notifier: f.mailer, cancel: cancel}
	admin := f.adminUser(t)
	target := f.unconfirmedIn(t, hoodCecap)

	err := auth.AdminResendConfirmation(ctx, admin, target, "pediu")
	assert.ErrorIs(t, err, service.ErrConfirmationSendFailed)
	assert.Empty(t, links.All(), "o link some")
	var failed int
	for _, a := range f.actions.All() {
		if a.Action == domain.ActionResendConfirmationFailed {
			failed++
		}
	}
	assert.Equal(t, 1, failed, "a linha da falha foi gravada")
}
