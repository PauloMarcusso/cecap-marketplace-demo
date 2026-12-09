package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type ListingCategory string

const (
	CategorySale     ListingCategory = "sale"
	CategoryGiveaway ListingCategory = "giveaway"
	CategoryService  ListingCategory = "service"
	CategoryWanted   ListingCategory = "wanted"
	CategoryRent     ListingCategory = "rent"
	// CategoryProperty é Imóveis: exige finalidade e tipo.
	CategoryProperty ListingCategory = "property"
)

func (c ListingCategory) Valid() bool {
	switch c {
	case CategorySale, CategoryGiveaway, CategoryService, CategoryWanted, CategoryRent, CategoryProperty:
		return true
	}
	return false
}

// PricePeriod é o período do preço de um aluguel ("R$ 800,00/mês"). Só o aluguel tem.
type PricePeriod string

const (
	PeriodDay   PricePeriod = "day"
	PeriodWeek  PricePeriod = "week"
	PeriodMonth PricePeriod = "month"
)

func (p PricePeriod) Valid() bool {
	switch p {
	case PeriodDay, PeriodWeek, PeriodMonth:
		return true
	}
	return false
}

// ListingPurpose é a finalidade de um imóvel: venda ou aluguel. Só os anúncios de Imóveis têm.
type ListingPurpose string

const (
	PurposeSale ListingPurpose = "sale"
	PurposeRent ListingPurpose = "rent"
)

func (p ListingPurpose) Valid() bool { return p == PurposeSale || p == PurposeRent }

// PropertyType é o tipo do imóvel. Só os anúncios de Imóveis têm.
type PropertyType string

const (
	PropertyHouse      PropertyType = "house"
	PropertyApartment  PropertyType = "apartment"
	PropertyRoom       PropertyType = "room" // quarto ou kitnet
	PropertyLand       PropertyType = "land"
	PropertyCommercial PropertyType = "commercial"
)

func (t PropertyType) Valid() bool {
	switch t {
	case PropertyHouse, PropertyApartment, PropertyRoom, PropertyLand, PropertyCommercial:
		return true
	}
	return false
}

type ListingStatus string

const (
	ListingActive  ListingStatus = "active"
	ListingPaused  ListingStatus = "paused"
	ListingSold    ListingStatus = "sold"
	ListingExpired ListingStatus = "expired"
)

func (s ListingStatus) Valid() bool {
	switch s {
	case ListingActive, ListingPaused, ListingSold, ListingExpired:
		return true
	}
	return false
}

// ContactVisibility diz quem vê o contato do anúncio. Sem conta, ninguém vê.
type ContactVisibility string

const (
	// ContactNeighborhoodOnly: só quem mora no bairro do anúncio.
	ContactNeighborhoodOnly ContactVisibility = "neighborhood_only"
	// ContactRegistered: qualquer pessoa com conta (o padrão).
	ContactRegistered ContactVisibility = "registered"
)

func (v ContactVisibility) Valid() bool {
	return v == ContactNeighborhoodOnly || v == ContactRegistered
}

// ContactHiddenReason diz por que o contato foi ocultado para quem pediu o anúncio,
// para o frontend escolher a mensagem sem repetir a regra.
type ContactHiddenReason string

const (
	HiddenLoginRequired ContactHiddenReason = "login_required"
	// HiddenNeighborhoodOnly: o contato é só para moradores do bairro do anúncio, que vem
	// em neighborhood_name para o app citá-lo.
	HiddenNeighborhoodOnly ContactHiddenReason = "neighborhood_only"
	// HiddenEmailUnconfirmed só vale quando confirmar o e-mail bastaria para ver o contato.
	HiddenEmailUnconfirmed ContactHiddenReason = "email_unconfirmed"
	// HiddenContactLimit: o contato seria mostrado, mas a conta já abriu contatos demais
	// na última hora (proteção contra coleta).
	HiddenContactLimit ContactHiddenReason = "contact_limit"
)

type Listing struct {
	ID          uuid.UUID       `json:"id"`
	UserID      uuid.UUID       `json:"user_id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Price       *float64        `json:"price,omitempty"`
	Category    ListingCategory `json:"category"`
	// Purpose e PropertyType são de Imóveis; nulos nas outras categorias.
	Purpose      *ListingPurpose `json:"purpose,omitempty"`
	PropertyType *PropertyType   `json:"property_type,omitempty"`
	// Period é o período do preço no aluguel (categoria Aluguel ou imóvel para alugar); nulo nos outros casos.
	Period            *PricePeriod      `json:"period,omitempty"`
	Photos            []string          `json:"photos"`
	ContactPhone      *string           `json:"contact_phone,omitempty"`
	ContactWhatsApp   *string           `json:"contact_whatsapp,omitempty"`
	ContactVisibility ContactVisibility `json:"contact_visibility"`
	Status            ListingStatus     `json:"status"`
	ExpiresAt         time.Time         `json:"expires_at"`
	ExpiryNotifiedAt  *time.Time        `json:"-"`
	CreatedAt         time.Time         `json:"created_at"`

	// Bairro de quem publicou, no momento da publicação. Nulo só em anúncios antigos.
	// Vai no JSON (ausente em anúncio sem bairro) para o app comparar com o bairro da conta
	// pelo id, não pelo nome, que se repete entre cidades.
	NeighborhoodID *uuid.UUID `json:"neighborhood_id,omitempty"`
	// Somente leitura, vem do JOIN com neighborhoods.
	NeighborhoodName *string `json:"neighborhood_name,omitempty"`
	// Somente leitura, do mesmo JOIN: "cidade" quando o bairro é a cidade toda, para o app
	// mostrar "Cunha (cidade toda)". Nulo quando o anúncio não tem bairro.
	NeighborhoodKind *NeighborhoodKind `json:"neighborhood_kind,omitempty"`
	// OwnerSuspended diz que a conta do dono está suspensa (somente leitura, do JOIN com
	// users): o anúncio some do feed e o detalhe é 404, sem mudar de status.
	OwnerSuspended bool `json:"-"`
	// Owner só vai no detalhe (GET /listings/:id): quem anuncia, sem dado de contato nem
	// identificação além do primeiro nome. Nunca vem do feed nem das telas do admin.
	Owner *ListingSeller `json:"owner,omitempty"`
	// Preenchido quando o contato foi removido da resposta; nunca é gravado.
	ContactHiddenReason ContactHiddenReason `json:"contact_hidden_reason,omitempty"`
}

// ListingSeller é o que o detalhe do anúncio mostra de quem anuncia: o primeiro nome, o
// mês em que a conta foi criada (AAAA-MM) e quantos anúncios ativos ela tem, contando
// este. Nunca carrega sobrenome, e-mail, telefone, WhatsApp, endereço nem CEP.
type ListingSeller struct {
	FirstName      string `json:"first_name"`
	MemberSince    string `json:"member_since"`
	ActiveListings int    `json:"active_listings"`
}

// FirstName devolve a primeira palavra do nome, sem espaços nas pontas.
func FirstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}
