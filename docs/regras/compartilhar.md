# Sharing: link preview, sitemap, robots and llms.txt

The complete rule. The summary and what must not be weakened live in `AGENTS.md`; change both together.

Four public API routes, with no token, outside `OptionalAuth` and with no attempt limit (reads, like the others). Code: `handler/share_handler.go` and `handler/seo_handler.go`.

## `GET /s/:id` (link preview)

- It is the link of the Share button and of the ready-made WhatsApp message (`listingUrl` in `frontend/src/lib/share.ts`): `{APP_URL}/s/:id`. Always `200` with `text/html; charset=utf-8`.
- An active listing, from a non-suspended owner: `og:title` is the title; `og:description` is "price · category · neighborhood" (for example "R$ 350,00 · Venda · Parque Cecap"; "Grátis" for a giveaway; with no price, the price part disappears; rentals and real estate for rent carry "/dia", "/semana" or "/mês"; a whole-city neighborhood comes out as "Cunha (cidade toda)"); `og:image` is the first photo, or `{APP_URL}/icon-512.png` with no photo; `og:url` is `{APP_URL}/s/:id`; plus `og:site_name`, `twitter:card` `summary_large_image`, an immediate `meta refresh` and a visible link to `{APP_URL}/listings/:id`.
- A listing that does not exist, is paused, sold, expired, from a suspended owner, or an `:id` that is not a UUID: the same page with the title "Cecap Marketplace" and the generic description from `frontend/index.html`, the app icon as the image, still leading to `/listings/:id` (where the SPA shows the 404). The preview is read under the rules of the public detail for a visitor: it never reveals a title that the detail would not show.
- It never shows contact (phone, WhatsApp) nor account data (surname, email, address, CEP). All the listing's text is escaped by `html/template`.
- Cache: the API sets none; `frontend/nginx.conf` (and CloudFront in the go-live work) serve `/s/*` without a long cache, so a price edit shows up.

## `GET /sitemap.xml`

`application/xml; charset=utf-8`, a `<urlset>` with the home page (no `lastmod`) and `/listings/:id` of each `active` listing of a non-suspended owner (the same as a visitor's feed), with `lastmod` YYYY-MM-DD equal to the creation date (the listing does not store the edit date). Up to 49,999 listings plus the home page. An expired listing that is still `active` until the hourly job appears, as in the feed. The XML stays in memory for 15 minutes (`Cache-Control: public, max-age=900`, single-instance API): a paused, sold or suspended-account listing may stay listed until then, but it is only the URL, and the detail and `/s/:id` apply the rule immediately. Past the ceiling, the API logs it.

The four routes also answer `HEAD`.

## `GET /robots.txt`

`text/plain; charset=utf-8`. `User-agent: *`, a `Disallow` for each of `/account`, `/my-listings`, `/admin`, `/listings/new`, `/confirm-email`, `/confirm-email-change`, `/reset-password` and `/apagar-conta`, and the line `Sitemap: {APP_URL}/sitemap.xml`. It comes from the API because it needs the absolute `APP_URL`.

## `GET /llms.txt`

`text/plain; charset=utf-8`, in the llmstxt.org format, so AI assistants can understand the site. The content is fixed, written in the code (`SEOHandler.LLMs`): nothing comes from the database, so it never carries a listing, highlight, contact or account data. It starts with `# Cecap Marketplace` and a quote with the site description, followed by the sections "Para quem é" (who it is for: residents who sell, rent, offer a service, look for something or give away; the neighborhood comes from the CEP and none has more rights), "Como anunciar" (how to post: a complete profile, a listing in the poster's neighborhood, up to 6 photos, a price ceiling per category without citing values, 30 days of validity, renewing, pausing, marking as sold and deleting), "Categorias" (categories: Venda, Aluguel, Serviço, Procuro, Desapego without a price and Imóveis as its own category), "Feed, bairros e vizinhos" (feed, neighborhoods and neighbors: scopes, non-transitive borders, whole city, a neighborhood created at sign-up), "Contato e segurança" (contact and safety: contact only for an account with a confirmed email, the neighborhood restriction, the limit of contacts opened, direct negotiation with no payment or delivery on the site, reporting), "Destaques" (highlights: always "Patrocinado", with approval, in the home carousel, never in the feed), "Perguntas frequentes" (FAQ) and "Links" (home, `/login`, sign-up, terms, privacy and `/sitemap.xml`). It does not say that promoting is free (the price notice is the admin's). No email nor a sequence of 4 or more digits. The links are absolute, built with `APP_URL` without a double slash. It is not a listing map (that is the sitemap) and does not change `/robots.txt` nor `/sitemap.xml`.

## Routing

The four routes live on the same domain as the app and reach the API **without stripping the prefix** (unlike `/api/`): the Vite proxy in dev, a `location` in `frontend/nginx.conf` in Docker and CloudFront behaviors in the go-live work (which reproduces `nginx.conf`).
