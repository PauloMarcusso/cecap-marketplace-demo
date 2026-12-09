package service

import (
	"errors"
	"time"
)

var (
	ErrInvalidCredentials = errors.New("e-mail ou senha incorretos")
	ErrInvalidToken       = errors.New("sessão inválida ou expirada")
	ErrEmailTaken         = errors.New("e-mail já cadastrado")
	ErrForbidden          = errors.New("operação não permitida")
	ErrCEPNotFound        = errors.New("CEP não encontrado")
	ErrCEPUnavailable     = errors.New("não foi possível confirmar o CEP agora; tente de novo em alguns minutos")
	// ErrConfirmationSendFailed: o reenvio da confirmação pelo admin não saiu (SMTP); o link foi desfeito.
	ErrConfirmationSendFailed = errors.New("não foi possível enviar o e-mail agora; tente de novo em alguns minutos")
	ErrStorageUnavailable     = errors.New("armazenamento de arquivos não configurado")
	// ErrPhotosChanged é a remoção de foto pedida sobre uma lista que já mudou (tela
	// desatualizada ou duplo clique).
	ErrPhotosChanged = errors.New("As fotos do anúncio mudaram; recarregue a página")

	ErrInvalidLink           = errors.New("link de confirmação inválido, expirado ou já usado; peça um novo")
	ErrResendTooSoon         = errors.New("aguarde 1 minuto antes de pedir um novo link")
	ErrEmailAlreadyConfirmed = errors.New("e-mail já confirmado")

	ErrInvalidResetLink = errors.New("link de redefinição de senha inválido, expirado ou já usado; peça um novo")

	// Denúncias (regras 8 e 15).
	ErrReportNeedsConfirmedEmail = errors.New("Confirme seu e-mail para denunciar")
	ErrReportOwnListing          = errors.New("Você não pode denunciar o seu próprio anúncio")
	ErrAlreadyReported           = errors.New("Você já denunciou este anúncio. Vamos analisar.")
	ErrNoOpenReports             = errors.New("Este anúncio não tem denúncias abertas")

	// Suspensão (regra 13).
	ErrSuspendSelf      = errors.New("Você não pode suspender a sua própria conta")
	ErrSuspendAdmin     = errors.New("Para suspender um admin, rebaixe-o antes")
	ErrAlreadySuspended = errors.New("Esta conta já está suspensa")
	ErrNotSuspended     = errors.New("Esta conta não está suspensa")

	// Promoção (regra 13.2 e 13.3).
	ErrDemoteSelf       = errors.New("Você não pode rebaixar a sua própria conta")
	ErrAlreadyAdmin     = errors.New("Esta conta já é admin")
	ErrNotAdmin         = errors.New("Esta conta não é admin")
	ErrLastAdmin        = errors.New("Não dá para rebaixar o último admin")
	ErrPromoteSuspended = errors.New("Reative a conta antes de promovê-la a admin")

	// Apagar a própria conta: o último admin não pode (o app nunca fica sem admin).
	ErrLastAdminDelete = errors.New("Não dá para apagar a conta do último admin. Promova outra conta antes.")
)

// NeighborhoodCooldownError é a recusa da segunda troca de bairro antes de 30 dias (regra
// 3.3); Until é quando a troca fica liberada. Vira HTTP 409 com a data no corpo.
type NeighborhoodCooldownError struct{ Until time.Time }

func (e *NeighborhoodCooldownError) Error() string {
	return "Você já trocou de bairro há pouco. A próxima troca fica liberada em " +
		e.Until.In(brasilia).Format("02/01/2006") + "."
}

// DefaultSupportEmail é o e-mail de suporte da mensagem de conta suspensa quando
// SUPPORT_EMAIL não vem.
const DefaultSupportEmail = "suporte@cecap.example"

// AccountSuspendedError é a recusa de quem tem a conta suspensa (login, refresh e
// requisições autenticadas); vira HTTP 403 com a mensagem. Não diz mais que isso (regra
// 13.1.1): nem o motivo nem a data.
type AccountSuspendedError struct{ SupportEmail string }

func (e *AccountSuspendedError) Error() string {
	email := e.SupportEmail
	if email == "" {
		email = DefaultSupportEmail
	}
	return "Conta suspensa. Fale com o suporte pelo e-mail " + email
}

// ValidationError indica entrada inválida do usuário; vira HTTP 400 com o campo.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

func invalid(field, msg string) error { return &ValidationError{Field: field, Message: msg} }

// PublishNotAllowedError indica que o usuário não pode criar anúncios nem mantê-los no ar
// (situação "outro"); vira HTTP 403 com a mensagem.
type PublishNotAllowedError struct{ Message string }

func (e *PublishNotAllowedError) Error() string { return e.Message }
