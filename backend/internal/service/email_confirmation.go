package service

import (
	"context"
	"errors"
	"log"
	"net/url"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

const (
	confirmLinkTTL = 24 * time.Hour
	// ConfirmResendDelay é o intervalo mínimo entre links de confirmação (também o
	// Retry-After do ErrResendTooSoon).
	ConfirmResendDelay = time.Minute
)

// sendConfirmation gera um link de confirmação novo (o anterior deixa de valer) e o envia.
// Com minGap > 0, recusa com ErrResendTooSoon se o último link saiu há menos que isso; a
// checagem e a troca são atômicas na loja, então pedidos simultâneos mandam um e-mail só.
func (s *AuthService) sendConfirmation(ctx context.Context, u domain.User, minGap time.Duration) error {
	return s.sendConfirmationAs(ctx, u, minGap, nil)
}

// sendConfirmationAs é o sendConfirmation com o registro do admin (nil = pedido da
// própria pessoa ou do cadastro), gravado junto com o link.
func (s *AuthService) sendConfirmationAs(ctx context.Context, u domain.User, minGap time.Duration, a *domain.AdminAction) error {
	link, confirmURL, err := s.createConfirmation(ctx, u, minGap, a)
	if err != nil {
		return err
	}
	sendErr := s.Notifier.EmailConfirmation(u.Email, u.Name, confirmURL)
	if sendErr == nil || a == nil {
		return sendErr
	}
	// Reenvio pelo admin que não saiu: o link não chegou a ninguém, então some (o admin
	// pode tentar de novo sem esperar o intervalo) e o histórico ganha a linha da falha. Sem o
	// cancelamento do pedido: o cliente pode ter desistido durante o envio.
	log.Printf("reenvio da confirmação para %s falhou: %v", u.ID, sendErr)
	failed := *a
	failed.ID, failed.Action, failed.CreatedAt = uuid.New(), domain.ActionResendConfirmationFailed, s.Now()
	if err := s.Links.DiscardAdminResend(context.WithoutCancel(ctx), link.ID, failed); err != nil {
		log.Printf("não foi possível desfazer o reenvio da confirmação de %s: %v", u.ID, err)
	}
	return ErrConfirmationSendFailed
}

// createConfirmation grava o link novo no banco (rápido) e devolve a URL a enviar. Com a
// (reenvio pelo admin), o registro do histórico entra na mesma transação do link, com a
// data do link.
func (s *AuthService) createConfirmation(ctx context.Context, u domain.User, minGap time.Duration, a *domain.AdminAction) (domain.OneTimeLink, string, error) {
	link, token, err := newLink(u.ID, domain.LinkEmailConfirmation, s.Now(), confirmLinkTTL)
	if err != nil {
		return domain.OneTimeLink{}, "", err
	}
	if a == nil {
		err = s.Links.Replace(ctx, link, minGap)
	} else {
		a.CreatedAt = link.CreatedAt
		err = s.Links.ReplaceByAdmin(ctx, link, minGap, *a)
	}
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrConflict):
			return link, "", ErrResendTooSoon
		case errors.Is(err, repository.ErrAlreadyConfirmed):
			return link, "", ErrEmailAlreadyConfirmed
		case errors.Is(err, repository.ErrInvalidReference):
			return link, "", ErrForbidden // a conta do admin sumiu depois do RequireAdmin
		}
		return link, "", err
	}
	return link, s.AppURL + "/confirm-email?token=" + url.QueryEscape(token), nil
}

// notifyConfirmation manda o e-mail do cadastro. Com AsyncNotify, o envio roda numa
// goroutine: SMTP lento ou fora do ar não pode prender o POST /auth/register.
func (s *AuthService) notifyConfirmation(ctx context.Context, u domain.User) {
	_, confirmURL, err := s.createConfirmation(ctx, u, 0, nil)
	if err != nil {
		logNotify(err, "confirmação de e-mail")
		return
	}
	send := func() error { return s.Notifier.EmailConfirmation(u.Email, u.Name, confirmURL) }
	if s.AsyncNotify {
		goNotify("confirmação de e-mail", send)
		return
	}
	logNotify(send(), "confirmação de e-mail")
}

// ConfirmEmail confirma a conta dona do token. Token usado, vencido ou inexistente
// devolve ErrInvalidLink.
func (s *AuthService) ConfirmEmail(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidLink
	}
	err := s.Links.ConsumeEmailConfirmation(ctx, hashToken(token), s.Now())
	if errors.Is(err, repository.ErrNotFound) {
		return ErrInvalidLink
	}
	return err
}

// ResendConfirmation manda um link novo para quem está logado e ainda não confirmou.
// Recusa se o último link saiu há menos de 1 minuto (inclusive o do cadastro).
func (s *AuthService) ResendConfirmation(ctx context.Context, userID uuid.UUID) error {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	// "Já confirmado" é conferido pela loja, sob a mesma trava da troca do link: uma
	// confirmação simultânea não deixa passar um reenvio.
	return s.sendConfirmation(ctx, u, ConfirmResendDelay)
}

// AdminResendConfirmation é o reenvio da confirmação pedido pelo admin (regra 12.3.4): o
// mesmo link e o mesmo e-mail do reenvio da própria pessoa, com registro no histórico do
// admin gravado junto com o link (note é uma nota opcional). O admin não entra no limite
// por e-mail da pessoa, mas respeita o intervalo mínimo entre links (ConfirmResendDelay),
// contado junto com os pedidos dela: ErrResendTooSoon. Quem já confirmou:
// ErrEmailAlreadyConfirmed. Nas recusas nada é gravado nem enviado.
func (s *AuthService) AdminResendConfirmation(ctx context.Context, adminID, userID uuid.UUID, note string) error {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	a := domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: domain.ActionResendConfirmation,
		TargetType: domain.TargetUser, TargetID: &userID, Reason: strings.TrimSpace(note),
	}
	return s.sendConfirmationAs(ctx, u, ConfirmResendDelay, &a)
}
