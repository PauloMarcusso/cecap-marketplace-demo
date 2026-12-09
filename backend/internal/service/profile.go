package service

import (
	"context"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ProfileInput são os únicos campos que a pessoa edita no próprio perfil. Por ter só
// eles, qualquer outro campo do JSON (e-mail, CEP, endereço, bairro, is_admin) é
// ignorado por construção: o bairro continua vindo só do CEP. É um PATCH: campo ausente
// (nil) fica como está, e campo enviado vazio é limpo.
type ProfileInput struct {
	Name       *string `json:"name"`
	Phone      *string `json:"phone"`
	WhatsApp   *string `json:"whatsapp"`
	Complement *string `json:"complement"`
}

// ErrWrongCurrentPassword é a recusa da troca de senha com a senha atual errada (400 no
// campo current_password). É um valor só para o handler distinguir essa falha, que conta
// no limite de tentativas, das outras recusas.
var ErrWrongCurrentPassword error = &ValidationError{Field: "current_password", Message: "senha atual incorreta"}

// profileFields são os quatro campos do perfil, já normalizados como no cadastro.
type profileFields struct{ Name, Phone, WhatsApp, Complement string }

// applyProfile parte do perfil atual de u e troca os campos que vieram em in.
func applyProfile(u domain.User, in ProfileInput) profileFields {
	p := profileFields{Name: u.Name, Phone: u.Phone, WhatsApp: u.WhatsApp, Complement: u.Complement}
	if in.Name != nil {
		p.Name = *in.Name
	}
	if in.Phone != nil {
		p.Phone = *in.Phone
	}
	if in.WhatsApp != nil {
		p.WhatsApp = *in.WhatsApp
	}
	if in.Complement != nil {
		p.Complement = *in.Complement
	}
	p.Name, p.Complement = strings.TrimSpace(p.Name), strings.TrimSpace(p.Complement)
	p.Phone, p.WhatsApp = canonicalPhone(p.Phone), canonicalPhone(p.WhatsApp)
	return p
}

// validateProfile segue as regras do cadastro, exceto que na edição basta um entre
// telefone e WhatsApp (o cadastro exige o telefone). Valida o resultado inteiro (perfil
// atual mais o que veio), então um telefone antigo fora da regra recusa aqui até ser corrigido.
func validateProfile(in profileFields) error {
	if err := validateName(in.Name); err != nil {
		return err
	}
	if err := validateComplement(in.Complement); err != nil {
		return err
	}
	if in.Phone == "" && in.WhatsApp == "" {
		return invalid("phone", "informe um telefone ou WhatsApp")
	}
	if err := validateOptionalPhone("phone", in.Phone); err != nil {
		return err
	}
	return validateOptionalPhone("whatsapp", in.WhatsApp)
}

// UpdateProfile grava os campos do perfil que vieram em in (os ausentes ficam como estão)
// e devolve o perfil como o /me. Os anúncios já publicados guardam os próprios contatos e não mudam.
func (s *AuthService) UpdateProfile(ctx context.Context, id uuid.UUID, in ProfileInput) (Profile, error) {
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return Profile{}, err
	}
	p := applyProfile(u, in)
	if err := validateProfile(p); err != nil {
		return Profile{}, err
	}
	err = s.users.UpdateProfile(ctx, domain.User{
		ID: id, Name: p.Name, Phone: p.Phone, WhatsApp: p.WhatsApp, Complement: p.Complement,
	})
	if err != nil {
		return Profile{}, err
	}
	return s.Me(ctx, id)
}

// ChangePassword troca a senha de quem está logado e devolve um par novo de tokens para a
// sessão atual. A senha nova é validada primeiro (barato e não revela nada) e só depois a
// atual é conferida; errada, ErrWrongCurrentPassword. A troca grava password_changed_at,
// como a redefinição: os refresh tokens emitidos antes dela deixam de valer (ver Refresh),
// e os novos, que levam a versão nova da senha, valem.
func (s *AuthService) ChangePassword(ctx context.Context, id uuid.UUID, current, password string) (TokenPair, error) {
	if err := validatePassword(password); err != nil {
		return TokenPair{}, err
	}
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return TokenPair{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return TokenPair{}, ErrWrongCurrentPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return TokenPair{}, err
	}
	// Na precisão do Postgres, para a versão da senha nos tokens novos ser a mesma que o
	// Refresh vai ler do banco.
	at := s.Now().Truncate(time.Microsecond)
	if err := s.users.ChangePassword(ctx, id, string(hash), at); err != nil {
		return TokenPair{}, err
	}
	u.PasswordChangedAt = &at
	return s.issue(u)
}
