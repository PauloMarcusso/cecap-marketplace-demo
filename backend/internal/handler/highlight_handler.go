package handler

import (
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HighlightHandler atende o pedido de destaque de quem tem conta (RequireAuth, sempre os
// destaques da própria conta: de outra conta é 404).
type HighlightHandler struct {
	svc *service.HighlightService
	// submit conta os envios para aprovação por usuário.
	submit *ratelimit.Limiter
}

func NewHighlightHandler(svc *service.HighlightService, submit *ratelimit.Limiter) *HighlightHandler {
	return &HighlightHandler{svc: svc, submit: submit}
}

// Public é a página pública do destaque: sem login, sem limite (leitura), só do aprovado no
// período e de conta não suspensa; nos outros casos, 404.
func (h *HighlightHandler) Public(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, "não encontrado") // não é um destaque que existe
		return
	}
	hl, err := h.svc.Public(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

// Carousel devolve os banners da home: para quem tem conta, os do bairro e dos vizinhos; para
// os outros, até 5 entre todos. OptionalAuth; a resposta nunca é guardada em cache.
func (h *HighlightHandler) Carousel(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	items, err := h.svc.Carousel(c.Request.Context(), viewer(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *HighlightHandler) Create(c *gin.Context) {
	var in service.HighlightInput
	if !bindJSON(c, &in) {
		return
	}
	hl, err := h.svc.Create(c.Request.Context(), currentUser(c), in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, hl)
}

func (h *HighlightHandler) Mine(c *gin.Context) {
	items, err := h.svc.Mine(c.Request.Context(), currentUser(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *HighlightHandler) Get(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	hl, err := h.svc.Get(c.Request.Context(), currentUser(c), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

func (h *HighlightHandler) Update(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in service.HighlightInput
	if !bindJSON(c, &in) {
		return
	}
	// Editar um aprovado reenvia a versão para aprovação: gasta a mesma cota do envio, com a
	// vaga devolvida nas recusas que vêm antes de gravar. Rascunho, recusado e pendente não.
	release := func() {}
	if cur, err := h.svc.Get(c.Request.Context(), currentUser(c), id); err == nil && cur.Status == domain.HighlightApproved {
		rel, ok, retry := h.submit.Reserve(currentUser(c).String())
		if !ok {
			middleware.TooManyRequests(c, retry)
			return
		}
		release = rel
	}
	hl, err := h.svc.Update(c.Request.Context(), currentUser(c), id, in)
	if err != nil {
		if refusedBeforeSaving(err) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

// refusedBeforeSaving diz se o erro é uma recusa que vem antes de gravar o envio.
func refusedBeforeSaving(err error) bool {
	var verr *service.ValidationError
	var perr *service.PublishNotAllowedError
	return errors.As(err, &verr) || errors.As(err, &perr) || errors.Is(err, repository.ErrNotFound) ||
		errors.Is(err, service.ErrHighlightSent) || errors.Is(err, service.ErrHighlightNoSend) ||
		errors.Is(err, service.ErrHighlightFinal)
}

// Submit envia o destaque para aprovação. Só o envio feito gasta a cota: a vaga é reservada
// antes (uma rajada em paralelo não passa do limite) e devolvida nas recusas que vêm antes
// de gravar (cadastro incompleto, sem aceite, formulário incompleto, estado, 404).
func (h *HighlightHandler) Submit(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		AcceptRules bool `json:"accept_rules"`
	}
	if !bindOptionalJSON(c, &body) {
		return
	}
	release, ok, retry := h.submit.Reserve(currentUser(c).String())
	if !ok {
		middleware.TooManyRequests(c, retry)
		return
	}
	hl, err := h.svc.Submit(c.Request.Context(), currentUser(c), id, body.AcceptRules)
	if err != nil {
		if refusedBeforeSaving(err) {
			release()
		}
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

func (h *HighlightHandler) End(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	hl, err := h.svc.End(c.Request.Context(), currentUser(c), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

func (h *HighlightHandler) Delete(c *gin.Context) {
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

// uploads lê o multipart do campo field (como as fotos dos anúncios). Já responde 400 e
// devolve false se o envio é inválido; close libera os arquivos abertos.
func uploads(c *gin.Context, field string) (list []service.PhotoUpload, closeAll func(), ok bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPhotos*service.MaxPhotoBytes+1<<20)
	form, err := c.MultipartForm()
	if err != nil {
		writeError(c, http.StatusBadRequest, "envio de fotos inválido (máximo 2 MB por foto)")
		return nil, nil, false
	}
	var files []multipart.File
	closeAll = func() {
		for _, f := range files {
			_ = f.Close()
		}
		_ = form.RemoveAll()
	}
	for _, fh := range form.File[field] {
		f, err := fh.Open()
		if err != nil {
			closeAll()
			writeError(c, http.StatusBadRequest, "envio de fotos inválido (máximo 2 MB por foto)")
			return nil, nil, false
		}
		files = append(files, f)
		list = append(list, service.PhotoUpload{Body: f, Size: fh.Size})
	}
	return list, closeAll, true
}

// SetBanner recebe multipart com uma foto no campo `photo`: a foto de fundo do banner.
func (h *HighlightHandler) SetBanner(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	list, closeAll, ok := uploads(c, "photo")
	if !ok {
		return
	}
	defer closeAll()
	if len(list) != 1 {
		writeServiceError(c, &service.ValidationError{Field: "photo", Message: "envie uma foto"})
		return
	}
	hl, err := h.svc.SetBanner(c.Request.Context(), currentUser(c), id, list[0])
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

// AddPhotos recebe multipart com o campo repetível `photos` (cartaz e fotos da página).
func (h *HighlightHandler) AddPhotos(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	list, closeAll, ok := uploads(c, "photos")
	if !ok {
		return
	}
	defer closeAll()
	hl, err := h.svc.AddPhotos(c.Request.Context(), currentUser(c), id, list)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}

// RemovePhoto tira a foto :n da página; ?url= é a URL que o app espera nessa posição.
func (h *HighlightHandler) RemovePhoto(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	n, err := strconv.Atoi(c.Param("n"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "índice de foto inválido")
		return
	}
	hl, err := h.svc.RemovePhoto(c.Request.Context(), currentUser(c), id, n, c.Query("url"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, hl)
}
