package service

import (
	"context"
	"errors"
	"net/url"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

const (
	resetLinkTTL      = time.Hour
	resetRequestDelay = time.Minute
)

// RequestPasswordReset manda um link de redefinição para o e-mail, se houver conta com
// ele. A resposta não pode revelar quem tem conta: e-mail inexistente e pedido dentro do
// intervalo de 1 minuto devolvem o mesmo nil, só sem mandar e-mail. Com AsyncNotify, a
// busca, a gravação do link e o envio rodam todos em segundo plano, para que o tempo de
// resposta também seja o mesmo nos dois casos.
func (s *AuthService) RequestPasswordReset(ctx context.Context, email string) error {
	email = NormalizeEmail(email)
	if err := validateEmail(email); err != nil {
		return err
	}
	if s.AsyncNotify {
		bg := context.WithoutCancel(ctx)
		goNotify("redefinição de senha", func() error { return s.sendPasswordReset(bg, email) })
		return nil
	}
	return s.sendPasswordReset(ctx, email)
}

// sendPasswordReset grava o link novo (o anterior deixa de valer) e o envia. E-mail sem
// conta e pedido dentro do intervalo terminam sem erro e sem e-mail.
func (s *AuthService) sendPasswordReset(ctx context.Context, email string) error {
	u, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	link, token, err := newLink(u.ID, domain.LinkPasswordReset, s.Now(), resetLinkTTL)
	if err != nil {
		return err
	}
	switch err := s.Links.Replace(ctx, link, resetRequestDelay); {
	case errors.Is(err, repository.ErrConflict):
		return nil // pedido há menos de 1 minuto: o link anterior continua valendo
	case err != nil:
		return err
	}
	return s.Notifier.PasswordReset(u.Email, u.Name, s.AppURL+"/reset-password?token="+url.QueryEscape(token))
}

// ResetPassword troca a senha da conta dona do token. A senha nova segue as regras do
// cadastro. Token usado, vencido ou inexistente devolve ErrInvalidResetLink. Depois da
// troca, os refresh tokens emitidos antes dela deixam de valer (ver Refresh).
func (s *AuthService) ResetPassword(ctx context.Context, token, password string) error {
	if token == "" {
		return ErrInvalidResetLink
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	err = s.Links.ConsumePasswordReset(ctx, hashToken(token), string(hash), s.Now())
	if errors.Is(err, repository.ErrNotFound) {
		return ErrInvalidResetLink
	}
	return err
}
