package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// ErrBorderExists: o par de bairros já tem fronteira (em qualquer ordem).
var ErrBorderExists = errors.New("Esses bairros já fazem fronteira")

const errNotMergeableMsg = "Só dá para juntar bairros da mesma cidade, UF e tipo"

// ListNeighborhoods lista os bairros para o admin (spec 16.1), com os números de cada um.
// q busca por nome, cidade ou UF, com as regras da busca do feed.
func (s *AdminService) ListNeighborhoods(ctx context.Context, q string) ([]domain.AdminNeighborhood, error) {
	words, err := searchWords(q)
	if err != nil {
		return nil, err
	}
	return s.d.Neighborhoods.AdminList(ctx, words)
}

// NeighborhoodBorders devolve os vizinhos do bairro id (para o admin escolher qual
// fronteira remover). repository.ErrNotFound se o bairro não existe.
func (s *AdminService) NeighborhoodBorders(ctx context.Context, id uuid.UUID) ([]domain.Neighborhood, error) {
	return s.d.Neighborhoods.BorderNeighbors(ctx, id)
}

// AddBorder grava a fronteira entre hoodID e otherID (spec 16.2), com registro no
// histórico junto. Bairro com ele mesmo é recusado (400, neighbor_id) e o par que já
// existe, em qualquer ordem, é conflito. O app nunca deduz fronteiras: só grava o que o
// admin pediu.
func (s *AdminService) AddBorder(ctx context.Context, adminID, hoodID, otherID uuid.UUID, reason string) error {
	if hoodID == otherID {
		return invalid("neighbor_id", "Um bairro não faz fronteira com ele mesmo")
	}
	a, err := s.borderAction(domain.ActionAddBorder, adminID, hoodID, reason)
	if err != nil {
		return err
	}
	err = s.d.Neighborhoods.AddBorderByAdmin(ctx, a, otherID)
	return borderError(err, ErrBorderExists)
}

// RemoveBorder apaga a fronteira entre hoodID e otherID, com registro no histórico junto.
// repository.ErrNotFound se um bairro ou o par não existe.
func (s *AdminService) RemoveBorder(ctx context.Context, adminID, hoodID, otherID uuid.UUID, reason string) error {
	if hoodID == otherID {
		return invalid("neighbor_id", "Um bairro não faz fronteira com ele mesmo")
	}
	a, err := s.borderAction(domain.ActionRemoveBorder, adminID, hoodID, reason)
	if err != nil {
		return err
	}
	err = s.d.Neighborhoods.RemoveBorderByAdmin(ctx, a, otherID)
	return borderError(err, nil)
}

func (s *AdminService) borderAction(kind domain.AdminActionKind, adminID, hoodID uuid.UUID, reason string) (domain.AdminAction, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return domain.AdminAction{}, invalid("reason", "A nota pode ter até 500 caracteres")
	}
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: kind, TargetType: domain.TargetNeighborhood,
		TargetID: &hoodID, Reason: reason, CreatedAt: s.Now(),
	}, nil
}

func borderError(err, conflict error) error {
	switch {
	case errors.Is(err, repository.ErrConflict) && conflict != nil:
		return conflict
	case errors.Is(err, repository.ErrSameNeighborhood):
		return invalid("neighbor_id", "Um bairro não faz fronteira com ele mesmo")
	case errors.Is(err, repository.ErrNotMergeable):
		return invalid("from_id", errNotMergeableMsg)
	case errors.Is(err, repository.ErrInvalidReference):
		// O repositório só devolve ErrInvalidReference pela FK do admin no histórico: um
		// bairro que some no meio (junção) é ErrNotFound, 404.
		return ErrForbidden // a conta do admin sumiu depois do RequireAdmin
	}
	return err
}

// MergePreview mostra os números da junção de leavingID em keepID (spec 16.3), para o
// admin confirmar. Um bairro com ele mesmo é recusado (400, from_id).
func (s *AdminService) MergePreview(ctx context.Context, keepID, leavingID uuid.UUID) (domain.NeighborhoodMerge, error) {
	if keepID == leavingID {
		return domain.NeighborhoodMerge{}, invalid("from_id", "Escolha dois bairros diferentes")
	}
	m, err := s.d.Neighborhoods.MergePreview(ctx, keepID, leavingID)
	return m, borderError(err, nil)
}

// MergeNeighborhoods junta leavingID em keepID (spec 16.3): usuários e anúncios passam
// para keepID, as fronteiras são somadas e leavingID é apagado, com o registro no
// histórico na mesma transação. Os números vão no motivo.
func (s *AdminService) MergeNeighborhoods(ctx context.Context, adminID, keepID, leavingID uuid.UUID, reason string) (domain.NeighborhoodMerge, error) {
	if keepID == leavingID {
		return domain.NeighborhoodMerge{}, invalid("from_id", "Escolha dois bairros diferentes")
	}
	a, err := s.borderAction(domain.ActionMergeNeighborhoods, adminID, keepID, reason)
	if err != nil {
		return domain.NeighborhoodMerge{}, err
	}
	m, err := s.d.Neighborhoods.MergeByAdmin(ctx, a, leavingID)
	return m, borderError(err, nil)
}
