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
	"golang.org/x/crypto/bcrypt"
)

// NeighborhoodChangeInterval é o intervalo mínimo entre duas trocas de bairro da própria
// pessoa (regra 3.3).
const NeighborhoodChangeInterval = 30 * 24 * time.Hour

// MaxNeighborhoodNote é o tamanho máximo da nota da correção do admin, em caracteres (o mesmo
// da nota ao arquivar denúncias).
const MaxNeighborhoodNote = 500

// ChangeCEPInput é o corpo da troca de CEP. O bairro não está aqui de propósito: vem só da
// consulta do CEP, como no cadastro. MoveListings é a escolha da regra 3.4 (nil, ausente
// no corpo, vale false: os anúncios ficam onde estão).
type ChangeCEPInput struct {
	CEP             string `json:"cep"`
	Street          string `json:"street"`
	Number          string `json:"number"`
	CurrentPassword string `json:"current_password"`
	MoveListings    *bool  `json:"move_listings"`
}

// ChangeCEP troca o CEP de quem está logado (regra 3) e devolve o perfil como o /me. A
// senha atual é conferida (errada: ErrWrongCurrentPassword, sem trocar nada); o bairro vem
// da consulta do CEP, criado se não existe, ou a cidade toda para CEP sem bairro. Se o
// bairro muda, vale o intervalo de 30 dias (NeighborhoodCooldownError) e, havendo anúncios,
// a escolha de levá-los (todos, em qualquer status) ou deixá-los (sem escolha, deixa). Outro CEP do
// mesmo bairro troca só o endereço, a qualquer momento, sem reiniciar o prazo nem mover
// anúncios. Tudo é gravado numa transação.
func (s *AuthService) ChangeCEP(ctx context.Context, id uuid.UUID, in ChangeCEPInput) (Profile, error) {
	cep := digitsOnly(in.CEP)
	street, number := strings.TrimSpace(in.Street), strings.TrimSpace(in.Number)
	switch {
	case len(cep) != 8:
		return Profile{}, invalid("cep", "o CEP deve ter 8 dígitos")
	case street == "" || number == "":
		return Profile{}, invalid("address", "endereço incompleto")
	}
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return Profile{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.CurrentPassword)) != nil {
		return Profile{}, ErrWrongCurrentPassword
	}
	n, nid, err := s.resolveNeighborhood(ctx, cep)
	if err != nil {
		return Profile{}, err
	}
	err = s.users.ChangeNeighborhood(ctx, repository.NeighborhoodChange{
		UserID: id, CEP: cep, Street: street, Number: number,
		Neighborhood: n.Name, City: n.City, State: n.State, NeighborhoodID: nid,
		At: s.Now().Truncate(time.Microsecond), Cooldown: NeighborhoodChangeInterval, MoveListings: in.MoveListings,
	})
	if err := neighborhoodChangeError(err); err != nil {
		return Profile{}, err
	}
	return s.Me(ctx, id)
}

// AdminChangeNeighborhood é a correção do bairro de uma conta por CEP, pedida pelo admin
// (regra 12.3.3): o mesmo caminho da troca da pessoa, sem a senha e sem o prazo de 30 dias,
// e sem mexer nos anúncios (quem decide é o dono, ao editá-los) nem no prazo dela. O
// registro vai ao histórico na mesma transação, com o bairro novo e a nota. O endereço
// antigo (rua e número) é limpo, porque era do CEP anterior.
func (s *AuthService) AdminChangeNeighborhood(ctx context.Context, adminID, userID uuid.UUID, cep, note string) error {
	cep = digitsOnly(cep)
	if len(cep) != 8 {
		return invalid("cep", "o CEP deve ter 8 dígitos")
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxNeighborhoodNote {
		return invalid("reason", "a nota pode ter até 500 caracteres")
	}
	if _, err := s.users.GetByID(ctx, userID); err != nil {
		return err
	}
	n, nid, err := s.resolveNeighborhood(ctx, cep)
	if err != nil {
		return err
	}
	reason := "CEP " + cep + ", " + n.Name + " (" + n.City + "/" + n.State + ")"
	if note != "" {
		reason += ". " + note
	}
	now := s.Now()
	a := domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: domain.ActionChangeUserNeighborhood,
		TargetType: domain.TargetUser, TargetID: &userID, Reason: reason, CreatedAt: now,
	}
	keep := false
	err = s.users.ChangeNeighborhood(ctx, repository.NeighborhoodChange{
		UserID: userID, CEP: cep, Neighborhood: n.Name, City: n.City, State: n.State, NeighborhoodID: nid,
		At: now, MoveListings: &keep, Action: &a,
	})
	return neighborhoodChangeError(err)
}

// resolveNeighborhood consulta o CEP e liga ao bairro do banco (criado se não existe).
func (s *AuthService) resolveNeighborhood(ctx context.Context, cep string) (domain.Neighborhood, uuid.UUID, error) {
	if s.Lookup == nil || s.Neighborhoods == nil {
		return domain.Neighborhood{}, uuid.Nil, ErrCEPUnavailable
	}
	n, err := s.lookupNeighborhood(ctx, cep)
	if err != nil {
		return domain.Neighborhood{}, uuid.Nil, err
	}
	got, err := s.Neighborhoods.Ensure(ctx, n)
	if err != nil {
		return domain.Neighborhood{}, uuid.Nil, err
	}
	return n, got.ID, nil
}

// neighborhoodChangeError traduz as recusas da loja.
func neighborhoodChangeError(err error) error {
	var cooldown *repository.CooldownError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &cooldown):
		return &NeighborhoodCooldownError{Until: cooldown.Until}
	case errors.Is(err, repository.ErrInvalidReference):
		return ErrForbidden // a conta do admin sumiu depois do RequireAdmin
	}
	return err
}
