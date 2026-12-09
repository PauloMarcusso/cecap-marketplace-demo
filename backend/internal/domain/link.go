package domain

import (
	"time"

	"github.com/google/uuid"
)

// LinkKind diz para que serve um link de uso único enviado por e-mail.
type LinkKind string

const (
	LinkEmailConfirmation LinkKind = "email_confirmation"
	LinkPasswordReset     LinkKind = "password_reset"
	// LinkEmailChange confirma a troca do e-mail da conta; o e-mail novo fica em NewEmail.
	LinkEmailChange LinkKind = "email_change"
)

// OneTimeLink é um link de uso único. Só o hash do token é guardado; o token em texto
// puro existe apenas no e-mail enviado.
type OneTimeLink struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Kind      LinkKind
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
	// NewEmail é o e-mail pendente do LinkEmailChange (já normalizado); vazio nos outros tipos.
	NewEmail string
}
