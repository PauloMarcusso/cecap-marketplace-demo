package handler

import (
	"encoding/xml"
	"net/http"
	"strings"
	"sync"
	"time"

	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
)

// SEOHandler serve GET /sitemap.xml, GET /robots.txt e GET /llms.txt, públicos e sem limite.
type SEOHandler struct {
	svc    *service.ListingService
	appURL string
	now    func() time.Time

	// Cache do XML pronto (a API é instância única, como o job de expiração).
	mu      sync.Mutex
	cached  []byte
	expires time.Time
}

// sitemapTTL é por quanto tempo o sitemap.xml pronto fica em memória.
const sitemapTTL = 15 * time.Minute

// NewSEOHandler recebe o relógio (nil = time.Now) que conta o prazo do cache.
func NewSEOHandler(svc *service.ListingService, appURL string, now func() time.Time) *SEOHandler {
	if now == nil {
		now = time.Now
	}
	return &SEOHandler{svc: svc, appURL: strings.TrimRight(appURL, "/"), now: now}
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

// Sitemap lista a home e os anúncios ativos de donos não suspensos. O XML pronto fica em
// memória por sitemapTTL, para o endpoint público não ler até 49.999 anúncios a cada chamada.
func (h *SEOHandler) Sitemap(c *gin.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cached == nil || !h.now().Before(h.expires) {
		out, err := h.build(c)
		if err != nil {
			writeError(c, http.StatusInternalServerError, "erro interno")
			return
		}
		h.cached, h.expires = out, h.now().Add(sitemapTTL)
	}
	c.Header("Cache-Control", "public, max-age=900")
	c.Data(http.StatusOK, "application/xml; charset=utf-8", h.cached)
}

func (h *SEOHandler) build(c *gin.Context) ([]byte, error) {
	ls, err := h.svc.SitemapListings(c.Request.Context())
	if err != nil {
		return nil, err
	}
	set := sitemapSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: []sitemapURL{{Loc: h.appURL + "/"}}}
	for _, l := range ls {
		set.URLs = append(set.URLs, sitemapURL{
			Loc: h.appURL + "/listings/" + l.ID.String(), LastMod: l.CreatedAt.UTC().Format("2006-01-02"),
		})
	}
	out, err := xml.Marshal(set)
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

// Robots permite tudo, menos as telas privadas e as de link, e aponta para o sitemap.
func (h *SEOHandler) Robots(c *gin.Context) {
	var b strings.Builder
	b.WriteString("User-agent: *\n")
	for _, p := range []string{"/account", "/my-listings", "/admin", "/listings/new", "/confirm-email", "/confirm-email-change", "/reset-password", "/apagar-conta"} {
		b.WriteString("Disallow: " + p + "\n")
	}
	b.WriteString("\nSitemap: " + h.appURL + "/sitemap.xml\n")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(b.String()))
}

// LLMs serve o llms.txt (llmstxt.org): texto fixo para assistentes de IA, com links
// absolutos. Nada vem do banco: nunca leva anúncio, destaque, contato ou dado de conta.
func (h *SEOHandler) LLMs(c *gin.Context) {
	u := h.appURL
	body := "# Cecap Marketplace\n\n" +
		"> Classificados de bairro que começaram no Parque Cecap (Guarulhos, SP) e estão abertos a qualquer bairro.\n\n" +
		"## Para quem é\n\n" +
		"Para moradores que querem vender, alugar, oferecer um serviço, procurar algo ou doar coisas perto de casa. Cada pessoa tem um bairro, que vem do CEP informado no cadastro, e nenhum bairro tem mais direitos que outro.\n\n" +
		"## Como anunciar\n\n" +
		"- Para anunciar, o perfil precisa estar completo: nome, e-mail confirmado, telefone ou WhatsApp e bairro. O site avisa o primeiro item que faltar.\n" +
		"- O anúncio fica no bairro de quem publicou, até o dono movê-lo para o bairro atual dele.\n" +
		"- Cada anúncio pode ter até 6 fotos.\n" +
		"- Cada categoria tem um teto de preço. Acima dele o anúncio é recusado.\n" +
		"- O anúncio fica ativo por 30 dias e pode ser renovado. O dono também pode pausar, marcar como vendido ou apagar.\n\n" +
		"## Categorias\n\n" +
		"- Venda: algo que a pessoa vende.\n" +
		"- Aluguel: algo que a pessoa aluga, com preço por período.\n" +
		"- Serviço: algo que a pessoa oferece fazer.\n" +
		"- Procuro: algo que a pessoa está procurando.\n" +
		"- Desapego: doação, sem preço.\n" +
		"- Imóveis: categoria própria, para venda ou aluguel de imóvel. Venda e Aluguel não servem para imóvel.\n\n" +
		"## Feed, bairros e vizinhos\n\n" +
		"- O feed tem três escopos: bairro (o da pessoa, completado com anúncios de vizinhos quando há poucos), vizinhos (o bairro e os vizinhos dele) e todos. Bairro e vizinhos pedem uma conta com bairro.\n" +
		"- Vizinhos são bairros com fronteira cadastrada. A fronteira vale nos dois sentidos e não é transitiva: o vizinho de um vizinho não é vizinho.\n" +
		"- Se o CEP não tem bairro (cidade de CEP único), a pessoa fica ligada à cidade toda, mostrada como \"cidade toda\".\n" +
		"- Se o bairro ainda não existe, ele é criado no cadastro, a partir do CEP.\n\n" +
		"## Contato e segurança\n\n" +
		"- Sem conta ninguém vê o contato (telefone e WhatsApp). Para ver, é preciso ter conta com e-mail confirmado.\n" +
		"- Quem anuncia pode restringir o contato ao próprio bairro.\n" +
		"- Há um limite de anúncios diferentes cujo contato uma conta abre por período. Passando dele, anúncios novos continuam visíveis, mas sem o contato; os já abertos nesse período continuam mostrando o contato.\n" +
		"- A negociação é direta com o anunciante: por enquanto o site não recebe pagamento e não faz entrega. Combine num lugar movimentado e desconfie de pedido de pagamento adiantado.\n" +
		"- Quem tem conta com e-mail confirmado pode denunciar um anúncio.\n\n" +
		"## Destaques\n\n" +
		"- Destaques são eventos ou promoções do bairro, sempre marcados \"Patrocinado\".\n" +
		"- Passam por aprovação antes de aparecer.\n" +
		"- Aparecem no carrossel da página inicial e nunca entram no feed de anúncios. Com conta, o carrossel mostra os destaques do bairro da pessoa e dos vizinhos; sem conta, de todos os bairros.\n\n" +
		"## Perguntas frequentes\n\n" +
		"- Como vendo algo no meu bairro? Crie uma conta com o CEP, confirme o e-mail, complete o perfil e publique um anúncio na categoria Venda.\n" +
		"- Por que não vejo o telefone do anunciante? O contato só aparece para quem tem conta com e-mail confirmado, e o anunciante pode restringi-lo ao próprio bairro. Se a causa for o e-mail, entre na conta e confirme-o; se o anunciante restringiu ao bairro, só quem mora no bairro do anúncio, com e-mail confirmado, vê o contato; se você abriu o contato de muitos anúncios diferentes em pouco tempo, os anúncios novos ficam sem contato até o período passar.\n" +
		"- Meu bairro não aparece, posso usar? Pode. O bairro vem do CEP no cadastro e, se ainda não existir, é criado na hora.\n\n" +
		"## Links\n\n" +
		"- [Início](" + u + "/): anúncios do bairro\n" +
		"- [Entrar](" + u + "/login): acessar a conta\n" +
		"- [Cadastro](" + u + "/register): criar uma conta\n" +
		"- [Termos de uso](" + u + "/termos): regras de uso do site\n" +
		"- [Política de privacidade](" + u + "/privacidade): como os dados são tratados\n" +
		"- [Mapa do site](" + u + "/sitemap.xml): lista dos anúncios ativos\n"
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(body))
}
