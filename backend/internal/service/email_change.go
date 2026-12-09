package service

import (
	"context"
	"errors"
	"net/url"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// RequestEmailChange pede a troca do e-mail de quem está logado (regra 12.3.3 e critério 7).
// A senha atual é conferida (errada: ErrWrongCurrentPassword); o e-mail novo, normalizado
// como no cadastro, tem de ser válido (400 email), diferente do atual (400 email) e de
// ninguém (ErrEmailTaken, 409, como o cadastro). O e-mail novo fica pendente no link, de 24 h e uso único,
// que vai para ele; o antigo recebe um aviso sem link, e o login continua com o antigo até
// confirmar. Um pedido novo invalida o anterior; entre dois links vale o intervalo de
// ConfirmResendDelay (ErrResendTooSoon). Nas recusas nada é gravado nem enviado.
func (s *AuthService) RequestEmailChange(ctx context.Context, id uuid.UUID, newEmail, currentPassword string) error {
	newEmail = NormalizeEmail(newEmail)
	if err := validateEmail(newEmail); err != nil {
		return err
	}
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if newEmail == u.Email {
		return invalid("email", "o novo e-mail é igual ao atual")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)) != nil {
		return ErrWrongCurrentPassword
	}
	switch _, err := s.users.GetByEmail(ctx, newEmail); {
	case err == nil:
		return ErrEmailTaken
	case !errors.Is(err, repository.ErrNotFound):
		return err
	}
	link, token, err := newLink(u.ID, domain.LinkEmailChange, s.Now(), confirmLinkTTL)
	if err != nil {
		return err
	}
	link.NewEmail = newEmail
	if err := s.Links.Replace(ctx, link, ConfirmResendDelay); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return ErrResendTooSoon
		}
		return err
	}
	confirmURL := s.AppURL + "/confirm-email-change?token=" + url.QueryEscape(token)
	s.notifyEmailChange("troca de e-mail: link", func() error { return s.Notifier.EmailChangeConfirmation(newEmail, u.Name, confirmURL) })
	s.notifyEmailChange("troca de e-mail: aviso", func() error { return s.Notifier.EmailChangeNotice(u.Email, u.Name) })
	return nil
}

// notifyEmailChange envia em segundo plano com AsyncNotify (SMTP lento não prende o POST);
// sem ele, na hora. Falha de envio só é registrada: o pedido já está gravado.
func (s *AuthService) notifyEmailChange(what string, send func() error) {
	if s.AsyncNotify {
		goNotify(what, send)
		return
	}
	logNotify(send(), what)
}

// ConfirmEmailChange conclui a troca do e-mail da conta dona do token: o e-mail pendente
// vira o da conta, já confirmado. Token usado, vencido, substituído ou inexistente devolve
// ErrInvalidLink; e-mail que outra conta passou a usar desde o pedido, ErrEmailTaken.
func (s *AuthService) ConfirmEmailChange(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidLink
	}
	err := s.Links.ConsumeEmailChange(ctx, hashToken(token), s.Now())
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrInvalidLink
	case errors.Is(err, repository.ErrDuplicate):
		return ErrEmailTaken
	}
	return err
}
