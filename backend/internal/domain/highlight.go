package domain

import (
	"sort"
	"time"

	"github.com/google/uuid"
)

// HighlightKind é o tipo do destaque: evento ou divulgação. Os códigos são os da CHECK da
// tabela highlights (migration 000029). O tipo não muda depois de criado.
type HighlightKind string

const (
	HighlightEvent HighlightKind = "event" // título, data, horário, local, preço do ingresso
	HighlightPromo HighlightKind = "promo" // título, texto curto, período
)

func (k HighlightKind) Valid() bool { return k == HighlightEvent || k == HighlightPromo }

// HighlightStatus é a situação do destaque: rascunho, aguardando aprovação, aprovado
// (no ar na data de início), recusado (com motivo), encerrado (por quem pediu ou pelo fim
// do período) ou tirado do ar pelo admin. Encerrado e removido são definitivos.
type HighlightStatus string

const (
	HighlightDraft    HighlightStatus = "draft"
	HighlightPending  HighlightStatus = "pending"
	HighlightApproved HighlightStatus = "approved"
	HighlightRejected HighlightStatus = "rejected"
	HighlightEnded    HighlightStatus = "ended"
	HighlightRemoved  HighlightStatus = "removed"
)

// Final diz que o destaque não volta mais (encerrado ou tirado do ar).
func (s HighlightStatus) Final() bool { return s == HighlightEnded || s == HighlightRemoved }

// Highlight é o pedido de destaque de uma conta. Não tem telefone nem WhatsApp: o contato
// é só o link. Revision é a versão em revisão de um aprovado (uma linha própria, com
// RevisionOf apontando para o aprovado); só vem preenchida na linha principal.
type Highlight struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"-"`
	RevisionOf *uuid.UUID `json:"revision_of"`
	Revision   *Highlight `json:"revision"`

	Kind        HighlightKind   `json:"kind"`
	Status      HighlightStatus `json:"status"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	Location    string          `json:"location"`
	TicketPrice string          `json:"ticket_price"`
	Description string          `json:"description"`
	LinkURL     string          `json:"link_url"`
	// StartsAt e EndsAt: o evento (fim opcional) ou o período da divulgação (os dois);
	// ShowFrom é o "mostrar a partir de" do evento.
	StartsAt time.Time  `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
	ShowFrom *time.Time `json:"show_from"`

	NeighborhoodID   uuid.UUID         `json:"neighborhood_id"`
	NeighborhoodName *string           `json:"neighborhood_name"`
	NeighborhoodKind *NeighborhoodKind `json:"neighborhood_kind"`

	BannerPhoto *string  `json:"banner_photo"`
	Photos      []string `json:"photos"`

	// RulesAcceptedAt e RulesVersion: só a data e a versão das regras de conteúdo
	// patrocinado que a pessoa aceitou (nada de IP nem user-agent).
	RulesAcceptedAt *time.Time `json:"rules_accepted_at"`
	RulesVersion    *string    `json:"rules_version"`

	SubmittedAt     *time.Time `json:"submitted_at"`
	RejectionReason string     `json:"rejection_reason"`
	ApprovedAt      *time.Time `json:"approved_at"`
	ApprovedBy      *uuid.UUID `json:"-"`
	LiveFrom        *time.Time `json:"live_from"`
	LiveUntil       *time.Time `json:"live_until"`
	EndedAt         *time.Time `json:"ended_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// WentLive diz que o destaque já foi aprovado alguma vez: a partir daí não se apaga, só
// se encerra.
func (h Highlight) WentLive() bool { return h.ApprovedAt != nil }

// MaxHighlightsPerNeighborhood é quantos destaques aprovados um bairro alcançado (o do
// destaque e cada vizinho) pode ter no ar ao mesmo tempo: o tamanho do carrossel.
const MaxHighlightsPerNeighborhood = 5

// HighlightPeriod é o período no ar de um aprovado: de From (incluído) a Until (excluído).
// nil é sem limite daquele lado.
type HighlightPeriod struct {
	From  *time.Time
	Until *time.Time
}

// MaxConcurrent é o maior número de períodos que se sobrepõem num mesmo instante dentro
// de [from, until). Um período que termina no instante em que outro começa não conta junto.
func MaxConcurrent(periods []HighlightPeriod, from, until time.Time) int {
	type edge struct {
		at    time.Time
		delta int
	}
	var edges []edge
	for _, p := range periods {
		s, e := from, until
		if p.From != nil && p.From.After(s) {
			s = *p.From
		}
		if p.Until != nil && p.Until.Before(e) {
			e = *p.Until
		}
		if !s.Before(e) {
			continue
		}
		edges = append(edges, edge{s, 1}, edge{e, -1})
	}
	sort.Slice(edges, func(i, j int) bool {
		if !edges[i].at.Equal(edges[j].at) {
			return edges[i].at.Before(edges[j].at)
		}
		return edges[i].delta < edges[j].delta // quem sai antes de quem entra
	})
	cur, max := 0, 0
	for _, e := range edges {
		cur += e.delta
		if cur > max {
			max = cur
		}
	}
	return max
}

// HighlightPriceMode é o modo do aviso de preço do formulário "Divulgar no bairro".
type HighlightPriceMode string

const (
	PriceFree       HighlightPriceMode = "free"       // "Gratuito por enquanto"
	PriceNegotiable HighlightPriceMode = "negotiable" // "Valor a combinar comigo"
)

func (m HighlightPriceMode) Valid() bool { return m == PriceFree || m == PriceNegotiable }

// HighlightPriceNotice é o aviso de preço que o dono grava no painel e o formulário mostra.
type HighlightPriceNotice struct {
	Mode      HighlightPriceMode `json:"mode"`
	Text      string             `json:"text"`
	UpdatedAt time.Time          `json:"updated_at"`
}

// HighlightPublic é o que a página pública do destaque mostra a qualquer pessoa, com ou
// sem conta: o conteúdo aprovado e o bairro. Nunca traz quem pediu (nome, e-mail, telefone,
// WhatsApp, endereço, CEP), nem situação, motivo de recusa, aceite ou datas internas.
// Sponsored é sempre true: o app mostra o selo "Patrocinado" em todo destaque.
type HighlightPublic struct {
	ID               uuid.UUID         `json:"id"`
	Kind             HighlightKind     `json:"kind"`
	Title            string            `json:"title"`
	Summary          string            `json:"summary"`
	Location         string            `json:"location"`
	TicketPrice      string            `json:"ticket_price"`
	Description      string            `json:"description"`
	LinkURL          string            `json:"link_url"`
	StartsAt         time.Time         `json:"starts_at"`
	EndsAt           *time.Time        `json:"ends_at"`
	NeighborhoodID   uuid.UUID         `json:"neighborhood_id"`
	NeighborhoodName *string           `json:"neighborhood_name"`
	NeighborhoodKind *NeighborhoodKind `json:"neighborhood_kind"`
	BannerPhoto      *string           `json:"banner_photo"`
	Photos           []string          `json:"photos"`
	Sponsored        bool              `json:"sponsored"`
}

// LiveAt diz que o destaque está no ar em now: é a linha principal, está aprovado e now cai
// no período gravado na aprovação (de LiveFrom, incluído, a LiveUntil, excluído).
func (h Highlight) LiveAt(now time.Time) bool {
	if h.RevisionOf != nil || h.Status != HighlightApproved {
		return false
	}
	if h.LiveFrom != nil && now.Before(*h.LiveFrom) {
		return false
	}
	return h.LiveUntil == nil || now.Before(*h.LiveUntil)
}

// Public é a visão pública do destaque.
func (h Highlight) Public() HighlightPublic {
	photos := h.Photos
	if photos == nil {
		photos = []string{}
	}
	return HighlightPublic{
		ID: h.ID, Kind: h.Kind, Title: h.Title, Summary: h.Summary, Location: h.Location,
		TicketPrice: h.TicketPrice, Description: h.Description, LinkURL: h.LinkURL,
		StartsAt: h.StartsAt, EndsAt: h.EndsAt, NeighborhoodID: h.NeighborhoodID,
		NeighborhoodName: h.NeighborhoodName, NeighborhoodKind: h.NeighborhoodKind,
		BannerPhoto: h.BannerPhoto, Photos: photos, Sponsored: true,
	}
}

// HighlightBanner é o que o banner do carrossel da home precisa: o selo, o título, a linha de
// detalhe (resumo, local, preço do ingresso, datas), a foto de fundo e o bairro. O link para
// "Ver detalhes" é a página pública (GET /highlights/:id), pelo ID. Nunca traz quem pediu,
// nem o link externo, a descrição, a situação ou o aceite.
type HighlightBanner struct {
	ID               uuid.UUID         `json:"id"`
	Kind             HighlightKind     `json:"kind"`
	Title            string            `json:"title"`
	Summary          string            `json:"summary"`
	Location         string            `json:"location"`
	TicketPrice      string            `json:"ticket_price"`
	StartsAt         time.Time         `json:"starts_at"`
	EndsAt           *time.Time        `json:"ends_at"`
	NeighborhoodID   uuid.UUID         `json:"neighborhood_id"`
	NeighborhoodName *string           `json:"neighborhood_name"`
	NeighborhoodKind *NeighborhoodKind `json:"neighborhood_kind"`
	BannerPhoto      *string           `json:"banner_photo"`
	Sponsored        bool              `json:"sponsored"`
}

// Banner é a visão do carrossel.
func (h Highlight) Banner() HighlightBanner {
	return HighlightBanner{
		ID: h.ID, Kind: h.Kind, Title: h.Title, Summary: h.Summary, Location: h.Location,
		TicketPrice: h.TicketPrice, StartsAt: h.StartsAt, EndsAt: h.EndsAt,
		NeighborhoodID: h.NeighborhoodID, NeighborhoodName: h.NeighborhoodName,
		NeighborhoodKind: h.NeighborhoodKind, BannerPhoto: h.BannerPhoto, Sponsored: true,
	}
}
