# Compartilhar: prévia do link, sitemap, robots e llms.txt

Regra completa. O resumo e o que não pode ser enfraquecido ficam no `AGENTS.md`; mude os dois juntos.

Quatro rotas públicas da API, sem token, fora de `OptionalAuth` e sem limite de tentativas (leituras, como as outras). Código: `handler/share_handler.go` e `handler/seo_handler.go`.

## `GET /s/:id` (prévia do link)

- É o link do botão Compartilhar e da mensagem pronta do WhatsApp (`listingUrl` em `frontend/src/lib/share.ts`): `{APP_URL}/s/:id`. Sempre `200` com `text/html; charset=utf-8`.
- Anúncio ativo, de dono não suspenso: `og:title` é o título; `og:description` é "preço · categoria · bairro" (por exemplo "R$ 350,00 · Venda · Parque Cecap"; "Grátis" no desapego; sem preço, a parte do preço some; aluguel e imóvel para alugar levam "/dia", "/semana" ou "/mês"; bairro de cidade inteira sai "Cunha (cidade toda)"); `og:image` é a primeira foto, ou `{APP_URL}/icon-512.png` sem foto; `og:url` é `{APP_URL}/s/:id`; mais `og:site_name`, `twitter:card` `summary_large_image`, um `meta refresh` imediato e um link visível para `{APP_URL}/listings/:id`.
- Anúncio inexistente, pausado, vendido, vencido, de dono suspenso ou `:id` que não é UUID: a mesma página com o título "Cecap Marketplace" e a descrição genérica de `frontend/index.html`, ícone do app como imagem, ainda levando a `/listings/:id` (onde a SPA mostra o 404). A prévia é lida com as regras do detalhe público de um visitante: nunca revela um título que o detalhe não mostraria.
- Nunca mostra contato (telefone, WhatsApp) nem dado da conta (sobrenome, e-mail, endereço, CEP). Todo texto do anúncio é escapado pelo `html/template`.
- Cache: a API não define; o `frontend/nginx.conf` (e o CloudFront da #202) servem `/s/*` sem cache longo, para uma edição de preço aparecer.

## `GET /sitemap.xml`

`application/xml; charset=utf-8`, `<urlset>` com a home (sem `lastmod`) e `/listings/:id` de cada anúncio `active` de dono não suspenso (os mesmos do feed de um visitante), com `lastmod` AAAA-MM-DD igual à data de criação (o anúncio não guarda a de edição). Até 49.999 anúncios mais a home. Anúncio vencido que ainda está `active` até o job horário aparece, como no feed. O XML fica em memória por 15 min (`Cache-Control: public, max-age=900`, API em instância única): um anúncio pausado, vendido ou de conta suspensa pode continuar listado até lá, mas é só a URL, e o detalhe e a `/s/:id` aplicam a regra na hora. Passando do teto, a API registra um log.

As quatro rotas também respondem a `HEAD`.

## `GET /robots.txt`

`text/plain; charset=utf-8`. `User-agent: *`, um `Disallow` para cada um de `/account`, `/my-listings`, `/admin`, `/listings/new`, `/confirm-email`, `/confirm-email-change`, `/reset-password` e `/apagar-conta`, e a linha `Sitemap: {APP_URL}/sitemap.xml`. Vem da API porque precisa do `APP_URL` absoluto.

## `GET /llms.txt`

`text/plain; charset=utf-8`, no formato do llmstxt.org, para assistentes de IA entenderem o site. O conteúdo é fixo, escrito no código (`SEOHandler.LLMs`): nada vem do banco, então nunca leva anúncio, destaque, contato nem dado de conta. Começa com `# Cecap Marketplace` e uma citação com a descrição do site, seguida das seções "Para quem é" (moradores que vendem, alugam, oferecem serviço, procuram ou doam; bairro vindo do CEP e nenhum com mais direitos), "Como anunciar" (perfil completo, anúncio no bairro de quem publicou, até 6 fotos, teto de preço por categoria sem citar valores, 30 dias de validade, renovar, pausar, marcar como vendido e apagar), "Categorias" (Venda, Aluguel, Serviço, Procuro, Desapego sem preço e Imóveis como categoria própria), "Feed, bairros e vizinhos" (escopos, fronteiras não transitivas, cidade toda, bairro criado no cadastro), "Contato e segurança" (contato só para conta com e-mail confirmado, restrição ao bairro, limite de contatos abertos, negociação direta sem pagamento nem entrega no site, denúncia), "Destaques" (sempre "Patrocinado", com aprovação, no carrossel da home, nunca no feed), "Perguntas frequentes" e "Links" (início, `/login`, cadastro, termos, privacidade e `/sitemap.xml`). Não diz que divulgar é gratuito (o aviso de preço é do admin). Sem e-mail nem sequência de 4 ou mais dígitos. Os links são absolutos, feitos com o `APP_URL` sem barra dupla. Não é um mapa de anúncios (isso é o sitemap) e não muda `/robots.txt` nem `/sitemap.xml`.

## Roteamento

As quatro rotas ficam no mesmo domínio do app e vão à API **sem tirar o prefixo** (ao contrário de `/api/`): proxy do Vite em dev, `location` no `frontend/nginx.conf` no Docker e comportamentos do CloudFront na #202 (que reproduz o `nginx.conf`).
