package service_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sentOf devolve "destino|detalhe" dos e-mails enviados do tipo kind.
func (f *confirmFixture) sentOf(kind string) []string {
	var out []string
	for _, s := range f.mailer.Sent {
		if s.Kind == kind {
			out = append(out, s.To+"|"+s.Detail)
		}
	}
	return out
}

// changeLinks são os links de troca de e-mail guardados (o cadastro deixa o de confirmação).
func (f *confirmFixture) changeLinks() []domain.OneTimeLink {
	var out []domain.OneTimeLink
	for _, l := range f.links.All() {
		if l.Kind == domain.LinkEmailChange {
			out = append(out, l)
		}
	}
	return out
}

func (f *confirmFixture) changeToken(t *testing.T) string {
	t.Helper()
	var last string
	for _, s := range f.mailer.Sent {
		if s.Kind == "email_change" {
			last = s.Detail
		}
	}
	require.NotEmpty(t, last)
	u, err := url.Parse(last)
	require.NoError(t, err)
	return u.Query().Get("token")
}

// Critério 7: o link vai para o e-mail novo, o aviso (sem link) para o antigo, e o login
// segue com o antigo até confirmar.
func TestRequestEmailChange_LinkToNewNoticeToOld(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com")
	f.mailer.Sent = nil

	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "  Novo@Example.com ", "senha123"))

	links := f.sentOf("email_change")
	require.Len(t, links, 1)
	assert.True(t, strings.HasPrefix(links[0], "novo@example.com|http://app.test/confirm-email-change?token="), links[0])
	notice := f.sentOf("email_change_notice")
	require.Len(t, notice, 1)
	assert.Equal(t, "velho@example.com|", notice[0], "aviso sem link")

	stored := f.changeLinks()
	require.Len(t, stored, 1)
	assert.Equal(t, domain.LinkEmailChange, stored[0].Kind)
	assert.Equal(t, "novo@example.com", stored[0].NewEmail)
	assert.Equal(t, f.now.Add(24*time.Hour), stored[0].ExpiresAt)
	assert.NotContains(t, stored[0].TokenHash, f.changeToken(t), "só o hash é guardado")

	_, err := f.svc.Login(ctx, "velho@example.com", "senha123")
	require.NoError(t, err)
	_, err = f.svc.Login(ctx, "novo@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)
}

func TestRequestEmailChange_Refusals(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com")
	f.register(t, "outra@example.com")
	f.mailer.Sent = nil

	err := f.svc.RequestEmailChange(ctx, id, "novo@example.com", "errada123")
	assert.ErrorIs(t, err, service.ErrWrongCurrentPassword)

	err = f.svc.RequestEmailChange(ctx, id, "sem-arroba", "senha123")
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "email", verr.Field)

	err = f.svc.RequestEmailChange(ctx, id, " VELHO@example.com", "senha123")
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "email", verr.Field, "igual ao atual")

	err = f.svc.RequestEmailChange(ctx, id, "outra@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrEmailTaken)

	assert.Empty(t, f.mailer.Sent, "nada enviado nas recusas")
	assert.Empty(t, f.changeLinks())
}

func TestRequestEmailChange_GapAndReplacement(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com")

	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "um@example.com", "senha123"))
	first := f.changeToken(t)
	assert.ErrorIs(t, f.svc.RequestEmailChange(ctx, id, "dois@example.com", "senha123"), service.ErrResendTooSoon)

	f.now = f.now.Add(service.ConfirmResendDelay + time.Second)
	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "dois@example.com", "senha123"))

	// Critério 8: o novo pedido invalida o anterior.
	assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, first), service.ErrInvalidLink)
	require.NoError(t, f.svc.ConfirmEmailChange(ctx, f.changeToken(t)))
	_, err := f.svc.Login(ctx, "dois@example.com", "senha123")
	require.NoError(t, err)
}

// Critério 8: confirmar troca o e-mail, já confirmado; o antigo deixa de entrar.
func TestConfirmEmailChange_SwapsAndConfirms(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com") // cadastro sem confirmar
	require.False(t, f.confirmed(t, id))
	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "novo@example.com", "senha123"))
	token := f.changeToken(t)

	require.NoError(t, f.svc.ConfirmEmailChange(ctx, token))
	assert.True(t, f.confirmed(t, id))
	p, err := f.svc.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "novo@example.com", p.Email)
	_, err = f.svc.Login(ctx, "novo@example.com", "senha123")
	require.NoError(t, err)
	_, err = f.svc.Login(ctx, "velho@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)

	assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, token), service.ErrInvalidLink, "uso único")
	assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, ""), service.ErrInvalidLink)
	assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, "lixo"), service.ErrInvalidLink)
}

func TestConfirmEmailChange_Expired(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com")
	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "novo@example.com", "senha123"))
	token := f.changeToken(t)
	f.now = f.now.Add(24*time.Hour + time.Second)
	assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, token), service.ErrInvalidLink)
}

// Critério 8: e-mail que outra conta passou a usar entre o pedido e a confirmação: 409.
func TestConfirmEmailChange_TakenMeanwhile(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com")
	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "novo@example.com", "senha123"))
	token := f.changeToken(t)
	f.register(t, "novo@example.com")

	assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, token), service.ErrEmailTaken)
	p, err := f.svc.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "velho@example.com", p.Email)
}

// Links de redefinição e de confirmação mandados ao e-mail antigo deixam de valer.
func TestConfirmEmailChange_DropsOldAddressLinks(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "velho@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "velho@example.com"))
	require.NoError(t, f.svc.RequestEmailChange(ctx, id, "novo@example.com", "senha123"))
	require.NoError(t, f.svc.ConfirmEmailChange(ctx, f.changeToken(t)))
	assert.Empty(t, f.links.All())
}

// Trocar a senha (logado) ou redefini-la pelo link cancela o pedido de troca de e-mail
// pendente: o link do invasor não vale mais.
func TestEmailChange_PasswordChangeCancelsPendingRequest(t *testing.T) {
	ctx := context.Background()
	t.Run("troca logada", func(t *testing.T) {
		f := newConfirmFixture()
		id := f.register(t, "velho@example.com")
		require.NoError(t, f.svc.RequestEmailChange(ctx, id, "novo@example.com", "senha123"))
		token := f.changeToken(t)
		_, err := f.svc.ChangePassword(ctx, id, "senha123", "outrasenha456")
		require.NoError(t, err)
		assert.Empty(t, f.changeLinks())
		assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, token), service.ErrInvalidLink)
	})
	t.Run("redefinição pelo link", func(t *testing.T) {
		f := newConfirmFixture()
		id := f.register(t, "velho@example.com")
		require.NoError(t, f.svc.RequestPasswordReset(ctx, "velho@example.com"))
		var reset string
		for _, s := range f.mailer.Sent {
			if s.Kind == "password_reset" {
				u, err := url.Parse(s.Detail)
				require.NoError(t, err)
				reset = u.Query().Get("token")
			}
		}
		require.NotEmpty(t, reset)
		require.NoError(t, f.svc.RequestEmailChange(ctx, id, "novo@example.com", "senha123"))
		token := f.changeToken(t)
		require.NoError(t, f.svc.ResetPassword(ctx, reset, "outrasenha456"))
		assert.Empty(t, f.changeLinks())
		assert.ErrorIs(t, f.svc.ConfirmEmailChange(ctx, token), service.ErrInvalidLink)
	})
}
