# Highlights at the top of the home page (events and promotions)

Date: 2026-11-23. Brings forward, in a lean version, the items "Neighborhood events" (phase 2) and "Sponsored event listings" / "Paid highlight" (phase 3) of the 2026-07-31 spec and the Roadmap. Story numbers refer to the original private repository.

## Why

The owner wants a new way for the app to generate revenue. The case that motivated it: the Clube Recreativo do Parque Cecap (a local recreation club) will host a show by Zeca Pagodinho and wants the neighborhood to find out. Whoever buys a highlight (an event organizer, a shop) wants two things: **more people from the neighborhood seeing it** and **more people clicking to buy or learn more**. The view and click numbers prove this to the customer and help sell the next highlight.

**For now, nothing is charged.** The product starts free (or with a value agreed outside the app with the owner) to prove the demand before any payment exists in the app.

## Goals

- Whoever has an account requests a highlight in the app; the owner reviews and approves or rejects it.
- The highlight appears as a sponsored banner in a carousel at the top of the home page, for the requester's neighborhood and its neighbors.
- Each highlight has a public page with the details and a button to the customer's link.
- The customer sees in their account how many people saw, opened and clicked.

## Out of scope

- Payment in the app (gateway, automatic Pix, invoicing, refunds) and a price table.
- Little shops and the "Lojas do bairro" strip (another story; here we only do not block its place in the layout).
- Reach tiers (only the neighborhood, the city, etc.) with different prices.
- Selling tickets inside the app.

## Anti-goals (a failure even if it works)

- Paid content without the "Patrocinado" (sponsored) mark.
- Metrics that reveal to the customer who saw or clicked (totals only).
- Measuring visitors by IP or by any data that identifies the person.
- Weakening the listing rules (price ceiling, contact visibility, feed, a profile to publish) with exceptions for highlights.
- The top of the home page turning into a wall of ads (the limit of 5 exists for this).

## Approaches considered

1. **A highlight as a piece of its own** (chosen): its own table, routes, approval queue and metrics, reusing neighborhood and borders, photo upload and "Ajustar" (adjust), the expiry job and the admin pattern. It requires no exception in any listing rule; it costs more new code.
2. A highlight as a listing category: it gets photos, neighborhood and expiry for free, but almost every listing rule would gain an "except highlights".
3. A generic "paid slots" layer pointing to a listing, a shop or an event: it prepares the little shops, but it is an abstraction for a case that does not exist, and in the chosen layout the shops go in a separate strip.

The owner chose 1.

## Owner's decisions

- **One product, two types.** *Event*: title, date, time, place, ticket price (free text, e.g. "R$ 80" or "Grátis"), description, link. *Promotion*: title, short text, description, link. Both with a banner background photo and, optionally, the poster or photos in any format for the highlight's page.
- **Reach:** the highlight's neighborhood and the neighborhoods that border it (`neighborhood_borders`, not transitive). Someone who comes in without an account sees the active highlights of any neighborhood.
- **Flow:** whoever has an account fills in "Divulgar no bairro" (promote in the neighborhood) and sends it; the owner reviews the content and approves or rejects; the customer follows status and metrics in their own account. No payment in the app.
- **Price notice controlled by the owner.** The "Divulgar no bairro" form shows a notice that the owner defines in the panel, without a deploy: a mode "Gratuito por enquanto" (free for now) or "Valor a combinar comigo" (value to agree with me), with an editable text. The exact text and where else it appears will be settled with the owner during implementation.
- **Carousel:** up to **5** highlights at once, in a carousel of banners with arrows and dots, **right below the search** on the home page (option B of the mockup). Below the carousel, in the future, goes the "Lojas do bairro" strip; then come the filters and the listing grid.
- **The app builds the banner:** the background photo, framed by "Ajustar" in a strip format, receives on top the "Patrocinado" badge, the title, a detail line (event: date, time and place; promotion: short text) and "Ver detalhes" (see details). The customer does not send finished artwork. The text is real text (accessible), not image pixels.
- **Metrics:** saw (banner shown in the carousel), opened (the highlight's page) and clicked (the link button), in totals per day.

## Proposals accepted by the owner (no objection in the conversation)

- **Who can request:** whoever can publish a listing (a complete profile: name, confirmed email, phone or WhatsApp, neighborhood), with the same refusal that names the first missing item.
- **The highlight's neighborhood:** the requester's account neighborhood at the time of the request, read from the database, never from the form (like listings).
- **Status:** draft → awaiting approval → approved (goes live on the start date) → ended; or rejected (with a reason) and taken down by the owner. Approving, rejecting and taking down write `admin_actions` in the same transaction, with a snapshot of the title.
- **Slot:** the owner can only approve if, across the whole requested period, no reached neighborhood would end up with more than 5 active highlights at once (counting the highlight's neighborhood and the neighbors).
- **Editing after approval:** a content change goes back to approval; the approved version stays up until the new one is approved.
- **Duration:** an event stays up from the approved start date until the end of the event day; a promotion, between the requested start and end dates, checked by the owner. The hourly job that expires listings also ends highlights.
- **The highlight's page:** public, with photos or a poster in any format, all the details and the button to the link. The link must be `https://` and is seen by the owner when approving.
- **No phone or WhatsApp on the highlight:** the contact is only the link; the contact visibility rules of listings do not apply.
- **Outside the listing feed:** a highlight appears only in the carousel and on its own page.
- **Order:** drawn at random on each load; a visitor without an account sees at most 5, drawn among the active ones.
- **Counting:** once a day per person and per metric. With an account, by the account; without one, by a random identifier kept on the device (never IP). The customer only sees totals per day.
- **Reporting:** whoever has an account with a confirmed email can report an active highlight, as with listings.
- **Terms of use:** gain a section about sponsored content and what it is forbidden to promote.
- **Acceptance on the form (the owner's decision):** nobody re-accepts the terms. Whoever requests a highlight ticks "Li e aceito as regras de conteúdo patrocinado" (I have read and accept the sponsored content rules); the highlight stores the date and version of those rules (only that, no IP nor user-agent, as at sign-up). Without the tick, sending is refused with 400. Changing the rules means changing their version; new and resubmitted highlights accept the current version.

## My decisions after the review (the owner can change them)

- **Counting without a lasting trace:** to count "once a day", the server stores only a hash (highlight, metric, day and account or device identifier, with a salt that changes every day) and deletes those records the next day, through the hourly job. Only the totals per day remain. None of this links the person to the highlight after 24 h, and account deletion does not need to handle it. The privacy policy (`docs/lgpd/`) now mentions the counting.
- **"Saw" = the banner appeared on screen:** it counts when the slide is at least half visible for the first time in the day (not when the carousel is mounted). This number is what is shown to the customer, so it has to be honest.
- **Dates:** the event has a start date and time and, optionally, an end date and time (it serves for a multi-day party); it goes down at the end of the last day. The requester chooses "show from" (event) or start and end (promotion). The admin does not edit dates: they approve or reject with a reason, and whoever requested fixes and resends.
- **After approval:** the type does not change; dates and content can change and go back to approval (a date change rechecks the slot). If the new version is rejected, the approved one stays up. The requester can end their own highlight at any time (final) and delete the ones that never went live. "Taken down" by the admin is final.
- **Slot:** only approved highlights whose period overlaps the requested one count; pending requests do not hold a slot. If a new border or a merge of neighborhoods makes some neighborhood go over 5, nothing is blocked: the carousel draws 5 among the active ones.

## Project constraints that apply here

- A neighborhood only from the CEP through the database; borders are data, never deduced.
- Every admin action writes `admin_actions` (today `target_type` has a CHECK with `user`, `listing`, `neighborhood`, `report`: a new migration is needed for the highlight). Nobody edits or deletes those rows.
- A suspended account: its highlights disappear from the carousel and from the public page, without changing the status.
- Account deletion (`docs/regras/exclusao-de-conta.md`): the account's highlights go along; `admin_actions` about them lose the link and keep the title.
- Photos: the server reads and rewrites without metadata; a fake photo is refused (`docs/regras/fotos.md`).
- Rate limit: the highlight request and the metric records enter `docs/regras/limites-de-tentativas.md`.
- New migrations, never edit applied ones. Seed and Postman/test guide updated (definition of done).
- User-facing text in Portuguese. Each new long rule gets its own file in `docs/regras/` and a summary in `AGENTS.md`.

## Left to whoever implements

- The exact format of the banner strip (aspect ratio) and how it behaves on mobile and desktop.
- Table, route and field names, and whether the "revision version" of an approved highlight is a separate row or draft columns.
- How the carousel advances (manual only or also automatic, respecting `prefers-reduced-motion`).
- Where, in the panel, the price notice and the highlights queue go, following the pattern of the admin tabs.
- How many stories and subtasks: a likely split into (1) request + approval + page, (2) the carousel on the home page, (3) metrics; agree with the owner in `nova-historia`.
