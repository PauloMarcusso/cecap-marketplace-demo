package handler

import (
	"net/http"
	"time"

	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
)

// Painel do admin (RequireAdmin): a fila de destaques, aprovar, recusar e tirar do ar, e o
// aviso de preço. A leitura do aviso é pública (o formulário a mostra).

// AdminQueue lista a fila (sem status ou status=pending) ou os aprovados (status=approved).
func (h *HighlightHandler) AdminQueue(c *gin.Context) {
	var items []service.AdminHighlight
	var err error
	switch c.Query("status") {
	case "", "pending":
		items, err = h.svc.AdminQueue(c.Request.Context())
	case "approved":
		items, err = h.svc.AdminLive(c.Request.Context())
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Situação inválida: use pending ou approved", "field": "status"})
		return
	}
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *HighlightHandler) AdminGet(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	hl, err := h.svc.AdminGet(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

// highlightSeenBody traz o updated_at da versão que o painel mostrou (aprovar e recusar só
// valem para ela); recusar traz também o motivo.
type highlightSeenBody struct {
	UpdatedAt time.Time `json:"updated_at"`
	Reason    string    `json:"reason"`
}

func (h *HighlightHandler) Approve(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body highlightSeenBody
	if !bindOptionalJSON(c, &body) {
		return
	}
	hl, err := h.svc.Approve(c.Request.Context(), currentUser(c), id, body.UpdatedAt)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

type highlightReasonBody struct {
	Reason string `json:"reason"`
}

func (h *HighlightHandler) Reject(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body highlightSeenBody
	if !bindOptionalJSON(c, &body) {
		return
	}
	hl, err := h.svc.Reject(c.Request.Context(), currentUser(c), id, body.UpdatedAt, body.Reason)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

func (h *HighlightHandler) Remove(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body highlightReasonBody
	if !bindOptionalJSON(c, &body) {
		return
	}
	hl, err := h.svc.Remove(c.Request.Context(), currentUser(c), id, body.Reason)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

func (h *HighlightHandler) PriceNotice(c *gin.Context) {
	n, err := h.svc.PriceNotice(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}

func (h *HighlightHandler) SetPriceNotice(c *gin.Context) {
	var in service.PriceNoticeInput
	if !bindJSON(c, &in) {
		return
	}
	n, err := h.svc.SetPriceNotice(c.Request.Context(), currentUser(c), in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}
