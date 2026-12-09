package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// ReportThanks é a resposta a quem denuncia (regra 8.4); depois disso, nada mais.
const ReportThanks = "Obrigado, vamos analisar"

// ReportDeps usa struct para que dependências novas não mudem a assinatura do construtor.
type ReportDeps struct {
	Reports  ReportStore
	Listings ListingStore
	Users    UserStore
}

// ReportService reúne as denúncias de anúncios: quem denuncia (regra 8) e a fila do admin
// (regra 15). A remoção pela fila é o ListingService.AdminRemove, que resolve as
// denúncias como procedentes junto com a remoção.
type ReportService struct {
	d   ReportDeps
	Now func() time.Time
}

func NewReportService(d ReportDeps) *ReportService { return &ReportService{d: d, Now: time.Now} }

// ReportInput é o corpo da denúncia.
type ReportInput struct {
	Reason  domain.ReportReason `json:"reason"`
	Details string              `json:"details"`
}

// Report registra a denúncia de reporterID contra o anúncio. Só denuncia quem confirmou o
// e-mail (lido do banco, nunca do token) e não é o dono; anúncio fora do ar é 404 para
// quem não é o dono, como no GET. Uma denúncia aberta por pessoa por anúncio: a repetida é
// ErrAlreadyReported. Ninguém é avisado (regras 8.4 e 8.5) e nada é ocultado (8.6).
func (s *ReportService) Report(ctx context.Context, reporterID, listingID uuid.UUID, in ReportInput) error {
	u, err := s.d.Users.GetByID(ctx, reporterID)
	if err != nil {
		return err
	}
	if u.EmailConfirmedAt == nil {
		return ErrReportNeedsConfirmedEmail
	}
	l, err := s.d.Listings.GetByID(ctx, listingID)
	if err != nil {
		return err
	}
	if l.UserID == reporterID {
		return ErrReportOwnListing
	}
	if l.Status != domain.ListingActive || l.OwnerSuspended { // oculto, como no GET
		return repository.ErrNotFound
	}
	if !in.Reason.Valid() {
		return invalid("reason", "escolha um motivo")
	}
	details := strings.TrimSpace(in.Details)
	if details == "" {
		return invalid("details", "conte o que há de errado com o anúncio")
	}
	if utf8.RuneCountInString(details) > domain.MaxReportDetails {
		return invalid("details", "o texto pode ter até 500 caracteres")
	}
	err = s.d.Reports.Create(ctx, domain.Report{
		ID: uuid.New(), ListingID: &listingID, ReporterID: reporterID, Reason: in.Reason,
		Details: details, Status: domain.ReportOpen, CreatedAt: s.Now(),
	})
	switch {
	case errors.Is(err, repository.ErrDuplicate):
		return ErrAlreadyReported
	case errors.Is(err, repository.ErrInvalidReference):
		// O anúncio (ou a conta) sumiu entre a leitura e a gravação.
		return repository.ErrNotFound
	}
	return err
}

// ReportQuery são os filtros da fila como chegam na query string.
type ReportQuery struct {
	// Status: vazio ou "open" = a fila de abertas; "resolved" = todas as resolvidas;
	// "procedente", "improcedente" ou "apagado_pelo_dono" = só as resolvidas assim.
	Status string
	Page   int // 1-based; < 1 = 1
}

// ReportGroupPage é uma página da fila de abertas, um item por anúncio.
type ReportGroupPage struct {
	Items    []domain.ReportGroup `json:"items"`
	HasMore  bool                 `json:"has_more"`
	PageSize int                  `json:"page_size"`
}

// ResolvedReportPage é uma página das denúncias resolvidas, uma por item.
type ResolvedReportPage struct {
	Items    []domain.ResolvedReport `json:"items"`
	HasMore  bool                    `json:"has_more"`
	PageSize int                     `json:"page_size"`
}

// ReportsResolved é o valor de status que lista todas as resolvidas.
const ReportsResolved = "resolved"

// List devolve a fila de abertas (ReportGroupPage) ou as resolvidas (ResolvedReportPage),
// conforme q.Status.
func (s *ReportService) List(ctx context.Context, q ReportQuery) (any, error) {
	switch st := strings.TrimSpace(q.Status); st {
	case "", string(domain.ReportOpen):
		return s.OpenQueue(ctx, q.Page)
	case ReportsResolved, string(domain.ReportUpheld), string(domain.ReportDismissed), string(domain.ReportOwnerDeleted):
		return s.ResolvedReports(ctx, st, q.Page)
	}
	return nil, invalid("status", "situação inválida; use open, resolved, procedente, improcedente ou apagado_pelo_dono")
}

// OpenQueue devolve a fila de denúncias abertas agrupadas por anúncio (regra 15.1),
// PageSize anúncios por página.
func (s *ReportService) OpenQueue(ctx context.Context, page int) (ReportGroupPage, error) {
	limit, offset := pageWindow(page)
	items, err := s.d.Reports.OpenGroups(ctx, limit, offset)
	if err != nil {
		return ReportGroupPage{}, err
	}
	items, hasMore := trimPage(items)
	return ReportGroupPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}

// ResolvedReports devolve as denúncias resolvidas (regra 15.4), as resolvidas mais
// recentemente primeiro. status: "" ou "resolved" = todas; ou uma situação resolvida.
func (s *ReportService) ResolvedReports(ctx context.Context, status string, page int) (ResolvedReportPage, error) {
	var st domain.ReportStatus
	switch status {
	case "", ReportsResolved:
	case string(domain.ReportUpheld), string(domain.ReportDismissed), string(domain.ReportOwnerDeleted):
		st = domain.ReportStatus(status)
	default:
		return ResolvedReportPage{}, invalid("status", "situação inválida")
	}
	limit, offset := pageWindow(page)
	items, err := s.d.Reports.Resolved(ctx, st, limit, offset)
	if err != nil {
		return ResolvedReportPage{}, err
	}
	items, hasMore := trimPage(items)
	return ResolvedReportPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}

// OpenCount conta as denúncias abertas (o número do menu "Admin").
func (s *ReportService) OpenCount(ctx context.Context) (int, error) {
	return s.d.Reports.CountOpen(ctx)
}

// MaxArchiveNote é o tamanho máximo da nota ao arquivar, em caracteres.
const MaxArchiveNote = 500

// Archive resolve como improcedentes todas as denúncias abertas do anúncio, com a nota
// opcional, e registra no histórico do admin, juntos (regra 15.2.2). Ninguém é avisado.
func (s *ReportService) Archive(ctx context.Context, adminID, listingID uuid.UUID, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxArchiveNote {
		return invalid("note", "a nota pode ter até 500 caracteres")
	}
	err := s.d.Reports.ArchiveOpen(ctx, domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: domain.ActionArchiveReports,
		TargetType: domain.TargetListing, TargetID: &listingID, Reason: note, CreatedAt: s.Now(),
	})
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrNoOpenReports
	case errors.Is(err, repository.ErrInvalidReference):
		// A conta do admin sumiu depois do RequireAdmin: nada mudou, e quem não existe
		// mais não é admin (403, não 500), como no AdminRemove.
		return ErrForbidden
	}
	return err
}

// MadeReportPage é uma página das denúncias que a pessoa fez.
type MadeReportPage struct {
	Items    []domain.MadeReport `json:"items"`
	HasMore  bool                `json:"has_more"`
	PageSize int                 `json:"page_size"`
}

// ReceivedReportPage é uma página das denúncias procedentes que a pessoa recebeu.
type ReceivedReportPage struct {
	Items    []domain.ReceivedReport `json:"items"`
	HasMore  bool                    `json:"has_more"`
	PageSize int                     `json:"page_size"`
}

// Made lista as denúncias que userID fez (abertas e resolvidas, inclusive de anúncios já
// apagados), as mais recentes primeiro.
func (s *ReportService) Made(ctx context.Context, userID uuid.UUID, page int) (MadeReportPage, error) {
	limit, offset := pageWindow(page)
	items, err := s.d.Reports.MadeBy(ctx, userID, limit, offset)
	if err != nil {
		return MadeReportPage{}, err
	}
	items, hasMore := trimPage(items)
	return MadeReportPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}

// Received lista só as denúncias procedentes sobre anúncios de userID, sem quem denunciou
// nem os detalhes. Abertas e improcedentes não aparecem para o dono.
func (s *ReportService) Received(ctx context.Context, userID uuid.UUID, page int) (ReceivedReportPage, error) {
	limit, offset := pageWindow(page)
	items, err := s.d.Reports.UpheldAgainst(ctx, userID, limit, offset)
	if err != nil {
		return ReceivedReportPage{}, err
	}
	items, hasMore := trimPage(items)
	return ReceivedReportPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}
