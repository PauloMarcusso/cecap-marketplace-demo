package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
)

// newLink gera um link de uso único com token aleatório. Devolve o link (só com o hash,
// que vai para o banco) e o token em texto puro, que só deve ir no e-mail.
func newLink(userID uuid.UUID, kind domain.LinkKind, now time.Time, ttl time.Duration) (domain.OneTimeLink, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return domain.OneTimeLink{}, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return domain.OneTimeLink{
		ID: uuid.New(), UserID: userID, Kind: kind, TokenHash: hashToken(token),
		ExpiresAt: now.Add(ttl), CreatedAt: now,
	}, token, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
