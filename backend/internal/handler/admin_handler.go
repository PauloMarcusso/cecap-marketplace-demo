package handler

import (
	"context"
	"net/http"
	"strconv"

	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// AdminHandler atende as rotas do painel do admin que não são de anúncios.
type AdminHandler struct{ svc *service.AdminService }

func NewAdminHandler(svc *service.AdminService) *AdminHandler { return &AdminHandler{svc: svc} }

// History lista o histórico de ações do admin. Só leitura: não há rota para apagar nem
// editar registros.
func (h *AdminHandler) History(c *gin.Context) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		page = 1
	}
	res, err := h.svc.History(c.Request.Context(), service.HistoryQuery{
		AdminID: c.Query("admin_id"), Action: c.Query("action"),
		From: c.Query("from"), To: c.Query("to"), Page: page,
	})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Overview devolve os números atuais da visão geral do painel.
func (h *AdminHandler) Overview(c *gin.Context) {
	res, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// SuspendUser suspende a conta :id com motivo obrigatório (rota /admin).
func (h *AdminHandler) SuspendUser(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bindJSON(c, &in) {
		return
	}
	if err := h.svc.SuspendUser(c.Request.Context(), currentUser(c), id, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ReactivateUser reativa a conta :id; o corpo {"reason": "..."} é opcional.
func (h *AdminHandler) ReactivateUser(c *gin.Context) {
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
	if err := h.svc.ReactivateUser(c.Request.Context(), currentUser(c), id, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListUsers lista as contas da aba Usuários (busca, bairro, situação e página). Nunca
// mostra telefone nem WhatsApp.
func (h *AdminHandler) ListUsers(c *gin.Context) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		page = 1
	}
	res, err := h.svc.ListUsers(c.Request.Context(), service.AdminUserQuery{
		Q: c.Query("q"), NeighborhoodID: c.Query("neighborhood_id"), Status: c.Query("status"), Page: page,
	})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// UserDetail devolve o detalhe da conta :id para o admin. Nunca mostra telefone nem WhatsApp.
func (h *AdminHandler) UserDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	res, err := h.svc.UserDetail(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// PromoteUser dá a permissão de admin à conta :id; o corpo {"reason": "..."} é opcional.
func (h *AdminHandler) PromoteUser(c *gin.Context) {
	h.userAction(c, h.svc.PromoteUser)
}

// DemoteUser tira a permissão de admin da conta :id; o corpo {"reason": "..."} é opcional.
func (h *AdminHandler) DemoteUser(c *gin.Context) {
	h.userAction(c, h.svc.DemoteUser)
}

// userAction lê :id e a nota opcional e chama a ação do admin sobre a conta.
func (h *AdminHandler) userAction(c *gin.Context, act func(ctx context.Context, adminID, userID uuid.UUID, reason string) error) {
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
	if err := act(c.Request.Context(), currentUser(c), id, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListNeighborhoods lista os bairros com os números de cada um; ?q= busca por nome,
// cidade ou UF.
func (h *AdminHandler) ListNeighborhoods(c *gin.Context) {
	res, err := h.svc.ListNeighborhoods(c.Request.Context(), c.Query("q"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": res})
}

// NeighborhoodBorders lista os vizinhos do bairro :id.
func (h *AdminHandler) NeighborhoodBorders(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	res, err := h.svc.NeighborhoodBorders(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": res})
}

// AddBorder grava a fronteira entre o bairro :id e {"neighbor_id"}; "reason" é opcional.
func (h *AdminHandler) AddBorder(c *gin.Context) { h.borderAction(c, h.svc.AddBorder) }

// RemoveBorder apaga a fronteira entre o bairro :id e {"neighbor_id"}; "reason" é opcional.
func (h *AdminHandler) RemoveBorder(c *gin.Context) { h.borderAction(c, h.svc.RemoveBorder) }

func (h *AdminHandler) borderAction(c *gin.Context, act func(ctx context.Context, adminID, hoodID, otherID uuid.UUID, reason string) error) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		NeighborID string `json:"neighbor_id"`
		Reason     string `json:"reason"`
	}
	if !bindJSON(c, &in) {
		return
	}
	other, err := uuid.Parse(in.NeighborID)
	if err != nil {
		writeServiceError(c, &service.ValidationError{Field: "neighbor_id", Message: "bairro inválido"})
		return
	}
	if err := act(c.Request.Context(), currentUser(c), id, other, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// MergePreview mostra os números de juntar o bairro ?from_id= no bairro :id (que fica).
func (h *AdminHandler) MergePreview(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	from, err := uuid.Parse(c.Query("from_id"))
	if err != nil {
		writeServiceError(c, &service.ValidationError{Field: "from_id", Message: "bairro inválido"})
		return
	}
	res, err := h.svc.MergePreview(c.Request.Context(), id, from)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// MergeNeighborhoods junta o bairro {"from_id"} no bairro :id (que fica); "reason" é
// opcional. Devolve os números do que foi movido.
func (h *AdminHandler) MergeNeighborhoods(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		FromID string `json:"from_id"`
		Reason string `json:"reason"`
	}
	if !bindJSON(c, &in) {
		return
	}
	from, err := uuid.Parse(in.FromID)
	if err != nil {
		writeServiceError(c, &service.ValidationError{Field: "from_id", Message: "bairro inválido"})
		return
	}
	res, err := h.svc.MergeNeighborhoods(c.Request.Context(), currentUser(c), id, from, in.Reason)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
