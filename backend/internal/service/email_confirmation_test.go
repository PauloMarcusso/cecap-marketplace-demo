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
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type confirmFixture struct {
	svc    *service.AuthService
	users  *memstore.Users
	links  *memstore.Links
	mailer *memstore.Notifier
	now    time.Time
}

func newConfirmFixture() *confirmFixture {
	f := &confirmFixture{
		users: memstore.NewUsers(), mailer: memstore.NewNotifier(),
		now: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC),
	}
	f.links = memstore.NewLinks(f.users)
	f.svc = service.NewAuthService(f.users, testSecret)
	f.svc.Links = f.links
	f.svc.Notifier = f.mailer
	f.svc.AppURL = "http://app.test"
	f.svc.Now = func() time.Time { return f.now }
	return f
}

// register cadastra e devolve o ID do usuário.
func (f *confirmFixture) register(t *testing.T, email string) uuid.UUID {
	t.Helper()
	tokens, err := f.svc.Register(context.Background(), validInput(email))
	require.NoError(t, err)
	claims, err := f.svc.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	return claims.UserID
}

// lastToken é o token do último e-mail de confirmação enviado.
func (f *confirmFixture) lastToken(t *testing.T) string {
	t.Helper()
	require.NotEmpty(t, f.mailer.Sent)
	last := f.mailer.Sent[len(f.mailer.Sent)-1]
	require.Equal(t, "email_confirmation", last.Kind)
	u, err := url.Parse(last.Detail)
	require.NoError(t, err)
	token := u.Query().Get("token")
	require.NotEmpty(t, token)
	return token
}

func (f *confirmFixture) confirmed(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	p, err := f.svc.Me(context.Background(), id)
	require.NoError(t, err)
	return p.EmailConfirmed
}

func TestRegister_SendsConfirmationLink(t *testing.T) {
	f := newConfirmFixture()
	id := f.register(t, "nova@example.com")

	require.Len(t, f.mailer.Sent, 1)
	sent := f.mailer.Sent[0]
	assert.Equal(t, "nova@example.com", sent.To)
	assert.Equal(t, "email_confirmation", sent.Kind)
	assert.True(t, strings.HasPrefix(sent.Detail, "http://app.test/confirm-email?token="), sent.Detail)
	assert.False(t, f.confirmed(t, id), "conta recém-criada ainda não está confirmada")

	token := f.lastToken(t)
	stored := f.links.All()
	require.Len(t, stored, 1)
	sum := sha256.Sum256([]byte(token))
	assert.Equal(t, hex.EncodeToString(sum[:]), stored[0].TokenHash, "o banco guarda só o hash")
	assert.NotEqual(t, token, stored[0].TokenHash)
	assert.Equal(t, domain.LinkEmailConfirmation, stored[0].Kind)
	assert.Equal(t, f.now.Add(24*time.Hour), stored[0].ExpiresAt, "o link vale 24 horas")
}

func TestConfirmEmail_ValidTokenConfirmsOnlyOnce(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "c@example.com")
	token := f.lastToken(t)

	require.NoError(t, f.svc.ConfirmEmail(ctx, token))
	assert.True(t, f.confirmed(t, id))

	assert.ErrorIs(t, f.svc.ConfirmEmail(ctx, token), service.ErrInvalidLink, "link usado")
}

func TestConfirmEmail_ExpiredToken(t *testing.T) {
	f := newConfirmFixture()
	id := f.register(t, "exp@example.com")
	token := f.lastToken(t)

	f.now = f.now.Add(24*time.Hour + time.Second)

	assert.ErrorIs(t, f.svc.ConfirmEmail(context.Background(), token), service.ErrInvalidLink)
	assert.False(t, f.confirmed(t, id))
}

func TestConfirmEmail_UnknownToken(t *testing.T) {
	f := newConfirmFixture()
	f.register(t, "u@example.com")

	assert.ErrorIs(t, f.svc.ConfirmEmail(context.Background(), "nao-existe"), service.ErrInvalidLink)
	assert.ErrorIs(t, f.svc.ConfirmEmail(context.Background(), ""), service.ErrInvalidLink)
}

func TestResendConfirmation_InvalidatesPreviousLink(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "r@example.com")
	old := f.lastToken(t)

	f.now = f.now.Add(time.Minute)
	require.NoError(t, f.svc.ResendConfirmation(ctx, id))
	require.Len(t, f.mailer.Sent, 2)
	assert.Equal(t, "r@example.com", f.mailer.Sent[1].To)
	fresh := f.lastToken(t)
	assert.NotEqual(t, old, fresh)

	assert.ErrorIs(t, f.svc.ConfirmEmail(ctx, old), service.ErrInvalidLink, "o link anterior deixa de valer")
	require.NoError(t, f.svc.ConfirmEmail(ctx, fresh))
	assert.True(t, f.confirmed(t, id))
}

func TestResendConfirmation_RefusedWithinOneMinute(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "rl@example.com")

	assert.ErrorIs(t, f.svc.ResendConfirmation(ctx, id), service.ErrResendTooSoon, "logo após o cadastro")

	f.now = f.now.Add(time.Minute)
	require.NoError(t, f.svc.ResendConfirmation(ctx, id))

	f.now = f.now.Add(59 * time.Second)
	assert.ErrorIs(t, f.svc.ResendConfirmation(ctx, id), service.ErrResendTooSoon, "segundo reenvio em menos de 1 minuto")
	assert.Len(t, f.mailer.Sent, 2, "reenvio recusado não manda e-mail")

	f.now = f.now.Add(time.Second)
	assert.NoError(t, f.svc.ResendConfirmation(ctx, id))
}

func TestResendConfirmation_AlreadyConfirmed(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "ok@example.com")
	require.NoError(t, f.svc.ConfirmEmail(ctx, f.lastToken(t)))

	f.now = f.now.Add(time.Hour)
	assert.ErrorIs(t, f.svc.ResendConfirmation(ctx, id), service.ErrEmailAlreadyConfirmed)
}

// Sem loja de links (seed), o cadastro não manda e-mail nem falha.
func TestRegister_WithoutLinksSendsNothing(t *testing.T) {
	users := memstore.NewUsers()
	mailer := memstore.NewNotifier()
	svc := service.NewAuthService(users, testSecret)
	svc.Notifier = mailer

	_, err := svc.Register(context.Background(), validInput("seed@example.com"))
	require.NoError(t, err)
	assert.Empty(t, mailer.Sent)
}

// blockingNotifier segura o envio da confirmação até o teste liberar.
type blockingNotifier struct {
	*memstore.Notifier
	started chan struct{}
	release chan struct{}
	sent    chan struct{}
}

func (n *blockingNotifier) EmailConfirmation(to, name, confirmURL string) error {
	close(n.started)
	<-n.release
	defer close(n.sent)
	return n.Notifier.EmailConfirmation(to, name, confirmURL)
}

// Com AsyncNotify, SMTP travado não prende o cadastro: o link já está no banco e o
// e-mail sai depois.
func TestRegister_AsyncNotifyDoesNotWaitForEmail(t *testing.T) {
	f := newConfirmFixture()
	slow := &blockingNotifier{Notifier: f.mailer, started: make(chan struct{}), release: make(chan struct{}), sent: make(chan struct{})}
	f.svc.Notifier = slow
	f.svc.AsyncNotify = true

	done := make(chan error, 1)
	go func() {
		_, err := f.svc.Register(context.Background(), validInput("async@example.com"))
		done <- err
	}()

	<-slow.started // o envio começou e está bloqueado
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Register esperou o envio do e-mail")
	}
	assert.Len(t, f.links.All(), 1, "o link é gravado antes de responder")

	close(slow.release)
	<-slow.sent
	require.Len(t, f.mailer.Sent, 1)
	assert.Equal(t, "async@example.com", f.mailer.Sent[0].To)
}

// Um panic no envio da confirmação em segundo plano não derruba a API: sem o recover, o
// panic na goroutine encerraria o binário de teste inteiro.
func TestRegister_AsyncPanicIsRecovered(t *testing.T) {
	f := newConfirmFixture()
	called := make(chan struct{})
	f.svc.Notifier = &panickingConfirmNotifier{Notifier: f.mailer, called: called}
	f.svc.AsyncNotify = true

	_, err := f.svc.Register(context.Background(), validInput("panico@example.com"))
	require.NoError(t, err)
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("o envio em segundo plano não rodou")
	}
	time.Sleep(50 * time.Millisecond) // dá tempo de o panic sair do EmailConfirmation e chegar ao recover
}

type panickingConfirmNotifier struct {
	*memstore.Notifier
	called chan struct{}
}

func (n *panickingConfirmNotifier) EmailConfirmation(string, string, string) error {
	close(n.called)
	panic("SMTP explodiu")
}
