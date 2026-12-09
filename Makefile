# Atalhos do ambiente local. Rode `make` para ver a lista.
# Portas vêm do .env da raiz (copie de .env.example); sem ele, valem os padrões abaixo.

-include .env

WEB_PORT           ?= 5173
API_PORT           ?= 8080
POSTGRES_PORT      ?= 5432
MINIO_API_PORT     ?= 9000
MINIO_CONSOLE_PORT ?= 9001
MAILPIT_SMTP_PORT  ?= 1025
MAILPIT_UI_PORT    ?= 8025
JWT_SECRET         ?= segredo-local-de-desenvolvimento-com-32-caracteres

# Limites de tentativas do `make dev` (os mesmos do docker-compose.yml): por IP e por usuário
# altos no local, menos o de anúncios com contato aberto, que fica em 3 para a collection do Postman
# provar o `contact_limit`; os por e-mail e TRUSTED_PROXIES vêm do .env, e vazios valem os
# padrões de produção do config.go.
RATE_LOGIN_PER_IP            ?= 1000
RATE_REGISTER_PER_IP         ?= 1000
RATE_EMAIL_LINK_PER_IP       ?= 1000
RATE_LINK_USE_PER_IP         ?= 1000
RATE_LISTING_CREATE_PER_USER ?= 1000
RATE_HIGHLIGHT_SUBMIT_PER_USER ?= 1000
RATE_CONTACT_VIEWS_PER_USER  ?= 3

# Exporta as portas para o docker compose e para os processos do `make dev`.
export WEB_PORT API_PORT POSTGRES_PORT MINIO_API_PORT MINIO_CONSOLE_PORT MAILPIT_SMTP_PORT MAILPIT_UI_PORT JWT_SECRET

COMPOSE     := docker compose
COMPOSE_APP := docker compose --profile app

# Ambiente da API e do seed rodando fora do Docker (`make dev`).
DEV_ENV := APP_ENV=development DATABASE_URL="postgres://cecap:cecap@localhost:$(POSTGRES_PORT)/cecap?sslmode=disable" \
	JWT_SECRET="$(JWT_SECRET)" PORT=$(API_PORT) GIN_MODE=debug APP_URL=http://localhost:$(WEB_PORT) \
	S3_BUCKET=cecap-uploads S3_REGION=us-east-1 S3_ENDPOINT=http://localhost:$(MINIO_API_PORT) \
	S3_PUBLIC_URL=http://localhost:$(MINIO_API_PORT)/cecap-uploads \
	AWS_ACCESS_KEY_ID=cecap AWS_SECRET_ACCESS_KEY=cecap12345 \
	SMTP_HOST=localhost SMTP_PORT=$(MAILPIT_SMTP_PORT) FROM_EMAIL=noreply@cecap.example \
	RATE_LOGIN_PER_IP=$(RATE_LOGIN_PER_IP) RATE_REGISTER_PER_IP=$(RATE_REGISTER_PER_IP) \
	RATE_EMAIL_LINK_PER_IP=$(RATE_EMAIL_LINK_PER_IP) RATE_LINK_USE_PER_IP=$(RATE_LINK_USE_PER_IP) \
	RATE_LISTING_CREATE_PER_USER=$(RATE_LISTING_CREATE_PER_USER) \
	RATE_HIGHLIGHT_SUBMIT_PER_USER=$(RATE_HIGHLIGHT_SUBMIT_PER_USER) \
	RATE_CONTACT_VIEWS_PER_USER=$(RATE_CONTACT_VIEWS_PER_USER) \
	RATE_LOGIN_FAILURES_PER_EMAIL=$(RATE_LOGIN_FAILURES_PER_EMAIL) \
	RATE_EMAIL_LINK_PER_EMAIL=$(RATE_EMAIL_LINK_PER_EMAIL) TRUSTED_PROXIES="$(TRUSTED_PROXIES)"

.DEFAULT_GOAL := help
.PHONY: help up down seed dev infra reset logs test urls

help: ## Lista os comandos
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  make %-7s %s\n", $$1, $$2}'

up: ## Sobe tudo no Docker (infra, API, frontend) e popula os dados de exemplo
	$(COMPOSE_APP) up -d --build
	@$(COMPOSE_APP) wait seed >/dev/null || { $(COMPOSE_APP) logs seed; exit 1; }
	@$(COMPOSE_APP) logs --no-log-prefix seed
	@$(MAKE) --no-print-directory urls

seed: ## Popula (ou completa) os dados de exemplo sem duplicar nada
	$(COMPOSE) up -d --wait postgres minio mailpit
	$(COMPOSE) run --rm minio-init
	$(COMPOSE_APP) run --rm --no-deps --build seed

infra: ## Sobe só Postgres, MinIO e Mailpit e espera ficarem prontos
	$(COMPOSE) up -d --wait postgres minio mailpit
	$(COMPOSE) run --rm minio-init

dev: infra ## Infra no Docker + API e frontend locais com hot reload (Ctrl+C encerra)
	@$(COMPOSE_APP) stop api web seed >/dev/null 2>&1 || true
	@[ -d frontend/node_modules ] || (cd frontend && npm install)
	cd backend && env $(DEV_ENV) go run ./cmd/seed
	@$(MAKE) --no-print-directory urls
	@trap 'kill 0' INT TERM EXIT; \
	(cd backend && env $(DEV_ENV) go run ./cmd/api) & \
	(cd frontend && npm run dev -- --port $(WEB_PORT) --strictPort) & \
	wait

down: ## Para os containers (mantém os dados)
	$(COMPOSE_APP) down

reset: ## Apaga containers E dados (banco e arquivos) para recomeçar do zero
	@echo "Apagando containers e volumes (banco e MinIO)..."
	$(COMPOSE_APP) down -v --remove-orphans

logs: ## Acompanha os logs da API e do frontend em Docker
	$(COMPOSE_APP) logs -f api web

test: ## Roda os testes do backend (com Postgres) e do frontend
	$(COMPOSE) up -d --wait postgres
	cd backend && TEST_DATABASE_URL="postgres://cecap:cecap@localhost:$(POSTGRES_PORT)/cecap_test?sslmode=disable" go test ./...
	cd frontend && npm test -- --run

urls:
	@printf '\n  App:            http://localhost:%s\n' $(WEB_PORT)
	@printf '  API:            http://localhost:%s\n' $(API_PORT)
	@printf '  Mailpit:        http://localhost:%s\n' $(MAILPIT_UI_PORT)
	@printf '  Console MinIO:  http://localhost:%s  (cecap / cecap12345)\n' $(MINIO_CONSOLE_PORT)
	@printf '  Contas:         admin@ | morador@ | vizinho@ | miriam@ | cunha@cecap.dev — senha senha12345\n\n'
