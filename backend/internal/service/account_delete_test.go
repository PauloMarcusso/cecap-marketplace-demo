package service_test

import (
	"bytes"
	"context"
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

// failingFiles é um armazenamento cujo Delete sempre falha.
type failingFiles struct{ *memstore.Files }

func (failingFiles) Delete(context.Context, string) error { return errors.New("s3 fora do ar") }

type deleteFixture struct {
	*listingFixture
	auth *service.AuthService
}

func newDeleteFixture(t *testing.T) *deleteFixture {
	t.Helper()
	f := newListingFixture(t)
	auth := f.authFor()
	auth.Files = f.files
	auth.Notifier = f.mailer
	return &deleteFixture{listingFixture: f, auth: auth}
}

// register cadastra pelo AuthService (com senha de verdade) e devolve o ID.
func (f *deleteFixture) register(t *testing.T, email string) uuid.UUID {
	t.Helper()
	tokens, err := f.auth.Register(context.Background(), validInput(email))
	require.NoError(t, err)
	claims, err := f.auth.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	return claims.UserID
}

// listingWithPhoto grava um anúncio do usuário com uma foto no armazenamento e devolve o
// anúncio e a chave da foto.
func (f *deleteFixture) listingWithPhoto(t *testing.T, owner uuid.UUID, title string) (domain.Listing, string) {
	t.Helper()
	l := domain.Listing{
		ID: uuid.New(), UserID: owner, Title: title, Category: domain.CategoryGiveaway,
		ContactVisibility: domain.ContactRegistered, Status: domain.ListingActive,
		ExpiresAt: t0.Add(24 * time.Hour), CreatedAt: t0,
	}
	key := "listings/" + l.ID.String() + "/foto.jpg"
	require.NoError(t, f.files.Put(context.Background(), key, bytes.NewReader([]byte("x")), "image/jpeg"))
	l.Photos = []string{f.files.PublicURL(key)}
	require.NoError(t, f.listings.Create(context.Background(), l))
	return l, key
}

// Critérios 1 e 6: com a senha e a confirmação certas a conta some, o login falha, os
// anúncios saem do feed, as fotos saem do armazenamento e um e-mail confirma.
func TestDeleteAccount_Success(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	id := f.register(t, "apagar@example.com")
	l, key := f.listingWithPhoto(t, id, "Bicicleta")

	require.NoError(t, f.auth.DeleteAccount(ctx, " Apagar@Example.com ", "senha123", " APAGAR "))

	_, err := f.users.GetByID(ctx, id)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.auth.Login(ctx, "apagar@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)
	_, err = f.listings.GetByID(ctx, l.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.False(t, f.files.Has(key), "a foto sai do armazenamento")
	require.Len(t, f.mailer.Sent, 1)
	assert.Equal(t, memstore.SentEmail{To: "apagar@example.com", Kind: "account_deleted"}, f.mailer.Sent[0])
}

// Critério 2: confirmação ou senha errada recusa sem apagar nada.
func TestDeleteAccount_WrongConfirmationOrPassword(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	id := f.register(t, "fica@example.com")
	l, key := f.listingWithPhoto(t, id, "Fica")

	err := f.auth.DeleteAccount(ctx, "fica@example.com", "senha123", "apagar")
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "confirmation", verr.Field)
	assert.Equal(t, "Digite APAGAR para confirmar", verr.Message)
	err = f.auth.DeleteAccount(ctx, "fica@example.com", "senha123", "")
	assert.ErrorAs(t, err, &verr)

	err = f.auth.DeleteAccount(ctx, "fica@example.com", "errada123", "APAGAR")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)

	_, err = f.users.GetByID(ctx, id)
	assert.NoError(t, err)
	_, err = f.listings.GetByID(ctx, l.ID)
	assert.NoError(t, err)
	assert.True(t, f.files.Has(key))
	assert.Empty(t, f.mailer.Sent)
}

// E-mail sem conta dá o mesmo erro do login, para não revelar quem tem cadastro.
func TestDeleteAccount_UnknownEmailIsInvalidCredentials(t *testing.T) {
	f := newDeleteFixture(t)
	err := f.auth.DeleteAccount(context.Background(), "ninguem@example.com", "senha123", "APAGAR")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)
	assert.Empty(t, f.mailer.Sent)
}

// Falha no armazenamento só vai para o log: a conta já foi apagada e o e-mail sai.
func TestDeleteAccount_StorageFailureStillDeletes(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	f.auth.Files = failingFiles{f.files}
	id := f.register(t, "s3@example.com")
	f.listingWithPhoto(t, id, "Foto")

	require.NoError(t, f.auth.DeleteAccount(ctx, "s3@example.com", "senha123", "APAGAR"))

	_, err := f.users.GetByID(ctx, id)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Len(t, f.mailer.Sent, 1)
}

// Sem armazenamento configurado não há arquivos a apagar.
func TestDeleteAccount_NoFileStore(t *testing.T) {
	f := newDeleteFixture(t)
	f.auth.Files = nil
	id := f.register(t, "semfiles@example.com")
	f.listingWithPhoto(t, id, "Foto")
	require.NoError(t, f.auth.DeleteAccount(context.Background(), "semfiles@example.com", "senha123", "APAGAR"))
	_, err := f.users.GetByID(context.Background(), id)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// Critério 7: conta suspensa se apaga (a suspensão não barra) e o e-mail cadastra de novo.
func TestDeleteAccount_SuspendedCanDeleteAndEmailIsFree(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	id := f.register(t, "susp@example.com")
	require.NoError(t, f.admin.SuspendUser(ctx, admin, id, "Golpe"))
	f.mailer.Sent = nil

	require.NoError(t, f.auth.DeleteAccount(ctx, "susp@example.com", "senha123", "APAGAR"))

	_, err := f.users.GetByID(ctx, id)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.auth.Register(ctx, validInput("susp@example.com"))
	assert.NoError(t, err, "o mesmo e-mail cadastra de novo")
}

// Critério 5: o último admin não se apaga; havendo outro, apaga.
func TestDeleteAccount_LastAdminRefused(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	id := f.register(t, "admin@example.com")
	f.users.SetAdmin(id, true)

	err := f.auth.DeleteAccount(ctx, "admin@example.com", "senha123", "APAGAR")
	assert.ErrorIs(t, err, service.ErrLastAdminDelete)
	_, err = f.users.GetByID(ctx, id)
	assert.NoError(t, err)
	assert.Empty(t, f.mailer.Sent)

	other := f.register(t, "admin2@example.com")
	f.users.SetAdmin(other, true)
	require.NoError(t, f.auth.DeleteAccount(ctx, "admin@example.com", "senha123", "APAGAR"))
}

// Critério 6: o access token de uma conta apagada é recusado, e o refresh também.
func TestDeleteAccount_OldTokensRefused(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	tokens, err := f.auth.Register(ctx, validInput("tok@example.com"))
	require.NoError(t, err)
	claims, err := f.auth.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	_, err = f.auth.CheckAccount(ctx, claims.UserID)
	require.NoError(t, err)

	require.NoError(t, f.auth.DeleteAccount(ctx, "tok@example.com", "senha123", "APAGAR"))

	_, err = f.auth.CheckAccount(ctx, claims.UserID)
	assert.ErrorIs(t, err, service.ErrInvalidToken)
	_, err = f.auth.Refresh(ctx, tokens.RefreshToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken)
}

// Critério 4: as denúncias feitas pela pessoa somem; as dos outros sobre os anúncios dela
// ficam, soltas, resolvidas como apagado_pelo_dono.
func TestDeleteAccount_Reports(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	id := f.register(t, "dono@example.com")
	require.NoError(t, f.users.ConfirmEmail(ctx, id, t0))
	l, _ := f.listingWithPhoto(t, id, "Denunciado")
	reporter := f.user(t)
	require.NoError(t, f.report.Report(ctx, reporter, l.ID, reportIn(domain.ReasonScam, "detalhes")))
	other := f.user(t)
	otherListing, _ := f.listingWithPhoto(t, other, "Do outro")
	require.NoError(t, f.report.Report(ctx, id, otherListing.ID, reportIn(domain.ReasonSpam, "detalhes")))

	require.NoError(t, f.auth.DeleteAccount(ctx, "dono@example.com", "senha123", "APAGAR"))

	queue, err := f.report.OpenQueue(ctx, 1)
	require.NoError(t, err)
	assert.Empty(t, queue.Items, "nenhuma denúncia aberta sobrou")
	resolved, err := f.reports.Resolved(ctx, domain.ReportOwnerDeleted, 10, 0)
	require.NoError(t, err)
	require.Len(t, resolved, 1, "a do outro sobre o anúncio dela ficou, resolvida")
	assert.Equal(t, "Denunciado", resolved[0].ListingTitle)
}

// Só arquivos de anúncio saem do armazenamento: uma URL da loja fora de listings/ que
// estivesse nas fotos não é apagada.
func TestDeleteAccount_OnlyDeletesListingFiles(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	id := f.register(t, "prefixo@example.com")
	l, key := f.listingWithPhoto(t, id, "Mesa")
	other := "avatars/outra-coisa.jpg"
	require.NoError(t, f.files.Put(ctx, other, bytes.NewReader([]byte("x")), "image/jpeg"))
	l.Photos = append(l.Photos, f.files.PublicURL(other))
	require.NoError(t, f.listings.Update(ctx, l))

	require.NoError(t, f.auth.DeleteAccount(ctx, "prefixo@example.com", "senha123", "APAGAR"))

	assert.False(t, f.files.Has(key), "a foto do anúncio sai")
	assert.True(t, f.files.Has(other), "o arquivo fora de listings/ fica")
}

// Histórico do admin: apagar a conta troca o rótulo das linhas sobre ela por "Conta
// apagada" (o histórico lido pela tela volta assim); ação, data, admin e motivo ficam, as
// sobre os anúncios mantêm o título e as sobre outras contas não mudam.
func TestDeleteAccount_AnonymizesAdminHistory(t *testing.T) {
	f := newDeleteFixture(t)
	ctx := context.Background()
	id := f.register(t, "historico@example.com")
	l, _ := f.listingWithPhoto(t, id, "Bicicleta")
	admin := f.user(t)
	other := f.user(t)
	otherUser, err := f.users.GetByID(ctx, other)
	require.NoError(t, err)

	suspend := domain.AdminAction{ID: uuid.New(), AdminID: &admin, Action: domain.ActionSuspendUser,
		TargetType: domain.TargetUser, TargetID: &id, Reason: "motivo do admin", CreatedAt: t0}
	require.NoError(t, f.users.Suspend(ctx, suspend))
	remove := domain.AdminAction{ID: uuid.New(), AdminID: &admin, Action: domain.ActionRemoveListing,
		TargetType: domain.TargetListing, TargetID: &l.ID, TargetLabel: "Bicicleta", Reason: "golpe", CreatedAt: t0.Add(time.Minute)}
	require.NoError(t, f.listings.RemoveByAdmin(ctx, remove))
	otherSuspend := domain.AdminAction{ID: uuid.New(), AdminID: &admin, Action: domain.ActionSuspendUser,
		TargetType: domain.TargetUser, TargetID: &other, Reason: "outro", CreatedAt: t0.Add(2 * time.Minute)}
	require.NoError(t, f.users.Suspend(ctx, otherSuspend))

	require.NoError(t, f.auth.DeleteAccount(ctx, "historico@example.com", "senha123", "APAGAR"))

	got, err := f.actions.List(ctx, repository.AdminActionFilter{})
	require.NoError(t, err)
	byID := map[uuid.UUID]domain.AdminAction{}
	for _, a := range got {
		byID[a.ID] = a
		assert.NotContains(t, a.TargetLabel, "historico@example.com")
	}
	a := byID[suspend.ID]
	assert.Equal(t, "Conta apagada", a.TargetLabel)
	assert.Nil(t, a.TargetID)
	assert.Equal(t, domain.ActionSuspendUser, a.Action)
	assert.Equal(t, "motivo do admin", a.Reason)
	assert.True(t, a.CreatedAt.Equal(t0))
	require.NotNil(t, a.AdminID)
	assert.Equal(t, admin, *a.AdminID)
	assert.Equal(t, "Bicicleta", byID[remove.ID].TargetLabel)
	assert.Equal(t, repository.UserLabel(otherUser.Name, otherUser.Email), byID[otherSuspend.ID].TargetLabel)
}
