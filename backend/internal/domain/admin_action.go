package domain

import (
	"time"

	"github.com/google/uuid"
)

// AdminActionKind é a ação registrada no histórico do admin. Ações das próximas histórias
// (arquivar denúncia, suspender, promover...) entram aqui sem mudar a tabela.
type AdminActionKind string

const (
	ActionRemoveListing AdminActionKind = "remove_listing"
	// ActionArchiveReports arquiva as denúncias abertas de um anúncio como improcedentes.
	ActionArchiveReports AdminActionKind = "archive_reports"
	// ActionSuspendUser suspende uma conta (com motivo); ActionReactivateUser a reativa.
	ActionSuspendUser    AdminActionKind = "suspend_user"
	ActionReactivateUser AdminActionKind = "reactivate_user"
	// ActionPromoteUser dá a permissão de admin; ActionDemoteUser a tira.
	ActionPromoteUser AdminActionKind = "promote_user"
	ActionDemoteUser  AdminActionKind = "demote_user"
	// ActionResendConfirmation reenvia o link de confirmação de e-mail à pessoa.
	ActionResendConfirmation AdminActionKind = "resend_confirmation"
	// ActionResendConfirmationFailed registra que o e-mail do reenvio não saiu: o link
	// foi apagado e a linha resend_confirmation anterior continua como foi gravada.
	ActionResendConfirmationFailed AdminActionKind = "resend_confirmation_failed"
	// ActionChangeUserNeighborhood corrige o bairro de uma conta por CEP.
	ActionChangeUserNeighborhood AdminActionKind = "change_user_neighborhood"
	// ActionAddBorder e ActionRemoveBorder mexem numa fronteira entre dois bairros.
	ActionAddBorder    AdminActionKind = "add_border"
	ActionRemoveBorder AdminActionKind = "remove_border"
	// ActionMergeNeighborhoods junta um bairro duplicado em outro.
	ActionMergeNeighborhoods AdminActionKind = "merge_neighborhoods"
	// ActionApproveHighlight, ActionRejectHighlight e ActionRemoveHighlight são a
	// aprovação, a recusa (com motivo) e a retirada do ar (com motivo) de um destaque.
	ActionApproveHighlight AdminActionKind = "approve_highlight"
	ActionRejectHighlight  AdminActionKind = "reject_highlight"
	ActionRemoveHighlight  AdminActionKind = "remove_highlight"
	// ActionSetHighlightPriceNotice muda o aviso de preço do formulário de destaque.
	ActionSetHighlightPriceNotice AdminActionKind = "set_highlight_price_notice"
)

func (k AdminActionKind) Valid() bool {
	switch k {
	case ActionRemoveListing, ActionArchiveReports, ActionSuspendUser, ActionReactivateUser,
		ActionPromoteUser, ActionDemoteUser, ActionResendConfirmation, ActionResendConfirmationFailed, ActionChangeUserNeighborhood,
		ActionAddBorder, ActionRemoveBorder, ActionMergeNeighborhoods,
		ActionApproveHighlight, ActionRejectHighlight, ActionRemoveHighlight, ActionSetHighlightPriceNotice:
		return true
	}
	return false
}

// AdminTargetType é o tipo do alvo de uma ação do admin.
type AdminTargetType string

const (
	TargetUser         AdminTargetType = "user"
	TargetListing      AdminTargetType = "listing"
	TargetNeighborhood AdminTargetType = "neighborhood"
	TargetReport       AdminTargetType = "report"
	TargetHighlight    AdminTargetType = "highlight"
	// TargetSetting é uma configuração do painel (o aviso de preço dos destaques), sem id.
	TargetSetting AdminTargetType = "setting"
)

// AdminAction é um registro do histórico do admin. Não é apagado nem editado.
type AdminAction struct {
	ID uuid.UUID `json:"id"`
	// AdminID é quem fez; nil depois que a conta do admin for apagada.
	AdminID *uuid.UUID `json:"admin_id"`
	// AdminName e AdminEmail vêm do JOIN com users (só leitura); nil sem o admin.
	AdminName  *string         `json:"admin_name"`
	AdminEmail *string         `json:"admin_email"`
	Action     AdminActionKind `json:"action"`
	TargetType AdminTargetType `json:"target_type"`
	// TargetID é o id do alvo, sem vínculo: o alvo pode já não existir.
	TargetID *uuid.UUID `json:"target_id"`
	// Reason é o motivo ou a nota da ação.
	Reason string `json:"reason"`
	// TargetLabel é o retrato mínimo do alvo (título do anúncio, nome do bairro; no
	// usuário, "Nome (e-mail)").
	TargetLabel string    `json:"target_label"`
	CreatedAt   time.Time `json:"created_at"`
}
