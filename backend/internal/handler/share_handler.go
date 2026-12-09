package handler

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Textos genéricos do site, os mesmos de frontend/index.html.
const (
	shareSiteName    = "Cecap Marketplace"
	shareGenericDesc = "Classificados do seu bairro: compre, venda e doe perto de você."
)

// ShareHandler serve GET /s/:id: a página de prévia do link compartilhado (metas Open
// Graph) que leva ao anúncio no app. Pública e sem token: mostra só o que o detalhe
// público mostra, e nunca contato nem dado da conta.
type ShareHandler struct {
	svc    *service.ListingService
	appURL string
}

func NewShareHandler(svc *service.ListingService, appURL string) *ShareHandler {
	return &ShareHandler{svc: svc, appURL: strings.TrimRight(appURL, "/")}
}

var sharePage = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="pt-BR">
<head>
<meta charset="UTF-8">
<title>{{.Title}}</title>
<meta name="description" content="{{.Description}}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="{{.SiteName}}">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:image" content="{{.Image}}">
<meta property="og:url" content="{{.ShareURL}}">
<meta name="twitter:card" content="summary_large_image">
<meta http-equiv="refresh" content="0; url={{.Target}}">
</head>
<body>
<p><a href="{{.Target}}">Ver no {{.SiteName}}</a></p>
</body>
</html>
`))

type sharePageData struct {
	Title, Description, Image, ShareURL, Target, SiteName string
}

func (h *ShareHandler) Get(c *gin.Context) {
	raw := c.Param("id")
	data := sharePageData{
		Title: shareSiteName, Description: shareGenericDesc, SiteName: shareSiteName,
		Image: h.appURL + "/icon-512.png", ShareURL: h.appURL + "/s/" + url.PathEscape(raw),
		Target: h.appURL + "/listings/" + url.PathEscape(raw),
	}
	if id, err := uuid.Parse(raw); err == nil {
		// Visitante: as mesmas regras do detalhe público (pausado, inexistente e dono
		// suspenso dão erro e caem na prévia genérica).
		if l, err := h.svc.Get(c.Request.Context(), id, nil); err == nil && l.Status == domain.ListingActive {
			data.Title = l.Title
			data.Description = shareDescription(l)
			if len(l.Photos) > 0 {
				data.Image = l.Photos[0]
			}
			data.ShareURL = h.appURL + "/s/" + id.String()
			data.Target = h.appURL + "/listings/" + id.String()
		}
	}
	var buf bytes.Buffer
	if err := sharePage.Execute(&buf, data); err != nil {
		writeError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
}

// shareDescription é "preço · categoria · bairro", como o app mostra (formatPrice,
// categoryText e neighborhoodLabel de frontend/src/lib/format.ts).
func shareDescription(l domain.Listing) string {
	var parts []string
	if p := sharePrice(l); p != "" {
		parts = append(parts, p)
	}
	parts = append(parts, shareCategory(l))
	if l.NeighborhoodName != nil && *l.NeighborhoodName != "" {
		name := *l.NeighborhoodName
		if l.NeighborhoodKind != nil && *l.NeighborhoodKind == domain.NeighborhoodCidade {
			name += " (cidade toda)"
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, " · ")
}

func sharePrice(l domain.Listing) string {
	if l.Category == domain.CategoryGiveaway {
		return "Grátis"
	}
	if l.Price == nil {
		return ""
	}
	s := formatBRL(*l.Price)
	hasPeriod := l.Category == domain.CategoryRent ||
		(l.Category == domain.CategoryProperty && l.Purpose != nil && *l.Purpose == domain.PurposeRent)
	if hasPeriod && l.Period != nil {
		s += map[domain.PricePeriod]string{
			domain.PeriodDay: "/dia", domain.PeriodWeek: "/semana", domain.PeriodMonth: "/mês",
		}[*l.Period]
	}
	return s
}

// formatBRL escreve 1234.5 como "R$ 1.234,50".
func formatBRL(v float64) string {
	cents := strconv.FormatFloat(v, 'f', 2, 64)
	intPart, frac, _ := strings.Cut(cents, ".")
	var grouped []byte
	for i, ch := range []byte(intPart) {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			grouped = append(grouped, '.')
		}
		grouped = append(grouped, ch)
	}
	return fmt.Sprintf("R$ %s,%s", grouped, frac)
}

var shareCategoryLabel = map[domain.ListingCategory]string{
	domain.CategorySale: "Venda", domain.CategoryGiveaway: "Desapego", domain.CategoryService: "Serviço",
	domain.CategoryWanted: "Procuro", domain.CategoryRent: "Aluguel", domain.CategoryProperty: "Imóveis",
}

var sharePurposeLabel = map[domain.ListingPurpose]string{domain.PurposeSale: "Venda", domain.PurposeRent: "Aluguel"}

var sharePropertyLabel = map[domain.PropertyType]string{
	domain.PropertyHouse: "Casa", domain.PropertyApartment: "Apartamento", domain.PropertyRoom: "Quarto ou kitnet",
	domain.PropertyLand: "Terreno", domain.PropertyCommercial: "Comercial",
}

func shareCategory(l domain.Listing) string {
	parts := []string{shareCategoryLabel[l.Category]}
	if l.Category == domain.CategoryProperty {
		if l.Purpose != nil {
			parts = append(parts, sharePurposeLabel[*l.Purpose])
		}
		if l.PropertyType != nil {
			parts = append(parts, sharePropertyLabel[*l.PropertyType])
		}
	}
	return strings.Join(parts, " · ")
}
