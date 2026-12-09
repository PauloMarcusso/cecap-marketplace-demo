# Record of personal data processing operations

Cecap Marketplace · LGPD compliance work · last reviewed: 2026-11-26

This is the simple record of processing operations (a table in the repository, as the preliminary report suggests). It is the source of the Privacy Policy: each line of the policy comes from here. It does not replace legal advice. Points marked **to be confirmed** come from the preliminary research report (not included in this copy) and must be checked against the official text before launch. The LGPD is Brazil's general data protection law; the ANPD is Brazil's data protection authority.

When the code changes what is stored, shown or deleted, this page changes in the same PR.

## 1. Who processes

- **Controller:** "Cecap Marketplace", contact at the `SUPPORT_EMAIL` address (default `suporte@cecap.example`). The same contact serves as the data protection officer and receives data subjects' rights requests. When there is a company registration number (CNPJ), the identification changes (left for the go-live work or later).
- **Processors and third parties:**
  - **AWS**, São Paulo region (`sa-east-1`): hosting of the system, the database and the photos (S3). The region and the infrastructure come from the go-live work.
  - **Email provider** (SMTP): receives the recipient's address and the text of each email sent. The provider has not been chosen yet; the policy cites the category. The go-live work names the provider and declares the international transfer, if any (art. 33 of the LGPD and Res. CD/ANPD no. 19/2024, **to be confirmed**).
  - **ViaCEP**: receives only the CEP typed. Whether it is a processor or a third party, **to be confirmed**.
- **Processing between users:** whoever posts chooses who sees their phone and WhatsApp, but it is the app that decides to display it (see 3). Responsibility for the display is the app's. A point **to be confirmed** with a lawyer.

## 2. Legal bases used

| Code | Basis | Where it applies |
|---|---|---|
| **C** | Performance of a contract, art. 7, V | Sign-up, login, listings, contact, service emails |
| **LI** | Legitimate interest, art. 7, IX and art. 10 | Moderation, reports, admin history and access logs (see `legitimo-interesse.md`) |

Note: art. 15 of the Marco Civil da Internet (retention of access logs) has not been confirmed by a lawyer as applicable to this app (the report points out that, for an individual without economic purposes, the obligation is debatable). That is why access logs are **not** treated as a legal obligation: the basis is legitimate interest (security and operation), with a 30-day period.

The app **does not use consent** as a basis. Accepting the Terms is a contract, not consent. If marketing or analytics ever exist, separate consent will be requested and this record changes.

## 3. Record by data

"Where" points to the table and column, checked against the migrations in `backend/internal/database/migrations/`. "Who sees" is who can see the data through the app or the API.

### 3.1 Account (`users`)

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Name | `users.name` | Identify the account and personalize emails | C | The person themself; the admin (account list and detail, the report queue as the author of a report). Other users see only the first name, on the detail of the person's listings, together with the join month and the active listing count (legitimate interest, see `legitimo-interesse.md`, 5); the surname does not appear | AWS (storage); email provider (the name goes in emails) | While the account exists; deleted with the account |
| Email | `users.email` | Login, confirmation, notices, password recovery, support contact | C | The person themself; the admin (list, detail, report queue). Other users do not see it | AWS; email provider (recipient) | While the account exists; deleted with the account. May remain in backups for up to 30 days |
| Password hash | `users.password_hash` | Authenticate. Only the hash is stored, never the password | C | Nobody through the application | AWS | While the account exists |
| Profile phone and WhatsApp | `users.phone`, `users.whatsapp` | A complete profile, required to post; source of the copy used in listings | C | The person themself. The admin does not see it (admin screens carry no phone, WhatsApp or address). Other users see only the copy in the listing (3.2) | AWS | While the account exists |
| CEP | `users.cep` | Find the neighborhood and validate the address | C | The person themself. The admin does not see it | **ViaCEP** (receives only the CEP); AWS | While the account exists |
| Street, number, complement | `users.street`, `users.number`, `users.complement` | Profile address. The complement does not count toward a complete profile | C | The person themself. The admin does not see it. They do not appear in listings | AWS | While the account exists. Changing neighborhood deletes the complement; the admin's correction deletes street, number and complement |
| Neighborhood, city and state as text | `users.neighborhood`, `users.city`, `users.state` | A copy of what ViaCEP returned for the CEP (never comes from the browser) | C | The person themself | ViaCEP (origin); AWS | While the account exists |
| Link to the neighborhood | `users.neighborhood_id` → `neighborhoods` (`name`, `city`, `state`, `kind`) | Define the feed and contact visibility | C | The person themself and the admin. The neighborhood name appears on listings for everyone | AWS | While the account exists. The neighborhood (name, city, state) is not the person's data and remains |
| Account dates | `users.created_at`, `users.email_confirmed_at`, `users.password_changed_at`, `users.neighborhood_changed_at` | Email confirmation (required to post), invalidating old sessions after a password change, a limit of one neighborhood change every 30 days | C | The person themself (date of the next neighborhood change); the admin sees creation and confirmation | AWS | While the account exists |
| Administrator | `users.is_admin` | Access control to the panel | C | The admin and the person themself (Admin menu) | AWS | While the account exists |
| Suspension: date and reason | `users.suspended_at`, `users.suspension_reason` | Moderation: block access and hide the listings | LI | The admin. The reason is **never** shown to the person (the suspended-account message does not carry it); the date is not shown to other users | AWS; email provider (suspension and reactivation notices, without the reason) | While the account exists; deleted with the account. The admin history (3.4) follows its own rule |

Columns that existed and are gone: `condominium_id`, `block`, `apartment`, the `condominiums` table (migration 000013) and `verification_status` and `verification_requests` (000004, 000005 and 000008) were removed; they are not processed today.

### 3.2 Listings (`listings`)

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Title, description, price, category, price period (rentals) | `listings.title`, `description`, `price`, `category`, `price_period` | Publish the listing | C | **Anyone, even without an account** (the feed and the detail are public), while the listing is active and the account is not suspended | AWS | While the account exists, or until the owner deletes the listing. Expired, paused or sold listings stay in the account (they are not deleted on their own) |
| Listing phone and WhatsApp (copy) | `listings.contact_phone`, `listings.contact_whatsapp` | Let interested people get in touch | C | According to `listings.contact_visibility`, applied on the server: without an account, nobody sees it. "Todos" (everyone; the default): any signed-in user with a confirmed email. "Só do meu bairro" (neighborhood only; the choice of whoever wants more privacy): a signed-in user, with a confirmed email, from the same neighborhood as the listing. The owner always sees it. The admin follows the same rule as anyone | AWS | Same as the listing |
| Visibility choice | `listings.contact_visibility` (`neighborhood_only` or `registered`) | Give the person control over who sees the contact | C | The owner; the value is shown with the listing | AWS | Same as the listing |
| Photos (file address) and the file | `listings.photos`, file in S3 | Illustrate the listing | C | Whoever sees the listing. The file is served from a public address: whoever has the address opens the photo. Photos are written by the server **without metadata** (EXIF, XMP, GPS, comments); photos written before that change were not reprocessed, because the app is not live yet | AWS (S3, `sa-east-1`) | Until the owner removes the photo or the listing, or the account is deleted (the files are deleted after the commit; if that fails, it only produces a log). Backups: up to 30 days |
| Link to the listing's neighborhood | `listings.neighborhood_id` | Neighborhood of the listing when posted; it only changes when the owner moves the listing | C | Everyone (neighborhood name) | AWS | Same as the listing |
| Status and dates | `listings.status`, `expires_at`, `expiry_notified_at`, `created_at` | Expire listings, warn beforehand, order the feed | C | The owner; `status` and dates appear on the listing | AWS; email provider (expiry notice) | Same as the listing |

Note: `listings.user_id` links the listing to the owner, but the public listing detail carries from the owner only the first name, the join month and year and the active listing count, never the surname nor the email.

### 3.3 Reports (`listing_reports`)

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Who reported, reason, free text (up to 500 characters), date | `reporter_id`, `reason`, `details`, `created_at` | Moderate listings and contain scams and abuse | LI | The admin (name and email of who reported, never phone or WhatsApp). Whoever reported sees their own reports, with text and status. The listing owner sees only the upheld ones, with title, reason, date and result, never who reported nor the text. Nobody is told the result (there is no notification) | AWS | Deleted when the reporter's account is deleted |
| Listing title and listing owner (copy) | `listing_title`, `listing_owner_id`, `listing_id` | Keep the history of each account's behavior even after the listing is gone | LI | The admin; the listing owner sees the title only on the upheld ones | AWS | See after deletion (3.5) |
| Resolution | `status`, `resolved_at`, `resolved_by`, `resolution_note` | Record the result of the analysis and who decided | LI | The admin; the listing owner sees only the result of the upheld ones | AWS | See 3.5 |

The free text may carry sensitive data by accident (the report warns about this); the Terms ask that nobody include that kind of data in a listing, photo or report.

### 3.4 Admin history (`admin_actions`)

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Who did it (admin), what, when, reason | `admin_id`, `action`, `created_at`, `reason`, `target_type`, `target_id` | Account for moderation actions and allow review | LI | The admins | AWS | Kept. When the admin is deleted, `admin_id` becomes null |
| Target label | `target_label`: name and email of the account (actions on users), listing title (listings), neighborhoods (neighborhoods) | Know whom or what the action was about | LI | The admins | AWS | Actions on an account: when the account is deleted, `target_id` becomes null and `target_label` becomes "Conta apagada" (deleted account); action, date, admin and reason remain. Actions on listings keep the title. If the reason cites the person, it stays as written (see 3.5) |

### 3.5 What remains after the account is deleted

The account is deleted by the person themself (`/account`, `/apagar-conta`, `POST /auth/delete-account`) or on request by email. The admin does not delete accounts.

| What | Does it stay? | How it stays | For how long |
|---|---|---|---|
| Account, listings, photos, one-time links, reports the person made | No | Deleted in the database, in one transaction; photo files deleted after the commit | Backups: up to 30 days |
| Reports by other people against their listings | Yes | Unlinked from the person: the listing title, the reason and the resolution remain; `listing_id` and `listing_owner_id` become null. The open ones become `apagado_pelo_dono` (deleted by the owner) | No deletion period defined today. **An open decision for the owner**: define a period and note it here |
| Admin history about the account | Yes, anonymized | `target_label` = "Conta apagada"; `target_id` null; the reason remains | No deletion period defined (same point above) |
| Admin history about their listings | Yes | Keeps the title; `target_id` null | Same |
| Access logs | Yes | See 3.8 | 30 days |
| "Account deleted" email sent | Yes, at the email provider | Depends on the provider's policy (to be defined in the go-live work) | To be confirmed in the go-live work |

A limit to admit in the policy: the `reason` field of the history is free text written by the admin and may cite the person; the history anonymizes the label, it does not rewrite the reason. Tell admins not to write personal data in the reason.

### 3.6 One-time links (`one_time_links`)

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Token hash, type (email confirmation, password recovery, email change), validity, use | `token_hash`, `kind`, `expires_at`, `used_at`, `created_at` | Confirm the email, reset the password, change the email | C | Nobody through the app (only the hash is stored; the link goes by email) | AWS; email provider (carries the link) | Valid for 24 h (password recovery, 1 h) and single use. Expired ones, used or not, are deleted by the API's hourly routine up to one hour after they expire. Use deletes the link; new requests invalidate earlier ones; changing the password cancels a pending email change; deleted with the account |
| New pending email | `new_email` (email change) | Keep the address to be confirmed | C | Nobody through the app | AWS; email provider (the link goes to the new address and a notice without a link to the old one) | Same as the link |

Cleanup: the API's hourly routine (the same one that expires listings, also at startup) deletes every link past its deadline, of any type and account, used or not, so no expired link stays more than an hour. A pending email change whose link expired disappears with it. If the cleanup fails, it only produces a log and tries again the next hour.

### 3.7 Acceptance of the Terms

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Date of acceptance (UTC) and accepted version; the same date proves the declaration of being 18 or older, because sign-up requires both together | `users.terms_accepted_at` and `users.terms_version` (migration 000025) | Prove which text the person accepted and when; only people over 18 | C | Nobody through the app: the fields do not enter the API's JSON (neither `/me` nor the admin screens); they stay only in the database | AWS | While the account exists |

No IP or user-agent is recorded at acceptance, nor a hash of the text: the texts live in the repository and the git history proves what each version said. Accounts that existed before the change count as having accepted and as adults (the app is not live yet; the seed likewise). This line describes the behavior of that work; if it changes, fix it here.

### 3.8 IP address, access logs and attempt limits

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| IP, date and time, route, status and response time of each request | Output of the API's `gin.Logger()` (`router.go`); the access log of the `web` nginx (`frontend/nginx/00-log.conf`): IP, date and time, method, path **without the query string**, protocol, status, response size, user-agent and `X-Forwarded-For`; **no `Referer`** | Security, diagnosis and retention of access records | LI (see `legitimo-interesse.md`, section 4) | Whoever operates the infrastructure; no screen of the app | AWS (wherever the logs are stored; the go-live work defines it) | **30 days**, promised in the policy. The period and the disposal are met by the go-live infrastructure; without it, the code alone does not delete logs |
| IP and email in the attempt-limit counters | API memory (`internal/ratelimit`) | Curb brute force, spam and abuse (login, sign-up, password recovery, and others) | LI (security) | Nobody | None | Only in memory, windows of minutes to 1 hour; gone when the API restarts. It does not go to the database |
| Client IP via `X-Forwarded-For` | Header that nginx passes to the API | See the real IP behind the proxy | LI | Same | None | Same as the log |

The email is used as the key of the limits (per account), but the counter stores only the number of attempts and stays in memory.

API HTTP log: `gin.Logger()` records the IP, date and time, method, route, status and response time of each request; never the body nor the token. Basis: legitimate interest (security and operation). In dev, the log goes to the console and disappears. In prod, the retention decided is **30 days**.

nginx HTTP log: it records only the path, never the query string, which is where the tokens of one-time links go (section 3.6), nor the `Referer`; so no token stays in the access log. Exception: the nginx error log records the request line, with the query, on failures (upstream down, 400, 413); discarding or redacting it is up to the go-live infrastructure. nginx also sends `Referrer-Policy: no-referrer`, so the browser does not pass the URL with the token on to another site. Purpose: security and diagnosis. Retention: **30 days**, the same as the API log.

Without `SMTP_HOST` (development), the API prints the emails in the log, with the links hidden; that does not hold in production.

### 3.9 Browser

| Data | Where | Purpose | Basis | Who sees | Third party | Retention |
|---|---|---|---|---|---|---|
| Session (account data and the access tokens, 15 minutes, and refresh tokens, 7 days) | `localStorage`, key `cecap-auth` | Keep the person signed in | C | Only the person's browser | None | Until signing out, expiring or clearing the browser |
| Feed scope choice | `localStorage`, key `cecap-feed-scope` | Remember "Meu bairro" (my neighborhood), "Bairros vizinhos" (neighboring neighborhoods) or "Todos" (everyone) | C | Only the browser | None | Until clearing the browser. It does not go to the account |
| Copy of the app's files | Service worker cache (`public/sw.js`) | Open the installed app and work offline on the shell (the app's screens and files; API calls do not enter) | C | Only the browser | None | Replaced with each new version of the app |

The app uses no tracking cookies nor analytics, so it has no cookie banner (storage necessary to the service; the ANPD Cookie Guide was not consulted in the report, **to be confirmed**).

### 3.10 Emails sent (email provider)

Service messages, basis C: email confirmation, password recovery, email change (a link to the new one and a notice to the old one), listing expiry notice, suspension and reactivation, account deleted. Each one passes through the email provider with the recipient's address and the text. There is no marketing email.

## 4. Check against the migrations

| Migration | What it has | Record line |
|---|---|---|
| 000001, 000013 | `condominiums` (removed) | 3.1 (note "columns that are gone") |
| 000002 | `users` (name, email, hash, phone, WhatsApp, CEP, street, number, complement, neighborhood/city/state, `is_admin`, `created_at`) | 3.1 |
| 000003, 000012, 000017, 000018 | `listings` (title, description, price, photos, contacts, visibility, status, dates, category, period) | 3.2 |
| 000004, 000005, 000008 | verification (removed) | 3.1 (note) |
| 000006, 000009, 000011 | `neighborhoods`, `neighborhood_id` | 3.1 and 3.2 |
| 000007, 000016 | an enum value and the `unaccent` extension | no personal data |
| 000010, 000015, 000024 | `email_confirmed_at`, `password_changed_at`, `one_time_links` | 3.1 and 3.6 |
| 000014 | `neighborhood_borders` | Neighborhood data, no personal data |
| 000019 | `admin_actions` | 3.4 |
| 000020, 000021 | `listing_reports` | 3.3 and 3.5 |
| 000022 | `suspended_at`, `suspension_reason` | 3.1 |
| 000023 | `neighborhood_changed_at` | 3.1 |
| 000025 | `terms_accepted_at`, `terms_version` | 3.7 |

Later migrations are added here when they are created.

## 5. Open items this record assumes

- **Go-live infrastructure**: meets logs for 30 days and backups for 30 days (the mechanisms it needs to create are in `docs/deploy/README.md`, section "Retention"), names the email provider and declares the international transfer, if any.
- **Terms acceptance, photos without metadata, "Conta apagada" in the history**: acceptance with a UTC date and version, no IP; photos written by the server without metadata; "Conta apagada" in the history. The lines above already describe their result.
- **For the owner**: the retention period for received reports and for the admin history after deletion (today none).
- **For a lawyer**: the points marked "to be confirmed" and the gaps in section 16 of the report.
