package handler

import (
	"errors"
	"net/http"

	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
)

// AuthLimits são os limites que dependem do corpo ou da conta, por isso ficam no handler
// (os por IP são middleware no router).
type AuthLimits struct {
	// LoginFailures conta falhas de login por e-mail; o login certo zera. As senhas atuais
	// erradas da troca logada e as senhas erradas de apagar a conta contam no mesmo
	// contador, pelo e-mail da conta.
	LoginFailures *ratelimit.Limiter
	// ForgotPassword conta pedidos por e-mail, exista a conta ou não.
	ForgotPassword *ratelimit.Limiter
	// ResendConfirmation conta pedidos por conta: a conta tem um e-mail só.
	ResendConfirmation *ratelimit.Limiter
	// EmailChange conta os pedidos de troca de e-mail feitos, por conta.
	EmailChange *ratelimit.Limiter
}

type AuthHandler struct {
	auth   *service.AuthService
	limits AuthLimits
}

func NewAuthHandler(auth *service.AuthService, limits AuthLimits) *AuthHandler {
	return &AuthHandler{auth: auth, limits: limits}
}

// emailKey é a chave dos limites por e-mail: a mesma normalização da conta no service.
func emailKey(e string) string { return service.NormalizeEmail(e) }

// POST /auth/register
func (h *AuthHandler) Register(c *gin.Context) {
	var in service.RegisterInput
	if !bindJSON(c, &in) {
		return
	}
	tokens, err := h.auth.Register(c.Request.Context(), in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, tokens)
}

// POST /auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !bindJSON(c, &body) {
		return
	}
	// Cada tentativa reserva sua vaga (Allow conta) antes de checar a senha, para uma
	// rajada simultânea não testar mais senhas que o limite; o login certo zera. Erros
	// que não são de credencial (raros: banco fora) também ficam contados, por
	// simplicidade. E-mail com e sem conta conta igual, para o limite não revelar quem
	// tem cadastro.
	key := emailKey(body.Email)
	if ok, retry := h.limits.LoginFailures.Allow(key); !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	tokens, err := h.auth.Login(c.Request.Context(), body.Email, body.Password)
	var suspended *service.AccountSuspendedError
	if errors.As(err, &suspended) {
		// A recusa por suspensão só vem depois da senha certa: é um login correto, não uma
		// falha, e a pessoa precisa ver a mensagem de suporte em vez de um 429.
		h.limits.LoginFailures.Reset(key)
	}
	if err != nil {
		writeServiceError(c, err)
		return
	}
	h.limits.LoginFailures.Reset(key)
	c.JSON(http.StatusOK, tokens)
}

// POST /auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !bindJSON(c, &body) {
		return
	}
	tokens, err := h.auth.Refresh(c.Request.Context(), body.RefreshToken)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, tokens)
}

// GET /me
func (h *AuthHandler) Me(c *gin.Context) {
	id, _ := middleware.UserID(c)
	u, err := h.auth.Me(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// PATCH /me
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	var in service.ProfileInput // só os campos editáveis: o resto do JSON é ignorado
	if !bindJSON(c, &in) {
		return
	}
	p, err := h.auth.UpdateProfile(c.Request.Context(), currentUser(c), in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// POST /me/password
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		Password        string `json:"password"`
	}
	if !bindJSON(c, &body) {
		return
	}
	// A senha atual errada conta no mesmo limite das falhas de login da conta (pelo e-mail
	// dela), para quem tem um token roubado não somar as tentativas das duas rotas. Como no
	// login, cada tentativa reserva a vaga antes de conferir a senha; as outras recusas
	// (senha nova fora da regra, erro interno) devolvem a vaga, e a troca certa zera.
	ctx := c.Request.Context()
	me, err := h.auth.Me(ctx, currentUser(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	key := emailKey(me.Email)
	release, ok, retry := h.limits.LoginFailures.Reserve(key)
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	tokens, err := h.auth.ChangePassword(ctx, currentUser(c), body.CurrentPassword, body.Password)
	if err != nil {
		if !errors.Is(err, service.ErrWrongCurrentPassword) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	h.limits.LoginFailures.Reset(key)
	c.JSON(http.StatusOK, tokens)
}

// POST /me/cep
// Troca o CEP (e o bairro) de quem está logado; corpo em service.ChangeCEPInput. Como na
// troca de senha, a senha atual errada conta no mesmo limite das falhas de login da conta
// (pelo e-mail dela), com a vaga reservada antes de conferir; as outras recusas (CEP,
// prazo, escolha dos anúncios, erro interno) devolvem a vaga, e a troca feita zera.
func (h *AuthHandler) ChangeCEP(c *gin.Context) {
	var in service.ChangeCEPInput
	if !bindJSON(c, &in) {
		return
	}
	ctx := c.Request.Context()
	me, err := h.auth.Me(ctx, currentUser(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	key := emailKey(me.Email)
	release, ok, retry := h.limits.LoginFailures.Reserve(key)
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	profile, err := h.auth.ChangeCEP(ctx, currentUser(c), in)
	if err != nil {
		if !errors.Is(err, service.ErrWrongCurrentPassword) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	h.limits.LoginFailures.Reset(key)
	c.JSON(http.StatusOK, profile)
}

// POST /me/email
// Pede a troca do e-mail de quem está logado: {new_email, current_password} → 204, com o
// link no e-mail novo e um aviso no antigo. A senha errada conta no mesmo limite das falhas
// de login da conta, com a vaga reservada antes de conferir, como no /me/cep. O envio de
// e-mails tem cota própria por conta, como o reenvio da confirmação: só o pedido feito
// gasta; as recusas (e-mail inválido, igual, em uso, intervalo de 1 min) devolvem as vagas.
func (h *AuthHandler) RequestEmailChange(c *gin.Context) {
	var in struct {
		NewEmail        string `json:"new_email"`
		CurrentPassword string `json:"current_password"`
	}
	if !bindJSON(c, &in) {
		return
	}
	ctx := c.Request.Context()
	me, err := h.auth.Me(ctx, currentUser(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	key := emailKey(me.Email)
	releaseFail, ok, retry := h.limits.LoginFailures.Reserve(key)
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	releaseSend, ok, retry := h.limits.EmailChange.Reserve(currentUser(c).String())
	if !ok {
		releaseFail()
		middleware.TooManyRequests(c, retry)
		return
	}
	if err := h.auth.RequestEmailChange(ctx, currentUser(c), in.NewEmail, in.CurrentPassword); err != nil {
		if !errors.Is(err, service.ErrWrongCurrentPassword) {
			releaseFail()
		}
		releaseSend()
		writeEmailChangeError(c, err)
		return
	}
	h.limits.LoginFailures.Reset(key)
	c.Status(http.StatusNoContent)
}

// writeEmailChangeError é o writeServiceError da troca de e-mail, com o 409 de e-mail em uso
// no campo email (o do cadastro segue sem campo).
func writeEmailChangeError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrEmailTaken) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": err.Error(), "field": "email"})
		return
	}
	writeServiceError(c, err)
}

// POST /auth/confirm-email-change
// Pública, como a confirmação de e-mail: o token é a prova. {token} → 204.
func (h *AuthHandler) ConfirmEmailChange(c *gin.Context) {
	var body struct {
		Token string `json:"token"`
	}
	if !bindJSON(c, &body) {
		return
	}
	if err := h.auth.ConfirmEmailChange(c.Request.Context(), body.Token); err != nil {
		writeEmailChangeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// POST /auth/delete-account
// Pública, com o e-mail no corpo, porque a conta suspensa não consegue token: serve ao app
// logado (que manda o e-mail da própria conta) e à pessoa suspensa. A senha errada conta
// no mesmo limite do login (por e-mail, exista a conta ou não); como no login, a vaga é
// reservada antes de conferir. Confirmação errada, último admin e erro interno devolvem a
// vaga (não foi um palpite de senha), e a exclusão feita zera.
func (h *AuthHandler) DeleteAccount(c *gin.Context) {
	var body struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
	}
	if !bindJSON(c, &body) {
		return
	}
	key := emailKey(body.Email)
	release, ok, retry := h.limits.LoginFailures.Reserve(key)
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	err := h.auth.DeleteAccount(c.Request.Context(), body.Email, body.Password, body.Confirmation)
	if err != nil {
		if !errors.Is(err, service.ErrInvalidCredentials) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	h.limits.LoginFailures.Reset(key)
	c.Status(http.StatusNoContent)
}

// POST /auth/confirm-email
func (h *AuthHandler) ConfirmEmail(c *gin.Context) {
	var body struct {
		Token string `json:"token"`
	}
	if !bindJSON(c, &body) {
		return
	}
	if err := h.auth.ConfirmEmail(c.Request.Context(), body.Token); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// POST /auth/resend-confirmation
func (h *AuthHandler) ResendConfirmation(c *gin.Context) {
	// Só gasta a cota o reenvio feito: a vaga é reservada antes e devolvida nas recusas do
	// service, que vêm antes de criar o link (intervalo de 1 min, e-mail já confirmado).
	release, ok, retry := h.limits.ResendConfirmation.Reserve(currentUser(c).String())
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	if err := h.auth.ResendConfirmation(c.Request.Context(), currentUser(c)); err != nil {
		if errors.Is(err, service.ErrResendTooSoon) || errors.Is(err, service.ErrEmailAlreadyConfirmed) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// resetRequested é a resposta do pedido de redefinição, a mesma exista ou não a conta.
const resetRequested = "Se este e-mail estiver cadastrado, você vai receber um link para redefinir a senha."

// POST /auth/forgot-password
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var body struct {
		Email string `json:"email"`
	}
	if !bindJSON(c, &body) {
		return
	}
	// Antes do service: a recusa não manda e-mail e não depende de a conta existir.
	if ok, retry := h.limits.ForgotPassword.Allow(emailKey(body.Email)); !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	if err := h.auth.RequestPasswordReset(c.Request.Context(), body.Email); err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"message": resetRequested})
}

// POST /auth/reset-password
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !bindJSON(c, &body) {
		return
	}
	if err := h.auth.ResetPassword(c.Request.Context(), body.Token, body.Password); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// AdminResendConfirmation reenvia a confirmação de e-mail da conta :id a pedido do admin
// (rota /admin); o corpo {"reason": "..."} é uma nota opcional para o histórico. Não usa o
// limite por e-mail da pessoa: o intervalo mínimo entre links (429) basta contra repetição.
func (h *AuthHandler) AdminResendConfirmation(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bindOptionalJSON(c, &in) {
		return
	}
	if err := h.auth.AdminResendConfirmation(c.Request.Context(), currentUser(c), id, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// AdminChangeNeighborhood corrige o bairro da conta :id por CEP, a pedido do admin (rota
// /admin); corpo {"cep": "...", "reason": "..."}, com a nota opcional. Sem senha, sem prazo
// e sem mover anúncios. 204 em caso de sucesso.
func (h *AuthHandler) AdminChangeNeighborhood(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		CEP    string `json:"cep"`
		Reason string `json:"reason"`
	}
	if !bindJSON(c, &in) {
		return
	}
	if err := h.auth.AdminChangeNeighborhood(c.Request.Context(), currentUser(c), id, in.CEP, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
