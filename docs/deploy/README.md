# Deploy and configuration

Production-readiness work. This document holds the environments, the variables and the deploy policies. What is specific to AWS (commands, service names, console) lives in the per-phase AWS go-live guides, which are not part of this copy; this document only points to them.

## Environments

- **Dev (local):** `docker-compose.yml` and `.env` (copied from `.env.example`), as described in the root `README.md` and in `AGENTS.md` (Commands). `APP_ENV` stays `development` (the default).
- **Prod (AWS):** defined and assembled in the go-live guides. Secrets only in the hosting's secrets manager (Parameter Store); never in a repository file.
- There is no staging.

## Variables

All the ones read by `config.Load` (`backend/internal/config/config.go`) are in the table. The default values are in the code.

| Variable | Source in dev | Source in prod | Secret? | What it does |
|---|---|---|---|---|
| `APP_ENV` | `.env` / `docker-compose.yml` | service environment variable | No | `development` (default) or `production`; any other value is refused. In `production` it turns on the refusals below |
| `DATABASE_URL` | `.env` / `docker-compose.yml` | Parameter Store | Yes (embeds the password) | PostgreSQL connection. Required. In `production` it needs `sslmode=require`, `verify-ca` or `verify-full` |
| `JWT_SECRET` | `.env` / `docker-compose.yml` | Parameter Store | Yes | Signs the tokens. Required, at least 32 characters; in `production` the example value is refused |
| `PORT` | `docker-compose.yml` (8080); `make dev`: code default (8080) | service environment variable | No | API port |
| `APP_URL` | `docker-compose.yml` (built from `WEB_PORT` in `.env`); `make dev`: code default (`http://localhost:5173`) | service environment variable | No | App address, used in the links in emails. In `production` it must start with `https://` |
| `VIACEP_URL` | not set in dev (uses the code default) | service environment variable | No | ViaCEP address; in `production` it must start with `https://` |
| `FEED_FILL_MIN` | `docker-compose.yml` (default 8; `.env` overrides) | service environment variable | No | Feed minimum before filling in with neighbors (`docs/regras/feed.md`) |
| `RATE_LOGIN_PER_IP` | `docker-compose.yml` (default 1000; `.env` overrides) | service environment variable | No | Login limit per IP |
| `RATE_LOGIN_FAILURES_PER_EMAIL` | `docker-compose.yml` (empty: uses the code default, 5); `.env` overrides | service environment variable | No | Wrong-password failures per email |
| `RATE_REGISTER_PER_IP` | `docker-compose.yml` (default 1000; `.env` overrides) | service environment variable | No | Sign-ups per IP |
| `RATE_EMAIL_LINK_PER_EMAIL` | `docker-compose.yml` (empty: uses the code default, 3); `.env` overrides | service environment variable | No | Link requests per email |
| `RATE_EMAIL_LINK_PER_IP` | `docker-compose.yml` (default 1000; `.env` overrides) | service environment variable | No | Link requests per IP |
| `RATE_LINK_USE_PER_IP` | `docker-compose.yml` (default 1000; `.env` overrides) | service environment variable | No | Use of a one-time link per IP |
| `RATE_LISTING_CREATE_PER_USER` | `docker-compose.yml` (default 1000; `.env` overrides) | service environment variable | No | Listings created per user |
| `RATE_HIGHLIGHT_SUBMIT_PER_USER` | `docker-compose.yml` (default 1000; `.env` overrides) | service environment variable | No | Highlight submissions per user |
| `RATE_CONTACT_VIEWS_PER_USER` | `docker-compose.yml` (default 3; `.env` overrides) | service environment variable | No | Contacts of different listings opened per user |
| `TRUSTED_PROXIES` | `docker-compose.yml` (empty; `.env` overrides) | service environment variable | No | Proxies from which `X-Forwarded-For` is accepted; whatever sits in front of the API must be here. Required in `production` |
| `S3_BUCKET` | `docker-compose.yml` (`cecap-uploads`) | service environment variable | No | Photo bucket. Required in `production` |
| `S3_REGION` | `docker-compose.yml` (`us-east-1`) | service environment variable | No | Bucket region. In `production`, `sa-east-1` |
| `GIN_MODE` | `docker-compose.yml` (`${GIN_MODE:-debug}`; do not touch) | service environment variable (`release`) | No | Gin mode. In `production`, `release` |
| `S3_ENDPOINT` | `docker-compose.yml` (internal MinIO) | always empty in prod | No | S3-compatible endpoint; dev only (MinIO). In `production`, if set, it must start with `https://` |
| `S3_PUBLIC_URL` | `docker-compose.yml` (built from `MINIO_API_PORT` in `.env`) | service environment variable | No | Public address of the photos |
| `AWS_ACCESS_KEY_ID` | `docker-compose.yml` (`cecap`, valid only for MinIO) | empty: the task's IAM role provides the credentials | No | S3 access key; dev only (MinIO). Empty, the SDK uses the default chain |
| `AWS_SECRET_ACCESS_KEY` | `docker-compose.yml` (`cecap12345`, valid only for MinIO) | empty: the task's IAM role provides the credentials | No | S3 access key secret; dev only (MinIO) |
| `SMTP_HOST` | `docker-compose.yml` (`mailpit`); `make dev`: empty (emails go to the log) | service environment variable | No | SMTP server. Required in `production` |
| `SMTP_PORT` | `docker-compose.yml` (`1025`); `make dev`: empty | service environment variable | No | SMTP port (code default 587) |
| `SMTP_USER` | not set in dev (Mailpit does not authenticate) | service environment variable | No | SMTP user |
| `SMTP_PASS` | not set in dev (Mailpit does not authenticate) | Parameter Store | Yes | SMTP password |
| `FROM_EMAIL` | `docker-compose.yml` (`noreply@cecap.example`) | service environment variable | No | Sender of the emails |
| `SUPPORT_EMAIL` | not set in dev (uses the code default, `suporte@cecap.example`) | service environment variable | No | Support and data-protection-officer contact. Required in `production` (no code default) |

In prod, `APP_ENV=production`, and the API refuses to start if any of these is missing (`config.validateEnv`, the message names the variable): `JWT_SECRET` different from the example value, `SMTP_HOST`, `S3_BUCKET`, `APP_URL` with `https://`, `TRUSTED_PROXIES` not empty, `GIN_MODE=release`, `S3_REGION=sa-east-1`, `SUPPORT_EMAIL` not empty, `DATABASE_URL` with `sslmode=require`, `verify-ca` or `verify-full` (read the way pgx reads it, so `PGSSLMODE` from the environment also counts), `VIACEP_URL` with `https://` and `S3_ENDPOINT`, when set, with `https://` (empty is accepted: native S3). The seed (`cmd/seed`) runs only in dev: it requires an explicit `APP_ENV=development` and refuses any other value, including a missing variable, without touching the database.

## How to generate secrets

```bash
openssl rand -base64 48 | cut -c1-48    # JWT_SECRET
```

In production `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` stay empty: the API uses the task's IAM role to talk to S3. `DATABASE_URL` and the SMTP password come from the database and the email provider; how to create and store them is in the go-live guides. Never paste a secret into the repository, a commit, a PR, an issue or a log (gitleaks runs in CI on every PR and on `main`). A leaked secret: `docs/lgpd/plano-de-incidentes.md`.

## Deploy

A PR with green CI, merge to `main`, image built and promoted in prod (details in the go-live guides). The API applies the migrations when it starts (as in dev), which is why the compatibility rule below applies.

The API in prod runs as **a single instance**: `cmd/api` runs the hourly expiry job (listings, highlights and one-time links), and two or more replicas would duplicate the job and its consequences (ending highlights, `admin_actions`, deleting expired links). Before scaling, the job has to leave the API (a queue or a separate service).

## Rollback

Going back is republishing the previous image. Never run a migration `down` in prod.

## Migrations

- Each migration is compatible with the previous version of the API: expand first (a new column or table, nullable or with a default) and contract in a later version (remove what nobody uses anymore).
- In prod, never `down`.
- Before a deploy with a migration, a database snapshot.
- An applied migration is not edited: the next pair is created (`AGENTS.md`, Database).

## CORS

Decision: it stays open. The API authenticates by a token in the `Authorization` header and uses no cookies, so there is no credential the browser attaches on its own; restricting CORS would only stop calls from other sites in the browser, not from other clients. The detail is in `AGENTS.md` (Backend architecture). Restricting it is out of scope.

## Security headers

The `web` nginx (`frontend/nginx/headers.conf`, copied to `/etc/nginx/snippets/` and included in the `server` and in each `location` with its own `add_header`) sends, with `always`, on every response (including proxied ones): `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` and a `Permissions-Policy` with camera, microphone and geolocation turned off. A new `location` with its own `add_header` has to repeat the `include`, otherwise it loses these headers.

The nginx access log does not record the query string nor the `Referer` (`frontend/nginx/00-log.conf`), so that the token of one-time links does not end up in a log. The nginx `error_log`, however, records the request line with the query when there is a failure (502, timeout, 400/413) and cannot be sanitized in nginx: the log infrastructure must discard it or redact the query. See `docs/lgpd/registro-de-operacoes.md`, 3.8.

HSTS and CSP are not in nginx: they will be configured in CloudFront, where TLS terminates, in the go-live work. A badly calibrated CSP breaks the PWA, so it is left for there, with time to test.

## Retention

A prerequisite for go-live: the Privacy Policy (`frontend/src/pages/PrivacyPage.tsx`) promises periods that the code alone does not meet (it does not delete logs, object versions or backups). Each promise below needs a mechanism in the infrastructure; without it, the Policy promises what is not done. This document says what must exist; how to create it is in the go-live guides. What each piece of data is and why it is kept: `docs/lgpd/registro-de-operacoes.md` (3.5 and 3.8).

| Policy promise | Where | Mechanism that meets it |
|---|---|---|
| Access logs (IP, date and time, address accessed): 30 days | §3 (table), §7 and §8 | The API logs (`gin.Logger()`) and the `web` nginx's go to a central log group with **30-day retention**. No log destination without a period (neither a file nor an export bucket) |
| The same promise, for the nginx `error_log`, which records the query with the token of one-time links | §3 and §7 | That log cannot stay past 30 days nor be read as if it were clean: discard it (do not send it to the log group) or redact the query before storing (see "Security headers" above) |
| The same promise, for the containers' local logs | §7 | Each container's log driver with `max-size` and `max-file` set, so the host disk does not grow without limit. This limits size, not age: with little traffic the file may keep IPs for more than 30 days. That is why the period holds through the central log group (row above); the local log is only a buffer and needs cleanup by time (or a size dimensioned to rotate in under 30 days) |
| Photos: "deleted soon after" the person removes the photo, the listing or the account; they may stay in backups for up to 30 days | §7 and §8 | A bucket lifecycle that **does not keep old versions for more than 30 days** (expiry of noncurrent versions and cleanup of incomplete uploads) or versioning turned off. Without it, the deleted photo stays in the bucket as an old version |
| Backups: "deleted data disappears from them within 30 days" | §7 and §8 | **30-day** retention on the automatic backups and the database snapshots, including manual ones (the snapshot before a migration, in "Migrations", also expires in 30 days or is deleted). A copy older than that does not exist |

After restoring a backup, the account deletions made since its date need to be reapplied: `docs/lgpd/plano-de-incidentes.md`, "Restoring a backup".
