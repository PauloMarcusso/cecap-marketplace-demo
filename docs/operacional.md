# Guia operacional

Material de apoio tirado do README: atualização de versão antiga, como tornar alguém admin, deploy e o roteiro E2E manual.

## Atualizando de uma versão antiga

Se você vem de uma versão com verificação por boleto, ou com a regra Cecap/satélite, recrie o banco local com `make reset && make up`. O seed é idempotente por e-mail e título, então não reescreve os dados de exemplo antigos. Se preferir manter o volume, remova só os boletos do bucket local:

```bash
docker compose run --rm --entrypoint sh minio-init -c "mc alias set local http://minio:9000 cecap cecap12345 && mc rm --recursive --force local/cecap-uploads/verifications/"
```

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
