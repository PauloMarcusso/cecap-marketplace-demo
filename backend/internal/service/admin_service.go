package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// AdminDeps usa struct para que dependências novas (usuários, denúncias, bairros) não
// mudem a assinatura do construtor.
type AdminDeps struct {
	Users   UserStore
	Actions AdminActionStore
	// Overview conta os números da visão geral.
	Overview AdminOverviewStore
	// Neighborhoods guarda bairros e fronteiras do painel. Obrigatório para as rotas
	// de bairros (nil dá panic); só quem não chega a elas pode montar sem.
	Neighborhoods AdminNeighborhoodStore
	// Notifier avisa a pessoa suspensa ou reativada. nil = sem e-mail.
	Notifier Notifier
}

// AdminService reúne o que é do painel do admin e não pertence a outro service: a
// checagem de admin no banco e o histórico de ações.
type AdminService struct {
	d   AdminDeps
	Now func() time.Time
}

func NewAdminService(d AdminDeps) *AdminService { return &AdminService{d: d, Now: time.Now} }

// OverviewWindow é o período dos "novos" da visão geral: cadastros e anúncios criados nos
// últimos 7 dias, contados do relógio do service.
const OverviewWindow = 7 * 24 * time.Hour

// Overview devolve os números atuais da visão geral do admin e as séries de 30 dias.
func (s *AdminService) Overview(ctx context.Context) (domain.AdminOverview, error) {
	now := s.Now()
	o, err := s.d.Overview.Overview(ctx, now.Add(-OverviewWindow), now)
	if err != nil {
		return domain.AdminOverview{}, err
	}
	o.Users.ConfirmedPercent = domain.ConfirmedPercent(o.Users.Confirmed, o.Users.Total)
	return o, nil
}

// HistoryQuery são os filtros do histórico como chegam na query string. Vazio = sem filtro.
type HistoryQuery struct {
	AdminID string // UUID do admin
	Action  string // uma das domain.AdminActionKind
	From    string // AAAA-MM-DD, dia inicial (incluído), no horário de Brasília
	To      string // AAAA-MM-DD, dia final (incluído), no horário de Brasília
	Page    int    // 1-based; < 1 = 1
}

// AdminActionPage é uma página do histórico, paginada como as listas de anúncios.
type AdminActionPage struct {
	Items    []domain.AdminAction `json:"items"`
	HasMore  bool                 `json:"has_more"`
	PageSize int                  `json:"page_size"`
}

// brasilia é o fuso dos dias do filtro de período. O Brasil não tem horário de verão
// desde 2019, e um fuso fixo não depende do tzdata da imagem.
var brasilia = time.FixedZone("BRT", -3*60*60)

// History lista o histórico do admin, mais novos primeiro, PageSize por página.
func (s *AdminService) History(ctx context.Context, q HistoryQuery) (AdminActionPage, error) {
	var f repository.AdminActionFilter
	if v := strings.TrimSpace(q.AdminID); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return AdminActionPage{}, invalid("admin_id", "admin inválido")
		}
		f.AdminID = &id
	}
	if v := strings.TrimSpace(q.Action); v != "" {
		k := domain.AdminActionKind(v)
		if !k.Valid() {
			return AdminActionPage{}, invalid("action", "ação inválida")
		}
		f.Action = k
	}
	if v := strings.TrimSpace(q.From); v != "" {
		day, err := time.ParseInLocation(time.DateOnly, v, brasilia)
		if err != nil {
			return AdminActionPage{}, invalid("from", "data inicial inválida; use AAAA-MM-DD")
		}
		f.From = &day
	}
	if v := strings.TrimSpace(q.To); v != "" {
		day, err := time.ParseInLocation(time.DateOnly, v, brasilia)
		if err != nil {
			return AdminActionPage{}, invalid("to", "data final inválida; use AAAA-MM-DD")
		}
		if f.From != nil && day.Before(*f.From) {
			return AdminActionPage{}, invalid("to", "a data final vem antes da inicial")
		}
		end := day.AddDate(0, 0, 1) // o dia final inteiro
		f.To = &end
	}

	f.Limit, f.Offset = pageWindow(q.Page)
	items, err := s.d.Actions.List(ctx, f)
	if err != nil {
		return AdminActionPage{}, err
	}
	items, hasMore := trimPage(items)
	return AdminActionPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}

// SuspendUser suspende a conta userID (regra 13): motivo obrigatório, registro no histórico
// do admin junto com a suspensão e e-mail com o motivo para a pessoa. Ninguém suspende a
// si mesmo, e um admin precisa ser rebaixado antes. Os anúncios da conta ficam ocultos do
// feed e do detalhe (sem mudar de status) e o acesso cai na requisição seguinte.
func (s *AdminService) SuspendUser(ctx context.Context, adminID, userID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return invalid("reason", "informe o motivo da suspensão")
	}
	if adminID == userID {
		return ErrSuspendSelf
	}
	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.IsAdmin {
		return ErrSuspendAdmin
	}
	if u.SuspendedAt != nil {
		return ErrAlreadySuspended
	}
	if err := s.d.Users.Suspend(ctx, s.userAction(domain.ActionSuspendUser, adminID, userID, reason)); err != nil {
		return suspensionError(err, ErrAlreadySuspended)
	}
	if s.d.Notifier != nil {
		logNotify(s.d.Notifier.AccountSuspended(u.Email, u.Name), "conta suspensa")
	}
	return nil
}

// ReactivateUser tira a suspensão da conta userID, registra no histórico (reason é uma
// nota opcional) e avisa a pessoa. Os anúncios voltam como estavam.
func (s *AdminService) ReactivateUser(ctx context.Context, adminID, userID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.SuspendedAt == nil {
		return ErrNotSuspended
	}
	if err := s.d.Users.Reactivate(ctx, s.userAction(domain.ActionReactivateUser, adminID, userID, reason)); err != nil {
		return suspensionError(err, ErrNotSuspended)
	}
	if s.d.Notifier != nil {
		logNotify(s.d.Notifier.AccountReactivated(u.Email, u.Name), "conta reativada")
	}
	return nil
}

func (s *AdminService) userAction(kind domain.AdminActionKind, adminID, userID uuid.UUID, reason string) domain.AdminAction {
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: kind, TargetType: domain.TargetUser,
		TargetID: &userID, Reason: reason, CreatedAt: s.Now(),
	}
}

// suspensionError traduz a recusa do store: a conta mudou de situação entre a leitura e a
// gravação (conflict) ou a conta do admin sumiu depois do RequireAdmin (403, não 500).
func suspensionError(err, conflict error) error {
	switch {
	case errors.Is(err, repository.ErrConflict):
		return conflict
	case errors.Is(err, repository.ErrTargetIsAdmin):
		return ErrSuspendAdmin
	case errors.Is(err, repository.ErrInvalidReference):
		return ErrForbidden
	}
	return err
}
