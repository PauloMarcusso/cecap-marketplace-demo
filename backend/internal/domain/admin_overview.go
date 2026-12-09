package domain

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// AdminOverview são os números atuais da visão geral do painel do admin (sem séries no
// tempo).
type AdminOverview struct {
	Users    OverviewUsers    `json:"users"`
	Listings OverviewListings `json:"listings"`
	Reports  OverviewReports  `json:"reports"`
	// NeighborhoodsWithActiveListings conta os bairros com pelo menos um anúncio ativo.
	NeighborhoodsWithActiveListings int            `json:"neighborhoods_with_active_listings"`
	Last7Days                       OverviewRecent `json:"last_7_days"`
	// Pending são as pendências do admin, com o que cada número conta.
	Pending OverviewPending `json:"pending"`
	// Activity30Days são exatamente 30 dias terminando hoje (horário de Brasília), do mais
	// antigo ao mais recente, com 0 nos dias sem atividade.
	Activity30Days []OverviewDay `json:"activity_30_days"`
	// TopNeighborhoods é o ranking de bairros por anúncios ativos.
	TopNeighborhoods OverviewRanking `json:"top_neighborhoods"`
}

// OverviewSeriesDays é o tamanho das séries diárias.
const OverviewSeriesDays = 30

// Brasilia é o fuso dos dias da visão geral. O Brasil não tem horário de verão desde
// 2019, e um fuso fixo não depende do tzdata da imagem.
var Brasilia = time.FixedZone("BRT", -3*60*60)

// OverviewPending são as pendências: cada uma bate com a lista filtrada correspondente.
type OverviewPending struct {
	// OpenReports são as denúncias abertas (o número do menu "Admin"): cada denúncia conta
	// uma vez, mesmo várias sobre o mesmo anúncio.
	OpenReports int `json:"open_reports"`
	// ListingsWithOpenReports são os anúncios com denúncia aberta: as linhas da fila de
	// denúncias (GET /admin/reports?status=open), que agrupa por anúncio.
	ListingsWithOpenReports int `json:"listings_with_open_reports"`
	// UnconfirmedAccounts são as contas sem e-mail confirmado e não suspensas: o total de
	// GET /admin/users?status=nao_confirmado.
	UnconfirmedAccounts int `json:"unconfirmed_accounts"`
}

// OverviewDay é um dia da série: anúncios criados (em qualquer situação atual) e contas
// criadas.
type OverviewDay struct {
	Date        string `json:"date"` // AAAA-MM-DD, horário de Brasília
	NewListings int    `json:"new_listings"`
	NewUsers    int    `json:"new_users"`
}

// OverviewRanked é um bairro do ranking. Só nome, cidade e UF: nada de pessoas.
type OverviewRanked struct {
	ID             uuid.UUID        `json:"id"`
	Name           string           `json:"name"`
	City           string           `json:"city"`
	State          string           `json:"state"`
	Kind           NeighborhoodKind `json:"kind"`
	ActiveListings int              `json:"active_listings"`
}

// OverviewRanking são os 5 bairros com mais anúncios ativos e o grupo "Outros".
type OverviewRanking struct {
	Items []OverviewRanked `json:"items"`
	// Others são os anúncios ativos fora dos 5 primeiros (inclui os sem bairro): Items mais
	// Others somam os anúncios ativos de listings.by_status.
	Others int `json:"others"`
}

// OverviewTopSize é quantos bairros o ranking mostra antes do grupo "Outros".
const OverviewTopSize = 5

// RankNeighborhoods ordena por anúncios ativos (maior primeiro), desempata por nome, cidade
// e id, e devolve os 5 primeiros; Others é o que sobra de activeTotal. Ignora bairros com 0.
func RankNeighborhoods(all []OverviewRanked, activeTotal int) OverviewRanking {
	list := make([]OverviewRanked, 0, len(all))
	for _, n := range all {
		if n.ActiveListings > 0 {
			list = append(list, n)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.ActiveListings != b.ActiveListings {
			return a.ActiveListings > b.ActiveListings
		}
		if x, y := strings.ToLower(a.Name), strings.ToLower(b.Name); x != y {
			return x < y
		}
		if x, y := strings.ToLower(a.City), strings.ToLower(b.City); x != y {
			return x < y
		}
		return a.ID.String() < b.ID.String()
	})
	if len(list) > OverviewTopSize {
		list = list[:OverviewTopSize]
	}
	r := OverviewRanking{Items: list, Others: activeTotal}
	for _, n := range list {
		r.Others -= n.ActiveListings
	}
	return r
}

// OverviewDays devolve as datas (AAAA-MM-DD) dos 30 dias terminando no dia de now em
// Brasília, do mais antigo ao mais recente, e o instante em que o primeiro começa.
func OverviewDays(now time.Time) (days []string, start time.Time) {
	n := now.In(Brasilia)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, Brasilia)
	start = today.AddDate(0, 0, -(OverviewSeriesDays - 1))
	for i := 0; i < OverviewSeriesDays; i++ {
		days = append(days, start.AddDate(0, 0, i).Format("2006-01-02"))
	}
	return days, start
}

// ConfirmedPercent é o percentual de e-mails confirmados com uma casa decimal; sem
// usuários, 0.
func ConfirmedPercent(confirmed, total int) float64 {
	if total <= 0 {
		return 0
	}
	if confirmed <= 0 {
		return 0
	}
	if confirmed >= total {
		return 100
	}
	// O arredondamento não pode mostrar 100 com contas sem confirmar, nem 0 com alguma
	// confirmada: nos extremos fica 99,9 ou 0,1.
	p := math.Round(float64(confirmed)*1000/float64(total)) / 10
	return math.Min(99.9, math.Max(0.1, p))
}

type OverviewUsers struct {
	Total int `json:"total"`
	// Confirmed são os usuários com e-mail confirmado.
	Confirmed int `json:"confirmed"`
	// Suspended são as contas suspensas agora.
	Suspended int `json:"suspended"`
	// ConfirmedPercent é Confirmed sobre Total (contas suspensas incluídas, como na lista),
	// com uma casa decimal; 0 sem usuários.
	ConfirmedPercent float64 `json:"confirmed_percent"`
}

type OverviewListings struct {
	// ByStatus traz todas as situações de anúncio, mesmo as com 0.
	ByStatus map[ListingStatus]int `json:"by_status"`
	// Total é a soma de ByStatus: todos os anúncios, em qualquer situação.
	Total int `json:"total"`
}

type OverviewReports struct {
	// Open são as denúncias abertas (o mesmo número do menu "Admin").
	Open int `json:"open"`
}

// OverviewRecent conta o que foi criado nos últimos 7 dias.
type OverviewRecent struct {
	NewUsers    int `json:"new_users"`
	NewListings int `json:"new_listings"`
}

// ListingStatuses são todas as situações de anúncio, na ordem do ciclo de vida.
var ListingStatuses = []ListingStatus{ListingActive, ListingPaused, ListingSold, ListingExpired}

// NewOverviewByStatus devolve a contagem por situação com todas as chaves em 0.
func NewOverviewByStatus() map[ListingStatus]int {
	m := make(map[ListingStatus]int, len(ListingStatuses))
	for _, s := range ListingStatuses {
		m[s] = 0
	}
	return m
}

// ListingOwner é o dono de um anúncio como o admin o vê: nome e e-mail. Telefone e
// WhatsApp do perfil nunca entram aqui; o contato do anúncio segue a regra de visibilidade.
type ListingOwner struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}
