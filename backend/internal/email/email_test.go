package email

import (
	"bufio"
	"bytes"
	"log"
	"mime"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildMessage_EncodesAccentedSubject(t *testing.T) {
	msg := string(buildMessage("noreply@x.com", "ana@x.com", "Anúncio removido — Cecap", "corpo"))

	assert.Contains(t, msg, "Content-Type: text/plain; charset=UTF-8")
	assert.NotContains(t, msg, "Anúncio", "o assunto precisa ir codificado")
	var subject string
	for _, line := range strings.Split(msg, "\r\n") {
		if strings.HasPrefix(line, "Subject: ") {
			subject = strings.TrimPrefix(line, "Subject: ")
		}
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(subject)
	require.NoError(t, err)
	assert.Equal(t, "Anúncio removido — Cecap", decoded)
}

func TestNew_WithoutSMTPHostLogsInsteadOfFailing(t *testing.T) {
	n := New(config.Config{})
	assert.NoError(t, n.ListingRemoved("ana@x.com", "Sofá", "spam"))
}

func TestLogSender_HidesToken(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	n := New(config.Config{})
	require.NoError(t, n.EmailConfirmation("ana@x.com", "Ana", "http://app.test/confirm-email?token=segredo-123"))

	out := buf.String()
	assert.NotContains(t, out, "segredo-123")
	assert.Contains(t, out, "/confirm-email?token=***")
	assert.Contains(t, out, "configure SMTP_HOST")
}

func TestSMTPSender_StalledServerTimesOut(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()
	go func() { // aceita e nunca responde (sem banner 220)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	host, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	send := smtpSender(config.Config{SMTPHost: host, SMTPPort: port, FromEmail: "noreply@x.com"}, time.Second, 200*time.Millisecond)

	start := time.Now()
	err = send("ana@x.com", "assunto", "corpo")

	require.Error(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestSMTPSender_DeliversMessage(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		reply := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		reply("220 fake ESMTP")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			switch {
			case inData && line == ".":
				inData = false
				got <- data.String()
				reply("250 ok")
			case inData:
				data.WriteString(line + "\n")
			case strings.HasPrefix(line, "EHLO"):
				reply("250 fake")
			case line == "DATA":
				inData = true
				reply("354 go")
			case line == "QUIT":
				reply("221 bye")
				return
			default: // MAIL FROM, RCPT TO
				reply("250 ok")
			}
		}
	}()
	host, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	send := smtpSender(config.Config{SMTPHost: host, SMTPPort: port, FromEmail: "noreply@x.com"}, time.Second, 2*time.Second)

	require.NoError(t, send("ana@x.com", "assunto", "corpo da mensagem"))

	assert.Contains(t, <-got, "corpo da mensagem")
}

func TestEmailConfirmation_CarriesLink(t *testing.T) {
	var to, subject, body string
	n := &notifier{send: func(t, s, b string) error { to, subject, body = t, s, b; return nil }}

	require.NoError(t, n.EmailConfirmation("ana@x.com", "Ana", "http://app.test/confirm-email?token=abc"))

	assert.Equal(t, "ana@x.com", to)
	assert.Equal(t, "Confirme seu e-mail — Cecap Marketplace", subject)
	assert.Contains(t, body, "http://app.test/confirm-email?token=abc")
	assert.Contains(t, body, "24 horas")
}

func TestLogSender_HidesPasswordResetToken(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	n := New(config.Config{})
	require.NoError(t, n.PasswordReset("ana@x.com", "Ana", "http://app.test/reset-password?token=segredo-456"))

	out := buf.String()
	assert.NotContains(t, out, "segredo-456")
	assert.Contains(t, out, "/reset-password?token=***")
	assert.Contains(t, out, "1 hora")
}

func TestAccountSuspended_BodyHasNoReason(t *testing.T) {
	var subject, body string
	n := &notifier{cfg: config.Config{SupportEmail: "ajuda@x.com"}, send: func(_, s, b string) error { subject, body = s, b; return nil }}

	require.NoError(t, n.AccountSuspended("ana@x.com", "Ana"))

	assert.Equal(t, "Conta suspensa — Cecap Marketplace", subject)
	assert.NotContains(t, body, "Motivo")
	assert.Contains(t, body, "Olá, Ana. Sua conta no Cecap Marketplace foi suspensa pela moderação.")
	assert.Contains(t, body, "ajuda@x.com")
}
