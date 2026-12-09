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

const supportEmail = "ajuda@example.com"

// authFor monta o AuthService sobre os usuários da fixture, com o e-mail de suporte.
func (f *listingFixture) authFor() *service.AuthService {
	auth := service.NewAuthService(f.users, testSecret)
	auth.SupportEmail = supportEmail
	auth.Now = func() time.Time { return *f.clock }
	return auth
}

// Critério 3: suspender exige motivo, manda e-mail com o motivo e grava o histórico com
// o retrato do alvo.
func TestSuspendUser_RecordsActionAndSendsEmail(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	target := f.user(t)

	require.NoError(t, f.admin.SuspendUser(ctx, admin, target, "  Golpes repetidos "))

	u, err := f.users.GetByID(ctx, target)
	require.NoError(t, err)
	require.NotNil(t, u.SuspendedAt)
	assert.True(t, t0.Equal(*u.SuspendedAt))
	assert.Equal(t, "Golpes repetidos", u.SuspensionReason)

	all := f.actions.All()
	require.Len(t, all, 1)
	got := all[0]
	assert.Equal(t, domain.ActionSuspendUser, got.Action)
	assert.Equal(t, domain.TargetUser, got.TargetType)
	require.NotNil(t, got.TargetID)
	assert.Equal(t, target, *got.TargetID)
	require.NotNil(t, got.AdminID)
	assert.Equal(t, admin, *got.AdminID)
	assert.Equal(t, "Golpes repetidos", got.Reason)
	assert.Equal(t, "Maria ("+target.String()+"@x.com)", got.TargetLabel)
	assert.True(t, t0.Equal(got.CreatedAt))

	require.Len(t, f.mailer.Sent, 1)
	assert.Equal(t, memstore.SentEmail{To: target.String() + "@x.com", Kind: "account_suspended"}, f.mailer.Sent[0])
}

func TestSuspendUser_Refusals(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	otherAdmin := f.adminUser(t)
	target := f.user(t)

	var verr *service.ValidationError
	require.ErrorAs(t, f.admin.SuspendUser(ctx, admin, target, "   "), &verr)
	assert.Equal(t, "reason", verr.Field)
	assert.ErrorIs(t, f.admin.SuspendUser(ctx, admin, admin, "x"), service.ErrSuspendSelf)
	assert.ErrorIs(t, f.admin.SuspendUser(ctx, admin, otherAdmin, "x"), service.ErrSuspendAdmin)
	assert.ErrorIs(t, f.admin.SuspendUser(ctx, admin, uuid.New(), "x"), repository.ErrNotFound)
	assert.Empty(t, f.actions.All(), "recusa não grava histórico")
	assert.Empty(t, f.mailer.Sent, "recusa não manda e-mail")

	require.NoError(t, f.admin.SuspendUser(ctx, admin, target, "x"))
	assert.ErrorIs(t, f.admin.SuspendUser(ctx, admin, target, "de novo"), service.ErrAlreadySuspended)
	assert.Len(t, f.actions.All(), 1)
}

// Admin que não existe mais: nada muda (a FK do histórico falha) e vira 403.
func TestSuspendUser_MissingAdminChangesNothing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	target := f.user(t)

	assert.ErrorIs(t, f.admin.SuspendUser(ctx, uuid.New(), target, "x"), service.ErrForbidden)
	u, err := f.users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.Nil(t, u.SuspendedAt)
	assert.Empty(t, f.actions.All())
	assert.Empty(t, f.mailer.Sent)
}

func TestReactivateUser_RecordsActionAndSendsEmail(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	target := f.user(t)

	assert.ErrorIs(t, f.admin.ReactivateUser(ctx, admin, target, ""), service.ErrNotSuspended)
	assert.ErrorIs(t, f.admin.ReactivateUser(ctx, admin, uuid.New(), ""), repository.ErrNotFound)

	require.NoError(t, f.admin.SuspendUser(ctx, admin, target, "Spam"))
	require.NoError(t, f.admin.ReactivateUser(ctx, admin, target, " Conversamos "))

	u, err := f.users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.Nil(t, u.SuspendedAt)
	assert.Empty(t, u.SuspensionReason)

	all := f.actions.All()
	require.Len(t, all, 2, "a suspensão anterior continua no histórico")
	assert.Equal(t, domain.ActionSuspendUser, all[0].Action)
	assert.Equal(t, domain.ActionReactivateUser, all[1].Action)
	assert.Equal(t, "Conversamos", all[1].Reason)
	assert.Equal(t, domain.TargetUser, all[1].TargetType)

	require.Len(t, f.mailer.Sent, 2)
	assert.Equal(t, "account_reactivated", f.mailer.Sent[1].Kind)
	assert.Equal(t, target.String()+"@x.com", f.mailer.Sent[1].To)
}

// Critério 3: a conta suspensa não entra (com a mensagem de suporte), não renova o token e
// o token de acesso já emitido é recusado na requisição seguinte (CheckAccount, lido do
// banco). Ao reativar, tudo volta.
func TestSuspendedAccount_LoginRefreshAndAccessRefused(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	auth := f.authFor()
	admin := f.adminUser(t)
	tokens, err := auth.Register(ctx, validInput("suspensa@example.com"))
	require.NoError(t, err)
	claims, err := auth.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	id := claims.UserID
	_, err = auth.CheckAccount(ctx, id)
	require.NoError(t, err)

	require.NoError(t, f.admin.SuspendUser(ctx, admin, id, "Golpe"))

	_, err = auth.Login(ctx, "suspensa@example.com", "senha123")
	var serr *service.AccountSuspendedError
	require.ErrorAs(t, err, &serr)
	assert.Equal(t, "Conta suspensa. Fale com o suporte pelo e-mail "+supportEmail, serr.Error())

	_, err = auth.Login(ctx, "suspensa@example.com", "senhaerrada")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials, "sem a senha certa, nada revela a suspensão")

	_, err = auth.Refresh(ctx, tokens.RefreshToken)
	assert.ErrorAs(t, err, &serr)

	_, err = auth.CheckAccount(ctx, id)
	assert.ErrorAs(t, err, &serr)

	require.NoError(t, f.admin.ReactivateUser(ctx, admin, id, ""))
	_, err = auth.Login(ctx, "suspensa@example.com", "senha123")
	assert.NoError(t, err)
	_, err = auth.Refresh(ctx, tokens.RefreshToken)
	assert.NoError(t, err)
	_, err = auth.CheckAccount(ctx, id)
	assert.NoError(t, err)
}

// Sem e-mail de suporte configurado, a mensagem usa o padrão.
func TestAccountSuspendedError_DefaultSupportEmail(t *testing.T) {
	err := &service.AccountSuspendedError{}
	assert.Equal(t, "Conta suspensa. Fale com o suporte pelo e-mail "+service.DefaultSupportEmail, err.Error())
}

// Critério 4: os anúncios da conta suspensa somem do feed (todos os alcances e a busca),
// o detalhe é 404 e ninguém os denuncia; não mudam de status e voltam como estavam ao
// reativar. O admin continua vendo-os na lista dele.
func TestSuspendedAccount_ListingsHiddenUntilReactivated(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	owner := f.user(t)
	viewer := f.user(t)
	other := f.user(t)
	hidden, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	paused, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, owner, paused.ID, domain.ListingPaused)
	require.NoError(t, err)
	visible, err := f.svc.Create(ctx, other, saleInput())
	require.NoError(t, err)

	feedIDs := func(scope service.FeedScope, q string) []uuid.UUID {
		t.Helper()
		page, err := f.svc.Feed(ctx, scope, "", q, 1, &viewer)
		require.NoError(t, err)
		ids := []uuid.UUID{}
		for _, l := range page.Items {
			ids = append(ids, l.ID)
		}
		return ids
	}

	require.NoError(t, f.admin.SuspendUser(ctx, admin, owner, "Golpe"))

	for _, scope := range []service.FeedScope{service.ScopeAll, service.ScopeNeighborhood, service.ScopeNeighbors} {
		assert.Equal(t, []uuid.UUID{visible.ID}, feedIDs(scope, ""), scope)
	}
	assert.Equal(t, []uuid.UUID{visible.ID}, feedIDs(service.ScopeAll, "bicicleta"), "busca")
	_, err = f.svc.Get(ctx, hidden.ID, &viewer)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.Get(ctx, hidden.ID, nil)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	err = f.report.Report(ctx, viewer, hidden.ID, service.ReportInput{Reason: domain.ReasonSpam, Details: "detalhes"})
	assert.ErrorIs(t, err, repository.ErrNotFound, "anúncio oculto não é denunciado")

	stored, err := f.listings.GetByID(ctx, hidden.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, stored.Status, "não muda de status")

	adminPage, err := f.svc.AdminList(ctx, admin, service.AdminListingQuery{UserID: owner.String()})
	require.NoError(t, err)
	assert.Len(t, adminPage.Items, 2, "o admin continua vendo os anúncios")

	require.NoError(t, f.admin.ReactivateUser(ctx, admin, owner, ""))
	assert.ElementsMatch(t, []uuid.UUID{hidden.ID, visible.ID}, feedIDs(service.ScopeAll, ""))
	got, err := f.svc.Get(ctx, hidden.ID, &viewer)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, got.Status)
	mine, err := f.svc.Mine(ctx, owner, "", 1)
	require.NoError(t, err)
	assert.Len(t, mine.Items, 2)
	stillPaused, err := f.listings.GetByID(ctx, paused.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingPaused, stillPaused.Status, "volta como estava")
}

// O job de expiração continua durante a suspensão.
func TestSuspendedAccount_ExpiryJobKeepsRunning(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	require.NoError(t, f.admin.SuspendUser(ctx, admin, owner, "Golpe"))

	*f.clock = t0.Add(service.ListingTTL + 1)
	require.NoError(t, f.svc.RunExpiryJob(ctx))

	stored, err := f.listings.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingExpired, stored.Status)
}

// A visão geral conta os suspensos.
func TestOverview_CountsSuspended(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	target := f.user(t)
	f.user(t)
	require.NoError(t, f.admin.SuspendUser(ctx, admin, target, "Golpe"))

	o, err := f.admin.Overview(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, o.Users.Suspended)
	assert.Equal(t, 3, o.Users.Total)
}
