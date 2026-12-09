package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// TokenValidator valida o access token e confere, no banco, se a conta ainda pode agir
// (service.AuthService). CheckAccount devolve *service.AccountSuspendedError para conta
// suspensa (a suspensão vale na requisição seguinte, mesmo com um token emitido antes) e
// service.ErrInvalidToken para conta que não existe mais (apagada).
type TokenValidator interface {
	ValidateAccessToken(token string) (*service.Claims, error)
	CheckAccount(ctx context.Context, userID uuid.UUID) (domain.AccountState, error)
}

// Chave no contexto do Gin (c.Set / c.Get). O claim adm do token não vai para o contexto:
// a permissão de admin é sempre lida do banco (RequireAdmin).
const (
	keyUserID  = "auth.userID"
	keyIsAdmin = "auth.isAdmin"
)

// setUser guarda o usuário e o is_admin lido do banco nesta requisição (CheckAccount).
func setUser(c *gin.Context, claims *service.Claims, st domain.AccountState) {
	c.Set(keyUserID, claims.UserID)
	c.Set(keyIsAdmin, st.IsAdmin)
}

// UserID devolve o usuário autenticado, se houver.
func UserID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(keyUserID)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

func bearer(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}

// AccountSuspended é o único lugar que monta o 403 de conta suspensa: a mensagem de
// suporte (sem o motivo) e o code estável que o app usa para reconhecê-lo.
func AccountSuspended(c *gin.Context, err *service.AccountSuspendedError) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": err.Error(), "code": "account_suspended"})
}

// RequireAuth exige access token válido de conta que não está suspensa. A suspensão é
// lida do banco a cada requisição (uma consulta), como is_admin e a confirmação de
// e-mail: conta suspensa recebe 403 com a mensagem de suporte.
func RequireAuth(v TokenValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, err := v.ValidateAccessToken(bearer(c))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
			return
		}
		st, err := v.CheckAccount(c.Request.Context(), claims.UserID)
		if err != nil {
			if errors.Is(err, service.ErrInvalidToken) { // conta apagada
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
				return
			}
			var suspended *service.AccountSuspendedError
			if errors.As(err, &suspended) {
				AccountSuspended(c, suspended)
				return
			}
			log.Printf("erro interno: checagem da conta: %v", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		setUser(c, claims, st)
		c.Next()
	}
}

// OptionalAuth identifica o usuário se houver token válido, mas nunca bloqueia. O token
// de conta suspensa ou apagada vale como sem token (a pessoa vê o que um visitante vê).
func OptionalAuth(v TokenValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		if tok := bearer(c); tok != "" {
			if claims, err := v.ValidateAccessToken(tok); err == nil {
				st, err := v.CheckAccount(c.Request.Context(), claims.UserID)
				var suspended *service.AccountSuspendedError
				switch {
				case err == nil:
					setUser(c, claims, st)
				case !errors.As(err, &suspended) && !errors.Is(err, service.ErrInvalidToken): // suspensa ou apagada: visitante
					log.Printf("checagem da conta (rota pública, segue sem usuário): %v", err)
				}
			}
		}
		c.Next()
	}
}

// RequireAdmin deve vir depois de RequireAuth. Usa o is_admin que o RequireAuth acabou de
// ler do banco nesta requisição (sem nova consulta), nunca o do token: quem foi rebaixado
// perde o acesso na chamada seguinte, e quem foi promovido ganha.
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		v, ok := c.Get(keyIsAdmin)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
			return
		}
		if isAdmin, _ := v.(bool); !isAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "acesso restrito a administradores"})
			return
		}
		c.Next()
	}
}
