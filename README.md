# Cecap Marketplace

[![CI](https://github.com/PauloMarcusso/cecap-marketplace-demo/actions/workflows/ci.yml/badge.svg)](https://github.com/PauloMarcusso/cecap-marketplace-demo/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-Gin-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React_19-Vite-61DAFB?logo=react&logoColor=black)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![PWA](https://img.shields.io/badge/PWA-installable-5A0FC8)

**Neighborhood classifieds.** People who live nearby post and find what they need: items for sale, rentals, services, giveaways, wanted ads and real estate. It started in Parque Cecap (Guarulhos, SP, Brazil) and is open to any neighborhood, with no neighborhood having more rights than another.

It is more than a CRUD app: the neighborhood comes from the postal code (CEP), contact details only show to people entitled to see them, every admin action leaves a trail, and privacy (Brazil's LGPD) is part of the design, not bolted on later.

> This is a public copy of the project, with no history and no personal data. Accounts, phone numbers and photos are fictional. There is no live instance: run it locally with one command (below). The app's user interface is in Brazilian Portuguese, because it is built for Brazilian neighbors; the documentation is in English.

![Home page with search, a carousel of sponsored highlights and category filters](docs/img/home.png)

| A listing as seen by someone with an account and a confirmed email | Admin panel |
|---|---|
| ![Listing detail with the contact unlocked and a summary of who is selling](docs/img/detalhe-contato.png) | ![Admin overview with pending items and numbers](docs/img/admin.png) |

Without an account, the same listing does not show the contact: the rule runs in the backend.

## Quick start (2 minutes)

Requirement: Docker.

```bash
make up
```

Open http://localhost:5173 and sign in with `morador@cecap.dev` / `senha12345`. The command starts Postgres, MinIO (S3), Mailpit (emails), the API and the frontend, and loads sample data.

| Account (password `senha12345`) | What to look at |
|---|---|
| `morador@cecap.dev` | Parque Cecap: sees the "Só do meu bairro" (neighborhood only) contact on that neighborhood's listings |
| `vizinho@cecap.dev` | Vila Barros: another neighborhood, does not see that contact |
| `admin@cecap.dev` | Admin panel: reports, listings, users, neighborhoods, highlights and history |
| `cunha@cecap.dev` | Cunha, a town with a single postal code: the whole city is the neighborhood |

Emails the app sends (confirmation, password recovery) show up at http://localhost:8025.

## What the product does

- **Feed by scope:** only my neighborhood, my neighborhood and its neighbors, or everyone. Borders between neighborhoods are data, never inferred by code.
- **Protected contact:** without an account, nobody sees a phone number or WhatsApp. The rule runs in the backend; the frontend only reflects it.
- **Publishing with photos:** the server parses the image and stores it without metadata (EXIF and GPS are dropped); fake images are refused. The owner adjusts the framing on the device.
- **Moderation:** reports go to an admin queue, accounts can be suspended, duplicate neighborhoods can be merged, and every action records a reason.
- **Sponsored highlights:** events and promos approved by an admin, shown in a home carousel, always labeled "Patrocinado" (sponsored).
- **Sharing:** links with a preview (Open Graph), `sitemap.xml` and `llms.txt` for AI assistants.
- **Installable PWA**, with terms of use, a privacy policy and self-service account deletion.

## Architecture

```mermaid
flowchart LR
  U[Browser / PWA] -->|HTTPS, JWT| API
  subgraph Go backend
    API[Gin handlers<br/>thin] --> S[Services<br/>business rules]
    S -->|interfaces in ports.go| R[(Repository<br/>PostgreSQL)]
    S --> ST[Storage<br/>S3 / MinIO]
    S --> M[Email<br/>SMTP]
    S --> A[Address<br/>ViaCEP]
  end
```

- **Backend:** Go (Gin) + PostgreSQL. Services depend on interfaces declared by whoever consumes them (`internal/service/ports.go`); the implementations (Postgres, S3, SMTP, ViaCEP) and an in-memory `memstore` for tests live outside the services. Handlers only translate HTTP.
- **Frontend:** React 19, Vite and Tailwind; session in Zustand; tests with Vitest and MSW.
- **Data:** 30 numbered SQL migrations, applied when the API starts. An applied migration is never edited: the next one is added.
- **Numbers:** about 15 thousand lines of Go and 11 thousand of TypeScript (without tests), around 800 backend test functions and 1,145 frontend tests.

## Engineering decisions

| Decision | Why |
|---|---|
| The neighborhood comes from the CEP through ViaCEP, never from text the browser sends | A client cannot claim to live in a neighborhood. A CEP with no neighborhood becomes "whole city". |
| Contact visibility and email confirmation are read from the database on every request, not from the token | Suspending, demoting or confirming takes effect on the next call, without waiting for a token to expire. |
| Contact redaction (`redactContact`) lives only in the backend | Moving that check to the frontend would expose the data. The listing feed never carries a phone number; only the detail does, with a per-account limit. |
| An admin action and its `admin_actions` row share one transaction | There is no action without a trail. No route deletes or edits that history. |
| Attempt limits per IP, email and user, without revealing whether an account exists | Prevents account enumeration. All of them are described in [docs/regras/limites-de-tentativas.md](docs/regras/limites-de-tentativas.md). |
| Neighborhood borders stored as data (`neighborhood_borders`) | No rule infers adjacency from names or CEPs; admins edit it in the panel. |
| Account deletion keeps the admin history without identifying the person | Balances auditing and LGPD: the label becomes "Conta apagada" (deleted account). |

Each business rule has its contract in [docs/regras/](docs/regras/) (routes, fields, error codes) and changes together with the code.

## How it was built, with AI

The product is built **with** AI, and what keeps that reliable is versioned here. The only AI-facing feature in the product itself is `/llms.txt`.

| Where | What it shows |
|---|---|
| [`AGENTS.md`](AGENTS.md) | Project context and business rules that must not be weakened, read by any agent |
| [`.claude/skills/nova-historia`](.claude/skills/nova-historia/SKILL.md) | A short conversation with the owner, a draft, and only then creates the story (an issue with subtasks) |
| [`.claude/skills/implementar-historia`](.claude/skills/implementar-historia/SKILL.md) | Implements a story through to the PR: one subagent per subtask, review, definition of done; never merges |
| [`.claude/agents/`](.claude/agents/) | `implementador` (tests first), `revisor` (read-only, returns approved or findings), `executor` (runs commands and returns only the evidence) |
| [`.claude/hooks/`](.claude/hooks/) | Deterministic guardrails, for example blocking edits to an applied migration, tested by `testar-hooks.sh` |
| [`docs/superpowers/`](docs/superpowers/) | Specs and plans written before the code |

The AI writes; the rules, tests, hooks and review are what hold the result up.

## Quality

CI (`.github/workflows/ci.yml`) runs on every PR and every push to `main`: `gofmt`, `go vet`, backend tests against Postgres (repository tests may not be skipped), frontend tests, lint and build, the issue validator, the hooks tests and `gitleaks` over the whole history.

Locally:

```bash
make test    # backend against Postgres + frontend
```

To run only one part:

```bash
docker compose up -d postgres
cd backend && TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable" go test ./...
cd frontend && npm test -- --run
```

Without `TEST_DATABASE_URL`, repository tests are skipped, so a green run without it proves less.

## Status and limits

- There is no public instance. The deploy guides in [docs/deploy/](docs/deploy/) describe the path to AWS (VPC, RDS, S3), designed for a single API instance (attempt limits and the expiry job are in memory).
- Highlights: request, approval, public page and carousel are done; metrics and reporting a highlight come later.
- No payments: the goal is to bring neighbors together, not to intermediate sales.

## More documentation

- [docs/lgpd/](docs/lgpd/): record of processing operations, legitimate interest and incident plan.
- [docs/design-system.md](docs/design-system.md) and [docs/ux-ui/](docs/ux-ui/): visual decisions.
