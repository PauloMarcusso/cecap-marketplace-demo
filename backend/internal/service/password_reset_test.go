package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// resetEmails são os e-mails de redefinição de senha enviados (o cadastro também manda
// o de confirmação, que não conta aqui).
func (f *confirmFixture) resetEmails() []memstore.SentEmail {
	var out []memstore.SentEmail
	for _, s := range f.mailer.Sent {
		if s.Kind == "password_reset" {
			out = append(out, s)
		}
	}
	return out
}

// lastResetToken é o token do último e-mail de redefinição enviado.
func (f *confirmFixture) lastResetToken(t *testing.T) string {
	t.Helper()
	sent := f.resetEmails()
	require.NotEmpty(t, sent)
	u, err := url.Parse(sent[len(sent)-1].Detail)
	require.NoError(t, err)
	token := u.Query().Get("token")
	require.NotEmpty(t, token)
	return token
}

func resetLinks(links *memstore.Links) []domain.OneTimeLink {
	var out []domain.OneTimeLink
	for _, l := range links.All() {
		if l.Kind == domain.LinkPasswordReset {
			out = append(out, l)
		}
	}
	return out
}

func TestRequestPasswordReset_KnownEmailCreatesLinkAndSends(t *testing.T) {
	f := newConfirmFixture()
	f.register(t, "esqueci@example.com")

	require.NoError(t, f.svc.RequestPasswordReset(context.Background(), "  Esqueci@Example.com "))

	sent := f.resetEmails()
	require.Len(t, sent, 1)
	assert.Equal(t, "esqueci@example.com", sent[0].To)
	assert.True(t, strings.HasPrefix(sent[0].Detail, "http://app.test/reset-password?token="), sent[0].Detail)

	token := f.lastResetToken(t)
	stored := resetLinks(f.links)
	require.Len(t, stored, 1)
	sum := sha256.Sum256([]byte(token))
	assert.Equal(t, hex.EncodeToString(sum[:]), stored[0].TokenHash, "o banco guarda só o hash")
	assert.Equal(t, f.now.Add(time.Hour), stored[0].ExpiresAt, "o link vale 1 hora")
}

// E-mail sem conta: mesma resposta (nenhum erro), nenhum link e nenhum e-mail.
func TestRequestPasswordReset_UnknownEmailSameAnswerNoEmail(t *testing.T) {
	f := newConfirmFixture()
	f.register(t, "existe@example.com")
	before := len(f.mailer.Sent)

	require.NoError(t, f.svc.RequestPasswordReset(context.Background(), "nao-existe@example.com"))

	assert.Len(t, f.mailer.Sent, before, "nenhum e-mail sai")
	assert.Empty(t, resetLinks(f.links))
}

func TestRequestPasswordReset_InvalidEmail(t *testing.T) {
	f := newConfirmFixture()
	for _, email := range []string{"", "   ", "sem-arroba"} {
		err := f.svc.RequestPasswordReset(context.Background(), email)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, email)
		assert.Equal(t, "email", verr.Field)
	}
}

func TestRequestPasswordReset_NewRequestInvalidatesPrevious(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.register(t, "dois@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "dois@example.com"))
	old := f.lastResetToken(t)

	f.now = f.now.Add(time.Minute)
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "dois@example.com"))
	require.Len(t, f.resetEmails(), 2)
	fresh := f.lastResetToken(t)
	assert.NotEqual(t, old, fresh)

	assert.ErrorIs(t, f.svc.ResetPassword(ctx, old, "novasenha1"), service.ErrInvalidResetLink, "o link anterior deixa de valer")
	require.NoError(t, f.svc.ResetPassword(ctx, fresh, "novasenha1"))
}

// Segundo pedido em menos de 1 minuto: mesma resposta, mas nenhum e-mail novo, e o link
// anterior continua valendo.
func TestRequestPasswordReset_WithinOneMinuteSendsNothing(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.register(t, "pressa@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "pressa@example.com"))
	first := f.lastResetToken(t)

	f.now = f.now.Add(59 * time.Second)
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "pressa@example.com"))
	assert.Len(t, f.resetEmails(), 1, "pedido dentro de 1 minuto não manda e-mail")
	require.NoError(t, f.svc.ResetPassword(ctx, first, "novasenha1"), "o link anterior continua valendo")

	f.now = f.now.Add(time.Second)
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "pressa@example.com"))
	assert.Len(t, f.resetEmails(), 2, "passado 1 minuto, o pedido manda e-mail de novo")
}

func TestResetPassword_ChangesPasswordOnce(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.register(t, "troca@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "troca@example.com"))
	token := f.lastResetToken(t)

	require.NoError(t, f.svc.ResetPassword(ctx, token, "novasenha1"))

	_, err := f.svc.Login(ctx, "troca@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials, "a senha antiga não entra mais")
	_, err = f.svc.Login(ctx, "troca@example.com", "novasenha1")
	assert.NoError(t, err, "a nova entra")

	assert.ErrorIs(t, f.svc.ResetPassword(ctx, token, "outrasenha1"), service.ErrInvalidResetLink, "link usado")
	assert.Empty(t, resetLinks(f.links), "depois da troca, os links de redefinição saem")
}

func TestResetPassword_ExpiredOrUnknownToken(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.register(t, "venceu@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "venceu@example.com"))
	token := f.lastResetToken(t)

	assert.ErrorIs(t, f.svc.ResetPassword(ctx, "nao-existe", "novasenha1"), service.ErrInvalidResetLink)
	assert.ErrorIs(t, f.svc.ResetPassword(ctx, "", "novasenha1"), service.ErrInvalidResetLink)

	f.now = f.now.Add(time.Hour + time.Second)
	assert.ErrorIs(t, f.svc.ResetPassword(ctx, token, "novasenha1"), service.ErrInvalidResetLink, "vencido")
	_, err := f.svc.Login(ctx, "venceu@example.com", "senha123")
	assert.NoError(t, err, "a senha não mudou")
}

// A senha nova segue as regras do cadastro; recusada, o link continua valendo.
func TestResetPassword_PasswordRulesFromRegister(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.register(t, "regra@example.com")
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "regra@example.com"))
	token := f.lastResetToken(t)

	for _, pw := range []string{"curta", strings.Repeat("a", 73)} {
		err := f.svc.ResetPassword(ctx, token, pw)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, pw)
		assert.Equal(t, "password", verr.Field)
	}
	require.NoError(t, f.svc.ResetPassword(ctx, token, "agora-sim"))
}

// Refresh tokens emitidos antes da troca são recusados; os emitidos depois valem, mesmo
// no mesmo segundo da troca (o token traz a versão da senha, ver session_cutoff_test.go).
func TestResetPassword_RefusesRefreshTokensIssuedBefore(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.now = time.Date(2026, 11, 2, 10, 0, 0, 500_000_000, time.UTC)
	before, err := f.svc.Register(ctx, validInput("sessao@example.com"))
	require.NoError(t, err)

	f.now = f.now.Add(30 * time.Second) // 10:00:30.5
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "sessao@example.com"))
	f.now = f.now.Add(-250 * time.Millisecond) // 10:00:30.25: a troca
	require.NoError(t, f.svc.ResetPassword(ctx, f.lastResetToken(t), "novasenha1"))

	f.now = f.now.Add(500 * time.Millisecond) // 10:00:30.75, mesmo segundo da troca
	after, err := f.svc.Login(ctx, "sessao@example.com", "novasenha1")
	require.NoError(t, err)

	_, err = f.svc.Refresh(ctx, before.RefreshToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken, "emitido antes da troca")
	_, err = f.svc.Refresh(ctx, after.RefreshToken)
	assert.NoError(t, err, "login no mesmo segundo da troca não é recusado")

	f.now = f.now.Add(time.Hour)
	_, err = f.svc.Refresh(ctx, after.RefreshToken)
	assert.NoError(t, err)
	_, err = f.svc.ValidateAccessToken(before.AccessToken)
	assert.Error(t, err, "o access token antigo só vence pelo prazo de 15 minutos")
}

// Com AsyncNotify, o pedido responde sem esperar o banco nem o SMTP, exista ou não o
// e-mail: o tempo de resposta não denuncia quem tem conta.
func TestRequestPasswordReset_AsyncDoesNotWait(t *testing.T) {
	f := newConfirmFixture()
	f.register(t, "lento@example.com")
	slow := &blockingResetNotifier{Notifier: f.mailer, started: make(chan struct{}), release: make(chan struct{}), sent: make(chan struct{})}
	f.svc.Notifier = slow
	f.svc.AsyncNotify = true

	done := make(chan error, 1)
	go func() { done <- f.svc.RequestPasswordReset(context.Background(), "lento@example.com") }()

	<-slow.started
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("RequestPasswordReset esperou o envio do e-mail")
	}
	close(slow.release)
	<-slow.sent
	require.Len(t, f.resetEmails(), 1)
}

// Um panic no envio em segundo plano não derruba a API: sem o recover, o panic na goroutine
// encerraria o binário de teste inteiro.
func TestRequestPasswordReset_AsyncPanicIsRecovered(t *testing.T) {
	f := newConfirmFixture()
	f.register(t, "panico@example.com")
	called := make(chan struct{})
	f.svc.Notifier = &panickingResetNotifier{Notifier: f.mailer, called: called}
	f.svc.AsyncNotify = true

	require.NoError(t, f.svc.RequestPasswordReset(context.Background(), "panico@example.com"))
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("o envio em segundo plano não rodou")
	}
	time.Sleep(50 * time.Millisecond) // dá tempo de o panic sair do PasswordReset e chegar ao recover
}

type panickingResetNotifier struct {
	*memstore.Notifier
	called chan struct{}
}

func (n *panickingResetNotifier) PasswordReset(string, string, string) error {
	close(n.called)
	panic("SMTP explodiu")
}

type blockingResetNotifier struct {
	*memstore.Notifier
	started chan struct{}
	release chan struct{}
	sent    chan struct{}
}

func (n *blockingResetNotifier) PasswordReset(to, name, resetURL string) error {
	close(n.started)
	<-n.release
	defer close(n.sent)
	return n.Notifier.PasswordReset(to, name, resetURL)
}
