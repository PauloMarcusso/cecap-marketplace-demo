package domain

import (
	"time"

	"github.com/google/uuid"
)

// ReportReason é o motivo de uma denúncia (regra 8.2). Os códigos são os mesmos da CHECK
// da tabela listing_reports (migration 000020).
type ReportReason string

const (
	ReasonScam       ReportReason = "golpe"    // Golpe ou fraude
	ReasonProhibited ReportReason = "proibido" // Item proibido
	ReasonOffensive  ReportReason = "ofensivo" // Conteúdo ofensivo
	ReasonSpam       ReportReason = "spam"     // Repetido ou spam
	ReasonOther      ReportReason = "outro"    // Outro
)

func (r ReportReason) Valid() bool {
	switch r {
	case ReasonScam, ReasonProhibited, ReasonOffensive, ReasonSpam, ReasonOther:
		return true
	}
	return false
}

// MaxReportDetails é o tamanho máximo do texto da denúncia, em caracteres (não bytes).
const MaxReportDetails = 500

// ReportStatus é a situação de uma denúncia: aberta ou resolvida pelo admin.
type ReportStatus string

const (
	ReportOpen ReportStatus = "open"
	// ReportUpheld: o admin removeu o anúncio.
	ReportUpheld ReportStatus = "procedente"
	// ReportDismissed: o admin arquivou as denúncias do anúncio.
	ReportDismissed ReportStatus = "improcedente"
	// ReportOwnerDeleted: o dono apagou o anúncio antes de o admin julgar. Não tem admin
	// em ResolvedBy; fica no histórico de quem anunciou.
	ReportOwnerDeleted ReportStatus = "apagado_pelo_dono"
)

// Report é uma denúncia como é gravada.
type Report struct {
	ID uuid.UUID
	// ListingID fica nil depois que o anúncio é apagado.
	ListingID *uuid.UUID
	// ListingTitle é o retrato do título na hora da denúncia (gravado pelo store).
	ListingTitle string
	// ListingOwnerID é o retrato de quem anunciou (gravado pelo store); nil depois que a
	// conta do anunciante for apagada.
	ListingOwnerID *uuid.UUID
	ReporterID     uuid.UUID
	Reason         ReportReason
	Details        string
	Status         ReportStatus
	CreatedAt      time.Time
	ResolvedAt     *time.Time
	ResolvedBy     *uuid.UUID
	ResolutionNote string
}

// ReportPerson identifica alguém na fila do admin: quem denunciou, o dono do anúncio ou
// quem resolveu. Telefone e WhatsApp do perfil nunca entram aqui.
type ReportPerson struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

// ReportedListing é o anúncio denunciado como a fila o mostra.
type ReportedListing struct {
	ID     uuid.UUID     `json:"id"`
	Title  string        `json:"title"`
	Status ListingStatus `json:"status"`
	Owner  ReportPerson  `json:"owner"`
	// Photo é a URL da primeira foto; vazia se o anúncio não tem foto.
	Photo string `json:"photo"`
}

// OpenReport é uma denúncia aberta dentro do grupo do anúncio.
type OpenReport struct {
	ID        uuid.UUID    `json:"id"`
	Reason    ReportReason `json:"reason"`
	Details   string       `json:"details"`
	CreatedAt time.Time    `json:"created_at"`
	Reporter  ReportPerson `json:"reporter"`
}

// ReportGroup são as denúncias abertas de um anúncio (regra 15.1).
type ReportGroup struct {
	Listing ReportedListing `json:"listing"`
	Count   int             `json:"count"`
	// ByReason conta as denúncias por motivo; só os motivos presentes.
	ByReason map[ReportReason]int `json:"by_reason"`
	// OldestAt é a data da denúncia aberta mais antiga (o desempate da fila).
	OldestAt time.Time `json:"oldest_at"`
	// Reports vêm da mais antiga para a mais nova.
	Reports []OpenReport `json:"reports"`
}

// ResolvedReport é uma denúncia já resolvida, como a consulta do admin a mostra.
type ResolvedReport struct {
	ID uuid.UUID `json:"id"`
	// ListingID é nil quando o anúncio foi apagado.
	ListingID    *uuid.UUID `json:"listing_id"`
	ListingTitle string     `json:"listing_title"`
	// ListingOwner é quem anunciou; nil depois que a conta do anunciante for apagada.
	ListingOwner *ReportPerson `json:"listing_owner"`
	Reason       ReportReason  `json:"reason"`
	Details      string        `json:"details"`
	CreatedAt    time.Time     `json:"created_at"`
	Reporter     ReportPerson  `json:"reporter"`
	Status       ReportStatus  `json:"status"`
	ResolvedAt   time.Time     `json:"resolved_at"`
	// ResolvedBy é nil depois que a conta do admin for apagada.
	ResolvedBy     *ReportPerson `json:"resolved_by"`
	ResolutionNote string        `json:"resolution_note"`
}

// MadeReport é uma denúncia feita pela própria pessoa, como "Denúncias que fiz" a mostra:
// o título é o retrato da hora da denúncia, e o anúncio pode já ter sido apagado.
type MadeReport struct {
	ID uuid.UUID `json:"id"`
	// ListingID é nil quando o anúncio foi apagado.
	ListingID    *uuid.UUID   `json:"listing_id"`
	ListingTitle string       `json:"listing_title"`
	Reason       ReportReason `json:"reason"`
	Details      string       `json:"details"`
	Status       ReportStatus `json:"status"`
	CreatedAt    time.Time    `json:"created_at"`
	// ResolvedAt é nil enquanto a denúncia está aberta.
	ResolvedAt *time.Time `json:"resolved_at"`
}

// ReceivedReport é uma denúncia procedente sobre um anúncio da pessoa, como "Denúncias
// que recebi" a mostra. Nunca tem quem denunciou nem o texto dos detalhes.
type ReceivedReport struct {
	ID           uuid.UUID    `json:"id"`
	ListingTitle string       `json:"listing_title"`
	Reason       ReportReason `json:"reason"`
	CreatedAt    time.Time    `json:"created_at"`
	// Result é sempre "procedente" (só essas aparecem); ResolvedAt é a data do resultado.
	Result     ReportStatus `json:"result"`
	ResolvedAt time.Time    `json:"resolved_at"`
}
