package router

import (
	"net/http"
	"time"

	"example.com/cecap-marketplace/internal/config"
	"example.com/cecap-marketplace/internal/handler"
	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
)

// Deps cresce a cada task; campos novos não quebram quem já monta o router.
type Deps struct {
	Auth     *service.AuthService
	Listings *service.ListingService
	// Admin é o histórico do admin e a visão geral (RequireAdmin usa o estado da conta do RequireAuth).
	Admin *service.AdminService
	// Reports são as denúncias: quem denuncia e a fila do admin.
	Reports *service.ReportService
	// Highlights é o pedido de destaque de quem tem conta; nil = sem as rotas /me/highlights.
	Highlights *service.HighlightService
	// AppURL é o endereço do app (APP_URL): os links da página de prévia /s/:id.
	AppURL string
	// RateLimits são os limites de tentativas da autenticação (config.Load).
	RateLimits config.RateLimits
	// TrustedProxies: só deles X-Forwarded-For dá o IP do cliente; vazio, nenhum.
	TrustedProxies []string
	// Now é o relógio dos limites; nil = time.Now.
	Now func() time.Time
}

func New(d Deps) *gin.Engine {
	mustPositiveLimits(d.RateLimits)
	r := gin.New()
	// Por padrão o Gin confia em todo proxy; nil faz valer só o IP da conexão. A lista
	// já foi validada no config.Load, então erro aqui é de programação.
	if err := r.SetTrustedProxies(d.TrustedProxies); err != nil {
		panic("proxies confiáveis inválidos: " + err.Error())
	}
	r.Use(gin.Logger(), gin.Recovery(), cors())

	r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	now := d.Now
	if now == nil {
		now = time.Now
	}
	limiter := func(limit int, window time.Duration) *ratelimit.Limiter {
		l := ratelimit.New(limit, window)
		l.Now = now
		return l
	}
	perIP := func(limit int, window time.Duration) gin.HandlerFunc {
		return middleware.RateLimitByIP(limiter(limit, window))
	}
	lim := d.RateLimits

	// Cada rota tem seus contadores, mesmo quando o limite configurado é o mesmo.
	authH := handler.NewAuthHandler(d.Auth, handler.AuthLimits{
		LoginFailures:      limiter(lim.LoginFailuresPerEmail, 15*time.Minute),
		ForgotPassword:     limiter(lim.EmailLinkPerEmail, time.Hour),
		ResendConfirmation: limiter(lim.EmailLinkPerEmail, time.Hour),
		EmailChange:        limiter(lim.EmailLinkPerEmail, time.Hour),
	})
	r.POST("/auth/register", perIP(lim.RegisterPerIP, time.Hour), authH.Register)
	r.POST("/auth/login", perIP(lim.LoginPerIP, time.Minute), authH.Login)
	r.POST("/auth/delete-account", perIP(lim.LoginPerIP, time.Minute), authH.DeleteAccount)
	r.POST("/auth/refresh", authH.Refresh)
	r.POST("/auth/confirm-email", perIP(lim.LinkUsePerIP, time.Minute), authH.ConfirmEmail)
	r.POST("/auth/confirm-email-change", perIP(lim.LinkUsePerIP, time.Minute), authH.ConfirmEmailChange)
	r.POST("/auth/forgot-password", perIP(lim.EmailLinkPerIP, time.Hour), authH.ForgotPassword)
	r.POST("/auth/reset-password", perIP(lim.LinkUsePerIP, time.Minute), authH.ResetPassword)

	listH := handler.NewListingHandler(d.Listings, limiter(lim.ListingCreatePerUser, time.Hour))

	// Públicas, mas identificam o usuário se houver token (contato do anúncio)
	public := r.Group("", middleware.OptionalAuth(d.Auth))
	public.GET("/listings", listH.Feed)
	public.GET("/listings/:id", listH.Get)
	// Prévia do link compartilhado (metas Open Graph); leitura pública, sem limite.
	shareH := handler.NewShareHandler(d.Listings, d.AppURL)
	r.GET("/s/:id", shareH.Get)
	r.HEAD("/s/:id", shareH.Get)
	// Mapa do site e robots.txt (precisam do APP_URL absoluto); leitura pública, sem limite.
	seoH := handler.NewSEOHandler(d.Listings, d.AppURL, now)
	r.GET("/sitemap.xml", seoH.Sitemap)
	r.HEAD("/sitemap.xml", seoH.Sitemap)
	r.GET("/robots.txt", seoH.Robots)
	r.HEAD("/robots.txt", seoH.Robots)
	// llms.txt: texto fixo para assistentes de IA; público, sem limite, nada do banco.
	r.GET("/llms.txt", seoH.LLMs)
	r.HEAD("/llms.txt", seoH.LLMs)

	// Rotas autenticadas (as próximas tasks adicionam aqui)
	authed := r.Group("", middleware.RequireAuth(d.Auth))
	authed.GET("/me", authH.Me)
	authed.PATCH("/me", authH.UpdateProfile)
	authed.POST("/me/password", authH.ChangePassword)
	authed.POST("/me/cep", authH.ChangeCEP)
	authed.POST("/me/email", authH.RequestEmailChange)
	authed.POST("/auth/resend-confirmation", perIP(lim.EmailLinkPerIP, time.Hour), authH.ResendConfirmation)
	authed.GET("/me/listings", listH.Mine)
	authed.POST("/listings", listH.Create)
	authed.PATCH("/listings/:id/renew", listH.Renew)
	authed.PATCH("/listings/:id/status", listH.SetStatus)
	authed.PATCH("/listings/:id", listH.Update)
	authed.POST("/listings/:id/move-to-my-neighborhood", listH.MoveToMyNeighborhood)
	authed.POST("/listings/:id/photos", listH.AddPhotos)
	authed.DELETE("/listings/:id/photos/:n", listH.RemovePhoto)
	authed.PUT("/listings/:id/photos/:n", listH.ReplacePhoto)
	authed.DELETE("/listings/:id", listH.Delete)
	reportH := handler.NewReportHandler(d.Reports)
	authed.POST("/listings/:id/reports", reportH.Create)
	authed.GET("/me/reports/made", reportH.Made)
	authed.GET("/me/reports/received", reportH.Received)

	// Pedido de destaque: sempre os da própria conta; só o envio para aprovação tem limite.
	var hlH *handler.HighlightHandler
	if d.Highlights != nil {
		hlH = handler.NewHighlightHandler(d.Highlights, limiter(lim.HighlightSubmitPerUser, time.Hour))
		// O aviso de preço do formulário: leitura pública, sem limite.
		r.GET("/highlights/price-notice", hlH.PriceNotice)
		// A página pública do destaque: sem OptionalAuth (a resposta não muda com o token) e
		// sem limite. Não é a prévia /s/:id dos anúncios.
		r.GET("/highlights/:id", hlH.Public)
		// O carrossel da home: OptionalAuth (o alcance muda com a conta), sem limite.
		public.GET("/highlights/carousel", hlH.Carousel)
		authed.GET("/me/highlights", hlH.Mine)
		authed.POST("/me/highlights", hlH.Create)
		authed.GET("/me/highlights/:id", hlH.Get)
		authed.PATCH("/me/highlights/:id", hlH.Update)
		authed.POST("/me/highlights/:id/submit", hlH.Submit)
		authed.POST("/me/highlights/:id/end", hlH.End)
		authed.DELETE("/me/highlights/:id", hlH.Delete)
		authed.POST("/me/highlights/:id/banner", hlH.SetBanner)
		authed.POST("/me/highlights/:id/photos", hlH.AddPhotos)
		authed.DELETE("/me/highlights/:id/photos/:n", hlH.RemovePhoto)
	}

	// Admin: herda o RequireAuth do grupo authed; is_admin é lido do banco a cada requisição.
	adminH := handler.NewAdminHandler(d.Admin)
	admin := authed.Group("/admin", middleware.RequireAdmin())
	admin.GET("/listings", listH.AdminList)
	admin.POST("/listings/:id/remove", listH.AdminRemove)
	admin.POST("/listings/:id/reports/archive", reportH.Archive)
	admin.GET("/reports", reportH.List)
	admin.GET("/reports/open-count", reportH.OpenCount)
	admin.GET("/actions", adminH.History)
	admin.GET("/overview", adminH.Overview)
	admin.POST("/users/:id/suspend", adminH.SuspendUser)
	admin.POST("/users/:id/reactivate", adminH.ReactivateUser)
	admin.GET("/users", adminH.ListUsers)
	admin.GET("/users/:id", adminH.UserDetail)
	admin.POST("/users/:id/promote", adminH.PromoteUser)
	admin.POST("/users/:id/demote", adminH.DemoteUser)
	// O reenvio é do AuthService, dono dos links de confirmação; o limite por e-mail da
	// pessoa não vale para o admin, mas o intervalo mínimo entre links vale.
	admin.POST("/users/:id/resend-confirmation", authH.AdminResendConfirmation)
	// A correção do bairro também é do AuthService (consulta de CEP e bairros).
	admin.POST("/users/:id/neighborhood", authH.AdminChangeNeighborhood)

	// Bairros e fronteiras: a lista com números e as ações do admin (cada ação grava no
	// histórico na mesma transação).
	admin.GET("/neighborhoods", adminH.ListNeighborhoods)
	admin.GET("/neighborhoods/:id/borders", adminH.NeighborhoodBorders)
	admin.POST("/neighborhoods/:id/borders", adminH.AddBorder)
	admin.POST("/neighborhoods/:id/borders/remove", adminH.RemoveBorder)
	admin.GET("/neighborhoods/:id/merge-preview", adminH.MergePreview)
	admin.POST("/neighborhoods/:id/merge", adminH.MergeNeighborhoods)

	// Destaques: a fila, aprovar (com a conferência de vaga), recusar e tirar do ar (cada
	// ação grava no histórico na mesma transação) e o aviso de preço do formulário.
	if hlH != nil {
		admin.GET("/highlights", hlH.AdminQueue)
		admin.GET("/highlights/:id", hlH.AdminGet)
		admin.POST("/highlights/:id/approve", hlH.Approve)
		admin.POST("/highlights/:id/reject", hlH.Reject)
		admin.POST("/highlights/:id/remove", hlH.Remove)
		admin.POST("/highlights/price-notice", hlH.SetPriceNotice)
	}

	return r
}

// mustPositiveLimits recusa limite menor que 1: com ele, toda tentativa receberia 429
// (ex.: Deps montado sem RateLimits). O config.Load nunca devolve um assim.
func mustPositiveLimits(l config.RateLimits) {
	if err := l.Validate(); err != nil {
		panic("router: " + err.Error())
	}
}

// cors libera qualquer origem: a API usa token no header (não cookie), então não há
// risco de CSRF por ser permissivo. Middleware global do Gin também roda em rotas
// inexistentes (404), por isso o preflight OPTIONS é respondido aqui mesmo sem rota OPTIONS.
func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization,Content-Type")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
