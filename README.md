# Cecap Marketplace

Marketplace de bairro que nasceu no Parque Cecap (Guarulhos) e está aberto a qualquer bairro: vitrine pública de anúncios entre vizinhos. O bairro vem do CEP do cadastro e decide só quem vê o contato "Só do meu bairro"; qualquer bairro publica. API em Go (Gin) + PostgreSQL + armazenamento S3; frontend em React (PWA instalável).

## Sobre esta cópia (portfólio)

Cópia do projeto sem histórico e sem dados pessoais: contas, telefones e fotos da seed são fictícios, e o caminho do módulo Go, o domínio e o usuário do GitHub foram trocados por valores genéricos (`example.com`, `cecap.example`). Foi construída por uma pessoa, com IA como parceira de desenvolvimento, e o fluxo que mantém isso confiável está versionado aqui:

| Onde | O que mostra |
|---|---|
| `AGENTS.md` | Contexto do projeto e regras de negócio que não podem ser enfraquecidas, lidos por qualquer agente |
| `.claude/skills/nova-historia` | Conversa curta com o dono, rascunho e só então cria a issue com subtarefas |
| `.claude/skills/implementar-historia` | Implementa uma história até o PR: subtarefa por subagente, revisão, definição de pronto; nunca faz merge |
| `.claude/agents/` | `implementador` (testes primeiro), `revisor` (só lê, devolve aprovado ou achados) e `executor` (roda comandos e devolve a evidência) |
| `.claude/hooks/` | Guarda-corpos determinísticos (por exemplo, impedem editar migration aplicada), com testes em `testar-hooks.sh` |
| `docs/superpowers/specs` e `plans` | Decisão escrita antes do código |
| `docs/regras/` | Contrato de cada regra de negócio, mantido junto com o código |
| `.github/workflows/ci.yml` | Backend com Postgres, frontend, validador de issues, testes dos hooks e gitleaks |

O produto é construído **com** IA; o único recurso voltado a assistentes de IA no produto é o `/llms.txt`.

## Rodar localmente

Pré-requisito: Docker. Um comando sobe tudo e popula os dados de exemplo:

```bash
make up
```

Abra http://localhost:5173 e entre com `morador@cecap.dev` / `senha12345`.

| Comando | O que faz |
|---|---|
| `make up` | Infra + API + frontend no Docker e seed dos dados de exemplo |
| `make dev` | Infra no Docker + API e frontend locais com hot reload (requer Go e Node) |
| `make seed` | Recria dados de exemplo que estiverem faltando, sem duplicar nada |
| `make down` / `make reset` | Para os containers / apaga também os dados |
| `make test` | Testes do backend e do frontend |

**Atualizando de uma versão antiga (com verificação por boleto, ou com a regra Cecap/satélite):** recrie o banco local com `make reset && make up`. O seed é idempotente por e-mail e título, então não reescreve os dados de exemplo antigos. Se preferir manter o volume, remova só os boletos do bucket local:

```bash
docker compose run --rm --entrypoint sh minio-init -c "mc alias set local http://minio:9000 cecap cecap12345 && mc rm --recursive --force local/cecap-uploads/verifications/"
```

Contas criadas pelo seed (senha `senha12345`):

| Conta | Bairro | Para testar |
|---|---|---|
| `admin@cecap.dev` | Parque Cecap | painel admin |
| `morador@cecap.dev` | Parque Cecap | vê o contato "Só do meu bairro" dos anúncios do Parque Cecap |
| `vizinho@cecap.dev` | Vila Barros | outro bairro: não vê o contato "Só do meu bairro" do Parque Cecap |
| `miriam@cecap.dev` | Vila Miriam | mais um bairro, com um anúncio |
| `cunha@cecap.dev` | Cunha (cidade toda) | cidade com CEP único: a cidade inteira é o bairro |

Todas publicam. Também são criados 10 anúncios, nas duas visibilidades de contato, em todas as categorias e estados.

Portas ocupadas? Copie `.env.example` para `.env` e troque só as que conflitam (por exemplo, `MAILPIT_UI_PORT=8026`).

O passo a passo completo está em [docs/testing/GUIA-DE-TESTES.md](docs/testing/GUIA-DE-TESTES.md): contas, endpoints, collection do Postman, consultas no banco e problemas comuns.

### Serviços locais

| Serviço | Endereço |
|---|---|
| App | http://localhost:5173 |
| API | http://localhost:8080 |
| Console do MinIO | http://localhost:9001 (cecap / cecap12345) |
| Mailpit (e-mails enviados) | http://localhost:8025 |

## Testes

Backend (sem `TEST_DATABASE_URL`, os testes de repository são pulados):

```bash
docker compose up -d postgres
cd backend
export TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable"
go test ./...
```

Frontend:

```bash
cd frontend && npm test -- --run
```

## Bairros: quem pode o quê

O bairro é identificado pelo CEP do cadastro (o backend consulta o ViaCEP); bairro que ainda não existe é criado na hora, e CEP sem bairro (cidade com CEP único) faz da cidade inteira o bairro, como "Cunha (cidade toda)". Nenhum bairro tem mais direitos que outro: qualquer pessoa com cadastro completo (nome, e-mail confirmado, telefone ou WhatsApp) publica. Quem anuncia escolhe quem vê o contato (padrão: "Só do meu bairro"); o anúncio inteiro é sempre público.

| Quem está olhando | Publicar anúncio | Contato "Todos" | Contato "Só do meu bairro" |
|---|---|---|---|
| Visitante sem conta | não | não | não |
| Logado, e-mail ainda não confirmado | não | não | não |
| Logado e confirmado, de outro bairro | sim | sim | não |
| Logado e confirmado, do bairro do anúncio | sim | sim | sim |

O dono sempre vê o próprio contato. Quem não pode publicar não vê "+ Anunciar" e a API responde 403 dizendo o que falta. Detalhes, CEPs de referência e o roteiro de teste por bairro estão no [guia de testes](docs/testing/GUIA-DE-TESTES.md#4-contas-para-logar).

## Tornar alguém admin

```sql
UPDATE users SET is_admin = true WHERE email = '...';
```

A API passa a aceitar as rotas de admin no próximo refresh de token (até 15 min), mas o painel Admin só aparece depois que a pessoa sair e entrar de novo (o app lê `is_admin` salvo no login).

```bash
docker compose exec postgres psql -U cecap -d cecap -c "UPDATE users SET is_admin = true WHERE email = 'fulano@exemplo.com'"
```

## Deploy (Railway ou Render)

**Backend** — pelo `backend/Dockerfile` (as migrations já vão embutidas no binário). Configure as variáveis de `backend/.env.example` apontando para:

- um Postgres gerenciado (`DATABASE_URL`);
- um bucket S3 (ou compatível, como R2/B2: `S3_ENDPOINT` e `S3_PUBLIC_URL`) com leitura pública nos prefixos `listings/` (fotos dos anúncios) e `highlights/` (banner e fotos dos destaques);
- um SMTP real (`SMTP_*`, `FROM_EMAIL`);
- `GIN_MODE=release`, um `JWT_SECRET` aleatório com 32+ caracteres e `APP_URL` com a URL pública do frontend.

Build local da imagem (use a mesma versão do `go` do `go.mod`):

```bash
cd backend && docker build --build-arg GO_VERSION=$(go mod edit -json | sed -nE 's/.*"Go": "([0-9]+\.[0-9]+).*/\1/p') -t cecap-api .
# Linux:
docker run --rm --network host --env-file .env cecap-api
# macOS: use -p 8080:8080 e, no .env, troque localhost por host.docker.internal (DATABASE_URL, S3_ENDPOINT, SMTP_HOST)
curl -s localhost:8080/health   # ok
```

O `--env-file` do Docker não aceita comentários na mesma linha da variável; por isso o `.env.example` mantém os comentários em linhas separadas.

**Frontend** — site estático: `npm run build` e publicar `dist/`, com `VITE_API_URL=https://<api>` definida no build e rewrite de todas as rotas para `/index.html`.

## Roteiro E2E manual

Uma passada completa antes de divulgar. O roteiro por bairro, conta a conta, está na seção 5.1 do [guia de testes](docs/testing/GUIA-DE-TESTES.md).

| # | Fluxo | Passos | Esperado |
|---|---|---|---|
| 1 | Navegar sem login | abrir a home anônimo | feed com anúncios ativos, mais novos primeiro, com o bairro de cada anunciante |
| 2 | Contato sem conta | abrir anúncios anônimo | nenhum contato aparece; "Entre ou crie uma conta para ver o contato" |
| 3 | Cadastro + CEP | `/register` com `07190-050` | endereço preenchido ("Parque Cecap"); conta criada, sem "+ Anunciar" até confirmar o e-mail |
| 4 | Cadastro em bairro novo | `/register` com `07120-000` (Jardim Pinhal), confirmar o e-mail | conta criada; depois de confirmar, "+ Anunciar" aparece e o anúncio sai com "Jardim Pinhal" |
| 5 | Anunciar de outro bairro | `vizinho@cecap.dev` cria anúncio com 3 fotos | aparece no feed com "Vila Barros"; contato "Só do meu bairro" por padrão |
| 6 | Contato "Só do meu bairro" | abrir o "Sofá 3 lugares" como `vizinho@` e como `morador@` | oculto para o vizinho ("Contato disponível só para moradores de Parque Cecap"); visível para o morador |
| 7 | Moderação | admin remove anúncio com motivo | some do feed; dono recebe e-mail |
| 8 | Expiração | forçar `expires_at` (abaixo) | aviso 3 dias antes (uma vez); depois "Expirado"; "Renovar" reativa por 30 dias |
| 9 | Sessão longa | esperar 15+ min com a aba aberta e navegar | continua logado (refresh) |
| 10 | Instalar | "Adicionar à tela inicial" no celular | abre em tela cheia com ícone |

Forçar expiração (o job roda na subida do backend e de hora em hora, então reinicie a API depois de cada comando):

```bash
# aviso "expira em 3 dias"
docker compose exec postgres psql -U cecap -d cecap -c \
  "UPDATE listings SET expires_at = NOW() + interval '2 days' WHERE title = 'Sofá 3 lugares'"
# expirar de fato
docker compose exec postgres psql -U cecap -d cecap -c \
  "UPDATE listings SET expires_at = NOW() - interval '1 hour' WHERE title = 'Sofá 3 lugares'"
```
