package service_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateProfile_SavesAndMeReturnsNewValues(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "perfil@example.com")
	before, err := f.svc.Me(ctx, id)
	require.NoError(t, err)

	got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{
		Name: str("  Maria Souza "), Phone: str("(11) 97777-0000"), WhatsApp: str("11 96666-0000"), Complement: str(" Bloco 3, ap 12 "),
	})
	require.NoError(t, err)

	me, err := f.svc.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, me, got, "a resposta é o mesmo perfil do /me")
	assert.Equal(t, "Maria Souza", me.Name)
	assert.Equal(t, "11977770000", me.Phone, "telefone só com dígitos, como no cadastro")
	assert.Equal(t, "11966660000", me.WhatsApp)
	assert.Equal(t, "Bloco 3, ap 12", me.Complement)

	// O resto do cadastro fica como estava.
	assert.Equal(t, before.Email, me.Email)
	assert.Equal(t, before.CEP, me.CEP)
	assert.Equal(t, before.Street, me.Street)
	assert.Equal(t, before.Number, me.Number)
	assert.Equal(t, before.Neighborhood, me.Neighborhood)
	assert.Equal(t, before.NeighborhoodID, me.NeighborhoodID)
	assert.Equal(t, before.IsAdmin, me.IsAdmin)
	assert.Equal(t, before.PasswordHash, me.PasswordHash)
}

func str(s string) *string { return &s }

// PATCH de verdade: campo ausente fica como está; só o que veio no corpo muda.
func TestUpdateProfile_MissingFieldsKeepTheirValues(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "parcial@example.com")
	_, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{
		Name: str("Maria"), Phone: str("11988880000"), WhatsApp: str("11977770000"), Complement: str("Casa 2"),
	})
	require.NoError(t, err)

	got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria Souza")})
	require.NoError(t, err)
	assert.Equal(t, "Maria Souza", got.Name)
	assert.Equal(t, "11988880000", got.Phone)
	assert.Equal(t, "11977770000", got.WhatsApp)
	assert.Equal(t, "Casa 2", got.Complement)

	// Tirar o telefone com o WhatsApp mantido vale; tirar os dois, não.
	got, err = f.svc.UpdateProfile(ctx, id, service.ProfileInput{Phone: str("")})
	require.NoError(t, err)
	assert.Equal(t, "", got.Phone)
	_, err = f.svc.UpdateProfile(ctx, id, service.ProfileInput{WhatsApp: str("")})
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "phone", verr.Field)
}

func TestUpdateProfile_ComplementCanBeCleared(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "compl@example.com")
	_, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria"), Phone: str("11988880000"), Complement: str("Casa 2")})
	require.NoError(t, err)

	got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria"), Phone: str("11988880000"), Complement: str("   ")})
	require.NoError(t, err)
	assert.Equal(t, "", got.Complement)
}

func TestUpdateProfile_Validation(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "valida@example.com")

	cases := map[string]struct {
		in    service.ProfileInput
		field string
	}{
		"nome vazio":                {service.ProfileInput{Name: str("   "), Phone: str("11988880000")}, "name"},
		"sem telefone nem WhatsApp": {service.ProfileInput{Name: str("Maria"), Phone: str(""), WhatsApp: str("")}, "phone"},
		"telefone sem dígitos":      {service.ProfileInput{Name: str("Maria"), Phone: str("abc"), WhatsApp: str(" - ")}, "phone"},
	}
	for name, tc := range cases {
		_, err := f.svc.UpdateProfile(ctx, id, tc.in)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, name)
		assert.Equal(t, tc.field, verr.Field, name)
	}

	me, err := f.svc.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Maria", me.Name, "a recusa não grava nada")
	assert.Equal(t, "11988880000", me.Phone)
}

// Na edição basta um entre telefone e WhatsApp (no cadastro o telefone é obrigatório).
func TestUpdateProfile_OnlyWhatsAppIsEnough(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "zap@example.com")

	got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria"), Phone: str(""), WhatsApp: str("(11) 95555-0000")})
	require.NoError(t, err)
	assert.Equal(t, "", got.Phone)
	assert.Equal(t, "11955550000", got.WhatsApp)
}

// O perfil devolvido recalcula a recusa de anunciar: sem e-mail confirmado, continua a
// recusa do e-mail; confirmado, nenhuma.
func TestUpdateProfile_RecomputesPublishRefusal(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "recusa@example.com")

	got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria"), WhatsApp: str("11955550000")})
	require.NoError(t, err)
	assert.False(t, got.EmailConfirmed)
	assert.Equal(t, service.ConfirmEmailToPublish, got.PublishRefusal)

	require.NoError(t, f.users.ConfirmEmail(ctx, id, f.now))
	hood := uuid.New() // o fixture não liga bairro; o perfil completo precisa de um
	f.users.Edit(id, func(u *domain.User) { u.NeighborhoodID = &hood })
	got, err = f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria"), WhatsApp: str("11955550000")})
	require.NoError(t, err)
	assert.True(t, got.EmailConfirmed)
	assert.Empty(t, got.PublishRefusal)
}

func TestUpdateProfile_UnknownUser(t *testing.T) {
	f := newConfirmFixture()
	_, err := f.svc.UpdateProfile(context.Background(), uuid.New(), service.ProfileInput{Name: str("Maria"), Phone: str("11988880000")})
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestChangePassword_WrongCurrentPassword(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "errada@example.com")

	_, err := f.svc.ChangePassword(ctx, id, "naoeessa1", "novasenha1")
	assert.ErrorIs(t, err, service.ErrWrongCurrentPassword)
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "current_password", verr.Field)
	assert.Equal(t, "senha atual incorreta", verr.Message)

	_, err = f.svc.Login(ctx, "errada@example.com", "senha123")
	assert.NoError(t, err, "a senha não mudou")
}

// A senha nova é validada antes da atual (é barato e não revela nada): senha nova curta
// recusa no campo password com a mensagem da redefinição, mesmo com a atual errada.
func TestChangePassword_NewPasswordRules(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "regra@example.com")

	for _, current := range []string{"senha123", "errada99"} {
		_, err := f.svc.ChangePassword(ctx, id, current, "curta")
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, current)
		assert.Equal(t, "password", verr.Field)
		assert.Equal(t, "a senha precisa ter ao menos 8 caracteres", verr.Message)
	}
	_, err := f.svc.Login(ctx, "regra@example.com", "senha123")
	assert.NoError(t, err, "a senha não mudou")
}

// Depois da troca: a senha antiga não entra, a nova entra, o refresh token de outra
// sessão (emitido num segundo anterior) é recusado e os tokens novos funcionam.
func TestChangePassword_EndsOtherSessionsAndIssuesNewTokens(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	other, err := f.svc.Register(ctx, validInput("sessoes@example.com")) // outra sessão
	require.NoError(t, err)
	claims, err := f.svc.ValidateAccessToken(other.AccessToken)
	require.NoError(t, err)
	id := claims.UserID

	f.now = f.now.Add(30 * time.Second)
	fresh, err := f.svc.ChangePassword(ctx, id, "senha123", "novasenha1")
	require.NoError(t, err)
	require.NotEmpty(t, fresh.AccessToken)
	require.NotEmpty(t, fresh.RefreshToken)

	_, err = f.svc.Refresh(ctx, other.RefreshToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken, "a outra sessão perde o refresh")

	got, err := f.svc.ValidateAccessToken(fresh.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, id, got.UserID)
	_, err = f.svc.Refresh(ctx, fresh.RefreshToken)
	assert.NoError(t, err, "a sessão atual continua com os tokens novos")

	_, err = f.svc.Login(ctx, "sessoes@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials, "a senha antiga não entra mais")
	_, err = f.svc.Login(ctx, "sessoes@example.com", "novasenha1")
	assert.NoError(t, err)
}

func TestChangePassword_UnknownUser(t *testing.T) {
	f := newConfirmFixture()
	_, err := f.svc.ChangePassword(context.Background(), uuid.New(), "senha123", "novasenha1")
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// A troca logada invalida os links de redefinição pendentes, como a própria redefinição
// faz: um link pedido antes da troca não pode desfazê-la.
func TestChangePassword_InvalidatesPendingResetLinks(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "pendente@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "pendente@example.com"))
	link := f.lastResetToken(t)

	_, err := f.svc.ChangePassword(ctx, id, "senha123", "novasenha1")
	require.NoError(t, err)

	assert.ErrorIs(t, f.svc.ResetPassword(ctx, link, "outrasenha1"), service.ErrInvalidResetLink)
	_, err = f.svc.Login(ctx, "pendente@example.com", "novasenha1")
	assert.NoError(t, err, "a senha da troca continua valendo")
}
