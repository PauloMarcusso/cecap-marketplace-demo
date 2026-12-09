// Package email implementa service.Notifier: SMTP em produção, log quando SMTP_HOST está vazio.
package email

import (
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"net"
	"net/smtp"
	"regexp"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/config"
	"example.com/cecap-marketplace/internal/service"
)

// New devolve o Notifier do ambiente: SMTP quando configurado, senão imprime no log.
func New(cfg config.Config) service.Notifier {
	if cfg.SMTPHost == "" {
		return &notifier{cfg: cfg, send: logSender}
	}
	return &notifier{cfg: cfg, send: smtpSender(cfg, smtpDialTimeout, smtpIOTimeout)}
}

type sender func(to, subject, body string) error

type notifier struct {
	cfg  config.Config
	send sender
}

// tokenParam acha o valor de token=... em links (confirmação de e-mail e redefinição de senha).
var tokenParam = regexp.MustCompile(`token=[^&\s]+`)

// logSender imprime o e-mail sem o token dos links: o token em texto puro existe apenas
// no e-mail enviado (domain/link.go), e log costuma ir parar em lugares mais expostos.
func logSender(to, subject, body string) error {
	redacted := tokenParam.ReplaceAllString(body, "token=***")
	note := ""
	if redacted != body {
		note = "\n(o token do link não é impresso; configure SMTP_HOST, por exemplo o Mailpit, para receber o link)"
	}
	log.Printf("[e-mail] para=%s assunto=%q\n%s%s", to, subject, redacted, note)
	return nil
}

// Prazos do envio SMTP: um servidor travado não pode prender requisições do admin
// nem a goroutine única do job de expiração.
const (
	smtpDialTimeout = 10 * time.Second
	smtpIOTimeout   = 15 * time.Second
)

func smtpSender(cfg config.Config, dialTimeout, ioTimeout time.Duration) sender {
	return func(to, subject, body string) error {
		addr := net.JoinHostPort(cfg.SMTPHost, cfg.SMTPPort)
		conn, err := net.DialTimeout("tcp", addr, dialTimeout)
		if err != nil {
			return err
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(ioTimeout)); err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, cfg.SMTPHost)
		if err != nil {
			return err
		}
		defer c.Close()
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: cfg.SMTPHost}); err != nil {
				return err
			}
		}
		if cfg.SMTPUser != "" { // sem usuário (Mailpit) não autentica
			if err := c.Auth(smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPass, cfg.SMTPHost)); err != nil {
				return err
			}
		}
		if err := c.Mail(cfg.FromEmail); err != nil {
			return err
		}
		if err := c.Rcpt(to); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(buildMessage(cfg.FromEmail, to, subject, body)); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return c.Quit()
	}
}

// buildMessage monta a mensagem RFC 5322; o assunto tem acentos, então vai codificado.
func buildMessage(from, to, subject, body string) []byte {
	headers := []string{
		"From: " + from,
		"To: " + to,
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)
}

func (n *notifier) ListingRemoved(to, title, reason string) error {
	return n.send(to, "Anúncio removido — Cecap Marketplace",
		fmt.Sprintf("Seu anúncio \"%s\" foi removido pela moderação. Motivo: %s", title, reason))
}

func (n *notifier) ListingExpiringSoon(to, title, renewURL string) error {
	return n.send(to, "Seu anúncio expira em 3 dias — Cecap Marketplace",
		fmt.Sprintf("O anúncio \"%s\" expira em 3 dias. Renove com 1 clique em %s", title, renewURL))
}

func (n *notifier) EmailConfirmation(to, name, confirmURL string) error {
	return n.send(to, "Confirme seu e-mail — Cecap Marketplace",
		fmt.Sprintf("Olá, %s! Para confirmar seu e-mail no Cecap Marketplace, acesse %s\n\nO link vale por 24 horas e só pode ser usado uma vez.", name, confirmURL))
}

func (n *notifier) PasswordReset(to, name, resetURL string) error {
	return n.send(to, "Redefinir sua senha — Cecap Marketplace",
		fmt.Sprintf("Olá, %s! Para criar uma senha nova no Cecap Marketplace, acesse %s\n\nO link vale por 1 hora e só pode ser usado uma vez. Se você não pediu a redefinição, ignore este e-mail: sua senha continua a mesma.", name, resetURL))
}

func (n *notifier) EmailChangeConfirmation(to, name, confirmURL string) error {
	return n.send(to, "Confirme seu novo e-mail — Cecap Marketplace",
		fmt.Sprintf("Olá, %s! Para trocar o e-mail da sua conta no Cecap Marketplace para este endereço, acesse %s\n\nO link vale por 24 horas e só pode ser usado uma vez. Se você não pediu a troca, ignore este e-mail.", name, confirmURL))
}

func (n *notifier) EmailChangeNotice(to, name string) error {
	return n.send(to, "Pedido de troca de e-mail — Cecap Marketplace",
		fmt.Sprintf("Olá, %s. Alguém pediu para trocar o e-mail da sua conta no Cecap Marketplace. Enquanto o novo endereço não for confirmado, nada muda: você continua entrando com este e-mail.\n\nSe foi você, não precisa fazer nada neste e-mail. Se não foi, troque sua senha agora.", name))
}

func (n *notifier) AccountSuspended(to, name string) error {
	return n.send(to, "Conta suspensa — Cecap Marketplace",
		fmt.Sprintf("Olá, %s. Sua conta no Cecap Marketplace foi suspensa pela moderação.\n\nEnquanto a conta estiver suspensa, você não consegue entrar e seus anúncios não aparecem para ninguém. Eles não foram apagados.\n\nSe quiser conversar sobre a suspensão, escreva para %s.", name, n.supportEmail()))
}

func (n *notifier) AccountReactivated(to, name string) error {
	return n.send(to, "Conta reativada — Cecap Marketplace",
		fmt.Sprintf("Olá, %s! Sua conta no Cecap Marketplace foi reativada. Você já pode entrar de novo, e seus anúncios voltaram como estavam.", name))
}

func (n *notifier) AccountDeleted(to, name string) error {
	return n.send(to, "Conta apagada — Cecap Marketplace",
		fmt.Sprintf("Olá, %s. Sua conta no Cecap Marketplace foi apagada, como você pediu. Seus dados pessoais, seus anúncios e as fotos deles foram removidos.\n\nSe foi engano, você pode criar uma conta nova com este e-mail quando quiser; os anúncios apagados não voltam.", name))
}

// supportEmail é o endereço de suporte dos e-mails; sem SUPPORT_EMAIL, o padrão.
func (n *notifier) supportEmail() string {
	if n.cfg.SupportEmail != "" {
		return n.cfg.SupportEmail
	}
	return service.DefaultSupportEmail
}
