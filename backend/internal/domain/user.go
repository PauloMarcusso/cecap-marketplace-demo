package domain

import (
	"time"

	"github.com/google/uuid"
)

// AccountState é a situação da conta lida do banco a cada requisição (uma consulta só em
// users, sem JOIN): suspensão e is_admin. Nunca vem do token.
type AccountState struct {
	IsAdmin     bool
	SuspendedAt *time.Time
}

type User struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	PasswordHash   string     `json:"-"`
	Phone          string     `json:"phone"`
	WhatsApp       string     `json:"whatsapp"`
	CEP            string     `json:"cep"`
	Street         string     `json:"street"`
	Number         string     `json:"number"`
	Complement     string     `json:"complement"` // complemento do endereço (bloco, apartamento, casa dos fundos...)
	Neighborhood   string     `json:"neighborhood"`
	City           string     `json:"city"`
	State          string     `json:"state"`
	NeighborhoodID *uuid.UUID `json:"neighborhood_id"`
	// NeighborhoodName e NeighborhoodKind vêm do JOIN com neighborhoods (só leitura; o
	// Create não grava); nil quando a conta não tem bairro ligado.
	NeighborhoodName *string           `json:"neighborhood_name"`
	NeighborhoodKind *NeighborhoodKind `json:"neighborhood_kind"`
	IsAdmin          bool              `json:"is_admin"`
	CreatedAt        time.Time         `json:"created_at"`
	// EmailConfirmedAt é nil enquanto a pessoa não confirmou o e-mail; o /me expõe só o booleano.
	EmailConfirmedAt *time.Time `json:"-"`
	// PasswordChangedAt é a última troca de senha (nil se nunca trocou): refresh tokens
	// emitidos antes dela são recusados.
	PasswordChangedAt *time.Time `json:"-"`
	// NeighborhoodChangedAt é a última troca de bairro feita pela própria pessoa (nil = nunca
	// trocou); só ela conta para o intervalo de 30 dias. A correção do admin não a muda.
	NeighborhoodChangedAt *time.Time `json:"-"`
	// TermsAcceptedAt (UTC) e TermsVersion são o aceite dos termos no cadastro; vazios nas
	// contas anteriores a ele.
	TermsAcceptedAt *time.Time `json:"-"`
	TermsVersion    string     `json:"-"`
	// SuspendedAt é a data da suspensão pelo admin (nil = conta ativa); SuspensionReason é
	// o motivo dela (vazio sem suspensão). Lidos do banco a cada requisição, nunca do token.
	SuspendedAt      *time.Time `json:"-"`
	SuspensionReason string     `json:"-"`
}
