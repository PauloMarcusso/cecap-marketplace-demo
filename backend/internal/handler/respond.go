package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// writeError responde {"error": msg} e interrompe a cadeia de handlers.
func writeError(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// bindJSON lê o corpo (até 1 MB) em dst. Em caso de erro já responde 400 e retorna false.
func bindJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(dst); err != nil {
		writeError(c, http.StatusBadRequest, "JSON inválido")
		return false
	}
	return true
}

// bindOptionalJSON é o bindJSON para corpo opcional: corpo vazio (inclusive em chunked,
// sem Content-Length) deixa dst como está.
func bindOptionalJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := json.NewDecoder(c.Request.Body).Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, "JSON inválido")
		return false
	}
	return true
}

// writeServiceError traduz erros de negócio em status HTTP. Erros desconhecidos
// viram 500 e são logados — a mensagem interna nunca vai para o cliente.
func writeServiceError(c *gin.Context, err error) {
	var verr *service.ValidationError
	var perr *service.PublishNotAllowedError
	var serr *service.AccountSuspendedError
	var cerr *service.NeighborhoodCooldownError
	var slot *service.HighlightSlotError
	switch {
	case errors.As(err, &slot):
		writeError(c, http.StatusConflict, slot.Error())
	case errors.As(err, &cerr):
		// 409, não 429: não é limite de requisições, e a data em que libera vai no corpo.
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": cerr.Error(), "available_at": cerr.Until})
	case errors.As(err, &verr):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": verr.Message, "field": verr.Field})
	case errors.As(err, &perr):
		writeError(c, http.StatusForbidden, perr.Message)
	case errors.As(err, &serr):
		middleware.AccountSuspended(c, serr)
	case errors.Is(err, service.ErrInvalidLink), errors.Is(err, service.ErrInvalidResetLink):
		writeError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrResendTooSoon):
		// Teto da espera: o intervalo inteiro entre reenvios (o service não diz quanto falta).
		c.Header("Retry-After", strconv.Itoa(int(service.ConfirmResendDelay.Seconds())))
		writeError(c, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, service.ErrEmailTaken), errors.Is(err, service.ErrEmailAlreadyConfirmed),
		errors.Is(err, service.ErrPhotosChanged), errors.Is(err, repository.ErrStatusChanged),
		errors.Is(err, service.ErrAlreadyReported), errors.Is(err, service.ErrAlreadySuspended),
		errors.Is(err, service.ErrNotSuspended), errors.Is(err, service.ErrAlreadyAdmin),
		errors.Is(err, service.ErrNotAdmin), errors.Is(err, service.ErrLastAdmin),
		errors.Is(err, service.ErrPromoteSuspended), errors.Is(err, service.ErrLastAdminDelete), errors.Is(err, service.ErrBorderExists),
		errors.Is(err, service.ErrHighlightFinal), errors.Is(err, service.ErrHighlightLive), errors.Is(err, service.ErrHighlightSent),
		errors.Is(err, service.ErrHighlightNoSend), errors.Is(err, service.ErrHighlightLiveEdit), errors.Is(err, service.ErrHighlightRevision),
		errors.Is(err, service.ErrHighlightNotPending), errors.Is(err, service.ErrHighlightNotLive),
		errors.Is(err, service.ErrHighlightExpired), errors.Is(err, service.ErrHighlightChanged):
		writeError(c, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidCredentials), errors.Is(err, service.ErrInvalidToken):
		writeError(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrForbidden), errors.Is(err, service.ErrReportNeedsConfirmedEmail),
		errors.Is(err, service.ErrReportOwnListing), errors.Is(err, service.ErrSuspendSelf),
		errors.Is(err, service.ErrSuspendAdmin), errors.Is(err, service.ErrDemoteSelf):
		writeError(c, http.StatusForbidden, err.Error())
	case errors.Is(err, service.ErrNoOpenReports):
		writeError(c, http.StatusNotFound, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "não encontrado")
	case errors.Is(err, service.ErrStorageUnavailable), errors.Is(err, service.ErrCEPUnavailable),
		errors.Is(err, service.ErrConfirmationSendFailed):
		writeError(c, http.StatusServiceUnavailable, err.Error())
	default:
		log.Printf("erro interno: %v", err)
		writeError(c, http.StatusInternalServerError, "erro interno")
	}
}

// paramID lê :id da rota; responde 400 e retorna false se não for UUID.
func paramID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "id inválido")
		return uuid.Nil, false
	}
	return id, true
}

// currentUser é o usuário autenticado (rotas atrás de RequireAuth).
func currentUser(c *gin.Context) uuid.UUID {
	id, _ := middleware.UserID(c)
	return id
}

// viewer é o usuário, se houver (rotas atrás de OptionalAuth).
func viewer(c *gin.Context) *uuid.UUID {
	if id, ok := middleware.UserID(c); ok {
		return &id
	}
	return nil
}
