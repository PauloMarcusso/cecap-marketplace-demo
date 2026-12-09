package service

import (
	"strings"

	"example.com/cecap-marketplace/internal/domain"
)

// Recusas de publicação, uma por item do cadastro completo. Nenhuma cita bairro: qualquer
// bairro anuncia.
const (
	NameToPublish         = "Informe seu nome para anunciar"
	ConfirmEmailToPublish = "Confirme seu e-mail para anunciar"
	PhoneToPublish        = "Informe um telefone ou WhatsApp para anunciar"
	// NeighborhoodToPublish é para quem não tem bairro ligado. Todo cadastro novo tem
	// bairro (o do CEP ou a cidade toda) e a migration 000011 deu bairro aos antigos.
	NeighborhoodToPublish = "Informe seu CEP para anunciar"
)

// publishRefusalFor diz por que u não pode anunciar (vazio quando pode): o primeiro item
// pendente do cadastro completo, na ordem nome, e-mail confirmado, telefone ou WhatsApp,
// bairro. O complemento do endereço não conta.
func publishRefusalFor(u domain.User) string {
	switch {
	case strings.TrimSpace(u.Name) == "":
		return NameToPublish
	case u.EmailConfirmedAt == nil:
		return ConfirmEmailToPublish
	case strings.TrimSpace(u.Phone) == "" && strings.TrimSpace(u.WhatsApp) == "":
		return PhoneToPublish
	case u.NeighborhoodID == nil:
		return NeighborhoodToPublish
	}
	return ""
}
