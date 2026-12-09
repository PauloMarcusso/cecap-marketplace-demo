package handler

import (
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
)

type ListingHandler struct {
	svc *service.ListingService
	// create conta os anúncios criados por usuário (só editar/renovar/fotos ficam de fora).
	create *ratelimit.Limiter
}

func NewListingHandler(svc *service.ListingService, create *ratelimit.Limiter) *ListingHandler {
	return &ListingHandler{svc: svc, create: create}
}

func (h *ListingHandler) Feed(c *gin.Context) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		page = 1
	}
	res, err := h.svc.FeedFiltered(c.Request.Context(), service.FeedScope(c.Query("scope")),
		domain.ListingCategory(c.Query("category")), domain.ListingPurpose(c.Query("purpose")),
		domain.PropertyType(c.Query("property_type")), c.Query("q"), page, viewer(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *ListingHandler) Get(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	l, err := h.svc.Get(c.Request.Context(), id, viewer(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

func (h *ListingHandler) Create(c *gin.Context) {
	var in service.ListingInput
	if !bindJSON(c, &in) {
		return
	}
	// Só o anúncio criado gasta a cota: a vaga é reservada antes (uma rajada em paralelo não
	// passa do limite) e devolvida só nas recusas que vêm antes de gravar (validação,
	// cadastro incompleto). Outro erro pode ter vindo depois do INSERT e continua contado.
	release, ok, retry := h.create.Reserve(currentUser(c).String())
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	l, err := h.svc.Create(c.Request.Context(), currentUser(c), in)
	if err != nil {
		var verr *service.ValidationError
		var perr *service.PublishNotAllowedError
		if errors.As(err, &verr) || errors.As(err, &perr) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, l)
}

func (h *ListingHandler) Mine(c *gin.Context) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		page = 1
	}
	res, err := h.svc.Mine(c.Request.Context(), currentUser(c), domain.ListingStatus(c.Query("status")), page)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *ListingHandler) Renew(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	l, err := h.svc.Renew(c.Request.Context(), currentUser(c), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

func (h *ListingHandler) SetStatus(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		Status domain.ListingStatus `json:"status"`
	}
	if !bindJSON(c, &body) {
		return
	}
	l, err := h.svc.SetStatus(c.Request.Context(), currentUser(c), id, body.Status)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// AddPhotos recebe multipart com o campo repetível `photos`.
func (h *ListingHandler) AddPhotos(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPhotos*service.MaxPhotoBytes+1<<20)
	form, err := c.MultipartForm()
	if err != nil {
		writeError(c, http.StatusBadRequest, "envio de fotos inválido (máximo 2 MB por foto)")
		return
	}
	defer func() { _ = form.RemoveAll() }()

	headers := form.File["photos"]
	uploads := make([]service.PhotoUpload, 0, len(headers))
	for _, fh := range headers {
		f, err := fh.Open()
		if err != nil {
			writeError(c, http.StatusBadRequest, "envio de fotos inválido (máximo 2 MB por foto)")
			return
		}
		defer func(f multipart.File) { _ = f.Close() }(f)
		uploads = append(uploads, service.PhotoUpload{Body: f, Size: fh.Size})
	}

	l, err := h.svc.AddPhotos(c.Request.Context(), currentUser(c), id, uploads)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// Update recebe o mesmo corpo da criação e troca todos os campos editáveis.
func (h *ListingHandler) Update(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in service.ListingInput
	if !bindJSON(c, &in) {
		return
	}
	l, err := h.svc.Update(c.Request.Context(), currentUser(c), id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// MoveToMyNeighborhood liga o anúncio :id ao bairro atual do dono. Sem corpo: o bairro é
// lido do banco, nunca do navegador.
func (h *ListingHandler) MoveToMyNeighborhood(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	l, err := h.svc.MoveToMyNeighborhood(c.Request.Context(), currentUser(c), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// RemovePhoto tira a foto :n (índice 0-based em photos) e devolve o anúncio. O
// parâmetro opcional ?url= é a URL que o app espera nessa posição; se não confere, 409.
func (h *ListingHandler) RemovePhoto(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	n, err := strconv.Atoi(c.Param("n"))
	if err != nil {
		n = -1 // índice que não é número: o serviço recusa como qualquer índice inválido
	}
	l, err := h.svc.RemovePhoto(c.Request.Context(), currentUser(c), id, n, c.Query("url"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// ReplacePhoto troca a foto :n (índice 0-based em photos) pelo arquivo do campo multipart
// `photo`, na mesma posição, e devolve o anúncio. ?url= confere a posição, como na remoção.
func (h *ListingHandler) ReplacePhoto(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	n, err := strconv.Atoi(c.Param("n"))
	if err != nil {
		n = -1
	}
	// Todo envio inválido aponta o campo da foto, para o app mostrar o erro junto dela.
	badPhoto := &service.ValidationError{Field: "photos", Message: "envie uma foto (JPEG, PNG ou WebP de até 2 MB)"}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPhotoBytes+1<<20)
	form, err := c.MultipartForm()
	if err != nil {
		writeServiceError(c, badPhoto)
		return
	}
	defer func() { _ = form.RemoveAll() }()
	headers := form.File["photo"]
	if len(headers) != 1 {
		writeServiceError(c, badPhoto)
		return
	}
	f, err := headers[0].Open()
	if err != nil {
		writeServiceError(c, badPhoto)
		return
	}
	defer func() { _ = f.Close() }()

	l, err := h.svc.ReplacePhoto(c.Request.Context(), currentUser(c), id, n, c.Query("url"),
		service.PhotoUpload{Body: f, Size: headers[0].Size})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

func (h *ListingHandler) Delete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), currentUser(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// AdminList lista anúncios em qualquer situação para o painel do admin (rota /admin). O
// contato segue a regra de visibilidade, com o admin como quem vê.
func (h *ListingHandler) AdminList(c *gin.Context) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		page = 1
	}
	res, err := h.svc.AdminList(c.Request.Context(), currentUser(c), service.AdminListingQuery{
		Status: c.Query("status"), Category: c.Query("category"),
		NeighborhoodID: c.Query("neighborhood_id"), UserID: c.Query("user_id"),
		Q: c.Query("q"), Page: page,
	})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// AdminRemove apaga o anúncio de qualquer usuário e registra no histórico quem removeu
// (rota /admin, protegida por RequireAdmin).
func (h *ListingHandler) AdminRemove(c *gin.Context) {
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
	if err := h.svc.AdminRemove(c.Request.Context(), currentUser(c), id, in.Reason); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
