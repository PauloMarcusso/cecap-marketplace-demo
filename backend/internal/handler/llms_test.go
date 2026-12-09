package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestLLMs_AppURLComBarraFinalNaoGeraBarraDupla(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSEOHandler(nil, "https://app.exemplo.com.br/", nil)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/llms.txt", nil)
	h.LLMs(c)
	body := rec.Body.String()
	assert.Contains(t, body, "](https://app.exemplo.com.br/)")
	assert.Contains(t, body, "](https://app.exemplo.com.br/sitemap.xml)")
	assert.NotContains(t, strings.ReplaceAll(body, "://", ""), "//")
}
