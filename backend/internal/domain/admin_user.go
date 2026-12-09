package domain

import (
	"time"

	"github.com/google/uuid"
)

// AdminUserStatus é a situação do filtro da aba Usuários do admin.
type AdminUserStatus string

const (
	// UserStatusActive: conta não suspensa e com e-mail confirmado.
	UserStatusActive AdminUserStatus = "ativo"
	// UserStatusUnconfirmed: conta não suspensa que ainda não confirmou o e-mail.
	UserStatusUnconfirmed AdminUserStatus = "nao_confirmado"
	// UserStatusSuspended: conta suspensa pelo admin.
	UserStatusSuspended AdminUserStatus = "suspenso"
	// UserStatusAdmin: conta com permissão de admin (pode também estar em "ativo").
	UserStatusAdmin AdminUserStatus = "admin"
)

func (s AdminUserStatus) Valid() bool {
	switch s {
	case UserStatusActive, UserStatusUnconfirmed, UserStatusSuspended, UserStatusAdmin:
		return true
	}
	return false
}

// AdminUser é uma conta como o admin a vê na lista da aba Usuários. Não tem telefone,
// WhatsApp nem endereço (anti-objetivo 1): é um retrato próprio, nunca o domain.User.
type AdminUser struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	EmailConfirmed bool      `json:"email_confirmed"`
	CEP            string    `json:"cep"`
	// NeighborhoodID, NeighborhoodName e NeighborhoodKind vêm do JOIN com neighborhoods;
	// nil quando a conta não tem bairro ligado.
	NeighborhoodID   *uuid.UUID        `json:"neighborhood_id"`
	NeighborhoodName *string           `json:"neighborhood_name"`
	NeighborhoodKind *NeighborhoodKind `json:"neighborhood_kind"`
	IsAdmin          bool              `json:"is_admin"`
	// SuspendedAt é a data da suspensão atual; nil = conta ativa.
	SuspendedAt *time.Time `json:"suspended_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// AdminUserDetail é o detalhe de uma conta para o admin (regra 12.2): o mesmo da lista,
// mais o motivo da suspensão atual, os anúncios por situação, as denúncias feitas e
// recebidas e as suspensões (a atual inclusive). Sem telefone nem WhatsApp.
type AdminUserDetail struct {
	AdminUser
	// SuspensionReason é o motivo da suspensão atual; vazio sem suspensão.
	SuspensionReason string `json:"suspension_reason"`
	// Listings conta os anúncios da conta por situação, com todas as situações (0 inclusive).
	Listings map[ListingStatus]int `json:"listings"`
	// ReportsMade são as denúncias que a pessoa fez; ReportsReceived, as feitas contra
	// anúncios dela (pelo dono guardado na denúncia, que sobrevive ao anúncio).
	ReportsMade     int `json:"reports_made"`
	ReportsReceived int `json:"reports_received"`
	// Suspensions são os registros suspend_user do histórico do admin para a conta, mais
	// novos primeiro (a suspensão atual também entra).
	Suspensions []UserSuspension `json:"suspensions"`
}

// UserSuspension é uma suspensão registrada no histórico do admin.
type UserSuspension struct {
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
	// AdminName é quem suspendeu (do JOIN com users); nil se a conta do admin não existe mais.
	AdminName *string `json:"admin_name"`
}
