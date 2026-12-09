package middleware

import (
	"net/http"
	"time"

	"example.com/cecap-marketplace/internal/ratelimit"
	"github.com/gin-gonic/gin"
)

// RateLimitByIP conta cada requisição pelo IP do cliente e responde 429 ao passar do
// limite. O IP vem de c.ClientIP: X-Forwarded-For só vale vindo de proxy confiável
// (engine.SetTrustedProxies); sem proxies configurados, é o IP da conexão.
func RateLimitByIP(l *ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retry := l.Allow(c.ClientIP()); !ok {
			TooManyRequests(c, retry)
			return
		}
		c.Next()
	}
}

// TooManyRequests é a única resposta de excesso de tentativas: 429, a mensagem com os
// minutos e o cabeçalho Retry-After em segundos.
func TooManyRequests(c *gin.Context, retry time.Duration) {
	c.Header("Retry-After", ratelimit.RetryAfterSeconds(retry))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": ratelimit.Message(retry)})
}
