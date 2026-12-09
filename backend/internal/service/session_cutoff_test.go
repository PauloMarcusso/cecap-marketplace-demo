package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"example.com/cecap-marketplace/internal/service"
)

// A troca de senha logada existe para tirar quem tem um token roubado. Um refresh token
// emitido antes da troca, ainda que no mesmo segundo, não pode sobreviver a ela; os tokens
// emitidos depois (os da própria troca e um login logo em seguida) valem.
func TestChangePassword_RefusesRefreshIssuedEarlierInTheSameSecond(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.now = time.Date(2026, 11, 2, 12, 0, 5, 200_000_000, time.UTC) // 12:00:05.2
	other, err := f.svc.Register(ctx, validInput("mesmosegundo@example.com"))
	require.NoError(t, err)
	claims, err := f.svc.ValidateAccessToken(other.AccessToken)
	require.NoError(t, err)

	f.now = f.now.Add(500 * time.Millisecond) // 12:00:05.7, mesmo segundo
	fresh, err := f.svc.ChangePassword(ctx, claims.UserID, "senha123", "novasenha1")
	require.NoError(t, err)

	_, err = f.svc.Refresh(ctx, other.RefreshToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken, "emitido antes da troca, no mesmo segundo")
	_, err = f.svc.Refresh(ctx, fresh.RefreshToken)
	assert.NoError(t, err, "os tokens da própria troca valem")

	f.now = f.now.Add(100 * time.Millisecond) // 12:00:05.8
	after, err := f.svc.Login(ctx, "mesmosegundo@example.com", "novasenha1")
	require.NoError(t, err)
	_, err = f.svc.Refresh(ctx, after.RefreshToken)
	assert.NoError(t, err, "login logo depois da troca vale")
}

func TestResetPassword_RefusesRefreshIssuedEarlierInTheSameSecond(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.now = time.Date(2026, 11, 2, 10, 0, 30, 100_000_000, time.UTC) // 10:00:30.1
	before, err := f.svc.Register(ctx, validInput("reset-segundo@example.com"))
	require.NoError(t, err)
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "reset-segundo@example.com"))

	f.now = f.now.Add(400 * time.Millisecond) // 10:00:30.5: a troca, no mesmo segundo
	require.NoError(t, f.svc.ResetPassword(ctx, f.lastResetToken(t), "novasenha1"))

	_, err = f.svc.Refresh(ctx, before.RefreshToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken)
}

// Tokens emitidos antes desta versão não trazem a versão da senha: para eles vale a regra
// anterior, pelo iat em segundos.
func TestRefresh_TokenWithoutPasswordVersionUsesIssuedAt(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	f.now = time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	id := f.register(t, "legado@example.com")
	legacy := func(at time.Time) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"uid": id.String(), "adm": false, "typ": "refresh",
			"iat": at.Unix(), "exp": at.Add(time.Hour).Unix(),
		}).SignedString(testSecret)
		require.NoError(t, err)
		return tok
	}
	old := legacy(f.now)

	f.now = f.now.Add(10 * time.Second)
	_, err := f.svc.ChangePassword(ctx, id, "senha123", "novasenha1")
	require.NoError(t, err)

	_, err = f.svc.Refresh(ctx, old)
	assert.ErrorIs(t, err, service.ErrInvalidToken, "legado anterior à troca")
	_, err = f.svc.Refresh(ctx, legacy(f.now.Add(time.Second)))
	assert.NoError(t, err, "legado posterior à troca")
}
