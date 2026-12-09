package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/ratelimit"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimitByIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)
	l := ratelimit.New(2, time.Hour)
	l.Now = func() time.Time { return now }
	r := gin.New()
	require.NoError(t, r.SetTrustedProxies(nil))
	reached := 0
	r.POST("/x", middleware.RateLimitByIP(l), func(c *gin.Context) { reached++; c.Status(http.StatusNoContent) })
	call := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/x", nil)
		req.RemoteAddr = ip + ":1234"
		req.Header.Set("X-Forwarded-For", "203.0.113.9") // sem proxy confiável, ignorado
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	assert.Equal(t, http.StatusNoContent, call("198.51.100.1").Code)
	now = now.Add(30 * time.Minute)
	assert.Equal(t, http.StatusNoContent, call("198.51.100.1").Code)

	rec := call("198.51.100.1")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "1800", rec.Header().Get("Retry-After"))
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, map[string]string{"error": "Muitas tentativas. Tente de novo em 30 minutos."}, body)
	assert.Equal(t, 2, reached, "a recusa não chega ao handler")

	assert.Equal(t, http.StatusNoContent, call("198.51.100.2").Code, "outro IP")
}
