package handler

import (
	"net/http"
	"strconv"

	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
)

// ReportHandler atende as denúncias: a de quem denuncia (RequireAuth) e a fila do admin
// (/admin, RequireAdmin).
type ReportHandler struct{ svc *service.ReportService }

func NewReportHandler(svc *service.ReportService) *ReportHandler { return &ReportHandler{svc: svc} }

// Create denuncia o anúncio :id. 201 com a mensagem de agradecimento.
func (h *ReportHandler) Create(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in service.ReportInput
	if !bindJSON(c, &in) {
		return
	}
	if err := h.svc.Report(c.Request.Context(), currentUser(c), id, in); err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": service.ReportThanks})
}

// List devolve a fila de abertas (status vazio ou open) ou as resolvidas.
func (h *ReportHandler) List(c *gin.Context) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		page = 1
	}
	res, err := h.svc.List(c.Request.Context(), service.ReportQuery{Status: c.Query("status"), Page: page})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// OpenCount devolve quantas denúncias estão abertas (o número do menu "Admin").
func (h *ReportHandler) OpenCount(c *gin.Context) {
	n, err := h.svc.OpenCount(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"open": n})
}

// Archive arquiva as denúncias abertas do anúncio :id como improcedentes, com nota
// opcional. Corpo vazio vale como sem nota.
func (h *ReportHandler) Archive(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if !bindOptionalJSON(c, &in) {
		return
	}
	if err := h.svc.Archive(c.Request.Context(), currentUser(c), id, in.Note); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func pageQuery(c *gin.Context) int {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		return 1
	}
	return page
}

// Made devolve as denúncias que a pessoa logada fez.
func (h *ReportHandler) Made(c *gin.Context) {
	res, err := h.svc.Made(c.Request.Context(), currentUser(c), pageQuery(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Received devolve as denúncias procedentes sobre os anúncios da pessoa logada.
func (h *ReportHandler) Received(c *gin.Context) {
	res, err := h.svc.Received(c.Request.Context(), currentUser(c), pageQuery(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
