# Deploy e configuração

História #191 (prontidão para produção). Aqui ficam os ambientes, as variáveis e as políticas de deploy. O que é específico da AWS (comandos, nomes de serviços, console) fica nos guias da #86, por fase; este documento só aponta para eles.

## Ambientes

- **Dev (local):** `docker-compose.yml` e `.env` (copiado de `.env.example`), como descrito no `README.md` da raiz e no `AGENTS.md` (Commands). `APP_ENV` fica `development` (padrão).
- **Prod (AWS):** definido e montado na #86. Segredos só no gerenciador de segredos da hospedagem (Parameter Store, #86); nunca em arquivo do repositório.
- Não há homologação.

## Variáveis

Todas as lidas por `config.Load` (`backend/internal/config/config.go`) estão na tabela. Os valores padrão estão no código.

| Variável | Origem em dev | Origem em prod | Segredo? | O que faz |
|---|---|---|---|---|
| `APP_ENV` | `.env` / `docker-compose.yml` | variável de ambiente do serviço | Não | `development` (padrão) ou `production`; outro valor é recusado. Em `production` ativa as recusas abaixo |
| `DATABASE_URL` | `.env` / `docker-compose.yml` | Parameter Store (#86) | Sim (embute a senha) | Conexão com o PostgreSQL. Obrigatória. Em `production` precisa de `sslmode=require`, `verify-ca` ou `verify-full` |
| `JWT_SECRET` | `.env` / `docker-compose.yml` | Parameter Store (#86) | Sim | Assina os tokens. Obrigatória, mínimo 32 caracteres; em `production` o valor de exemplo é recusado |
| `PORT` | `docker-compose.yml` (8080); `make dev`: padrão do código (8080) | variável de ambiente do serviço | Não | Porta da API |
| `APP_URL` | `docker-compose.yml` (monta a partir de `WEB_PORT` do `.env`); `make dev`: padrão do código (`http://localhost:5173`) | variável de ambiente do serviço | Não | Endereço do app, usado nos links dos e-mails. Em `production` precisa começar com `https://` |
| `VIACEP_URL` | não setada em dev (usa o padrão do código) | variável de ambiente do serviço | Não | Endereço do ViaCEP; em `production` precisa começar com `https://` |
| `FEED_FILL_MIN` | `docker-compose.yml` (padrão 8; `.env` substitui) | variável de ambiente do serviço | Não | Mínimo do feed antes de completar com vizinhos (`docs/regras/feed.md`) |
| `RATE_LOGIN_PER_IP` | `docker-compose.yml` (padrão 1000; `.env` substitui) | variável de ambiente do serviço | Não | Limite de login por IP |
| `RATE_LOGIN_FAILURES_PER_EMAIL` | `docker-compose.yml` (vazio: usa o padrão do código, 5); `.env` substitui | variável de ambiente do serviço | Não | Falhas de senha por e-mail |
| `RATE_REGISTER_PER_IP` | `docker-compose.yml` (padrão 1000; `.env` substitui) | variável de ambiente do serviço | Não | Cadastros por IP |
| `RATE_EMAIL_LINK_PER_EMAIL` | `docker-compose.yml` (vazio: usa o padrão do código, 3); `.env` substitui | variável de ambiente do serviço | Não | Pedidos de link por e-mail |
| `RATE_EMAIL_LINK_PER_IP` | `docker-compose.yml` (padrão 1000; `.env` substitui) | variável de ambiente do serviço | Não | Pedidos de link por IP |
| `RATE_LINK_USE_PER_IP` | `docker-compose.yml` (padrão 1000; `.env` substitui) | variável de ambiente do serviço | Não | Uso de link de uso único por IP |
| `RATE_LISTING_CREATE_PER_USER` | `docker-compose.yml` (padrão 1000; `.env` substitui) | variável de ambiente do serviço | Não | Anúncios criados por usuário |
| `RATE_HIGHLIGHT_SUBMIT_PER_USER` | `docker-compose.yml` (padrão 1000; `.env` substitui) | variável de ambiente do serviço | Não | Envios de destaque por usuário |
| `RATE_CONTACT_VIEWS_PER_USER` | `docker-compose.yml` (padrão 3; `.env` substitui) | variável de ambiente do serviço | Não | Contatos de anúncios diferentes abertos por usuário |
| `TRUSTED_PROXIES` | `docker-compose.yml` (vazio; `.env` substitui) | variável de ambiente do serviço | Não | Proxies de que se aceita `X-Forwarded-For`; o que fica na frente da API precisa estar aqui. Obrigatória em `production` |
| `S3_BUCKET` | `docker-compose.yml` (`cecap-uploads`) | variável de ambiente do serviço | Não | Bucket das fotos. Obrigatória em `production` |
| `S3_REGION` | `docker-compose.yml` (`us-east-1`) | variável de ambiente do serviço | Não | Região do bucket. Em `production`, `sa-east-1` |
| `GIN_MODE` | `docker-compose.yml` (`${GIN_MODE:-debug}`; não mexer) | variável de ambiente do serviço (`release`) | Não | Modo do Gin. Em `production`, `release` |
| `S3_ENDPOINT` | `docker-compose.yml` (MinIO interno) | sempre vazio em prod | Não | Endpoint S3 compatível; só em dev (MinIO). Em `production`, se definido, precisa começar com `https://` |
| `S3_PUBLIC_URL` | `docker-compose.yml` (monta a partir de `MINIO_API_PORT` do `.env`) | variável de ambiente do serviço | Não | Endereço público das fotos |
| `AWS_ACCESS_KEY_ID` | `docker-compose.yml` (`cecap`, só vale para o MinIO) | vazia: a IAM role da task dá as credenciais (#86) | Não | Chave de acesso ao S3; só em dev (MinIO). Vazia, o SDK usa a cadeia padrão |
| `AWS_SECRET_ACCESS_KEY` | `docker-compose.yml` (`cecap12345`, só vale para o MinIO) | vazia: a IAM role da task dá as credenciais (#86) | Não | Segredo da chave de acesso ao S3; só em dev (MinIO) |
| `SMTP_HOST` | `docker-compose.yml` (`mailpit`); `make dev`: vazio (e-mails vão para o log) | variável de ambiente do serviço | Não | Servidor SMTP. Obrigatória em `production` |
| `SMTP_PORT` | `docker-compose.yml` (`1025`); `make dev`: vazio | variável de ambiente do serviço | Não | Porta SMTP (padrão do código 587) |
| `SMTP_USER` | não setada em dev (Mailpit não autentica) | variável de ambiente do serviço | Não | Usuário SMTP |
| `SMTP_PASS` | não setada em dev (Mailpit não autentica) | Parameter Store (#86) | Sim | Senha SMTP |
| `FROM_EMAIL` | `docker-compose.yml` (`noreply@cecap.example`) | variável de ambiente do serviço | Não | Remetente dos e-mails |
| `SUPPORT_EMAIL` | não setada em dev (usa o padrão do código, `suporte@cecap.example`) | variável de ambiente do serviço | Não | Contato de suporte e do encarregado. Obrigatória em `production` (sem o padrão do código) |

Em prod, `APP_ENV=production`, e a API recusa subir se faltar qualquer um destes (`config.validateEnv`, a mensagem cita a variável): `JWT_SECRET` diferente do valor de exemplo, `SMTP_HOST`, `S3_BUCKET`, `APP_URL` com `https://`, `TRUSTED_PROXIES` não vazio, `GIN_MODE=release`, `S3_REGION=sa-east-1`, `SUPPORT_EMAIL` não vazio, `DATABASE_URL` com `sslmode=require`, `verify-ca` ou `verify-full` (lido como o pgx lê, então `PGSSLMODE` do ambiente também conta), `VIACEP_URL` com `https://` e `S3_ENDPOINT`, quando definido, com `https://` (vazio é aceito: S3 nativo). O seed (`cmd/seed`) roda só em dev: exige `APP_ENV=development` explícito e recusa qualquer outro valor, inclusive a variável ausente, sem tocar no banco.

## Como gerar segredos

```bash
openssl rand -base64 48 | cut -c1-48    # JWT_SECRET
```

Em produção `AWS_ACCESS_KEY_ID` e `AWS_SECRET_ACCESS_KEY` ficam vazias: a API usa a IAM role da task para falar com o S3. `DATABASE_URL` e a senha SMTP vêm do banco e do provedor de e-mail; como criar e guardar, nos guias da #86. Nunca colar um segredo no repositório, em commit, em PR, em issue ou em log (o gitleaks roda no CI em todo PR e na `main`). Segredo vazado: `docs/lgpd/plano-de-incidentes.md`.

## Deploy

PR com CI verde, merge na `main`, imagem construída e promovida em prod (detalhes na #86). A API aplica as migrations ao subir (como em dev), por isso vale a regra de compatibilidade abaixo.

A API em prod roda com **uma instância só**: `cmd/api` executa o job horário de expiração (anúncios, destaques e links de uso único), e duas ou mais réplicas duplicariam o job e suas consequências (encerramento de destaques, `admin_actions`, apagar links vencidos). Antes de escalar, o job precisa sair da API (fila ou serviço separado).

## Rollback

Voltar é republicar a imagem anterior. Nunca rodar `down` de migration em prod.

## Migrations

- Cada migration é compatível com a versão anterior da API: expandir antes (coluna ou tabela nova, nullable ou com padrão) e contrair numa versão seguinte (remover o que já ninguém usa).
- Em prod, nunca `down`.
- Antes de um deploy com migration, snapshot do banco.
- Migration aplicada não se edita: cria-se o próximo par (`AGENTS.md`, Database).

## CORS

Decisão: continua aberto. A API autentica por token no header `Authorization` e não usa cookies, então não há credencial que o navegador anexe sozinho; restringir o CORS só impediria chamadas de outros sites no navegador, não de outros clientes. O detalhe está no `AGENTS.md` (Backend architecture). Restringir fica fora desta história.

## Headers de segurança

O nginx do `web` (`frontend/nginx/headers.conf`, copiado para `/etc/nginx/snippets/` e incluído no `server` e em cada `location` com `add_header` próprio) envia, com `always`, em todas as respostas (inclusive as de proxy): `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` e `Permissions-Policy` com câmera, microfone e geolocalização desligados. Um `location` novo com `add_header` próprio precisa repetir o `include`, senão perde esses headers.

O log de acesso do nginx não grava query string nem `Referer` (`frontend/nginx/00-log.conf`), para que o token dos links de uso único não fique em log. O `error_log` do nginx, porém, registra a linha da requisição com a query quando há falha (502, timeout, 400/413) e não tem como ser saneado no nginx: a infraestrutura de logs da #86 deve descartá-lo ou redigir a query. Ver `docs/lgpd/registro-de-operacoes.md`, 3.8.

HSTS e CSP não estão no nginx: serão configurados no CloudFront, onde o TLS termina, na #86. Uma CSP mal calibrada quebra o PWA, então fica para a #86, com tempo de teste.

## Retenção

Pré-requisito da #86: a Política de Privacidade (`frontend/src/pages/PrivacyPage.tsx`) promete prazos que o código sozinho não cumpre (ele não apaga logs, versões de objetos nem backups). Cada promessa abaixo precisa de um mecanismo na infraestrutura; sem ele, a Política promete o que não é feito. Este documento diz o que precisa existir; como criar, nos guias da #86. O que cada dado é e por que se guarda: `docs/lgpd/registro-de-operacoes.md` (3.5 e 3.8).

| Promessa da Política | Onde | Mecanismo que a cumpre |
|---|---|---|
| Registros de acesso (IP, data e hora, endereço acessado): 30 dias | §3 (tabela), §7 e §8 | Os logs da API (`gin.Logger()`) e do nginx do `web` vão para um grupo de logs central com **retenção de 30 dias**. Nenhum destino de log sem prazo (nem arquivo, nem bucket de exportação) |
| Mesma promessa, para o `error_log` do nginx, que grava a query com o token dos links de uso único | §3 e §7 | Esse log não pode ficar além dos 30 dias nem ser lido como se fosse limpo: descartá-lo (não enviar ao grupo de logs) ou redigir a query antes de guardar (ver "Headers de segurança" acima) |
| Mesma promessa, para os logs locais dos contêineres | §7 | Driver de log de cada contêiner com `max-size` e `max-file` definidos, para o disco do host não crescer sem limite. Isso limita o tamanho, não a idade: com pouco tráfego o arquivo pode guardar IPs por mais de 30 dias. Por isso o prazo vale pelo grupo de logs central (linha acima); o log local é só buffer e precisa de limpeza por tempo (ou tamanho dimensionado para girar em menos de 30 dias) |
| Fotos: "apagadas logo depois" de a pessoa remover a foto, o anúncio ou a conta; podem ficar em cópias de segurança por até 30 dias | §7 e §8 | Ciclo de vida do bucket que **não mantém versões antigas por mais de 30 dias** (expiração das versões não correntes e limpeza de envios incompletos) ou versionamento desligado. Sem isso, a foto apagada continua no bucket como versão antiga |
| Cópias de segurança: "um dado apagado some delas em até 30 dias" | §7 e §8 | Retenção de **30 dias** nos backups automáticos e nos snapshots do banco, inclusive os manuais (o snapshot antes de migration, em "Migrations", também expira em 30 dias ou é apagado). Cópia mais antiga que isso não existe |

Depois de restaurar uma cópia de segurança, as exclusões de conta feitas desde a data dela precisam ser reaplicadas: `docs/lgpd/plano-de-incidentes.md`, "Restaurar um backup".
