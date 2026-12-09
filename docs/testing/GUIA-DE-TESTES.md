# Guia de testes — Cecap Marketplace

Como rodar e testar o projeto na sua máquina, do clone até os testes automatizados: subir a infraestrutura, entrar no app, testar a API (curl e Postman), conferir o banco, uploads e e-mails. Depois do clone, todos os comandos partem da raiz do repositório (`cecap-marketplace/`).

## 1. Pré-requisitos

| Ferramenta | Versão | Para quê |
|---|---|---|
| Git | qualquer recente | clonar o repositório |
| Docker Desktop | rodando | Postgres, MinIO (S3 local) e Mailpit |
| Go | 1.27.2 ou mais nova (veja `backend/go.mod`) | API |
| Node.js | 22.12 ou mais nova, com npm | frontend (o Vitest exige Node 22.12+) |
| Postman (app) ou Postman CLI | opcional | rodar a collection da seção 6.3 |

Portas usadas por padrão: 5173 (app), 8080 (API), 5432 (Postgres), 9000 e 9001 (MinIO), 1025 e 8025 (Mailpit) e 4173 (app em preview). Todas podem ser trocadas no `.env` da raiz (seção 3.3).

> Para o `make up`, só o Docker é obrigatório: a API e o frontend são compilados dentro dos containers. Go e Node só são necessários para o `make dev` e para os testes automatizados.

## 2. Do zero, em 3 passos

```bash
# 1. Clonar (o repositório é privado: precisa de acesso e de login no GitHub, ex.: gh auth login)
git clone https://github.com/example-org/cecap-marketplace.git
cd cecap-marketplace

# 2. Subir tudo e popular os dados de exemplo
make up

# 3. Abra http://localhost:5173 e entre com morador@cecap.dev / senha12345
```

O `make up` faz, nesta ordem:

1. Compila as imagens da API e do frontend.
2. Sobe o Postgres, o MinIO e o Mailpit e espera os três ficarem saudáveis.
3. Cria o bucket do MinIO.
4. Sobe a API (que aplica as migrations) e espera o `/health` responder.
5. Roda o seed e sobe o frontend.

No fim, ele imprime as URLs e as contas. A primeira execução demora alguns minutos por causa da compilação; as seguintes são rápidas.

Se alguma porta estiver ocupada na sua máquina, crie o `.env` antes do `make up` (seção 3.3).

## 3. Subir os serviços

### 3.1 Comandos do Makefile

Rode `make` sem argumentos para ver a lista.

| Comando | O que faz | Quando usar |
|---|---|---|
| `make up` | Sobe tudo no Docker (infra, API, frontend) e roda o seed | Testar o sistema como um todo, sem instalar Go nem Node |
| `make dev` | Sobe a infra no Docker, roda o seed e inicia API e frontend **locais**, com hot reload (Ctrl+C encerra os dois) | Desenvolver: mudanças no código aparecem na hora |
| `make seed` | Roda o seed de novo; só cria o que estiver faltando | Recriar uma conta ou um anúncio que você apagou |
| `make infra` | Sobe só Postgres, MinIO e Mailpit | Rodar a API ou os testes à mão |
| `make logs` | Acompanha os logs da API e do frontend em Docker | Investigar erro depois do `make up` |
| `make down` | Para os containers e mantém os dados | Fim do dia |
| `make reset` | Apaga containers **e dados** (banco e arquivos do MinIO) | Recomeçar do zero |
| `make test` | Testes do backend (com Postgres) e do frontend | Antes de commitar |

`make up` e `make dev` usam as mesmas portas: o `make dev` para os containers da API e do frontend antes de iniciar as versões locais.

### 3.2 Serviços e endereços

| Serviço | Endereço | Credenciais |
|---|---|---|
| App | http://localhost:5173 | contas da seção 4 |
| API | http://localhost:8080 | token Bearer (seção 6) |
| Postgres | `localhost:5432`, bancos `cecap` (dev) e `cecap_test` (testes) | `cecap` / `cecap` |
| MinIO (S3 local), API | http://localhost:9000 | `cecap` / `cecap12345` |
| MinIO, console web | http://localhost:9001 | `cecap` / `cecap12345` |
| Mailpit (caixa de e-mails) | http://localhost:8025 (SMTP na 1025) | — |

Teste rápido da API:

```bash
curl -s localhost:8080/health          # → ok
curl -s "localhost:8080/listings?page=1"   # → JSON {items, has_more, page_size} com os anúncios do seed
```

### 3.3 Trocar portas

O `docker compose` e o `Makefile` leem o arquivo `.env` da raiz:

```bash
cp .env.example .env
# edite só o que conflitar, por exemplo outro projeto usando o Mailpit:
#   MAILPIT_SMTP_PORT=1026
#   MAILPIT_UI_PORT=8026
make up
```

Também dá para trocar uma porta só para um comando: `WEB_PORT=3000 make dev`. No `make dev`, o proxy do Vite segue a `API_PORT` automaticamente.

### 3.4 Como funciona por dentro

- O `docker-compose.yml` tem dois grupos:
  - **Sem profile:** a infraestrutura (Postgres, MinIO, `minio-init`, Mailpit), com healthchecks.
  - **Profile `app`:** a API, o frontend (build estático no nginx, que faz proxy de `/api`) e o `seed`.
- A API só sobe quando o Postgres e o Mailpit estão saudáveis e o bucket existe.
- O `seed` e o frontend só sobem quando a API responde ao `/health`.
- O `seed` (`backend/cmd/seed`) é um serviço "one-shot": roda e termina. É normal ele e o `minio-init` aparecerem como `Exited (0)` no `docker compose ps`.
- Sem o Makefile:
  - Infra: `docker compose up -d`.
  - Tudo: `docker compose --profile app up -d --build`.

## 4. Contas para logar

O seed cria estas contas, todas com a senha `senha12345`. Cada uma está num bairro, para dar para testar quem vê cada contato (seção 4.1). Todas podem publicar, menos a `suspenso@cecap.dev`, que não consegue nem entrar:

| E-mail | Bairro (CEP) | Para testar |
|---|---|---|
| `admin@cecap.dev` | Parque Cecap (`07190-050`) | painel `/admin`, remoção de anúncios, a fila de denúncias e a aba Usuários |
| `morador@cecap.dev` | Parque Cecap (`07190-050`) | vê o contato "Só do meu bairro" dos anúncios do Parque Cecap; "Meus anúncios" com um pausado e um expirado |
| `vizinho@cecap.dev` | Vila Barros (`07192-000`) | outro bairro: vê contato "Todos", mas não o "Só do meu bairro" do Parque Cecap. No feed, "Meu bairro" completa com o Parque Cecap, vizinho (seção 4.3) |
| `miriam@cecap.dev` | Vila Miriam (`07190-000`) | mais um bairro, com um anúncio "Só do meu bairro"; **sem fronteiras**, então "Bairros vizinhos" é o próprio bairro (seção 4.3) |
| `cunha@cecap.dev` | Cunha, cidade com CEP único (`12530-000`) | a cidade inteira é o bairro: o card mostra "Cunha (cidade toda)" |
| `admin2@cecap.dev` | Vila Barros (`07192-000`) | o **segundo admin**: entra no `/admin`, aparece em "Admin" na aba Usuários e serve para provar que um admin não suspende outro (seção 5.10) |
| `suspenso@cecap.dev` | Parque Cecap (`07190-050`) | conta **suspensa** pelo seed, com um anúncio ("Violão de nylon") que fica oculto. O login dá 403 "Conta suspensa. Fale com o suporte pelo e-mail ..." com `"code": "account_suspended"`; no detalhe da aba Usuários aparecem a suspensão atual e uma anterior já encerrada |
| `jdcecap@cecap.dev` | "Jd. Cecap", grafia duplicada do Parque Cecap (`07190-050`) | existe **só para a junção de bairros** (seção 5.12 e pasta 17 da collection): tem um anúncio pausado ("Ventilador de mesa"), que não entra no feed. Nada mais usa essa conta nem esse bairro |

| `helena@cecap.dev` | Centro, Guarulhos (`07010-000`) | dona de 10 anúncios de demonstração (fotos reais, sem fronteira com nenhum bairro); ver a seção "Vitrine de demonstração" abaixo |
| `gustavo@cecap.dev` | Gopoúva, Guarulhos (`07115-000`) | dono de 11 anúncios de demonstração, também sem fronteira |

Anúncios criados pelo seed:

| Título | Dono | Categoria | Contato visível para |
|---|---|---|---|
| Bicicleta aro 29 | morador | venda, R$ 450, com foto | todos (com conta) |
| Sofá 3 lugares | morador | venda, R$ 350, com foto | só do bairro (Parque Cecap) |
| Aulas de violão | morador | serviço, R$ 60 | só do bairro (Parque Cecap) |
| Geladeira Brastemp 400 L | morador | venda, R$ 900 | só do bairro; **pausado** (fora do feed) |
| Mesa de jantar 6 lugares | morador | venda, R$ 300 | só do bairro; **expirado** (use "Renovar") |
| Roupas de bebê | vizinho | desapego, com foto | todos (com conta) |
| Procuro bicicleta infantil | vizinho | procuro | só do bairro (Vila Barros) |
| Conserto de celulares | vizinho | serviço, R$ 80 | só do bairro (Vila Barros) |
| Cadeira de escritório | miriam | venda, R$ 120 | só do bairro (Vila Miriam) |
| Queijo artesanal | cunha | venda, R$ 45 | todos (com conta) |
| Violão de nylon | suspenso | venda, R$ 200 | ninguém: o dono está suspenso, então o anúncio (ativo) some do feed e do detalhe público (404) |

Os anúncios com foto (Bicicleta aro 29, Sofá 3 lugares, Roupas de bebê e os da vitrine de demonstração abaixo) usam fotos reais de banco livre, e não mais quadrados de cor.

**Vitrine de demonstração.** Para a home ter conteúdo de verdade (ao menos 24 anúncios ativos), `helena@cecap.dev` (Centro) e `gustavo@cecap.dev` (Gopoúva) publicam mais 21 anúncios, que cobrem as 6 categorias (inclusive Imóveis) e os casos difíceis de layout. São dois bairros sem fronteira com os outros: as contagens do "Meu bairro" de Parque Cecap, Vila Barros, Vila Miriam e Cunha continuam as da seção 4.3.

| Caso | Anúncio (dono) |
|---|---|
| Título longo (90 caracteres) | "Kit de ferramentas completo com maleta, chaves, alicates, martelo, trena e brocas, usado só em casa" (helena); "Apartamento de 2 quartos para alugar, perto do comércio e do ponto de ônibus" (helena) |
| Sem foto | "Aluguel de mesas e tendas para festas", "Conserto de cercas e portões", os três "Procuro ..." (diarista, estante, pedreiro) |
| Várias fotos (2) | Kit de ferramentas, "Quarto mobiliado para alugar", "Apartamento de 2 quartos ...", "Casa com quintal e 3 quartos à venda" |
| Foto em retrato (mais alta que larga) | "Pé de tomate-cereja em vaso" (gustavo), "Mudas de manjericão e hortelã" (gustavo), "Apartamento de 2 quartos ..." (primeira foto) |
| Preço longo | "Casa com quintal e 3 quartos à venda": R$ 489.900,50 |
| Aluguel com período | Quarto (R$ 1.100,00/mês), apartamento (R$ 2.350,00/mês), sala comercial (R$ 1.800,00/mês), mesas e tendas (R$ 80,00/dia), sítio (R$ 650,00/dia) |
| Imóveis (categoria própria) | Em Centro (helena): "Quarto mobiliado para alugar" (aluguel, quarto ou kitnet), "Apartamento de 2 quartos ..." (aluguel, apartamento), "Casa com quintal e 3 quartos à venda" (venda, casa). Em Gopoúva (gustavo): "Terreno de 250 m² ..." (venda, terreno, sem foto) e "Sala comercial térrea ..." (aluguel, comercial, sem foto). Os três primeiros eram Aluguel e Venda; no seed passaram a Imóveis (anúncios que já existem num banco antigo não mudam) |
| Desapego (sem preço) | "Pé de tomate-cereja em vaso", "Livros de histórias infantis, 12 volumes", "Mudas de manjericão e hortelã" |
| Procuro | "Procuro diarista duas vezes por semana", "Procuro estante para livros", "Procuro pedreiro para reforma de telhado" |

As fotos ficam em `backend/internal/seed/fotos/` (embutidas no binário do seed), com a fonte, o autor e a licença de cada uma em `fotos/LICENCAS.md`. Servem só ao ambiente local: o seed não roda em produção.

Denúncias abertas criadas pelo seed (todas de contas com e-mail confirmado, sobre anúncios de outra conta). A fila do admin nasce com dois anúncios:

| Anúncio denunciado | Quem denuncia | Motivo |
|---|---|---|
| Bicicleta aro 29 (morador) | vizinho | golpe ou fraude, com texto |
| Bicicleta aro 29 (morador) | miriam | repetido ou spam, com texto |
| Bicicleta aro 29 (morador) | cunha | outro, com texto |
| Conserto de celulares (vizinho) | morador | item proibido, com texto |

A suspensão de exemplo passa pelo caminho real (o mesmo da aba Usuários, em nome do `admin@cecap.dev`): o seed suspende `suspenso@cecap.dev`, reativa e suspende de novo, para o histórico trazer `suspend_user`, `reactivate_user` e `suspend_user` e o detalhe mostrar uma suspensão anterior. O e-mail de suspensão não é enviado (o seed não manda e-mails).

Com isso, "Bicicleta aro 29" abre a fila com 3 denúncias de pessoas e motivos diferentes, e "Conserto de celulares" vem depois com 1. O contador do menu Admin e a Visão geral mostram 4.

Cada anúncio mostra no card e no detalhe o bairro de quem publicou: "Parque Cecap", "Vila Barros", "Vila Miriam", "Centro", "Gopoúva" ou "Cunha (cidade toda)".

**Destaques de exemplo.** O seed também faz três pedidos de destaque, pelo caminho real (rascunho, foto de fundo, envio com o aceite das regras e, nos dois primeiros, aprovação em nome do `admin@cecap.dev`; precisam do MinIO, senão o seed avisa e não cria): o evento **"Festa do bairro no Clube Recreativo"** (do `morador@cecap.dev`, daqui a 10 dias, com cartaz), a divulgação **"Bolos caseiros por encomenda"** (do `vizinho@cecap.dev`, no ar por 30 dias), os dois aprovados e já no ar, e a divulgação **"Aulas de reforço escolar"** (da `miriam@cecap.dev`, aguardando aprovação, para a fila do painel). As datas são relativas ao dia em que o seed rodou: num banco antigo elas já passaram, e o jeito de ter dados novos é `make reset && make up`.

O seed é idempotente:

- Usuários são reconhecidos pelo e-mail, anúncios e destaques pelo título dentro do dono (um destaque que o admin já decidiu, ou que você encerrou, não é refeito). Uma denúncia aberta da mesma conta no mesmo anúncio já existe, então não duplica; uma que o admin já resolveu volta na próxima execução (o seed só enxerga as abertas).
- Quem já tem alguma suspensão no histórico não é suspenso de novo: rodar o seed outra vez não repete a suspensão nem desfaz uma reativação que você fez.
- Rodar `make seed` de novo só recria o que você apagou. As fotos seguem o anúncio: um anúncio que já existe não recebe a foto de novo, então não há foto duplicada.
- O seed não altera o que você mudou: um anúncio que você renovou continua renovado.
- O seed não envia e-mails, e as contas dele já nascem com o e-mail confirmado (`email_confirmed: true` no `/me`).
- O seed não reescreve dados antigos: um banco local de uma versão anterior (com boleto, ou com a regra Cecap/satélite e as contas antigas como `visitante@cecap.dev`) deve ser recriado com `make reset && make up`. Os boletos antigos ficam no bucket local; para removê-los sem apagar o resto:

  ```bash
  docker compose run --rm --entrypoint sh minio-init -c "mc alias set local http://minio:9000 cecap cecap12345 && mc rm --recursive --force local/cecap-uploads/verifications/"
  ```

### 4.1 Quem pode o quê

O bairro vem do CEP informado no cadastro: o backend consulta o ViaCEP e só o bairro que ele devolve vale; o bairro digitado no formulário nunca decide nada. Por isso:

- CEP inexistente recusa o cadastro com "CEP não encontrado" (`400`, campo `cep`);
- ViaCEP fora do ar recusa o cadastro com "não foi possível confirmar o CEP agora; tente de novo em alguns minutos" (`503`);
- bairro que ainda não existe é criado no cadastro (é só uma linha nova na tabela `neighborhoods`);
- CEP sem bairro (cidade com CEP único, como Cunha) liga a pessoa à cidade inteira: o bairro gravado é o nome da cidade e o app mostra "Cunha (cidade toda)". Para as regras abaixo, é um bairro como os outros.

O bairro e a confirmação do e-mail são lidos do banco a cada requisição, não do token.

| Bairro | CEP de referência |
|---|---|
| Parque Cecap (Guarulhos/SP) | `07190-050` |
| Vila Barros (Guarulhos/SP) | `07192-000` |
| Vila Miriam (Guarulhos/SP) | `07190-000` |
| Jardim Pinhal (Guarulhos/SP), fora do seed | `07120-000` |
| Cunha/SP, cidade toda | `12530-000` |

Nenhum bairro tem mais direitos que outro. **Publicar** (criar, editar, renovar, reativar e enviar fotos) exige cadastro completo: nome, e-mail confirmado, telefone ou WhatsApp e bairro. Quem se cadastra pelo app já informa nome, telefone e CEP, então na prática só falta confirmar o e-mail. Pausar, marcar como vendido, remover foto e apagar ficam sempre liberados.

**Contato:** quem anuncia escolhe entre "Todos" (`registered`, qualquer pessoa com conta; o padrão na API e no formulário) e "Só do meu bairro" (`neighborhood_only`). Sem conta, ninguém vê contato.

| Quem está olhando | Publicar | Contato "Todos" | Contato "Só do meu bairro" |
|---|---|---|---|
| Visitante sem conta | não | não | não |
| Logado, e-mail ainda não confirmado (qualquer bairro) | não | não | não |
| Logado e confirmado, de outro bairro | sim | sim | não |
| Logado e confirmado, do bairro do anúncio | sim | sim | sim |

- O anúncio é sempre público; só o contato é ocultado, com o motivo em `contact_hidden_reason`:
  - `login_required` (visitante sem conta, qualquer visibilidade): "Entre ou crie uma conta para ver o contato";
  - `email_unconfirmed` (logado sem confirmar, quando confirmar resolveria: anúncio "Todos", ou "Só do meu bairro" do próprio bairro): "Confirme seu e-mail para ver o contato";
  - `neighborhood_only` (anúncio "Só do meu bairro" de outro bairro, confirmado ou não, porque confirmar não muda isso): "Contato disponível só para moradores de Vila Barros", com o bairro que vem em `neighborhood_name`.
- O bairro do anúncio é o de quem publicou, no momento da publicação.
- **Quem anuncia (`owner`), só no detalhe `GET /listings/:id`**, para todos, inclusive visitante: `owner: {first_name, member_since, active_listings}`. `first_name` é a primeira palavra do nome ("Ana Paula Souza" vira "Ana"; nome de uma palavra só fica como está), `member_since` é o mês de criação da conta (`AAAA-MM`) e `active_listings` é quantos anúncios `active` a conta tem, contando este (pausados, vendidos e expirados não contam). Nunca vêm sobrenome, e-mail, telefone, WhatsApp, endereço nem CEP. O feed (`GET /listings`) e `/me/listings` não trazem `owner`; `/admin/listings` segue com o próprio `owner{name, email}`, sem `first_name`. O detalhe de dono suspenso continua `404`.
- O dono sempre vê o próprio contato.
- **O feed (`GET /listings`, em qualquer alcance) nunca traz `contact_phone` nem `contact_whatsapp`, para ninguém**, nem para quem poderia ver o contato no detalhe; `contact_visibility` e `contact_hidden_reason` continuam no item. O contato só vem do detalhe (`GET /listings/:id`), e `/me/listings` não muda. `/admin/listings` também nunca traz os dois campos (ausentes do JSON para todos, inclusive anúncio "Todos"), e o `contact_hidden_reason` segue o `redactContact`.
- **Limite de contatos abertos** (`contact_limit`): conta anúncios diferentes, não aberturas: cada anúncio de outra pessoa cujo contato é entregue ocupa uma vaga da conta por janela de 30 minutos, e reabrir um já liberado na janela não gasta vaga e sempre mostra o contato, mesmo com a cota cheia. Para um anúncio novo acima do limite, o detalhe responde `200` com o anúncio completo, sem telefone e WhatsApp e com `contact_hidden_reason: "contact_limit"` (o app mostra "Você abriu muitos contatos agora. Tente de novo em alguns minutos."). O dono, os motivos acima e as respostas já ocultas não contam. Tabela da seção 4.2.2.
- Recusa ao publicar (403): diz o primeiro item que falta, na ordem nome, e-mail, telefone ou WhatsApp e bairro ("Informe seu nome para anunciar", "Confirme seu e-mail para anunciar", "Informe um telefone ou WhatsApp para anunciar", "Informe seu CEP para anunciar"). O `/me` devolve a mesma frase em `publish_refusal` para quem não pode anunciar; o app mostra esse texto em vez de repeti-lo.

### 4.2 Confirmação de e-mail

Quem se cadastra pelo app ou por `POST /auth/register` entra já logado, mas com o e-mail **não confirmado** (`email_confirmed: false` no `/me`). Nesse estado a pessoa é tratada como visitante:

- não publica: a API responde `403` "Confirme seu e-mail para anunciar" (renovar, reativar e enviar fotos também), seja qual for o bairro;
- não vê contatos "Todos" nem "Só do meu bairro" do próprio bairro: o anúncio vem com `contact_hidden_reason: "email_unconfirmed"`. "Só do meu bairro" de outro bairro continua com `neighborhood_only`, porque confirmar não muda isso;
- continua podendo navegar e pausar, marcar como vendido e apagar o que já tem.

As contas do seed e as que já existiam antes do recurso nascem confirmadas.

**Confirmar pelo Mailpit**

1. Cadastre-se em `/register` (ou pela API). O app mostra o aviso de e-mail não confirmado.
2. Abra o Mailpit (http://localhost:8025) e a mensagem "Confirme seu e-mail — Cecap Marketplace" enviada ao e-mail cadastrado.
3. Clique no link `http://localhost:5173/confirm-email?token=...`. A página confirma a conta e o aviso some. Sem navegador, o mesmo vale por `POST /auth/confirm-email` com `{"token": "..."}` (`204`).

Regras do link:

- vale 24 horas e só pode ser usado uma vez; usado, vencido ou inexistente dá `400`;
- um link novo invalida o anterior, então vale sempre o e-mail mais recente.

**Reenviar o link**

- Pelo botão de reenvio do aviso no app, ou por `POST /auth/resend-confirmation` com o token da pessoa logada (`204`).
- O reenvio só sai depois de 1 minuto do último link, contado também a partir do cadastro: antes disso a API responde `429` "aguarde 1 minuto antes de pedir um novo link".
- Com o e-mail já confirmado a API responde `409`.

### 4.2.1 Redefinição de senha

Quem esqueceu a senha redefine pelo e-mail, sem estar logado. As contas do seed servem, mas **não troque a senha delas**: crie uma conta nova em `/register` e use essa.

**Roteiro pelo Mailpit**

1. Em `/login`, clique em **Esqueci minha senha** (leva a `/forgot-password`), informe o e-mail da conta e envie. O app mostra sempre a mesma mensagem, "Se este e-mail estiver cadastrado, você vai receber um link para redefinir a senha.", com e-mail cadastrado ou não.
2. Abra o Mailpit (http://localhost:8025) e a mensagem "Redefinir sua senha — Cecap Marketplace". Com um e-mail sem conta, nenhuma mensagem chega.
3. Clique no link `http://localhost:5173/reset-password?token=...`, digite a senha nova (8 a 72 caracteres, as mesmas regras do cadastro) e envie.
4. O app volta ao `/login` com o aviso "Senha alterada. Entre com a nova senha". Entre com a senha nova; a antiga dá `401`. Recarregar o login faz o aviso sumir.

Regras do link e do pedido:

- o link vale 1 hora e só pode ser usado uma vez; usado de novo, vencido ou inventado dá `400` "link de redefinição de senha inválido, expirado ou já usado; peça um novo", e a tela de nova senha mostra o link "Pedir um novo link";
- um pedido novo invalida o link anterior, então vale sempre o e-mail mais recente. Para ver isso: peça a redefinição, **espere 1 minuto**, peça de novo e abra o link da primeira mensagem, que dá `400`;
- dois pedidos para o mesmo e-mail em menos de 1 minuto: o segundo responde igual ao primeiro (`202`, sem aviso de espera, para não revelar a conta) e **não manda e-mail**, então o link do primeiro continua vigente;
- trocar a senha encerra as sessões abertas: o refresh token emitido antes da troca passa a dar `401` em `/auth/refresh`, e o emitido depois da troca (o do login com a senha nova) continua valendo. A recusa compara o `iat` do token (em segundos) com a data da troca truncada ao segundo, então um token emitido no mesmo segundo da troca ainda vale.

Sem navegador: `POST /auth/forgot-password` com `{"email": "..."}` (`202`) e `POST /auth/reset-password` com `{"token": "...", "password": "..."}` (`204`).

### 4.2.2 Limite de tentativas

Login, cadastro, pedidos de link, uso de link e criação de anúncio têm limite de tentativas, em memória (reiniciar a API zera as contagens). Ao passar do limite, a API responde `429` com `{"error": "Muitas tentativas. Tente de novo em N minutos."}` e o cabeçalho `Retry-After` (em segundos), e o app mostra essa mensagem na tela.

| Rota | Limite de produção | Variável | No local (`make up` / `make dev`) |
|---|---|---|---|
| `POST /auth/login` | 10 por minuto por IP | `RATE_LOGIN_PER_IP` | 1000 |
| `POST /auth/login` | 5 falhas seguidas em 15 min por e-mail (de qualquer IP); um login certo zera | `RATE_LOGIN_FAILURES_PER_EMAIL` | 5 |
| `POST /me/password` | As senhas atuais erradas contam no mesmo contador das falhas de login da conta: as duas rotas juntas dão 5 em 15 min. As outras recusas não contam; a troca certa zera, como o login certo | `RATE_LOGIN_FAILURES_PER_EMAIL` | 5 |
| `POST /me/cep` | As senhas atuais erradas contam no mesmo contador das falhas de login da conta (login, troca de senha e troca de CEP e de e-mail juntos dão 5 em 15 min). As outras recusas (CEP, prazo) não contam; a troca feita zera. Sem limite por IP | `RATE_LOGIN_FAILURES_PER_EMAIL` | 5 |
| `POST /me/email` | Senha errada: o mesmo contador acima. Os pedidos feitos têm cota própria, por conta: 3 por hora, e só o pedido feito gasta (recusa de senha, e-mail inválido, igual ou em uso não gasta); entre dois links, 1 minuto (`429` com `Retry-After`). Sem limite por IP | `RATE_LOGIN_FAILURES_PER_EMAIL` e `RATE_EMAIL_LINK_PER_EMAIL` | 5 e 3 |
| `POST /auth/delete-account` | 10 por minuto por IP, e as senhas erradas contam no mesmo contador das falhas de login da conta (e-mail com e sem conta contam igual). A confirmação errada e a recusa do último admin não contam; a exclusão certa zera | `RATE_LOGIN_PER_IP` e `RATE_LOGIN_FAILURES_PER_EMAIL` | 1000 e 5 |
| `POST /auth/register` | 5 por hora por IP | `RATE_REGISTER_PER_IP` | 1000 |
| `POST /auth/forgot-password` e `POST /auth/resend-confirmation` | 3 por hora por e-mail (no reenvio, por conta, contando só os reenvios feitos) | `RATE_EMAIL_LINK_PER_EMAIL` | 3 |
| `POST /auth/forgot-password` e `POST /auth/resend-confirmation` | 10 por hora por IP | `RATE_EMAIL_LINK_PER_IP` | 1000 |
| `POST /auth/reset-password`, `POST /auth/confirm-email` e `POST /auth/confirm-email-change` | 10 por minuto por IP | `RATE_LINK_USE_PER_IP` | 1000 |
| `POST /listings` | 10 anúncios criados por hora por usuário (recusas de validação ou de cadastro incompleto não contam) | `RATE_LISTING_CREATE_PER_USER` | 1000 |
| `GET /listings/:id` | Anúncios diferentes de outras pessoas com contato entregue: 60 por janela fixa de 30 minutos por usuário (reabrir um já liberado não gasta). Dono e respostas já ocultas não contam. Acima do limite: `200` sem telefone e WhatsApp e com `contact_hidden_reason: "contact_limit"`, sem `429` | `RATE_CONTACT_VIEWS_PER_USER` | 3 |

Cada rota tem os seus contadores, mesmo quando duas usam a mesma variável. No local, os limites por IP e por usuário sobem para 1000 (no `docker-compose.yml` e no `Makefile`) porque tudo vem do mesmo IP e a collection do Postman roda várias vezes seguidas; a exceção é o de contatos abertos, que fica em 3 anúncios diferentes para a pasta 19 da collection conseguir bater nele (as outras pastas abrem poucos anúncios diferentes por conta, mas muitas execuções seguidas na mesma janela de 30 minutos com as contas do seed podem alcançá-lo: reinicie a API para zerar); os por e-mail ficam nos padrões de produção. Para testar um limite de verdade no local, ponha o valor no `.env` (ex.: `RATE_LOGIN_PER_IP=10`) e suba a API de novo.

O limite por e-mail do "Esqueci minha senha" vale igual para e-mail cadastrado ou não, e a chamada recusada não manda e-mail: o `429` não revela se a conta existe. O cooldown de 1 minuto do reenvio continua à parte (`429` "aguarde 1 minuto antes de pedir um novo link", com `Retry-After: 60`).

**IP do cliente.** Sem `TRUSTED_PROXIES`, o limite usa o IP da conexão e ignora `X-Forwarded-For`. Atrás do proxy da hospedagem, configure `TRUSTED_PROXIES` com os IPs ou CIDRs do proxy (separados por vírgula): só deles o `X-Forwarded-For` vale. Um valor inválido impede a API de subir. Atenção: no `make up`, o app chega à API pelo nginx do container `web` (`/api/`), que repassa o `X-Forwarded-For`. Sem `TRUSTED_PROXIES`, a API vê o IP do nginx em toda requisição, e todos os usuários dividem os mesmos limites por IP. No local isso passa despercebido porque esses limites estão em 1000; para subir com os limites de produção, configure `TRUSTED_PROXIES` com o IP ou a rede de quem fica na frente da API (o nginx do `web` ou o proxy da hospedagem).

**Roteiro rápido (sem mexer nos limites do local):** em `/forgot-password`, peça o link 4 vezes seguidas para o mesmo e-mail; a 4ª mostra "Muitas tentativas. Tente de novo em 60 minutos." (o número cai com o tempo). Em `/login`, erre a senha de uma conta 5 vezes; a 6ª tentativa, mesmo com a senha certa, mostra a mensagem do limite.

Para criar outras contas, use a tela `/register` (marque as duas caixas, termos e 18 anos) ou `POST /auth/register` (com `terms_version` e `age_confirmed`, seção 6.1); a senha precisa ter no mínimo 8 caracteres. Para promover alguém a admin:

```bash
docker compose exec postgres psql -U cecap -d cecap -c "UPDATE users SET is_admin = true WHERE email = 'fulano@exemplo.com'"
```

Nas rotas `/admin`, a permissão vale na próxima requisição: o backend lê `is_admin` do banco a cada chamada, nunca do token, então nem é preciso entrar de novo. O que depende de `/me` é o item **Admin** do menu do app: depois de promover, a pessoa precisa recarregar o app (ou sair e entrar) para ele aparecer. Rebaixar (`SET is_admin = false`) já vale na requisição seguinte, mesmo com o token antigo (roteiro da seção 5.8).

### 4.2.3 Minha conta

Quem está logado vê e edita o próprio perfil em **Minha conta** (`/account`, no cabeçalho ou, em tela estreita, no menu ao lado de "Meu painel"). Para editar ou trocar a senha, **use uma conta criada em `/register`**, não as do seed.

- A página tem três abas, com a aba escolhida no endereço: **Seus dados** (`/account`, a inicial, com o perfil, o endereço atual e a troca de CEP; `?aba=endereco`, de links antigos, também abre Seus dados; `?aba=seguranca` **Segurança**, `?aba=privacidade` **Privacidade**). Endereço de aba inválido cai em Seus dados; os links antigos com âncora (`#perfil`, `#endereco`, `#email-senha`, `#apagar`) abrem a aba certa. Cada troca de aba vale uma entrada do histórico (o voltar do navegador volta à aba anterior, sem pedir confirmação). Com formulário alterado e não salvo (inclusive senha digitada), trocar de aba pede "Descartar alterações?"; sem alterações, troca direto. As abas respondem a setas, Home e End, e cabem em 360 px sem rolagem da página (a faixa de abas rola sozinha). Os itens abaixo estão distribuídos assim: dados, e-mail confirmado e perfil em Seus dados; CEP, endereço e bairro também em Seus dados; e-mail e senha em Segurança; links legais e apagar conta em Privacidade.
- A página mostra nome, e-mail (e se está confirmado), telefone, WhatsApp, CEP, endereço, bairro (na cidade toda, "Cunha (cidade toda)") e a data de cadastro.
- Diz se a pessoa pode anunciar. Quando não pode, mostra o mesmo texto do `publish_refusal` do `/me` (por exemplo "Confirme seu e-mail para anunciar") e, se for o e-mail, o botão "Reenviar confirmação".
- **Editar o perfil:** só nome, telefone, WhatsApp e complemento. Nome é obrigatório e basta um entre telefone e WhatsApp. CEP, endereço, bairro e e-mail não se editam aqui: têm formulários próprios, **Trocar CEP** (também em Seus dados) e **Trocar e-mail** (seção 4.2.5). Mudar telefone ou WhatsApp não muda os anúncios já publicados: o contato de cada anúncio é editado no próprio anúncio. A API ignora qualquer outro campo do corpo (e-mail, CEP, bairro, `is_admin`).
- **Trocar a senha:** informe a atual e a nova (8 a 72 caracteres, as regras da redefinição). A sessão do aparelho continua, com tokens novos; as outras sessões são encerradas: o refresh token delas passa a dar `401`, e o access token que já tinham vale até vencer (no máximo 15 min), como na redefinição. As senhas atuais erradas somam com as falhas de login da conta: 5 em 15 min, entre as duas, bloqueiam a troca e o login dessa conta (seção 4.2.2).

Sem navegador: `PATCH /me` com `{"name", "phone", "whatsapp", "complement"}`, só os que mudam (`200` com o perfil; as regras de nome, telefone e complemento estão na seção 4.2.4) e `POST /me/password` com `{"current_password", "password"}` (`200` com tokens novos).

**Apagar a conta:** no fim de Minha conta, "Apagar minha conta" pede a senha e que se digite `APAGAR`, e traz o link "Esqueci minha senha" (leva a `/forgot-password`; também na página pública `/apagar-conta`). **Use uma conta criada só para isso**, nunca uma do seed. A exclusão é imediata e não tem volta:

- Apaga a conta, os anúncios dela (com as fotos no armazenamento), os links pendentes e as denúncias que ela fez. Um último e-mail ("Conta apagada") chega no Mailpit.
- **Fica** o que é histórico de outros: os registros do admin sobre a conta ou os anúncios dela continuam no Histórico, com o retrato ("Nome (e-mail)" ou o título), sem o vínculo (`target_id` nulo); as denúncias que outras pessoas fizeram sobre os anúncios dela continuam, com o título como retrato e sem anúncio nem anunciante, e as abertas viram `apagado_pelo_dono`.
- A sessão termina e o app volta ao login com "Sua conta foi apagada.". Login, refresh e o access token antigo passam a dar `401`.
- **Conta suspensa também se apaga:** ela não consegue entrar, então a mensagem "Conta suspensa..." do login traz o link "Apagar minha conta" (`/apagar-conta`), com e-mail, senha e `APAGAR`. Depois, o mesmo e-mail pode criar uma conta nova.
- **O último admin não se apaga:** `409` "Não dá para apagar a conta do último admin. Promova outra conta antes.".
- Sem navegador: `POST /auth/delete-account` com `{"email", "password", "confirmation": "APAGAR"}`, **sem token** (a rota é pública justamente para a conta suspensa) → `204`.

### 4.2.4 Telefone, nome e complemento

O cadastro, a edição do perfil e o anúncio recusam dados fora destas regras, com `400` e o campo na resposta:

| Dado | Regra | Campo da recusa e mensagem |
|---|---|---|
| Telefone e WhatsApp (cadastro e perfil) | DDD + número: 10 dígitos (fixo) ou 11 (celular). Um `55` na frente (12 ou 13 dígitos) é aceito e removido. Nenhum DDD começa com 0: `(011) 3333-4444`, com o 0 da operadora, é recusado. Só os dígitos de 0 a 9 contam; parênteses, espaços, hífen e `+` são ignorados | `phone` ou `whatsapp`: "informe o telefone com DDD (10 ou 11 dígitos)". Vazio continua valendo onde o campo é opcional (no cadastro o telefone é obrigatório: "informe um telefone") |
| Telefone e WhatsApp do contato do anúncio | A mesma regra, ao criar e ao editar | `contact_phone` ou `contact_whatsapp`: a mesma mensagem |
| Nome | De 2 a 80 caracteres, sem contar os espaços das pontas. Vazio continua "informe seu nome" | `name`: "o nome precisa ter de 2 a 80 caracteres" |
| Complemento do endereço | Até 100 caracteres (pode ficar vazio) | `complement`: "o complemento pode ter até 100 caracteres" |

- O que passa é gravado só com os dígitos e sem o `55`: `+55 (11) 98888-7777` vira `11988887777`, no perfil e no contato do anúncio.
- Os limites exatos passam: nome de 2 e de 80 caracteres, complemento de 100.
- No app, a recusa aparece junto do campo, no cadastro, em Minha conta e no formulário do anúncio (roteiros 5.7 e 5.5; o cadastro está na linha "Cadastro" da tabela de telas). No anúncio, o app avisa antes de enviar, com a mesma regra.
- Contas e anúncios antigos fora da regra continuam como estão: nenhuma migration os corrige, e a API não consegue criar um assim (por isso a collection não os monta). Quem tem telefone antigo fora da regra só precisa corrigi-lo ao editar o perfil ou o anúncio, quando a API pede o telefone certo.
- Fora do escopo: a API não confere se o número existe nem aceita números de fora do Brasil.

### 4.2.5 Trocar CEP, bairro e e-mail

O bairro da conta vem sempre do CEP, consultado no ViaCEP (nunca do que o navegador manda), e o e-mail só muda quando o endereço novo prova que é da pessoa. **Use contas criadas em `/register`**: as do seed servem de dados fixos para as outras seções.

**Trocar o CEP** (`/account`, formulário **Trocar CEP**; `POST /me/cep` com `{cep, street, number, current_password, move_listings}` → `200` com o perfil, no formato do `GET /me`):

- Pede a **senha atual**: errada → `400` no campo `current_password`, sem trocar nada (conta no limite da seção 4.2.2). CEP que não existe → `400` no campo `cep`; ViaCEP fora do ar → `503`; rua ou número vazios → `400` no campo `address`.
- **Outro CEP do mesmo bairro** grava só o endereço, a qualquer momento: não inicia prazo, não pede escolha e não move anúncio.
- **Mudar de bairro** vale uma vez a cada **30 dias**. Dentro do prazo: `409` "Você já trocou de bairro há pouco. A próxima troca fica liberada em DD/MM/AAAA." (data em horário de Brasília) e o corpo traz também `available_at` (RFC 3339). Depois de trocar, o `GET /me` e a resposta da troca trazem `neighborhood_change_available_at` (some quando já pode trocar). Trocar o bairro limpa o complemento do endereço.
- **Anúncios:** `move_listings: true` leva todos, em qualquer situação, ao bairro novo; `false` ou o campo ausente deixa os anúncios no bairro antigo (nunca `400` por isso). Se não muda de bairro, o campo é ignorado.
- Vale **na hora**: o feed "Meu bairro" e "Bairros vizinhos" e a visibilidade do contato passam a usar o bairro novo (lido do banco), e o anúncio que ficou continua no bairro antigo, com a regra de contato do bairro antigo.

**Mover um anúncio** (edição do anúncio, "Mover para meu bairro atual"; `POST /listings/:id/move-to-my-neighborhood`, sem corpo → `200` com o anúncio): o anúncio guarda o bairro da publicação até o **dono** movê-lo; o destino é sempre o bairro atual do dono, lido do banco (não se escolhe outro). Exige cadastro completo como editar (`403` com a mensagem do `publish_refusal`), `403` para quem não é o dono, `404` e `400` (id inválido); já no bairro do dono, devolve o anúncio como está. Não muda status, validade nem fotos. O botão só aparece quando o bairro do anúncio é diferente do atual.

**Trocar o e-mail** (`/account`, formulário **Trocar e-mail**; `POST /me/email` com `{new_email, current_password}` → `204`):

- A troca fica **pendente** até o link ser aberto. O link (`/confirm-email-change?token=...`, 24 h, uso único) vai para o **e-mail novo**; o **antigo** recebe só um aviso, sem link ("Pedido de troca de e-mail", no Mailpit). Até confirmar, o login segue com o e-mail antigo.
- Senha errada → `400` `current_password`; e-mail mal formado ou igual ao atual → `400` no campo `email`; e-mail que outra conta usa → `409` `{"error": "e-mail já cadastrado", "field": "email"}`. Um pedido novo invalida o anterior, mas só 1 minuto depois do último link (antes disso, `429` com `Retry-After`).
- `POST /auth/confirm-email-change` com `{token}` (público) → `204`: o e-mail da conta passa a ser o novo, já confirmado, e os links de confirmação e de redefinição do e-mail antigo são apagados. Link usado, vencido, trocado por outro ou inexistente → `400` "link de confirmação inválido, expirado ou já usado; peça um novo"; se outra conta ficou com o e-mail nesse meio-tempo, `409` no campo `email`. A página pública é `/confirm-email-change`.
- Trocar ou redefinir a **senha** cancela a troca de e-mail pendente (o link deixa de valer).

**O admin corrige o bairro** de uma conta (detalhe do usuário, "Corrigir bairro"; `POST /admin/users/:id/neighborhood` com `{cep, reason}` → `204`, `reason` opcional, até 500 caracteres): sem senha, sem o prazo de 30 dias, sem mexer nos anúncios (quem decide é o dono, ao editá-los) e sem mexer no prazo da conta; rua, número e complemento são limpos. `400` no campo `cep` (ou `reason`, com nota de mais de 500 caracteres), `404` (conta inexistente) e `503` (ViaCEP). Grava `change_user_neighborhood` no Histórico, na mesma transação, com "Nome (e-mail)" no retrato e o CEP, o bairro e a nota no motivo; o filtro `?action=change_user_neighborhood` o encontra (na tela, "Corrigiu o bairro de uma conta").

Limitação conhecida: o botão "Mover para meu bairro atual" compara o bairro pelo nome e pelo tipo, então dois bairros de mesmo nome em cidades diferentes parecem iguais e o botão não aparece (a API move normalmente).

### 4.3 Fronteiras e feed por alcance

Dois bairros são **vizinhos** quando fazem fronteira. As fronteiras são dados, na tabela `neighborhood_borders`: cada par é guardado uma vez e vale nos dois sentidos (A–B é o mesmo que B–A), mas não é transitivo (vizinho do vizinho não é vizinho). Elas são gravadas por migration, script ou pela aba Bairros do admin (seção 5.12), nunca deduzidas por código. Hoje existem duas, da migration `000014`:

| Bairro | Vizinhos |
|---|---|
| Parque Cecap | Vila Barros, Vila Fátima |
| Vila Barros | Parque Cecap |
| Vila Fátima (sem conta no seed) | Parque Cecap |
| Vila Miriam, Cunha (cidade toda), Jd. Cecap, bairros novos | nenhum |

Vila Barros e Vila Fátima não são vizinhas entre si: a fronteira não passa adiante pelo Parque Cecap.

A vitrine tem três **alcances** (`GET /listings?scope=`), sempre a partir do bairro de quem está logado, lido do banco:

| Alcance | `scope` | Mostra | Sem login |
|---|---|---|---|
| Meu bairro | `bairro` | os anúncios do seu bairro; com poucos, completa com os vizinhos (abaixo) | `400` no campo `scope` |
| Bairros vizinhos | `vizinhos` | os do seu bairro e os dos vizinhos, do mais novo para o mais antigo. Sem fronteiras, é o próprio bairro | `400` no campo `scope` |
| Todos | `todos` ou vazio | todos os anúncios ativos (o padrão da API) | igual a logado |

- **Complemento:** em "Meu bairro", se o bairro tem menos de N anúncios ativos (na categoria escolhida) e os vizinhos têm algum, a lista traz os do bairro primeiro e depois os dos vizinhos, e a resposta vem com `completed_with_neighbors: true`. O app mostra "Poucos anúncios em <bairro>. Mostrando também bairros vizinhos.". N é `FEED_FILL_MIN` (padrão 8). Sem anúncios dos vizinhos na categoria, não completa.
- Sem login, `bairro` e `vizinhos` respondem "Entre na sua conta para ver os anúncios do seu bairro"; um alcance desconhecido responde "alcance inválido". Os dois são `400` com `"field": "scope"`.
- O alcance só escolhe quais anúncios aparecem: o contato continua seguindo a seção 4.1. Um anúncio "Só do meu bairro" do vizinho aparece no feed sem o contato (`neighborhood_only`).
- No app, o seletor "Meu bairro | Bairros vizinhos | Todos" só aparece para quem está logado numa conta ligada a um bairro (`neighborhood_id` no `/me`), começa em "Meu bairro" e a escolha fica guardada no aparelho (não na conta). Sem login, ou numa conta sem bairro ligado, a vitrine é sempre "Todos". Uma sessão guardada antes desta versão fica em "Todos" até o app recarregar o `/me`, o que acontece ao abri-lo.

Com o seed (10 contas, 29 anúncios ativos no feed; o do `suspenso@cecap.dev` fica oculto e o "Ventilador de mesa" do `jdcecap@cecap.dev` está pausado): Parque Cecap e Vila Barros têm 3 anúncios ativos cada, Vila Miriam e Cunha têm 1, e Centro e Gopoúva (vitrine de demonstração, sem fronteiras) têm 10 e 11. Por isso o "Meu bairro" do `vizinho@cecap.dev` e o do `morador@cecap.dev` completam com o bairro vizinho, e o da `miriam@cecap.dev` não, porque Vila Miriam não tem fronteiras.

### 4.4 Busca por texto

A vitrine tem um campo de busca (`GET /listings?q=`) que filtra pelo título e pela descrição:

- Sem diferenciar maiúsculas de minúsculas nem acentos: "SOFA" acha "Sofá 3 lugares", "violao" acha "Aulas de violão".
- Todas as palavras precisam aparecer, em qualquer ordem e em qualquer um dos dois campos: "bicicleta aro" acha "Procuro bicicleta infantil" ("Aro 16" está só na descrição), e "bicicleta infantil" não acha "Bicicleta aro 29". A palavra casa também dentro de outra ("aro" acha "caro").
- `q` vazio ou só com espaços é o feed sem busca. Com 1 caractere ou mais de 100 (contados depois de tirar os espaços das pontas), a resposta é `400` "A busca precisa ter de 2 a 100 caracteres"; com bytes que não são UTF-8 ou o byte nulo, `400` "A busca tem caracteres inválidos". Os dois vêm com `"field": "q"`.
- A ordem continua do mais novo para o mais antigo, sem relevância. A busca vale junto com o alcance, a categoria e a paginação. Em "Meu bairro", o complemento conta só os anúncios que casam com a busca: com o seed, "bicicleta" em Vila Barros traz "Procuro bicicleta infantil" e depois a "Bicicleta aro 29" do Parque Cecap, com `completed_with_neighbors: true`.
- O contato segue a seção 4.1, com ou sem busca.
- No app, a busca fica no endereço (`/?q=bicicleta`), para poder ser compartilhada, mas não é guardada no aparelho: abrir a Home sem `?q=` é o feed sem busca. O alcance continua guardado.

## 5. Testar pelo app

Teste no tamanho de celular também: no Chrome, abra o DevTools (F12), ative o modo dispositivo (Ctrl+Shift+M ou Cmd+Shift+M) e escolha uma largura de 375 px.

| Tela | URL | O que conferir |
|---|---|---|
| Cabeçalho | todas | Logado: a partir de 1024 px os links "Meu painel", "Minha conta" e "Admin" (só admin) ficam visíveis no cabeçalho; abaixo disso vão para o botão de menu (☰), com Sair. Visitante: "+ Anunciar" (leva ao login e volta para `/listings/new`), "Entrar" e "Criar conta" (esta some abaixo de 640 px). Cabeçalho e rodapé têm o mesmo container de 1120 px em todas as rotas. "+ Anunciar" aparece para quem tem o cadastro completo, de qualquer bairro (não aparece antes de confirmar o e-mail). Nada é cortado a 375 px |
| Vitrine | `/` | Feed com todos os anúncios ativos, seletor de alcance para quem está logado (seção 5.2), filtros por categoria, "Carregar mais" (20 por página), bairro do anunciante em cada card ("Cunha (cidade toda)" para a cidade toda) |
| Detalhe | `/listings/:id` | Bairro do anunciante; contato ou a mensagem do motivo da ocultação (seção 4.1); galeria em moldura fixa 4:3, de mesma altura para foto em pé e deitada, com a foto inteira sobre o fundo desfocado, sem mudar de tamanho ao trocar de foto; clicar na foto (ou Enter) abre a foto ampliada em tela cheia, em qualquer categoria, com setas, deslizar, pinça, Esc ou "Fechar", e o foco volta ao botão "Ampliar foto" |
| Cadastro | `/register` | Duas caixas obrigatórias, desmarcadas: "Li e aceito os Termos de Uso e a Política de Privacidade" (com links para `/termos` e `/privacidade`) e "Declaro ter 18 anos ou mais"; o botão só envia com as duas marcadas e a API recusa sem elas (`terms`, `age`). O CEP preenche o endereço (ViaCEP); o complemento (bloco, apartamento etc.) é opcional. Nome, telefone, WhatsApp e complemento fora das regras da seção 4.2.4 são recusados junto do campo, com a mensagem da API |
| Privacidade e Termos | `/privacidade`, `/termos` | Públicos (sem login), com a data de vigência 26/11/2026 nos Termos e 29/11/2026 na Política (a versão aceita no cadastro é 2026-11-26); os Termos têm a seção 9, "Conteúdo patrocinado (destaques)", com a versão das regras (`2026-11-25`, que não é a do cadastro) e a Política traz os dados dos destaques na tabela da seção 3; os dois links ficam no rodapé de todas as páginas |
| Login | `/login` | Volta para a página de origem (`?next=`) |
| Novo anúncio | `/listings/new` | Telefone ou WhatsApp do contato fora da regra da seção 4.2.4 é recusado junto do campo; visibilidade do contato ("Todos", o padrão, à esquerda, ou "Só do meu bairro"; na edição vem a salva); preço obrigatório só em venda; o campo só aceita dígitos e a vírgula dos centavos (letras e símbolos são descartados ao digitar ou colar: "R$ 1.500,00" vira "1500,00"; com vírgula, os pontos somem; sem vírgula, se o texto é milhar agrupado ("1.500", "10.000", "1.250.000") os pontos somem ("1500"), senão o primeiro ponto vira a vírgula dos centavos: "19.99" vira "19,99", "1.5" vira "1,5"; centavos cortados em 2 casas) e é completado com os centavos ao sair do campo ("45" → "45,00", "45,5" → "45,50"); até 6 fotos comprimidas para menos de 1 MB. Quem não pode publicar vê a recusa |
| Meu painel | `/my-listings` | Título "Meu painel" com duas seções (abas): Meus anúncios (padrão) e Denúncias (`/my-listings?secao=denuncias`), esta com "Que fiz" (título do anúncio, motivo, detalhes, data e situação: Aberta, Procedente, Improcedente ou Apagado pelo dono) e "Que recebi" (só as procedentes: título, motivo, datas e resultado, nunca quem denunciou nem os detalhes), cada uma com estado vazio próprio. Em Meus anúncios: miniatura da primeira foto (ícone neutro sem foto); filtros Todos, Ativos, Pausados, Expirados e Encerrados (os vendidos; filtro sem anúncios mostra mensagem própria); Editar (em qualquer status), Renovar (só em expirado, ou ativo que vence em até 3 dias; pausado não tem Renovar, porque renovar o reativaria; depois mostra no topo o aviso `"<título>": Renovado até dd/mm/aaaa`, também quando o filtro tira o anúncio da lista), Pausar, Reativar, Vendido (pede confirmação: vendido não volta, para vender de novo use Pausar), Remover; "Carregar mais" depois de 20 anúncios |
| Editar anúncio | `/my-listings/:id/edit` | Formulário preenchido com o anúncio; "Remover foto N"; salvar não muda status, validade nem bairro (seção 5.5) |
| Divulgar no bairro | `/destaques/novo`, `/destaques/:id/editar` | Formulário de evento ou divulgação, com o aviso de preço do painel, a foto de fundo do banner (faixa 5:2 no "Ajustar"), fotos ou cartaz da página e a caixa "Li e aceito as regras de conteúdo patrocinado" (com link para a seção 9 dos Termos). Roteiro na seção 5.13 |
| Meus destaques | `/my-listings?secao=destaques` | Os destaques da conta com a situação, o motivo da recusa, "Encerrar", "Apagar" e "Descartar nova versão". Roteiro na seção 5.13 |
| Página do destaque | `/destaques/:id` | Pública, sem login: selo "Patrocinado", galeria 4:3, detalhes e o botão para o link (só `https://`); "não encontrado" para o que não está no ar |
| Admin | `/admin` | Sete abas (`?aba=visao-geral`, `denuncias`, `anuncios`, `destaques`, `usuarios`, `bairros`, `historico`), com Destaques (três partes, uma por vez, em `?secao=`: "Pedidos para aprovar", "Destaques no ar" e "Aviso de preço"; seção 5.13): Visão geral (pendências, números e gráficos, com links para as outras abas já filtradas), Denúncias (a fila de abertas por anúncio e as resolvidas), Anúncios (todas as situações, filtros, remoção com motivo), Usuários (busca, filtros, detalhe e ações sobre a conta; seção 5.10), Bairros (fronteiras e junção; seção 5.12) e Histórico das ações do admin. O item Admin do menu mostra o número de denúncias abertas. Roteiro na seção 5.8; o de denunciar, na 5.9; o de usuários, na 5.10 |

### 5.1 Roteiro por bairro

Pré-requisito: `make up` (ou `make seed`) feito, para existirem as 10 contas e os 33 anúncios. Use uma janela anônima para o passo 1.

1. **Visitante sem conta** (janela anônima):
   - a vitrine mostra todos os anúncios ativos, cada um com o bairro do anunciante, inclusive "Cunha (cidade toda)" no "Queijo artesanal";
   - em qualquer anúncio ("Sofá 3 lugares", "Roupas de bebê") aparece "Entre ou crie uma conta para ver o contato", com os botões Entrar e Criar conta;
   - não há "+ Anunciar".
2. **`vizinho@cecap.dev`** (Vila Barros):
   - "+ Anunciar" aparece; publique um anúncio e confira que o padrão marcado é "Todos", à esquerda e que o card mostra "Vila Barros";
   - "Bicicleta aro 29" (do morador, "Todos") mostra o contato;
   - "Sofá 3 lugares" (do morador, "Só do meu bairro") mostra "Contato disponível só para moradores de Parque Cecap";
   - nos próprios anúncios o contato aparece sempre.
3. **`morador@cecap.dev`** (Parque Cecap):
   - vê o contato do "Sofá 3 lugares" e do "Aulas de violão" (mesmo bairro) e do "Roupas de bebê" e do "Queijo artesanal" ("Todos");
   - "Conserto de celulares" (do vizinho) mostra "Contato disponível só para moradores de Vila Barros", e "Cadeira de escritório" a mesma frase com Vila Miriam.
4. **`cunha@cecap.dev`** (Cunha, cidade toda): publica normalmente; o anúncio novo sai com "Cunha (cidade toda)".
5. **`admin@cecap.dev`**: em `/admin`, aba Anúncios, remova um anúncio com motivo. Ele some do feed, o e-mail com o motivo aparece no Mailpit e a remoção aparece na aba Histórico (roteiro completo na seção 5.8).
6. **Cadastro de verdade**: em `/register`, cadastre-se com `07190-050` (Parque Cecap), `07120-000` (Jardim Pinhal, bairro que o seed não cria) e `12530-000` (Cunha, cidade com CEP único). Um CEP que não existe (por exemplo `00000-000`) recusa o cadastro com "CEP não encontrado". Em cada cadastro, antes de confirmar o e-mail:
   - o app mostra o aviso de e-mail não confirmado e não há "+ Anunciar";
   - a API recusa a publicação com "Confirme seu e-mail para anunciar" (403), em qualquer bairro, e o `/me` traz essa frase em `publish_refusal`;
   - "Roupas de bebê" (contato "Todos") fica sem contato, com o pedido de confirmação;
   - o `/me` traz o bairro do CEP em `neighborhood` ("Jardim Pinhal"; em Cunha, "Cunha"), mesmo que você digite outro no formulário, e o bairro ligado à conta em `neighborhood_name` ("Jardim Pinhal"; em Cunha, "Cunha") com `neighborhood_kind` `bairro` (em Cunha, `cidade`).
7. **Confirmar o e-mail** (seção 4.2), numa conta recém-cadastrada e ainda não confirmada, nesta ordem:
   1. Logo após o cadastro, clique em "Reenviar e-mail" no aviso: aparece a mensagem de espera de 1 minuto (429).
   2. Espere 1 minuto e reenvie: dá certo e chegam dois e-mails no Mailpit para a conta.
   3. Abra o link **antigo** (o do primeiro e-mail): erro de link inválido, porque o novo invalidou o anterior (400).
   4. Abra o link **novo**: a página mostra "E-mail confirmado" e o aviso some. A conta passa a publicar, seja qual for o bairro, e a ver os contatos da tabela da seção 4.1. Em Jardim Pinhal, o anúncio publicado sai com "Jardim Pinhal" e o contato "Só do meu bairro" dele fica oculto para o `morador@cecap.dev`.
   5. Abra o mesmo link de novo: erro, porque o link é de uso único.
   6. Peça o reenvio com o e-mail já confirmado (`POST /auth/resend-confirmation` com o token da conta): `409`.

### 5.2 Roteiro do feed por alcance

Pré-requisito: o seed recém-criado (`make reset && make up`), para as contagens da seção 4.3 valerem. Anúncios que você criar no Parque Cecap ou em Vila Barros mudam o que aparece; com 8 ou mais num bairro, o "Meu bairro" dele deixa de completar.

1. **Visitante sem conta** (janela anônima): a vitrine mostra todos os anúncios ativos e **não há seletor de alcance**. Pela API, `GET /listings?scope=bairro` responde `400` "Entre na sua conta para ver os anúncios do seu bairro".
2. **`vizinho@cecap.dev`** (Vila Barros), na vitrine:
   - o seletor "Meu bairro | Bairros vizinhos | Todos" aparece, com "Meu bairro" marcado na primeira vez;
   - **Meu bairro**: aparece o aviso "Poucos anúncios em Vila Barros. Mostrando também bairros vizinhos."; primeiro os 3 anúncios de Vila Barros, do mais novo para o mais antigo ("Conserto de celulares", "Procuro bicicleta infantil", "Roupas de bebê"), depois os 3 do Parque Cecap ("Aulas de violão", "Sofá 3 lugares", "Bicicleta aro 29"). Nenhum de Vila Miriam nem de Cunha. "Sofá 3 lugares" aparece, mas o contato continua oculto ("Contato disponível só para moradores de Parque Cecap");
   - **Meu bairro** com a categoria Procuro: só "Procuro bicicleta infantil", sem o aviso (o Parque Cecap não tem "Procuro"); o mesmo com Desapego ("Roupas de bebê");
   - **Meu bairro** com a categoria Serviço: o aviso volta, com "Conserto de celulares" e depois "Aulas de violão" (do Parque Cecap);
   - **Bairros vizinhos**: os mesmos 6 anúncios, do mais novo para o mais antigo, sem o aviso;
   - **Todos**: os 29 anúncios ativos (20 na primeira página, o resto em "Carregar mais"), inclusive "Cadeira de escritório" (Vila Miriam), "Queijo artesanal" (Cunha) e os de Centro e Gopoúva;
   - recarregue a página: o alcance escolhido continua marcado (fica guardado no aparelho).
3. **`morador@cecap.dev`** (Parque Cecap): **Meu bairro** também completa ("Poucos anúncios em Parque Cecap…"), com os 3 do Parque Cecap e depois os 3 de Vila Barros. Vila Fátima é vizinha, mas não tem anúncios.
4. **`miriam@cecap.dev`** (Vila Miriam, sem fronteiras):
   - **Meu bairro** e **Bairros vizinhos** mostram só "Cadeira de escritório", sem o aviso;
   - pause a "Cadeira de escritório" em `/my-listings` e volte à vitrine: em **Meu bairro** aparece "Ainda não há anúncios no seu bairro." com o botão "Ver bairros vizinhos"; ele troca para **Bairros vizinhos**, que também está vazio ("…no seu bairro nem nos vizinhos.") e oferece "Ver todos", que mostra os anúncios dos outros bairros. Reative o anúncio no fim.
5. **`cunha@cecap.dev`** (Cunha, cidade toda): **Meu bairro** mostra só o "Queijo artesanal"; a cidade toda segue as mesmas regras de um bairro.

### 5.3 Roteiro das correções do polimento

Cada item abaixo corresponde a uma correção feita depois do MVP.

**Menu do cabeçalho**

1. Logado e a 375 px, toque no ☰: os itens aparecem e nenhum fica cortado.
2. Com o menu aberto, aperte Esc: ele fecha e o foco volta para o ☰.
3. Abra de novo e clique em qualquer lugar fora do menu: ele fecha.
4. Abra de novo e use o botão Voltar do navegador: ele fecha.

**Paginação de "Meus anúncios"** (precisa de mais de 20 anúncios no mesmo usuário; o `morador@cecap.dev` já tem 5)

```bash
TOKEN=$(curl -s -X POST localhost:8080/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"morador@cecap.dev","password":"senha12345"}' | sed -E 's/.*"access_token":"([^"]+)".*/\1/')
for i in $(seq 1 16); do
  curl -s -o /dev/null -X POST localhost:8080/listings -H "Authorization: Bearer $TOKEN" \
    -H 'Content-Type: application/json' \
    -d "{\"title\":\"Teste paginação $i\",\"category\":\"sale\",\"price\":10,\"contact_phone\":\"11999990000\"}"
done
```

1. Em `/my-listings` aparecem 20 anúncios e o botão "Carregar mais".
2. Remova um anúncio da primeira página e clique em "Carregar mais" até o botão sumir. Todos os anúncios aparecem, sem repetidos e sem pular nenhum.
3. Na vitrine (`/`), "Carregar mais" também traz o restante.

Para apagar esses anúncios depois:

```bash
docker compose exec postgres psql -U cecap -d cecap -c \
  "DELETE FROM listings WHERE title LIKE 'Teste paginação %'"
```

**Reativar anúncio pausado que venceu**

1. Em `/my-listings`, pause o "Sofá 3 lugares".
2. Force o vencimento:
   ```bash
   docker compose exec postgres psql -U cecap -d cecap -c \
     "UPDATE listings SET expires_at = NOW() - interval '1 day' WHERE title = 'Sofá 3 lugares'"
   ```
3. Recarregue a página e clique em "Reativar": o anúncio volta ativo e "expira em" passa a ser daqui a 30 dias. Reativar um anúncio pausado ainda no prazo mantém a data original.

**Vitrine: troca de categoria com erro**

1. Na vitrine, com anúncios na tela, pare a API (Ctrl+C no terminal dela).
2. Clique em outra categoria: aparece "Não foi possível carregar os anúncios.", a lista anterior some e não há "Carregar mais".
3. Suba a API de novo e clique em outra categoria: a lista volta.

**Formulário de anúncio** (`/listings/new`)

- Envie uma venda sem preço: aparece "Informe o preço da venda.". Troque a categoria para Serviço: o erro some.
- Emojis contam como 1 caractere no título, como no backend.
- Selecione várias fotos com um arquivo que não é imagem (ex.: um `.txt` renomeado para `.jpg`): as fotos boas entram e o aviso diz quantas falharam. Durante a compressão, o × de remover foto fica desativado.
- Em cada foto, nova ou já salva, toque em "Ajustar": gire, aproxime e arraste (ou use a barra abaixo da moldura: girar, zoom por "−"/"+" ou pelo slider, setas de mover com "Centralizar" no meio, e "Restaurar" no topo; no teclado, setas movem, `+`/`=` e `-`/`_` (com ou sem Shift, e os do teclado numérico) mudam o zoom e `R` gira), depois Aplicar; a miniatura muda. O ajuste abre com a foto cobrindo a moldura 4:3, centralizada (sem faixa vazia). Ao arrastar (ou pelas setas), o movimento para quando a borda da foto encosta na borda da moldura, eixo por eixo. Afastando até o mínimo a foto aparece inteira, com o eixo menor centralizado, e as sobras são preenchidas com a própria foto desfocada (na prévia e no arquivo final), nunca com cinza ou cor lisa. "Centralizar" volta ao enquadramento de abertura da rotação atual (zoom que cobre, centralizado) e "Restaurar" volta à abertura sem giro. Cancelar mantém a versão anterior, e reabrir o ajuste de uma foto nova parte da foto original. Na edição, "Ajustar" numa foto já salva baixa a foto publicada, e Aplicar troca essa foto no mesmo lugar, na hora (sem precisar de "Salvar alterações"), com outra URL; o arquivo antigo sai do armazenamento e o foco volta ao "Ajustar". Se as fotos mudaram em outra tela, aparece "As fotos do anúncio mudaram; recarregue a página" e a lista é recarregada.

**Contato indisponível**

- "Contato indisponível. Entre novamente para ver os dados." só aparece para quem está logado com a sessão expirada; sem conta, a mensagem é o convite para entrar ou criar conta.

**Sessão com a API fora do ar**

1. Entre no app, pare a API e espere mais de 15 minutos (o access token expira).
2. Suba a API de novo e navegue: você continua logado. O app só faz logout quando `/auth/refresh` responde 400 ou 401, não por falha de rede ou erro 5xx.

### 5.4 PWA e service worker

O service worker só é registrado no build de produção:

```bash
cd frontend
npm run build
npm run preview      # http://localhost:4173, também repassa /api para a 8080
```

1. Abra http://localhost:4173 com a API no ar.
2. DevTools → **Application** → **Service workers**: o `sw.js` aparece ativo.
3. DevTools → **Application** → **Cache storage**: há um cache `cecap-<hash>`. O hash muda quando o código muda e se repete numa build idêntica. Respostas de erro (404/500) não entram no cache.
4. Para instalar o app, use o ícone de instalação na barra de endereço do Chrome.

### 5.5 Roteiro de editar anúncio e remover foto

Pré-requisito: `make up` feito. Entre como `morador@cecap.dev`.

1. **Editar**: em `/my-listings`, o "Editar" aparece em todos os anúncios, inclusive o pausado ("Geladeira Brastemp 400 L") e o expirado ("Mesa de jantar 6 lugares"). Abra o "Sofá 3 lugares": o formulário vem preenchido, com as fotos atuais. Este roteiro altera anúncios do seed; como o seed é idempotente pelo título, rode `make reset && make up` ao terminar, antes de outro `make seed`.
   - Mude título, descrição, preço e a visibilidade do contato e salve. Em `/my-listings` e no detalhe aparecem os valores novos; o status continua ativo, "expira em" não muda e o bairro continua "Parque Cecap".
   - Edite o pausado: ele continua pausado depois de salvar.
2. **Recusa de preço**: o "Sofá 3 lugares" já é Venda: apague o preço e salve: "Informe o preço da venda." e nada é gravado.
3. **Recusa de contato**: devolva o preço do "Sofá 3 lugares", ponha `1199999` no telefone e salve: o app avisa "Informe o telefone com DDD (10 ou 11 dígitos)." junto do telefone, antes de enviar, e nada é gravado; o mesmo vale para o WhatsApp. Com `(11) 99999-0000` salva, e o detalhe mostra o contato só com os dígitos (a regra está na seção 4.2.4; a recusa da API, em minúsculas e sem ponto, é coberta pela collection).
4. **Remover foto**: no "Sofá 3 lugares", clique em "Remover foto 1". A foto sai da tela e do anúncio (confira no detalhe) e o arquivo some do bucket (console do MinIO, `cecap-uploads/listings/<id>/`).
5. **Enviar de novo até 6**: na edição, adicione fotos até completar 6 e salve; com 6, não dá para adicionar mais uma.
6. **Fotos que mudaram (409)**: abra a edição do mesmo anúncio em duas abas. Numa, remova a foto 1 e salve. Na outra (ainda mostrando a foto antiga), clique em "Remover foto 1": aparece "As fotos do anúncio mudaram; recarregue a página" e a tela recarrega as fotos atuais, sem remover nenhuma foto a mais.
7. **Anúncio alheio**: logado como `vizinho@cecap.dev`, abra `/my-listings/<id do Sofá>/edit` (copie o id do detalhe): a tela recusa e não mostra o formulário.
8. **Cadastro incompleto**: deixe o `morador@cecap.dev` sem e-mail confirmado:

   ```bash
   docker compose exec postgres psql -U cecap -d cecap -c \
     "UPDATE users SET email_confirmed_at = NULL WHERE email = 'morador@cecap.dev'"
   ```

   Recarregue o app: salvar uma edição recusa com "Confirme seu e-mail para anunciar", mas "Remover foto N" funciona (remover foto, como pausar e apagar, não exige cadastro completo). Para desfazer:

   ```bash
   docker compose exec postgres psql -U cecap -d cecap -c \
     "UPDATE users SET email_confirmed_at = NOW() WHERE email = 'morador@cecap.dev'"
   ```

Os passos 6 e 7 não entram na collection do Postman porque o seed não tem conta incompleta com anúncio e a API não desfaz uma confirmação; a collection cobre o resto (seção 6.3).

### 5.5.1 Roteiro do aluguel

Pré-requisito: `make up` feito. Entre como `morador@cecap.dev`. O roteiro cria um anúncio; remova-o no fim (botão "Remover" em `/my-listings`).

1. **Formulário**: em "Anunciar", escolha a categoria "Aluguel". Aparece o campo "Período" sem nada marcado, com "Por dia", "Por semana" e "Por mês".
2. **Erros**: salve sem preço: "Informe o preço do aluguel." Informe `800` e salve sem escolher o período: "Escolha o período do aluguel." Nada é gravado nos dois casos.
3. **Publicar**: título "Furadeira para alugar", preço `800`, período "Por mês". No card da vitrine e no detalhe o preço aparece como "R$ 800,00/mês"; o texto do compartilhamento nativo (botão "Compartilhar") também traz "R$ 800,00/mês"; sem compartilhamento nativo o botão copia o link e avisa "Link copiado".
4. **Filtro**: na Home, toque em "Aluguel": só aparecem aluguéis, com a "Furadeira para alugar". Volte a "Todas".
5. **Editar**: em `/my-listings`, abra "Editar": o período vem com "Por mês". Troque para "Por semana" e salve: o card e o detalhe passam a "R$ 800,00/semana". Troque a categoria para "Venda" e salve: o período some do formulário e o preço passa a "R$ 800,00" (sem sufixo).
6. **Limpeza**: em `/my-listings`, toque em "Remover" e confirme.

A API desses casos (aluguel válido, sem preço, período inválido, filtro, edição) é a pasta "9. Aluguel e período" da collection (seção 6.3).

### 5.5.2 Roteiro dos imóveis

Pré-requisito: `make reset && make up` (o seed traz os imóveis). Entre como `morador@cecap.dev` (Parque Cecap).

1. **Chip**: na Home há o chip "Imóveis" depois de "Aluguel". Sem ele marcado não há filtros secundários.
2. **Filtros**: toque em "Imóveis": aparecem os grupos "Finalidade" ("Qualquer finalidade", "Venda", "Aluguel") e "Tipo de imóvel" ("Qualquer tipo", "Casa", "Apartamento", "Quarto ou kitnet", "Terreno", "Comercial"). Em "Todos" saem os 5 imóveis do seed. "Aluguel" deixa 3 (quarto, apartamento, sala comercial); somando "Comercial", só a sala; "Venda" deixa a casa e o terreno.
3. **Combinação**: com "Imóveis" e "Aluguel", busque "apartamento": só o apartamento. Troque o alcance para "Meu bairro" (Parque Cecap, que não tem imóveis): estado vazio "Nada encontrado para "apartamento" nesta categoria no seu bairro." e o botão "Ver todos os imóveis" limpa finalidade e tipo.
4. **Sair de Imóveis**: toque em "Venda" na barra de categorias (a de cima, não a "Finalidade"): os filtros secundários somem e a lista é só de Venda, sem nenhum imóvel. O mesmo vale para "Aluguel": o quarto, o apartamento e a sala não aparecem; ficam mesas e tendas, sítio e os alugueis criados à mão. Voltando a "Imóveis", finalidade e tipo estão em "Qualquer ...".
5. **Troca rápida**: alterne "Venda", "Aluguel" e tipos várias vezes seguidas: a lista final é sempre a do último filtro tocado.

A API desses casos (criar imóvel, erros de finalidade, tipo, preço e período, feed combinado e filtros que não trazem imóvel em Venda e Aluguel) é a pasta "18. Imóveis" da collection (seção 6.3).

### 5.6 Roteiro da busca

Pré-requisito: o seed recém-criado (`make reset && make up`).

1. **Visitante sem conta**, na vitrine: digite `bicicleta` e pare de digitar, sem Enter. Uma fração de segundo depois (300 ms), a lista mostra "Bicicleta aro 29" e "Procuro bicicleta infantil", e o endereço passa a `/?q=bicicleta`. Enquanto você digita sem parar, a lista não muda a cada letra; ela só atualiza na pausa. Enter (ou o botão "Buscar") busca na hora, sem esperar.
2. Busque `SOFA`: aparece "Sofá 3 lugares". Busque `bicicleta infantil` (o espaço depois de `bicicleta` continua no campo durante a pausa): só "Procuro bicicleta infantil".
3. Com a busca ativa, toque na categoria Venda: só "Bicicleta aro 29". Volte a "Todas".
4. Busque `bicicleta patinete`: a vitrine diz `Nada encontrado para "bicicleta patinete".` e oferece "Limpar busca".
5. Toque em "Limpar busca" (ou apague o campo e espere a pausa): volta o feed inteiro e o `?q=` sai do endereço. Busque `bicicleta` com Enter e depois troque por `sofa` no seu ritmo (com pausas ou com Enter): o voltar do navegador traz `bicicleta` de volta, com o campo e a lista dela. Agora vá a outra página (ex.: Entrar), toque no logo para voltar à vitrine e, sem Enter, digite `me`, pare, complete `mesa` e pare de novo: o voltar do navegador leva à vitrine sem busca (não a `me`), e mais um voltar leva à página Entrar. A primeira pausa cria uma entrada no histórico; as seguintes trocam essa entrada, sem criar uma por letra. Apagar o campo e esperar também volta à vitrine sem busca, sem deixar uma vitrine repetida no histórico.
6. Apague o campo, digite só `a` e pare (ou tecle Enter): nada acontece, sem aviso, e a lista não muda. Cole mais de 100 letras: "A busca pode ter até 100 caracteres". Abra `/?q=a` direto: a mensagem da API ("A busca precisa ter de 2 a 100 caracteres") aparece junto ao campo.
7. Copie o endereço `/?q=violao` e abra em outra aba: a busca já vem aplicada, com "Aulas de violão".
8. **`vizinho@cecap.dev`** (Vila Barros), em **Meu bairro**, busque `bicicleta`: aparece o aviso "Poucos anúncios em Vila Barros. Mostrando também bairros vizinhos.", primeiro "Procuro bicicleta infantil" e depois "Bicicleta aro 29" (Parque Cecap). Em **Meu bairro**, `violao` traz só "Aulas de violão", também com o aviso. Busque `patinete` em **Meu bairro**: o vazio diz `Nada encontrado para "patinete" no seu bairro.` e oferece "Ver bairros vizinhos".
9. Recarregue a Home sem `?q=` (pelo logo ou pelo endereço `/`): a busca não volta, mas o alcance escolhido continua marcado.

### 5.7 Roteiro de Minha conta

1. Crie uma conta em `/register` e, **sem confirmar o e-mail**, abra o menu e toque em **Minha conta**. A página abre na aba **Seus dados**; confira as três abas (`?aba=seguranca|privacidade`; o antigo `?aba=endereco` abre Seus dados), o voltar do navegador, uma aba inválida (`?aba=xyz`, cai em Seus dados) e o aviso "Descartar alterações?" ao trocar de aba com um campo alterado. A página mostra os dados da conta, o e-mail como não confirmado, a recusa "Confirme seu e-mail para anunciar" e o botão **Reenviar confirmação** (logo depois do cadastro, ele responde "aguarde 1 minuto antes de pedir um novo link"; depois de 1 minuto, manda um e-mail novo, visível no Mailpit).
2. Confirme o e-mail pelo link do Mailpit e volte a Minha conta: a página diz "Você pode anunciar.".
3. Em **Editar dados**, troque nome, telefone, WhatsApp e complemento e toque em **Salvar dados**: aparece "Dados salvos." e a lista **Seus dados** mostra os valores novos; recarregue a página e os valores novos continuam.
4. Apague o nome e salve: o erro "informe seu nome" aparece junto do campo. Apague telefone e WhatsApp e salve: "informe um telefone ou WhatsApp" junto do telefone. Só com o WhatsApp, salva.
   - Digite `1199999` no telefone e salve: "informe o telefone com DDD (10 ou 11 dígitos)" junto do telefone; o mesmo vale para o WhatsApp. Corrija para `+55 (11) 98888-7777`: salva, e a lista **Seus dados** mostra `11988887777`.
   - Troque o nome por uma letra só: "o nome precisa ter de 2 a 80 caracteres" junto do nome (com 81 caracteres, a mesma frase). Cole 101 caracteres no complemento: "o complemento pode ter até 100 caracteres" junto do complemento. Com 80 no nome e 100 no complemento, salva.
5. Abra a mesma conta em outra janela anônima (outra sessão). Na primeira, em **Trocar senha**, informe uma senha atual errada: "senha atual incorreta" no campo da senha atual. Informe a certa e uma nova curta: a regra da redefinição no campo da senha nova. Informe a certa e uma nova válida: "Senha alterada. Os outros aparelhos saem da conta em até 15 minutos." e a sessão continua.
6. Na janela anônima, espere o access token vencer (15 min) ou recarregue depois disso: a sessão cai e o app pede login. Entre com a senha nova; a antiga dá "e-mail ou senha incorretos".
7. **Apagar a conta.** Com uma conta criada só para isso (`/register`, e-mail confirmado), publique um anúncio com foto e, com outra conta do seed (`vizinho@cecap.dev`), denuncie esse anúncio. Abra a conta em outra janela anônima. Na primeira, em **Apagar minha conta**: com `apagar` minúsculo ou vazio, "Digite APAGAR para confirmar" junto do campo (nada é enviado); com a senha errada, "e-mail ou senha incorretos" e a conta continua. Com a senha certa e `APAGAR`: o app vai ao login com "Sua conta foi apagada.", chega o e-mail "Conta apagada" no Mailpit, o anúncio some do feed e o endereço da foto deixa de abrir. Na janela anônima, a próxima ação derruba a sessão. Como admin, em `/admin?aba=denuncias` (Resolvidas, "Apagadas pelo dono"), a denúncia do vizinho continua, com o título e sem anunciante. Entrar com a conta apagada dá "e-mail ou senha incorretos"; cadastrar de novo com o mesmo e-mail funciona.
8. **Conta suspensa se apaga.** Como admin, suspenda uma conta de teste. Tente entrar com ela: além do aviso de conta suspensa aparece "Apagar minha conta", que leva a `/apagar-conta` com o e-mail preenchido. Senha certa e `APAGAR`: "Sua conta foi apagada." no login, e o registro "Suspender conta" continua no Histórico do admin, com "Nome (e-mail)" no retrato.

### 5.8 Roteiro do painel do admin

Pré-requisito: seed recém-criado (`make reset && make up`). Entre como `admin@cecap.dev` e abra `/admin`.

1. **Visão geral** (`?aba=visao-geral`, a aba inicial), de cima para baixo: **Pendências** ("N denúncias abertas em M anúncios" e "N contas sem confirmar o e-mail", ou "Nada pendente por aqui." quando não há nada), **Números** (Usuários, Anúncios ativos, E-mails confirmados em % e Bairros ativos) e três gráficos: **Atividade em 30 dias** (anúncios novos em linha contínua com círculos e cadastros em linha tracejada com quadrados, com o total do período e, em "Ver os números de cada dia", a tabela diária), **Status dos anúncios** (Ativos, Pausados, Expirados e Encerrados, com número e %) e **Bairros com mais anúncios** (os 5 primeiros mais "Outros"). Cada gráfico tem a alternativa em texto (rótulo do SVG e legenda com números) e não depende só de cor. Cada pendência e cada número é um link para a aba com o filtro correspondente na URL (`?aba=denuncias`; `?aba=usuarios&status=nao_confirmado`; `?aba=usuarios`; `?aba=anuncios&status=active`; `?aba=bairros`): o filtro continua ao recarregar, cada troca de filtro vale uma entrada do histórico (o voltar do navegador desfaz) e valor inválido na URL cai no padrão. Confira que o número da Visão geral bate com a lista filtrada (a lista pagina de 20 em 20). A tela cabe em 360 px sem rolagem horizontal; com a API fora do ar mostra "Não foi possível carregar a visão geral." e o botão "Tentar de novo". Com o seed: 10 usuários (1 com a conta suspensa), 30 anúncios ativos (29 no feed, mais o do suspenso, que o admin enxerga), 1 pausado e 1 expirado, e 4 denúncias abertas em 2 anúncios. Confira com o `GET /admin/overview` (`reports.open` e `users.suspended`; a tela não mostra o número de contas suspensas: use o filtro "Suspensas" da aba Usuários). O mesmo endpoint traz `pending`, `activity_30_days` (30 itens; um cadastro às 23:30 de Brasília conta no dia de Brasília, não no dia seguinte de UTC) e `top_neighborhoods`: `items` mais `others` somam os 30 anúncios ativos, e `pending.unconfirmed_accounts` bate com o total de `/admin/users?status=nao_confirmado`. As denúncias têm roteiro próprio na seção 5.9.
2. **Anúncios** (`?aba=anuncios`): a lista traz anúncios em qualquer situação, com dono e bairro.
   - Filtre por situação, categoria e busca (2 a 100 caracteres): "Geladeira Brastemp 400 L" aparece em Pausados e "Mesa de jantar 6 lugares" em Expirados.
   - Clique no nome do dono ou no bairro de um anúncio: aparece um chip com o filtro e a lista fica só com ele; o chip se remove.
   - "Cadeira de escritório" (Vila Miriam, "Só do meu bairro"): o admin, do Parque Cecap, não vê o telefone, só o motivo. O admin segue a mesma regra de contato de qualquer pessoa.
   - Remova um anúncio com motivo: o motivo é obrigatório, o anúncio some do feed e o dono recebe o e-mail (Mailpit).
3. **Histórico** (`?aba=historico`): a remoção aparece no topo, com quem removeu, a data (horário de Brasília), o motivo e o título do anúncio (que continua aparecendo mesmo com o anúncio apagado). Filtre por admin e por período; clicar no nome do admin filtra. Não há botão para apagar ou editar registros, e a API não tem a rota (`DELETE /admin/actions/<id>` → 404/405).
4. **Rebaixamento imediato** (a permissão vem do banco, não do token): com a sessão do admin aberta, rode no terminal

   ```bash
   docker compose exec postgres psql -U cecap -d cecap -c "UPDATE users SET is_admin = false WHERE email = 'admin@cecap.dev'"
   ```

   Sem sair da conta, chame `GET /admin/overview` com o mesmo token (Postman ou curl): `403` "acesso restrito a administradores". No app, recarregue o painel: ele relê o `/me`, manda para a Home e o item Admin some do menu. Promova de novo com `SET is_admin = true`: a API volta a responder `200` na requisição seguinte, com o mesmo token; o item Admin do menu e o `/admin` voltam depois de recarregar o app.

### 5.9 Roteiro das denúncias

Pré-requisito: seed recém-criado (`make reset && make up`), que deixa 4 denúncias abertas (seção 4). Os passos 1 a 4 são de quem denuncia; do 5 em diante, do admin. Os comandos de `curl` ao fim de cada passo mostram o mesmo pela API; o ID do anúncio vem do endereço do detalhe (`/listings/<ID>`).

1. **Quem não pode denunciar.**
   - Sem login, abra o detalhe de um anúncio (por exemplo "Sofá 3 lugares"): ao clicar em "Denunciar anúncio", o app pede "Entre na sua conta para denunciar um anúncio." Pela API: `POST /listings/<ID>/reports` sem token → `401`.
   - Cadastre uma conta nova e **não confirme o e-mail**: "Denunciar anúncio" mostra "Confirme seu e-mail para denunciar." Pela API, com o token dela: `403` `{"error":"Confirme seu e-mail para denunciar"}`.
   - Entre como `morador@cecap.dev` e abra o detalhe de "Sofá 3 lugares" (dele): o botão não aparece. Pela API: `403` `{"error":"Você não pode denunciar o seu próprio anúncio"}`.
2. **Denunciar.** Entre como `miriam@cecap.dev`, abra "Sofá 3 lugares" e clique em "Denunciar anúncio": o título "Denunciar anúncio" continua na tela com o formulário aberto, e "Detalhes (obrigatório)" vale para qualquer motivo. Depois, em "Meu painel" > Denúncias > "Que fiz", a denúncia aparece como Aberta.
   - Sem escolher o motivo, "Enviar denúncia" aponta o campo do motivo.
   - Escolha qualquer motivo sem texto (ou só espaços): o campo de detalhes acusa que o texto é obrigatório. Cole 501 caracteres: o contador passa de 500 e o envio é recusado. Com exatos 500, passa.
   - Escolha "Golpe ou fraude", escreva o texto e envie: "Obrigado, vamos analisar". Pela API: `201` `{"message":"Obrigado, vamos analisar"}`; motivo fora da lista ou ausente → `400` com `field: "reason"`; qualquer motivo sem texto (ou só espaços) e texto de mais de 500 caracteres → `400` com `field: "details"`.
3. **Denunciar de novo.** Recarregue o detalhe e tente outra vez, com a mesma conta: "Você já denunciou este anúncio. Vamos analisar." (`409`), e a fila do admin não ganha uma segunda denúncia da mesma pessoa. Outra conta (por exemplo `vizinho@cecap.dev`) denuncia o mesmo anúncio normalmente: o grupo passa a ter 2.
4. **Ninguém é avisado.** Ninguém recebe e-mail (confira o Mailpit) e o anúncio continua no feed, mesmo com várias denúncias: só o admin age. Pela API, `GET /me/reports/made` (quem denunciou) lista só as denúncias da própria conta, com `details` e `status` (inclusive as de anúncios apagados, com `listing_id` nulo), e `GET /me/reports/received` (o dono) lista só as `procedente`, com `listing_title`, `reason`, `created_at`, `result` e `resolved_at`, sem `reporter`, e-mail, nome nem `details`; uma denúncia aberta ou arquivada não aparece para o dono, outra conta recebe `items: []`, sem token → `401`, conta suspensa → `403`.
5. **A fila.** Entre como `admin@cecap.dev` e abra `/admin?aba=denuncias`; o item Admin do menu mostra o número de abertas.
   - Um cartão por anúncio, com o número de denúncias e quantas de cada motivo. A ordem é a da API: mais denúncias primeiro e, no empate, a denúncia mais antiga. Com o seed, "Bicicleta aro 29" (3) vem antes de "Conserto de celulares" (1); "Sofá 3 lugares", que você denunciou, entra conforme a contagem.
   - Cada denúncia mostra nome e e-mail de quem denunciou, o motivo, o texto e a data. Nunca há telefone ou WhatsApp.
   - Pela API: `GET /admin/reports` (`items[]` com `listing{id, title, status, photo, owner}` (`photo` é a URL da primeira foto, vazia sem foto), `count`, `by_reason`, `oldest_at` e `reports[]`), `GET /admin/reports/open-count` → `{"open": N}` e `reports.open` no `GET /admin/overview`.
6. **Remover pela fila.** No cartão de "Conserto de celulares", informe o motivo (obrigatório) e clique em "Remover anúncio": o anúncio sai do feed, o dono recebe o e-mail (Mailpit), o cartão sai da fila e o contador desce. No filtro de situação "Procedentes" aparece a denúncia, com quem resolveu. Pela API: `POST /admin/listings/<ID>/remove` `{"reason":"..."}` → `204`, e `GET /admin/reports?status=procedente`.
7. **Arquivar.** No cartão de "Bicicleta aro 29", escreva uma nota (opcional) e clique em "Arquivar denúncias": as 3 saem da fila, o anúncio continua no ar e ninguém é avisado. No filtro "Improcedentes" aparecem as 3, com a nota. Pela API: `POST /admin/listings/<ID>/reports/archive` `{"note":"..."}` → `204` (corpo vazio vale como sem nota; nota de mais de 500 caracteres → `400` com `field: "note"`); arquivar de novo → `404` "Este anúncio não tem denúncias abertas".
8. **Histórico.** Em `?aba=historico` as duas ações aparecem com o título do anúncio: "Remover anúncio" (motivo) e "Arquivar denúncias" (a nota como motivo). Pela API: `GET /admin/actions?action=remove_listing` e `?action=archive_reports`. Como todo registro do histórico, não se edita nem se apaga.
9. **Resolvidas.** `GET /admin/reports?status=resolved` traz todas as resolvidas, `procedente` só as removidas, `improcedente` só as arquivadas e `apagado_pelo_dono` só as do anúncio que o dono apagou; outro valor → `400` com `field: "status"`. Cada uma mostra quem anunciou ("Anunciante", `listing_owner`). A aba mostra o mesmo no filtro de situação (Abertas, Resolvidas, Procedentes, Improcedentes, Apagadas pelo dono).
10. **Dono apaga o anúncio.** Entre como o dono de um anúncio que tem denúncias abertas e apague-o: as denúncias abertas saem da fila e do contador, mas não somem. No filtro "Apagadas pelo dono" elas aparecem com o título e o anunciante como retrato, "O dono apagou o anúncio" no lugar de quem resolveu, e sem o link para o anúncio (`listing_id` nulo). As já resolvidas ficam como estavam, também sem o link.
11. **Só o admin.** Com um usuário comum (token do `morador@cecap.dev`), `GET /admin/reports`, `GET /admin/reports/open-count` e `POST /admin/listings/<ID>/reports/archive` → `403`; sem token → `401`. No app, a aba Denúncias não existe para quem não é admin (o item Admin some do menu).

### 5.10 Roteiro dos usuários, da suspensão e dos admins

Pré-requisito: seed recém-criado (`make reset && make up`), que deixa o `admin2@cecap.dev` e o `suspenso@cecap.dev` (seção 4). Entre como `admin@cecap.dev` e abra `/admin?aba=usuarios`. O e-mail que a pessoa recebe ao ser suspensa ou reativada aparece no Mailpit.

1. **Lista, busca e filtros.** Uma conta por linha, das mais novas para as mais antigas, 20 por página ("Carregar mais"), com bairro e as marcas "Admin", "Suspensa" e "E-mail não confirmado" quando valem.
   - Busca por nome ou e-mail (2 a 100 caracteres, mesmas regras da busca do feed): "suspenso" acha a conta suspensa; um termo de 1 caractere é recusado junto do campo.
   - Situação: Todas, Ativas, E-mail não confirmado, Suspensas e Admins. "Suspensas" traz só o `suspenso@cecap.dev`; "Admins", o `admin@cecap.dev` e o `admin2@cecap.dev`.
   - Toque no bairro de uma conta: a lista fica só com as do bairro (chip que se remove).
   - Pela API: `GET /admin/users?q=&status=&neighborhood_id=&page=`; `status` fora de `ativo`, `nao_confirmado`, `suspenso` e `admin` → `400` com `field: "status"`; `neighborhood_id` que não é UUID → `400` com `field: "neighborhood_id"`.
2. **Detalhe sem contato.** "Ver detalhes" numa conta mostra e-mail confirmado, cadastro, bairro, anúncios por situação, denúncias feitas e recebidas e as suspensões. **Nunca há telefone, WhatsApp ou endereço**, nem na tela nem na resposta de `GET /admin/users/<id>` (confira o JSON: não existem `phone` nem `whatsapp`). Abra o `suspenso@cecap.dev`: "Suspensões" traz a atual e uma anterior, com o motivo e quem suspendeu, a mais nova primeiro. Na sua própria conta aparece "Esta é a sua conta: as ações sobre ela ficam com outro admin." e nenhum botão.
3. **Suspender com motivo.** Cadastre uma conta de teste (`/register`, e confirme o e-mail pelo Mailpit), publique um anúncio com ela e **deixe a sessão aberta numa janela anônima**. Na aba Usuários, abra a conta e clique em "Suspender": o motivo é obrigatório ("Confirmar suspensão" não segue sem ele; pela API, motivo ausente ou só espaços → `400` com `field: "reason"`). Confirme: "Conta suspensa." e a pessoa recebe o e-mail de aviso no Mailpit, **sem o motivo**: abra a mensagem e confira que o corpo não tem "Motivo" nem o texto digitado (ele fica só no Histórico e no detalhe da conta).
4. **A conta suspensa não entra.**
   - Login com a senha certa: `403` com `"code": "account_suspended"` e, na tela, "Conta suspensa. Fale com o suporte pelo e-mail ..." (o endereço vem de `SUPPORT_EMAIL`, padrão `suporte@cecap.example`). A mensagem **não** traz o motivo. O app reconhece a suspensão pelo `code`, não pelo texto; nenhum outro `403` traz `code`. Com a senha errada continua `401` "e-mail ou senha incorretos": a resposta não revela a conta.
   - Na janela anônima que ficou aberta: a próxima ação (abrir "Meu painel", por exemplo) encerra a sessão e o app volta ao login com o aviso de conta suspensa, uma única vez (o aviso fica só em memória: recarregar a página de login o faz sumir, e um login bem-sucedido o apaga). Pela API, o token de acesso antigo → `403` na requisição seguinte e `POST /auth/refresh` com o refresh token → `403`, os dois com `"code": "account_suspended"`.
   - **Página pública.** Repita com a janela anônima parada numa página pública (o feed, por exemplo): ao recarregar ou reabrir o app, ele confere a conta em `/me`, vê o `403` com o `code` e encerra a sessão; o aviso aparece ao ir para o login. Se a rede estiver fora ou a API responder `5xx`, a sessão é mantida; sem tokens guardados o app nem chama `/me`.
   - Um token de conta suspensa em rota pública (`GET /listings`) vale como visitante: não vê contatos.
5. **Os anúncios somem sem mudar de status.** O anúncio da conta suspensa (e o "Violão de nylon" do seed) não aparece no feed, na busca nem no detalhe público (`GET /listings/<id>` → `404`, para visitante e para outro morador). No `/admin`, aba Anúncios, filtre pelo dono: o anúncio continua **ativo**. Ao reativar, tudo volta como estava.
6. **Reativar.** No detalhe da conta suspensa, "Reativar" (a nota é opcional): "Conta reativada.", e-mail para a pessoa (Mailpit), login volta a funcionar com uma sessão nova e o anúncio volta ao feed. A suspensão anterior continua em "Suspensões" (o histórico da conta não some). Reativar uma conta que não está suspensa → `409` "Esta conta não está suspensa"; suspender uma já suspensa → `409` "Esta conta já está suspensa".
7. **Quem não se suspende.** Suspender a si mesmo → `403` "Você não pode suspender a sua própria conta" (a tela nem mostra o botão); suspender outro admin (o `admin2@cecap.dev`) → `403` "Para suspender um admin, rebaixe-o antes" (a tela não oferece "Suspender" para admin).
8. **Promover e rebaixar.** Na conta de teste, "Promover a admin" (nota opcional): "Conta promovida a admin.". A permissão vale na requisição seguinte, sem novo login: com o token da conta, `GET /admin/overview` → `200`; depois de recarregar o app, o item Admin aparece no menu dela. "Rebaixar" ("Conta rebaixada.") tira a permissão na hora: `GET /admin/overview` com o mesmo token → `403`. Promover quem já é admin → `409` "Esta conta já é admin"; rebaixar quem não é → `409` "Esta conta não é admin"; rebaixar a si mesmo → `403` "Você não pode rebaixar a sua própria conta"; promover uma conta **suspensa** → `409` "Reative a conta antes de promovê-la a admin".
9. **Sempre ao menos um admin.** Rebaixar o `admin2@cecap.dev` com o `admin@cecap.dev` é permitido (sobra um). Quem chama `/admin/users/<id>/demote` é sempre um admin e não rebaixa a si mesmo, então o último admin só seria atingido por dois rebaixamentos simultâneos (um admin rebaixando o outro ao mesmo tempo): o backend trava as linhas dos admins antes de contar, e quem perde a corrida recebe `409` "Não dá para rebaixar o último admin". Isso é coberto pelos testes do backend; não há roteiro manual. Se rebaixou o `admin2@cecap.dev`, promova-o de novo ao terminar.
10. **Reenviar a confirmação.** Cadastre uma conta sem confirmar o e-mail: na aba Usuários ela traz "E-mail não confirmado" e o botão "Reenviar confirmação" ("Link de confirmação reenviado.", novo e-mail no Mailpit, e o link anterior deixa de valer). Logo após o cadastro ou após outro reenvio → `429` "aguarde 1 minuto antes de pedir um novo link" com `Retry-After: 60`; conta que já confirmou → `409` "e-mail já confirmado" (a tela nem mostra o botão).
11. **Histórico.** Em `?aba=historico` aparecem "Suspender conta", "Reativar conta", "Promover a admin", "Rebaixar admin", "Reenviar confirmação" e "Reenvio da confirmação falhou" (quando o e-mail não sai, logo depois do "Reenviar confirmação"), com a conta como "Nome (e-mail)" no retrato do alvo (que continua assim mesmo se a conta mudar depois) e o motivo ou a nota. Pela API: `GET /admin/actions?action=suspend_user` (e `reactivate_user`, `promote_user`, `demote_user`, `resend_confirmation`, `resend_confirmation_failed`; outro valor → `400` com `field: "action"`). As recusas (409, 403, 429) não deixam registro. A falha do SMTP (`503`) não dá para reproduzir no ambiente local (o Mailpit aceita tudo): está coberta nos testes automáticos do backend. O seed deixa 2 `suspend_user` e 1 `reactivate_user`, em nome do `admin@cecap.dev`.
12. **Visão geral.** Em `?aba=visao-geral`, `users.suspended` no `GET /admin/overview` sobe e desce a cada suspensão e reativação (a tela não tem cartão para esse número).
13. **Só o admin.** Com um usuário comum, `GET /admin/users`, `GET /admin/users/<id>` e as ações → `403` "acesso restrito a administradores"; sem token → `401`. O admin não edita perfis nem apaga contas: a API não tem essas rotas (`DELETE /admin/users/<id>` → `404` ou `405`).

### 5.11 Roteiro de trocar CEP, mover anúncio e trocar e-mail

Pré-requisito: seed recém-criado, internet (o ViaCEP é consultado de verdade) e o Mailpit. CEPs úteis: `07190-050` (Parque Cecap), `07190-000` (Vila Miriam, sem fronteiras), `07192-000` (Vila Barros, vizinha do Parque Cecap) e `12530-000` (Cunha, cidade toda).

1. **Preparar.** Cadastre uma conta em `/register` com `07190-050`, confirme o e-mail pelo Mailpit e publique dois anúncios "Só do meu bairro" com telefone (A e B). Com `miriam@cecap.dev` (Vila Miriam), em outra janela, abra o anúncio A: sem contato, com o bairro do anúncio citado.
2. **Recusas.** Em `/account`, **Trocar CEP**: senha errada → "senha atual incorreta" junto da senha; CEP `00000-000` → recusa junto do CEP; rua ou número vazios → recusa do endereço; as recusas não mudam a conta. A caixa "Levar meus anúncios para o novo bairro" vem desmarcada e só aparece para quem tem anúncios (conta sem anúncios não a vê).
3. **Mesmo bairro é livre.** `07190-050` com outra rua e outro número: salva, o bairro não muda e **não** aparece aviso de prazo.
4. **Trocar de bairro deixando os anúncios.** `07190-000`, rua e número, sem marcar "Levar meus anúncios para o novo bairro": o perfil mostra Vila Miriam, o complemento sumiu e a tela diz "a próxima troca de bairro fica liberada em dd/mm/aaaa" (30 dias adiante). Pela API, `GET /me` traz `neighborhood_change_available_at`.
5. **Vale na hora.** No feed, "Meu bairro" mostra só a Vila Miriam (sem completar: ela não tem fronteiras) e **não** traz A nem B; em "Meu painel" (Meus anúncios) os dois seguem ativos, com o bairro antigo. O dono vê o contato dos dois.
6. **Prazo.** Tente `07192-000` (Vila Barros): recusa "Você já trocou de bairro há pouco. A próxima troca fica liberada em dd/mm/aaaa." com a mesma data do passo 4. Outro CEP da Vila Miriam continua livre e não muda a data.
7. **Mover um anúncio.** Edite o anúncio A: aparece "Este anúncio está em Parque Cecap. Seu bairro atual é Vila Miriam." e **Mover para meu bairro atual**. Toque: o anúncio passa à Vila Miriam, o botão some, status e validade não mudam. A miriam recarrega o anúncio A e agora **vê o contato**; o B segue no Parque Cecap, sem contato para ela. "Meu bairro" da conta traz o A e não o B.
8. **Trocar de bairro levando os anúncios.** Em outra conta nova (Parque Cecap, com anúncios), `07190-000` marcando "Levar meus anúncios para o novo bairro": todos passam à Vila Miriam, em qualquer situação (ativos, pausados, vendidos, expirados). A tela só mostra a caixa a quem tem anúncios; a API a aceita ausente (vale deixar).
9. **O admin corrige o bairro.** Como `admin@cecap.dev`, na aba Usuários abra a conta do passo 1, **Corrigir bairro**, informe `07192-000` e uma nota: a conta fica na Vila Barros, sem rua, número nem complemento, **sem senha e sem esperar os 30 dias**; o prazo da conta e a sessão (outra janela) continuam; os anúncios não se mexem. Em `?aba=historico` aparece "Corrigiu o bairro de uma conta" com "Nome (e-mail)", o CEP, o bairro e a nota; o filtro Ação do Histórico também a lista (pela API, `?action=change_user_neighborhood`). Nova troca pela própria conta → ainda `409` com a mesma data.
10. **Trocar o e-mail.** Em **Trocar e-mail**, senha errada → recusa junto da senha; e-mail igual ao atual ou mal formado → recusa junto do e-mail; `morador@cecap.dev` → "e-mail já cadastrado". Com um e-mail livre e a senha certa: aviso de pedido enviado. No Mailpit: o e-mail novo recebe o link (`/confirm-email-change?token=...`) e o antigo recebe o aviso "Pedido de troca de e-mail", **sem link**. Saia e entre de novo: o e-mail antigo ainda entra; o novo não.
11. **Pedido novo e link.** Peça outra troca logo em seguida: "aguarde 1 minuto". Depois de 1 minuto, com outro e-mail novo, o pedido sai e o link do primeiro deixa de valer (a página dá "link de confirmação inválido, expirado ou já usado; peça um novo"). Abra o link do segundo: "E-mail alterado. Use o e-mail novo para entrar."; o antigo agora dá "e-mail ou senha incorretos", o novo entra, e `/account` mostra o e-mail confirmado. Abrir o mesmo link de novo → link inválido.
12. **Senha cancela o pedido.** Com outra conta, peça a troca de e-mail e, antes de abrir o link, troque a senha em **Trocar senha**: o link passa a ser inválido.

### 5.12 Roteiro dos bairros, das fronteiras e da junção

Pré-requisito: seed recém-criado (`make reset && make up`), que deixa o bairro "Jd. Cecap" (seção 4). Entre como `admin@cecap.dev` e abra a aba Bairros do `/admin`.

1. **Lista e busca.** Cada bairro com número de usuários, anúncios ativos e fronteiras: Parque Cecap com 2 fronteiras (Vila Barros e Vila Fátima), "Jd. Cecap" com 1 usuário, 0 anúncios ativos (o do seed está pausado) e 0 fronteiras. A busca filtra por nome ou cidade; 1 caractere → `400`.
2. **Adicionar fronteira.** Em Vila Miriam, escolha Vila Barros e "Adicionar fronteira": a lista de fronteiras dos dois passa a trazer o outro e os números sobem. Como `miriam@cecap.dev` (e como `vizinho@cecap.dev`), "Bairros vizinhos" passa a incluir os anúncios do outro bairro. Adicionar o mesmo par de novo, em qualquer ordem → `409` "Esses bairros já fazem fronteira"; um bairro com ele mesmo → `400` (`neighbor_id`).
3. **Remover fronteira.** "Remover" na linha da fronteira desfaz o par nos dois sentidos e o feed "Bairros vizinhos" volta ao que era. **Remova a fronteira que criou**, para o seed ficar como estava.
4. **Prévia da junção.** Em Parque Cecap, "Juntar bairros", escolha "Jd. Cecap": a prévia mostra "Juntar Jd. Cecap em Parque Cecap?" com 1 usuário, 1 anúncio, 0 fronteiras passam e 0 descartadas. Nada é gravado até "Confirmar junção".
4b. **Só bairros compatíveis.** O select "Bairro que sai" lista apenas bairros da mesma cidade, UF e tipo (bairro ou cidade toda) do que fica: em Parque Cecap, Cunha (cidade toda, de outra cidade) não aparece; os outros bairros de Guarulhos/SP (Jd. Cecap, Vila Barros, Vila Fátima, Vila Miriam) aparecem. Cidade e UF contam sem caixa nem acento ("Sao Paulo" é o mesmo que "São Paulo"). Pela API, juntar bairros incompatíveis → `400` (`from_id`) "Só dá para juntar bairros da mesma cidade, UF e tipo", na prévia e na execução (o efeito nulo está coberto nos testes Go).
5. **Executar a junção.** Ao confirmar, "Jd. Cecap" some da lista, o `jdcecap@cecap.dev` passa a morar no Parque Cecap (`/me`), e o anúncio pausado também. Os números da resposta são os da prévia, e o app os mostra numa mensagem ("Juntado: N usuários, M anúncios, K fronteiras somadas"). **Não dá para repetir sem `make reset`**: o bairro que saiu foi apagado.
6. **Histórico.** Em `?aba=historico` aparecem "add_border" e "remove_border" (`target_type` `neighborhood`, alvo "A – B": A é o bairro da rota, o `:id`, e B o `neighbor_id`) e "merge_neighborhoods" (`target_type` `neighborhood`, `target_id` do bairro que fica, alvo "Jd. Cecap (Guarulhos/SP) → Parque Cecap (Guarulhos/SP)", com os números no motivo, no formato "1 usuários, 1 anúncios, 0 fronteiras somadas (0 descartadas)", seguido de ". nota" se o admin escreveu uma).
7. **Só o admin.** Morador comum → `403`; sem token → `401`.

Limitação conhecida: o bairro apagado volta a ser criado se alguém se cadastrar, ou trocar de bairro, com um CEP cujo ViaCEP devolve o nome que saiu.

### 5.13 Roteiro dos destaques

Pré-requisito: seed recém-criado com o MinIO no ar (`make reset && make up`), que deixa os três destaques da seção 4. Regras: `docs/regras/destaques.md`.

1. **Sem login.** `/destaques/:id` do evento e da divulgação aprovados abre sem conta, com o selo "Patrocinado" e o botão do link. A "Aulas de reforço escolar" (aguardando) dá "não encontrado".
2. **Pedir.** Como `morador@cecap.dev`, em "Meu painel" → "Meus destaques" → "Divulgar no bairro": o aviso de preço aparece (por padrão "Por enquanto, divulgar no bairro é gratuito."). Escolha "Divulgação", preencha, envie a foto de fundo e "Enviar para aprovação" **sem marcar** as regras: o botão explica e leva o foco à caixa. Link `http://...` é recusado junto do campo; com `https://` passa. Marque, envie: fica "Aguardando aprovação".
3. **Aprovar.** Como `admin@cecap.dev`, `/admin?aba=destaques`: o pedido aparece em "Pedidos para aprovar" (com a "Aulas de reforço escolar"). "Conferir e decidir" mostra o conteúdo, as fotos, nome e e-mail de quem pediu (sem telefone). "Recusar" sem motivo é impedido; "Aprovar" leva o pedido para "Destaques no ar". Aprovar de novo o mesmo pedido em outra aba do navegador dá "O pedido mudou..." ou "não está aguardando".
4. **Editar o aprovado.** Como `morador@cecap.dev`, edite o evento aprovado (marcando as regras): nasce a "nova versão" aguardando, e `/destaques/:id` segue com o texto antigo até o admin aprovar a nova (na fila ela mostra a versão no ar ao lado). Recusada, a aprovada continua no ar; "Descartar nova versão" a apaga.
5. **Vaga.** Cada bairro alcançado (o do destaque e os vizinhos) comporta 5 destaques no ar ao mesmo tempo. A collection (pasta 21) cria 6 pedidos em Cunha e mostra o sexto recusado, 409 com "Cunha (cidade toda)" no texto; pelo app, é preciso criar e aprovar seis pedidos para ver a mensagem na aba Destaques.
6. **Tirar do ar e encerrar.** "Tirar do ar" (aba No ar) exige motivo, é definitivo, e a página pública some; quem pediu vê "Este destaque foi tirado do ar" (o motivo fica no histórico do admin). "Encerrar" é de quem pediu, em qualquer aprovado.
7. **Aviso de preço.** Na aba Destaques, a parte "Aviso de preço": troque o modo e o texto e "Salvar aviso"; o formulário mostra o texto novo. **Devolva o texto original.**
8. **Histórico.** Em `?aba=historico`: "approve_highlight", "reject_highlight" e "remove_highlight" (`target_type` `highlight`, com o título) e "set_highlight_price_notice" (`target_type` `setting`).
9. **Carrossel (API).** `GET /highlights/carousel` sem token devolve `items` com até 5 destaques no ar, de qualquer bairro, em ordem sorteada (repita a chamada: a ordem muda quando há mais de um). Com o token do `morador@cecap.dev` (Parque Cecap) vêm os do Parque Cecap e dos vizinhos diretos (Vila Barros e Vila Fátima), não os de outro bairro sem fronteira. Cada item só tem o que o banner usa (sem e-mail, telefone nem link externo). O que está aguardando, recusado, encerrado, fora do período ou de conta suspensa nunca aparece; o token de conta suspensa vale como visitante. No app, a home mostra o carrossel entre a busca e os filtros (setas, pontos, deslizar e teclado; sem destaque, nada aparece) e cada banner leva à página do destaque.
10. **Conta suspensa e apagada.** Suspender `morador@cecap.dev` esconde o evento (a página dá "não encontrado") sem mudar o status; reativar traz de volta. Apagar uma conta leva os destaques dela, e o histórico mantém o título sem o vínculo.

## 6. Testar os endpoints

### 6.1 Mapa da API

Base: `http://localhost:8080`. Corpo e respostas em JSON `snake_case`. Erros vêm como `{"error": "mensagem"}`; os de validação incluem também `"field"`. Login, cadastro, `forgot-password`, `resend-confirmation`, `reset-password`, `confirm-email`, `confirm-email-change`, `POST /me/password`, `POST /me/cep`, `POST /me/email` e `POST /listings` respondem `429` com `Retry-After` ao passar do limite de tentativas (seção 4.2.2).

| Método | Rota | Auth | Corpo e observações |
|---|---|---|---|
| GET | `/health` | — | `ok` |
| GET | `/s/:id` | — | Página HTML (`200`, `text/html`) de prévia do link compartilhado, com `og:title` (título), `og:description` ("preço · categoria · bairro", ou "Grátis"), `og:image` (1ª foto; sem foto, `{APP_URL}/icon-512.png`), `og:url`, `og:site_name`, `twitter:card`, `meta refresh` e link para `/listings/:id`. Anúncio inexistente, pausado, vendido, de dono suspenso ou `:id` inválido também dá `200`, com o título e a descrição genéricos do site (nunca o título do anúncio). Nunca traz contato nem dado da conta; o título do anúncio vai escapado. É o link do botão Compartilhar e da mensagem do WhatsApp. Sem token e sem limite de tentativas. Em dev, `http://localhost:5173/s/:id` passa pelo proxy do Vite; no nginx do `web` e no CloudFront (#202) vai à API sem tirar o prefixo, sem cache longo |
| GET | `/sitemap.xml` | — | `200` `application/xml`: `<urlset>` com a home e `{APP_URL}/listings/:id` (com `lastmod` AAAA-MM-DD, a data de criação) de cada anúncio ativo de dono não suspenso; pausado, vendido e de dono suspenso ficam de fora. Montado no máximo a cada 15 min (`Cache-Control: public, max-age=900`): uma mudança leva até 15 min para aparecer. Também responde a `HEAD`. Sem limite |
| GET | `/robots.txt` | — | `200` `text/plain`: `User-agent: *`, `Disallow` de `/account`, `/my-listings`, `/admin`, `/listings/new`, `/confirm-email`, `/confirm-email-change`, `/reset-password` e `/apagar-conta`, e `Sitemap: {APP_URL}/sitemap.xml`. Sem limite |
| GET | `/llms.txt` | — | `200` `text/plain; charset=utf-8`, no formato do llmstxt.org: começa com `# Cecap Marketplace`, explica o site (bairro pelo CEP, categorias, contato, "Patrocinado") e lista links absolutos feitos com o `APP_URL` (início, cadastro, termos, privacidade, `/sitemap.xml`). Conteúdo fixo: nunca traz anúncio, destaque, contato nem dado de conta. Também responde a `HEAD`. Sem token e sem limite; no proxy do Vite, no nginx do `web` e no CloudFront (#202) vai à API sem tirar o prefixo |
| POST | `/auth/register` | — | Nome, e-mail, senha (8 a 72), telefone, CEP (8 dígitos) e endereço → `201 {access_token, refresh_token}`; `409` se o e-mail já existe; `400` no campo `cep` se o CEP não existe; `503` se o ViaCEP está fora do ar. Complemento opcional. **Aceite e idade:** o corpo leva também `terms_version` (a versão vigente, hoje `2026-11-26`) e `age_confirmed: true`; sem `terms_version` → `400` no campo `terms` ("aceite os termos de uso e a política de privacidade"), com outra versão → `400` no campo `terms` ("os termos foram atualizados; recarregue a página e aceite de novo"), sem a declaração → `400` no campo `age` ("confirme que você tem 18 anos ou mais"); `terms` é conferido antes de `age`, os dois depois dos campos de sempre. O aceite grava a data (UTC) e a versão na conta, sem IP nem user-agent Nome de 2 a 80 caracteres (`name`), telefone de 10 ou 11 dígitos com DDD (`phone`), WhatsApp opcional com a mesma regra (`whatsapp`) e complemento de até 100 (`complement`): fora disso, `400` no campo (seção 4.2.4). Só o bairro devolvido pelo ViaCEP vale: bairro novo é criado, e CEP sem bairro liga à cidade toda |
| POST | `/auth/login` | — | `{email, password}` → tokens; `401` se as credenciais estão erradas; `403` "Conta suspensa. Fale com o suporte pelo e-mail ..." para conta suspensa, só depois de conferir a senha (com a senha errada vem `401`) e sem o motivo |
| POST | `/auth/refresh` | — | `{refresh_token}` → novos tokens; `403` com a mesma mensagem se a conta está suspensa |
| POST | `/auth/confirm-email` | — | `{token}` (o do link do e-mail) → `204` e a conta fica confirmada; `400` se o link já foi usado, venceu (24 h) ou não existe |
| POST | `/auth/confirm-email-change` | — | `{token}` (o do link enviado ao e-mail novo) → `204`: o e-mail da conta passa a ser o novo, já confirmado, e saem os links de confirmação e de redefinição do e-mail antigo. `400` "link de confirmação inválido, expirado ou já usado; peça um novo" (usado, vencido de 24 h, trocado por um pedido novo ou inexistente); `409` com `field: "email"` se outra conta passou a usar o e-mail. Limite por IP como a confirmação de e-mail |
| POST | `/auth/resend-confirmation` | Bearer | Manda um link de confirmação novo e invalida o anterior → `204`; `429` se o último link saiu há menos de 1 minuto (inclusive o do cadastro); `409` se o e-mail já está confirmado |
| POST | `/auth/forgot-password` | — | `{email}` → `202 {message}` com o texto "Se este e-mail estiver cadastrado, você vai receber um link para redefinir a senha." para e-mail cadastrado, inexistente ou pedido repetido em menos de 1 minuto (só no primeiro caso sai e-mail, em segundo plano, com o link `/reset-password?token=...`, válido por 1 hora e de uso único; um pedido novo invalida o anterior). `400` no campo `email` se o e-mail é mal formado |
| POST | `/auth/reset-password` | — | `{token, password}` (o token do link do e-mail; senha de 8 a 72) → `204`; `400` "link de redefinição de senha inválido, expirado ou já usado; peça um novo" se o link já foi usado, venceu ou não existe; `400` no campo `password` se a senha foge das regras. Depois da troca, a senha antiga dá `401` no login e os refresh tokens emitidos antes dela deixam de valer |
| POST | `/auth/delete-account` | — | `{email, password, confirmation}` → `204`: apaga a conta, os anúncios (e as fotos), os links e as denúncias que ela fez, e manda o e-mail "Conta apagada". As linhas do histórico do admin sobre a conta (`target_type` `user`) ficam com `target_label` "Conta apagada" (a ação, a data, o admin e o motivo continuam; os anúncios mantêm o título). Sem token, para a conta suspensa também conseguir. `400` no campo `confirmation` ("Digite APAGAR para confirmar") se não for `APAGAR`, conferido antes da senha; `401` "e-mail ou senha incorretos", igual para e-mail sem conta; `409` "Não dá para apagar a conta do último admin. Promova outra conta antes."; `429` como no login. Depois, login, refresh e o access token antigo dão `401`; os registros do admin e as denúncias de outros sobre os anúncios ficam, sem vínculo, com o retrato |
| GET | `/me` | Bearer | Perfil (sem a senha), com o bairro do CEP em `neighborhood` (na cidade toda, o nome da cidade) e `email_confirmed` (`true` \| `false`). Traz o bairro ligado à conta em `neighborhood_id`, `neighborhood_name` (nome do bairro; na cidade toda, o nome da cidade) e `neighborhood_kind` (`bairro` \| `cidade`), os três `null` para quem não tem bairro ligado. Traz também `publish_refusal`, o primeiro item que falta no cadastro para anunciar (por exemplo "Confirme seu e-mail para anunciar"), só para quem não pode |
| PATCH | `/me` | Bearer | `{name, phone, whatsapp, complement}` → `200` com o perfil, no formato do `GET /me` (`publish_refusal` recalculado). É um PATCH: campo ausente fica como está, e campo enviado vazio é limpo (tirar telefone e WhatsApp juntos dá `400`). Só esses quatro campos mudam; e-mail, CEP, endereço, bairro, `is_admin` e qualquer outro campo do corpo são ignorados. Telefone e WhatsApp são gravados só com os dígitos. `400` no campo `name` ("informe seu nome"; com menos de 2 ou mais de 80 caracteres, "o nome precisa ter de 2 a 80 caracteres"), no campo `phone` quando faltam telefone e WhatsApp ("informe um telefone ou WhatsApp"), em `phone` ou `whatsapp` quando o número enviado não tem 10 ou 11 dígitos ("informe o telefone com DDD (10 ou 11 dígitos)"; um `55` na frente é removido) e em `complement` com mais de 100 caracteres ("o complemento pode ter até 100 caracteres"). Mudar o contato do perfil não muda os anúncios |
| POST | `/me/password` | Bearer | `{current_password, password}` → `200 {access_token, refresh_token}`, a sessão atual com tokens novos. `400` no campo `current_password` ("senha atual incorreta") e no campo `password` (8 a 72, as regras da redefinição; conferida antes da senha atual). Depois da troca, a senha antiga dá `401` no login e os refresh tokens emitidos antes dela deixam de valer. `429` depois de 5 falhas em 15 min na conta, somando senhas atuais erradas e falhas de login |
| POST | `/me/cep` | Bearer | `{cep, street, number, current_password, move_listings}` → `200` com o perfil, no formato do `GET /me`. O bairro vem só do ViaCEP. `400` com `field`: `cep` (inexistente), `address`, `current_password`; `503` ViaCEP fora; `409` `{error, available_at}` dentro dos 30 dias desde a última troca de bairro ("Você já trocou de bairro há pouco. A próxima troca fica liberada em DD/MM/AAAA."); `403` conta suspensa; `429`. Outro CEP do mesmo bairro grava só o endereço (sem prazo, sem mover; `move_listings` é ignorado). Trocar de bairro limpa o complemento, inicia o prazo e leva (`true`) ou deixa (`false` ou ausente) todos os anúncios |
| POST | `/me/email` | Bearer | `{new_email, current_password}` → `204`; o link de 24 h (uso único) vai ao e-mail novo e um aviso sem link, ao antigo; o login segue com o antigo até confirmar. `400` `current_password`; `400` `email` (inválido ou igual ao atual); `409` `{"error": "e-mail já cadastrado", "field": "email"}`; `429` com `Retry-After` (1 minuto entre links; 3 pedidos por hora por conta; senha errada no contador do login) |
| GET | `/listings?scope=&category=&purpose=&property_type=&q=&page=` | opcional | `{items, has_more, page_size, completed_with_neighbors}`, 20 por página. `q`: busca no título e na descrição, sem caixa nem acento, com todas as palavras; vazio ou só espaços é sem busca; com 1 caractere, mais de 100 ou bytes inválidos dá `400` no campo `q` (seção 4.4). `category=property` é Imóveis; `purpose` (`sale` \| `rent`) e `property_type` (`house` \| `apartment` \| `room` \| `land` \| `commercial`) filtram só imóveis, combinam com `category`, `q` e `scope` (o complemento com vizinhos usa os mesmos filtros) e, com outra categoria, a lista vem vazia; valor inválido dá `400` no campo `purpose` ou `property_type`; Venda e Aluguel nunca trazem imóveis. `scope`: `bairro` ("Meu bairro"), `vizinhos` ("Bairros vizinhos") ou `todos` (o padrão, também quando vazio); `bairro` e `vizinhos` exigem login e um usuário com bairro; sem login, sem bairro ou com outro valor dá `400` no campo `scope`. `completed_with_neighbors` é `true` quando "Meu bairro" teve menos de `FEED_FILL_MIN` anúncios e foi completado com os dos vizinhos, que vêm depois dos do bairro (seção 4.3). O contato vem filtrado pela visibilidade; quando oculto, o anúncio traz `contact_hidden_reason` (`login_required` \| `email_unconfirmed` \| `neighborhood_only`). Cada anúncio traz o bairro em `neighborhood_id`, `neighborhood_name` e `neighborhood_kind` (`bairro` \| `cidade`); o app compara o `neighborhood_id` com o do `/me` para oferecer "Mover para meu bairro atual" |
| GET | `/listings/:id` | opcional | Detalhe, com `neighborhood_name`, `neighborhood_kind` e `owner{first_name, member_since, active_listings}` (só aqui, seção 4.1); anúncio não ativo só aparece para o dono |
| POST | `/listings` | Bearer | `{title, description, price, period, category, purpose, property_type, contact_phone, contact_whatsapp, contact_visibility}`; `category` é `sale`, `giveaway`, `service`, `wanted`, `rent` (aluguel) ou `property` (Imóveis: `purpose` `sale`/`rent` e `property_type` `house`/`apartment`/`room`/`land`/`commercial` obrigatórios, senão `400` em `purpose` ou `property_type`; preço obrigatório, `400` em `price`; `period` obrigatório quando `purpose` é `rent`, `400` em `period`; em outras categorias `purpose` e `property_type` são descartados); `period` (`day` \| `week` \| `month`) só vale no aluguel e vem de volta como `period` (nos outros tipos é descartado e não aparece). Telefone ou WhatsApp de contato que não tem 10 ou 11 dígitos dá `400` no campo `contact_phone` ou `contact_whatsapp` ("informe o telefone com DDD (10 ou 11 dígitos)"), e o contato válido é gravado só com os dígitos. Aluguel sem preço dá `400` no campo `price` ("informe o preço do aluguel") e, com preço mas sem período ou com um fora de dia/semana/mês (ex.: `year`), `400` no campo `period` ("informe o período do aluguel: dia, semana ou mês"). `contact_visibility`: `registered` (padrão, "Todos") \| `neighborhood_only` ("Só do meu bairro"); outro valor dá `400` no campo `contact_visibility`. **Sem `contact_visibility`, o anúncio sai como `registered`**; envie `neighborhood_only` para só quem mora no bairro do anúncio ver o contato. Anúncios criados antes da troca do padrão mantêm a visibilidade que tinham. `403` para quem não tem o cadastro completo, com o que falta |
| GET | `/me/listings?status=&page=` | Bearer | Meus anúncios: `{items, has_more, page_size}`, 20 por página, só os do próprio dono. `status` filtra pela situação atual: `active`, `paused`, `expired` ou `sold`; vazio lista todos; outro valor dá `400` no campo `status` |
| PATCH | `/listings/:id/status` | Bearer (dono) | `{status: paused \| active \| sold}`. Reativar (`active`) um pausado já vencido renova por 30 dias. Reativar dá `403` para quem não pode anunciar. `409` "o anúncio mudou; recarregue a página" se o status já mudou desde a leitura (ex.: vendido em outra aba), sem gravar nada |
| PATCH | `/listings/:id/renew` | Bearer (dono) | +30 dias; também reativa anúncio expirado. `403` para quem não pode anunciar; `409` se o status mudou no meio |
| PATCH | `/listings/:id` | Bearer (dono) | Mesmo corpo do `POST /listings`; substitui todos os campos editáveis (`title`, `description`, `price`, `period`, `category`, `contact_phone`, `contact_whatsapp`, `contact_visibility`) → `200` com o anúncio; sem `contact_visibility`, mantém a visibilidade salva. Não muda `status`, `expires_at` nem o bairro. `400` com `field` (contato fora da regra → `contact_phone` ou `contact_whatsapp`; venda ou aluguel sem preço → `price`; aluguel sem período ou com período inválido → `period`); trocar um aluguel por outro tipo zera o período; `403` para anúncio de outra pessoa e para quem não pode anunciar (mensagem do primeiro item que falta); `404` se não existe |
| POST | `/listings/:id/move-to-my-neighborhood` | Bearer (dono) | Sem corpo → `200` com o anúncio ligado ao bairro atual do dono (lido do banco; não se escolhe o destino), em qualquer status, sem mudar status, validade nem fotos. `403` para quem não é o dono e para cadastro incompleto (mensagem do `publish_refusal`); `404`; `400` id inválido |
| POST | `/listings/:id/photos` | Bearer (dono) | multipart, campo `photos` (até 6 no total, JPEG/PNG/WebP de até 2 MB). `403` para quem não pode anunciar |
| PUT | `/listings/:id/photos/:n?url=` | Bearer (dono) | Troca a foto de índice `n` (começa em 0) pelo arquivo do campo multipart `photo` (um só, JPEG/PNG/WebP de até 2 MB, sem metadados como no envio) → `200` com o anúncio: a foto nova fica na mesma posição, com outra URL, e o arquivo antigo é apagado. Funciona com 6 fotos (o total não muda). `url` confere a posição como na remoção (`409` "As fotos do anúncio mudaram; recarregue a página" e nada muda). Envio sem exatamente um arquivo, ou arquivo inválido → `400` no campo `photos`; índice inválido sem `url` → `400` no campo `photo`. `403` para quem não é o dono e para quem não pode anunciar (como enviar fotos) |
| DELETE | `/listings/:id/photos/:n?url=` | Bearer (dono) | Remove a foto de índice `n` (começa em 0) → `200` com o anúncio e apaga o arquivo. `url` é opcional: a foto que a tela viu nessa posição; se não confere com a atual, `409` "As fotos do anúncio mudaram; recarregue a página" e nada muda. Índice inválido sem `url` → `400` no campo `photo`. Não exige cadastro completo. Depois de remover dá para enviar fotos de novo, até 6 |
| DELETE | `/listings/:id` | Bearer (dono) | `204` |
| GET | `/admin/overview` | Admin | Visão geral: `users{total, confirmed, suspended, confirmed_percent}` (percentual sobre o total, 0 sem usuários), `listings{by_status{active, paused, sold, expired}, total}`, `neighborhoods_with_active_listings`, `last_7_days{new_users, new_listings}`, `reports{open}`, `pending{open_reports, listings_with_open_reports, unconfirmed_accounts}` (denúncias abertas, linhas da fila agrupada por anúncio e contas sem confirmar e não suspensas, iguais a `/admin/users?status=nao_confirmado`), `activity_30_days[]` (30 dias terminando hoje em Brasília, do mais antigo ao mais novo, `{date AAAA-MM-DD, new_listings, new_users}`, com 0 nos dias vazios) e `top_neighborhoods{items[5], others}` (`items[]` com `id, name, city, state, kind, active_listings`, por anúncios ativos, desempate por nome; `others` são os ativos fora dos 5, inclusive sem bairro). Sem nome de pessoa, e-mail, telefone nem endereço |
| GET | `/admin/listings` | Admin | Anúncios em qualquer situação, do mais novo ao mais antigo, 20 por página. Query opcional: `status` (`active`, `paused`, `sold`, `expired`), `category`, `neighborhood_id` (UUID), `user_id` (UUID), `q` (2 a 100 caracteres, título ou descrição) e `page`. Valor inválido → `400` com `field` com o nome do parâmetro. Cada item traz os campos do anúncio do feed, mais `neighborhood_id` e `owner{name, email}`. Nunca traz `contact_phone` nem `contact_whatsapp` (ausentes do JSON, como no feed); o `contact_hidden_reason` segue a regra de qualquer pessoa (seção 4.1): o admin de outro bairro recebe `neighborhood_only` num anúncio "Só do meu bairro". O contato só sai no detalhe `GET /listings/:id` |
| POST | `/admin/listings/:id/remove` | Admin | `{reason}` → `204`; o dono recebe e-mail e as denúncias abertas do anúncio viram `procedente`. Grava, na mesma transação, um registro `remove_listing` no histórico (admin, data, motivo e o título do anúncio em `target_label`) |
| POST | `/listings/:id/reports` | Bearer | `{reason, details}` → `201` `{"message":"Obrigado, vamos analisar"}`. `reason`: `golpe`, `proibido`, `ofensivo`, `spam` ou `outro`; `details` até 500 caracteres, obrigatório para qualquer motivo (vazio ou só espaços: `400` `details`). `400` com `field` `reason` ou `details`; `403` "Confirme seu e-mail para denunciar" (e-mail lido do banco) e "Você não pode denunciar o seu próprio anúncio"; `404` se o anúncio não está no ar; `409` "Você já denunciou este anúncio. Vamos analisar." (uma denúncia aberta por pessoa por anúncio). Não avisa ninguém e não oculta o anúncio |
| GET | `/me/reports/made?page=` | Bearer | As denúncias que a conta fez, de qualquer situação: `{items, has_more, page_size}`, mais novas primeiro, com `listing_id` (nulo se o anúncio sumiu), `listing_title`, `reason`, `details`, `status` (`open`, `procedente`, `improcedente`, `apagado_pelo_dono`), `created_at` e `resolved_at`. Sem limite de taxa; `401` sem token, `403` conta suspensa |
| GET | `/me/reports/received?page=` | Bearer | Só as `procedente` sobre anúncios da conta: `listing_title`, `reason`, `created_at`, `result`, `resolved_at`. Nunca `reporter`, nome, e-mail nem `details`. Sem limite de taxa; `401` sem token, `403` conta suspensa |
| GET | `/admin/reports?status=&page=` | Admin | Sem `status` (ou `open`): a fila de abertas agrupada por anúncio, 20 por página (`items`, `has_more`, `page_size`); cada item: `listing{id, title, status, photo, owner{id, name, email}}` (`photo`: URL da primeira foto, vazia sem foto), `count`, `by_reason`, `oldest_at` e `reports[]` (`id`, `reason`, `details`, `created_at`, `reporter{id, name, email}`), os com mais denúncias primeiro e, no empate, o de denúncia mais antiga. `resolved`, `procedente`, `improcedente` ou `apagado_pelo_dono`: as resolvidas, uma por item, as mais recentes primeiro (`listing_id` nulo se o anúncio foi apagado, `listing_title`, `listing_owner{id, name, email}` (quem anunciou; nulo se a conta foi apagada), `status`, `resolved_at`, `resolved_by` (nulo em `apagado_pelo_dono` ou se a conta do admin foi apagada), `resolution_note`). Outro valor → `400` com `field: "status"`. Nunca traz telefone ou WhatsApp |
| GET | `/admin/reports/open-count` | Admin | `{"open": N}`: as denúncias abertas, o número do menu Admin |
| POST | `/admin/listings/:id/reports/archive` | Admin | `{note}` opcional (até 500 caracteres, `400` com `field: "note"`; corpo vazio vale) → `204`: as denúncias abertas do anúncio viram `improcedente` e sai um registro `archive_reports` no histórico, na mesma transação. `404` "Este anúncio não tem denúncias abertas" se não há nenhuma |
| GET | `/admin/users` | Admin | As contas, das mais novas às mais antigas, 20 por página (`items`, `has_more`, `page_size`). Query opcional: `q` (nome ou e-mail, 2 a 100 caracteres), `status` (`ativo`, `nao_confirmado`, `suspenso` ou `admin`), `neighborhood_id` (UUID) e `page`. Inválido → `400` com `field`. Cada item: `id`, `name`, `email`, `email_confirmed`, `cep`, `neighborhood_id`, `neighborhood_name`, `neighborhood_kind`, `is_admin`, `suspended_at` (nulo = ativa) e `created_at`. Nunca traz telefone, WhatsApp nem endereço |
| GET | `/admin/users/:id` | Admin | O item da lista mais `suspension_reason` (vazio sem suspensão), `listings` (contagem por `active`, `paused`, `sold` e `expired`), `reports_made`, `reports_received` e `suspensions[]` (`at`, `reason`, `admin_name`; a atual inclusive, a mais nova primeiro). `404` se a conta não existe; `400` se o id não é UUID. Sem telefone nem WhatsApp |
| POST | `/admin/users/:id/suspend` | Admin | `{reason}` (obrigatório, `400` com `field: "reason"`) → `204`; a pessoa recebe e-mail com o motivo. `403` ao suspender a si mesmo e ao suspender um admin; `409` se já está suspensa. Os anúncios dela somem do feed e do detalhe público sem mudar de status, e o acesso cai na requisição seguinte. Grava `suspend_user` no histórico, na mesma transação |
| POST | `/admin/users/:id/reactivate` | Admin | `{reason}` opcional → `204`; a pessoa recebe e-mail e os anúncios voltam. `409` se não está suspensa. Grava `reactivate_user` |
| POST | `/admin/users/:id/promote` | Admin | `{reason}` opcional → `204`; vale na requisição seguinte. `409` se já é admin ou se a conta está suspensa. Grava `promote_user` |
| POST | `/admin/users/:id/demote` | Admin | `{reason}` opcional → `204`. `403` ao rebaixar a si mesmo; `409` se não é admin e `409` "Não dá para rebaixar o último admin" (só numa corrida entre dois pedidos). Grava `demote_user` |
| POST | `/admin/users/:id/resend-confirmation` | Admin | `{reason}` opcional → `204`: link novo por e-mail, que invalida o anterior. `409` se o e-mail já está confirmado; `429` (com `Retry-After: 60`) se o último link saiu há menos de 1 minuto. Grava `resend_confirmation`; se o e-mail não sai: `503`, o link é apagado (dá para reenviar logo) e entra `resend_confirmation_failed` |
| POST | `/admin/users/:id/neighborhood` | Admin | `{cep, reason}` (`reason` opcional, até 500 caracteres) → `204`: corrige o bairro da conta pelo CEP, sem senha, sem o prazo de 30 dias e sem mover anúncios nem mexer no prazo da conta; limpa rua, número e complemento. `400` `cep` ou `reason`, `404`, `503` ViaCEP. Grava `change_user_neighborhood` na mesma transação, com "Nome (e-mail)" em `target_label` e o CEP e o bairro no motivo |
| GET | `/admin/neighborhoods?q=` | Admin | Os bairros com `users`, `active_listings` e `borders` (`items: [{id, name, city, state, kind, users, active_listings, borders}]`). `q` busca por nome ou cidade; 1 caractere → `400` (`field: "q"`) |
| GET | `/admin/neighborhoods/:id/borders` | Admin | As fronteiras do bairro (`items`, mesmo formato); `404` se o bairro não existe |
| POST | `/admin/neighborhoods/:id/borders` | Admin | `{neighbor_id, reason?}` → `204`: grava o par (uma vez, em qualquer ordem). `409` "Esses bairros já fazem fronteira"; consigo mesmo → `400` (`neighbor_id`); `reason` com mais de 500 caracteres → `400` (`reason`); `404`. Grava `add_border` |
| POST | `/admin/neighborhoods/:id/borders/remove` | Admin | `{neighbor_id, reason?}` → `204`: desfaz o par. Grava `remove_border` |
| GET | `/admin/neighborhoods/:id/merge-preview?from_id=` | Admin | Prévia da junção, sem gravar: `{keep, leaving, users, listings, borders_moved, borders_discarded}`. `:id` fica e `from_id` sai; só bairros da mesma cidade, UF e tipo; `400` (`from_id`: ele mesmo ou incompatível), `404` |
| POST | `/admin/neighborhoods/:id/merge` | Admin | `{from_id, reason?}` → mesmos números da prévia; `400` (`from_id`) se for ele mesmo ou de cidade, UF ou tipo diferente. Passa usuários e anúncios (qualquer situação) para `:id`, soma as fronteiras sem repetir nem criar o par entre os dois, apaga o que sai, numa transação; não mexe em `neighborhood_changed_at`. Grava `merge_neighborhoods` |
| GET | `/highlights/:id` | — | Página pública do destaque: `id`, `kind`, `title`, `summary`, `location`, `ticket_price`, `description`, `link_url`, `starts_at`, `ends_at`, `neighborhood_*`, `banner_photo`, `photos` e `sponsored: true`; nunca quem pediu nem a situação. `404` para o que não está aprovado no período, a revisão, o id que não é UUID e o dono suspenso. Sem limite |
| GET | `/highlights/carousel` | Opcional | Banners do carrossel da home: `{items}` com até 5, sorteados a cada chamada. Com conta, só o bairro dela (lido do banco) e os vizinhos diretos; sem conta (ou com token de conta suspensa), entre todos. Cada item: `id`, `kind`, `title`, `summary`, `location`, `ticket_price`, `starts_at`, `ends_at`, `neighborhood_*`, `banner_photo`, `sponsored: true`; nunca quem pediu. Sem limite |
| GET | `/highlights/price-notice` | — | O aviso de preço do formulário: `{mode: "free"\|"negotiable", text, updated_at}` |
| GET | `/me/highlights` | Bearer | Os destaques da conta, mais novos primeiro (`items`), cada um com a `revision` pendente, se houver |
| POST | `/me/highlights` | Bearer | `{kind: "event"\|"promo", title, summary?, location?, ticket_price?, description?, link_url, starts_at, ends_at?, show_from?}` → `201` rascunho no bairro da conta (o bairro do corpo é ignorado). `400` com `field` (`kind`, `title`, `summary`, `location`, `link_url` precisa de `https://`, `starts_at`, `ends_at`, `show_from`); `403` com o primeiro item que falta no perfil |
| GET, PATCH, DELETE | `/me/highlights/:id` | Bearer | Ler (`404` se for de outra conta), editar (num aprovado exige `accept_rules: true`, cria a revisão e gasta a mesma cota de envio do `submit`, com `429` acima do limite; `409` se encerrado ou tirado do ar) e apagar (`204`; `409` se já foi ao ar) |
| POST | `/me/highlights/:id/submit` | Bearer | `{accept_rules: true}` → `200` aguardando, gravando só a data e a versão das regras (`rules_version`). `400` `accept_rules`, `banner_photo` ou data vencida; `409` se não é rascunho nem recusado; `429` acima de 5 por hora por conta (`RATE_HIGHLIGHT_SUBMIT_PER_USER`; o compose local sobe o limite) |
| POST | `/me/highlights/:id/end` | Bearer | Encerra o destaque (definitivo) → `200`; `409` se já acabou |
| POST | `/me/highlights/:id/banner` | Bearer | Multipart, campo `photo` → a foto de fundo do banner. Requer MinIO |
| POST, DELETE | `/me/highlights/:id/photos`, `/me/highlights/:id/photos/:n?url=` | Bearer | Multipart `photos` (até 5) e remoção da foto `:n` (`409` se a URL daquela posição mudou) |
| GET | `/admin/highlights?status=` | Admin | A fila (sem `status` ou `pending`: aguardando e revisões, mais antigos primeiro) ou os no ar (`approved`); outro valor → `400` `status`. Cada item traz `owner{name,email}` |
| GET | `/admin/highlights/:id` | Admin | O pedido inteiro, com `updated_at` (guarde a string como veio) e, numa revisão, o `approved` que ela substitui |
| POST | `/admin/highlights/:id/approve` | Admin | `{updated_at}` (o do GET acima, reenviado como veio) → `200` aprovado, com `live_from` e `live_until`. `400` `updated_at` se falta; `409` "O pedido mudou; abra de novo para conferir" se mudou, não está aguardando, o período já passou ou **não há vaga** (o texto cita o bairro cheio) |
| POST | `/admin/highlights/:id/reject` | Admin | `{updated_at, reason}` (motivo até 500, `400` `reason`) → `200` recusado; mesmos `409` do aprovar |
| POST | `/admin/highlights/:id/remove` | Admin | `{reason}` → `200` tirado do ar (só um aprovado; definitivo) |
| POST | `/admin/highlights/price-notice` | Admin | `{mode: "free"\|"negotiable", text}` (texto de 1 a 300) → o aviso novo; `400` `mode` ou `text` |
| GET | `/admin/actions` | Admin | Histórico das ações do admin, mais novas primeiro, 20 por página (`items`, `has_more`, `page_size`). Query opcional: `admin_id` (UUID), `action` (`remove_listing`, `archive_reports`, `suspend_user`, `reactivate_user`, `promote_user`, `demote_user`, `resend_confirmation`, `resend_confirmation_failed`, `change_user_neighborhood`, `add_border`, `remove_border`, `merge_neighborhoods`, `approve_highlight`, `reject_highlight`, `remove_highlight` ou `set_highlight_price_notice`), `from` e `to` (`AAAA-MM-DD`, horário de Brasília, dias inclusivos) e `page`. Inválido → `400` com `field` (`admin_id`, `action`, `from`, `to`; `to` antes de `from` dá `to`). Cada item: `id`, `admin_id`, `admin_name`, `admin_email`, `action`, `target_type`, `target_id`, `reason`, `target_label`, `created_at`. Nenhuma rota apaga ou edita registros (`DELETE`, `PATCH` e `PUT` em `/admin/actions/:id` dão `404` ou `405`) |

Todas as rotas `/admin` leem `is_admin` do banco a cada requisição: morador comum → `403` `{"error": "acesso restrito a administradores"}`; sem token → `401`. Não há limite de taxa nas rotas de admin.

Regras dos anúncios:

- **Tetos de preço e título (criar e editar; renovar, pausar, reativar e vender não revalidam):** Venda, Serviço e Procuro até R$ 100.000,00; Aluguel até R$ 50.000,00 por período; Imóveis à venda até R$ 20.000.000,00 e para alugar até R$ 100.000,00 por mês; acima disso `400` em `price` ("O preço máximo em Venda é R$ 100.000,00.", e o mesmo formato com "Serviço", "Procuro", "Aluguel", "Imóveis à venda" ou "Imóveis para alugar"). O título, além de 3 a 100 caracteres, não pode ter palavra de 5 letras ou mais sem vogal (com ou sem acento): senão `400` em `title` ("Escreva o título com palavras. Ex.: Bicicleta aro 29."). Anúncios antigos fora da regra continuam no ar e podem ser renovados; só a edição pede o preço dentro do teto.
- **Categorias:** `sale` (preço obrigatório, até R$ 100.000,00; a coluna aceita até 99.999.999,99), `giveaway` (o preço é descartado), `service` e `wanted` (preço opcional) e `rent` (aluguel: preço obrigatório, maior que zero, e `period` obrigatório, `day` "por dia", `week` "por semana" ou `month` "por mês"; o preço é o de um período; em qualquer outro tipo o `period` enviado é descartado). O feed filtra com `?category=rent`. `property` (Imóveis): preço obrigatório e maior que zero, `purpose` e `property_type` obrigatórios, `period` obrigatório só com `purpose=rent` (nos imóveis à venda é descartado); o feed filtra com `?category=property&purpose=&property_type=`.
- **Contato:** telefone ou WhatsApp é obrigatório, com 10 ou 11 dígitos (DDD + número; seção 4.2.4).
- **Título:** de 3 a 100 caracteres (emoji conta como 1) e nenhuma palavra de 5 letras ou mais sem vogal ("gjhghjg" e "Vendo bcdfg" são recusados; "TV LG 43", "DVD" e "bcdf" passam).

### 6.2 Com curl

```bash
TOKEN=$(curl -s -X POST localhost:8080/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"morador@cecap.dev","password":"senha12345"}' | sed -E 's/.*"access_token":"([^"]+)".*/\1/')

curl -s localhost:8080/me -H "Authorization: Bearer $TOKEN"

curl -s "localhost:8080/me/listings?page=1" -H "Authorization: Bearer $TOKEN"

curl -s "localhost:8080/me/listings?status=paused" -H "Authorization: Bearer $TOKEN"

curl -s -X POST localhost:8080/listings -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Mesa de jantar","category":"sale","price":300,"contact_whatsapp":"11999990000"}'

curl -s -X POST localhost:8080/listings/<ID>/photos -H "Authorization: Bearer $TOKEN" \
  -F photos=@docs/testing/postman/fixtures/foto.png
```

O access token vale 15 minutos. Quando expirar, faça login de novo ou chame `/auth/refresh`.

### 6.3 Com a collection do Postman

Arquivo: `docs/testing/postman/cecap-marketplace.postman_collection.json`. São 678 requisições em 22 pastas (0 a 21), com testes automáticos. O Postman CLI (e o `newman`) conta 711 porque soma a elas as 33 chamadas feitas pelos scripts: 2 páginas seguintes (admin e feed anônimo) e 31 ao Mailpit, a busca e a leitura da mensagem nas 4 confirmações (as das pastas 13 e 14 inclusive) e na redefinição de senha, mais a busca que confere que o e-mail inexistente não recebeu nada.

| Pasta | O que cobre |
|---|---|
| 0. Saúde | Health check |
| 1. Autenticação (morador do Parque Cecap) | Cadastro de um morador do Parque Cecap (CEP `07190-050`, e-mail novo a cada execução; todos os cadastros da collection mandam `terms_version` da variável `termsVersion` e `age_confirmed: true`), 409, 400 (senha curta), as recusas do aceite (sem `terms_version` → 400 `terms`; versão antiga → 400 `terms`; sem `age_confirmed` → 400 `age`), as recusas do cadastro (telefone curto e telefone longo → 400 `phone`; WhatsApp fora da regra → 400 `whatsapp`; nome de 1 e de 81 caracteres → 400 `name`; complemento de 101 → 400 `complement`, todas com a mensagem exata) e um cadastro com **nome de 80 caracteres, complemento de 100, telefone `+55 (11) 98888-7777` e WhatsApp `(11) 3333-4444`** (201), cujo `/me` traz `11988887777` e `1133334444` e os textos inteiros (conta à parte, que as outras pastas não usam), login, 401, refresh, refresh com access token (401), `/me` com `neighborhood == "Parque Cecap"`, sem `resident_tier`, `email_confirmed == false` e `publish_refusal` pedindo a confirmação, confirmação com link inválido (400), reenvio logo após o cadastro (429); depois **confirma o e-mail lendo o link no Mailpit** (204), `/me` com `email_confirmed == true` e sem `publish_refusal`, reuso do link (400) e reenvio com o e-mail já confirmado (409) |
| 2. Anúncios | Criar com contato "Todos" (`registered`, com `neighborhood_name` e `neighborhood_kind`), criar sem `contact_visibility` (sai `registered`, o padrão), validações (inclusive a visibilidade antiga `public` → 400), feed e detalhe anônimo (`login_required`) e do dono, meus anúncios (formato paginado), pausar, meus anúncios filtrados por `status=paused` (só pausados, nenhum de outra pessoa) e por status inválido (400, `status`), reativar, renovar, fotos |
| 3. Bairros e contato | Morador publica "Só do meu bairro" (explícito; o padrão sem o campo é "Todos", conferido na pasta 2) e o anônimo o vê sem contato (`login_required`); cadastra uma moradora de **bairro novo** (Jardim Pinhal, `07120-000`) e, sem confirmar, confere o `/me`, o 403 "Confirme seu e-mail para anunciar", `email_unconfirmed` no contato "Todos" e `neighborhood_only` no "Só do meu bairro" do Parque Cecap; confirma o e-mail pelo Mailpit e então **publica** com `neighborhood_name == "Jardim Pinhal"`, vê o contato "Todos" e não vê o "Só do meu bairro" do Parque Cecap (`neighborhood_only`, com `neighborhood_name`); entra como `morador@cecap.dev` (seed): **mesmo bairro vê** o contato do Parque Cecap e não vê o de Jardim Pinhal; cadastra uma moradora de **cidade com CEP único** (Cunha, `12530-000`) e confere que o bairro gravado é a cidade, não o texto digitado |
| 4. Admin | 403 para morador em `/admin/overview`, `/admin/listings` e `/admin/actions` (e 401 sem token); login do `admin@cecap.dev`; visão geral (formato); lista de anúncios com filtros de status, categoria, `q`, `user_id`, `neighborhood_id` e somados, nenhum item da lista com `contact_phone` nem `contact_whatsapp` (inclusive os "Todos") e o `contact_hidden_reason` `neighborhood_only` para o admin de outro bairro ("Cadeira de escritório", da Vila Miriam) e os 400 com `field` para filtro inválido; remoção (400 sem motivo, 204, depois 404); histórico com o registro da remoção (`target_label` igual ao título, `reason`, `admin_email`), filtros `action`, `admin_id`, `from`/`to` e os 400 inválidos; `DELETE`, `PATCH` e `PUT` no registro → 404/405 e o registro continua intacto. Usa os anúncios do seed (seção 4.1) |
| 5. Feed por alcance | Feed sem `scope` e com `scope=todos` (iguais, com anúncios dos 4 bairros do seed); `bairro` e `vizinhos` sem login → 400 (`field: "scope"`); alcance inválido → 400; entra como `vizinho@cecap.dev` (Vila Barros): **"Meu bairro" completa** (`completed_with_neighbors: true`, os de Vila Barros primeiro, depois os do Parque Cecap, com o contato "Só do meu bairro" do vizinho ainda oculto), "Bairros vizinhos" traz os mesmos anúncios sem completar, e "Meu bairro" em Procuro não completa porque o vizinho não tem "Procuro"; entra como `miriam@cecap.dev` (Vila Miriam, **sem fronteiras**): "Meu bairro" e "Bairros vizinhos" trazem só Vila Miriam; confere o `/me` do `vizinho@cecap.dev` (`neighborhood_name` "Vila Barros", `neighborhood_kind` `bairro`) e o do `cunha@cecap.dev` (`neighborhood_name` "Cunha", `neighborhood_kind` `cidade`). **Busca** (`q`): "bicicleta" só traz anúncios ativos com a palavra, inclusive os do seed; "SOFA" acha "Sofá 3 lugares"; "bicicleta aro" acha "Procuro bicicleta infantil" ("Aro" só na descrição); "bicicleta infantil" não acha "Bicicleta aro 29"; sem resultado volta lista vazia; só espaços = feed sem busca; 1 caractere, 101 caracteres e bytes que não são UTF-8 → 400 (`field: "q"`); como `vizinho@cecap.dev`, "Meu bairro" com "bicicleta" completa (o de Vila Barros primeiro, depois os do Parque Cecap), com "violao" completa só com o Parque Cecap, e em Procuro com "bicicleta" não completa |
| 6. Edição de anúncio e remoção de foto | O dono cria um anúncio de venda e o **edita** (200 com os valores novos; o detalhe confirma, com `status`, `expires_at` e bairro inalterados); venda sem preço → 400 (`price`); sem login → 401; anúncio de outra pessoa (token do `morador@cecap.dev`) → 403; as duas recusas mandam um título diferente do gravado e um GET do dono confirma que o título e o preço continuam os da edição válida. **Contato fora da regra**: criar e editar com telefone fora → 400 (`contact_phone`) e com WhatsApp fora → 400 (`contact_whatsapp`); criar com contato formatado (`+55 (11) 99999-0000` e `(11) 98888-7777`) → 201 e o detalhe do dono traz `11999990000` e `11988887777` (esse anúncio é apagado em seguida); editar com contato formatado → 200, gravado só com os dígitos, e um GET confirma que as recusas não gravaram nada. Envia 2 fotos, **remove a foto 0 com a `url`** (200, sobra só a segunda), remove de novo com a `url` antiga → 409, índice inválido → 400 (`photo`); reenvia 5 fotos (6 no total) e a sétima → 400; **apaga o próprio anúncio no fim**, sem tocar nos do seed. O 403 por cadastro incompleto e a remoção de foto nesse estado não entram aqui: o roteiro manual da seção 5.5 cobre |
| 7. Limpeza | Apaga os anúncios criados |
| 8. Redefinição de senha | Fica depois das pastas que usam as contas do seed (as que vêm depois, 9 a 11, também não as usam) e usa uma **conta própria**, cadastrada pela pasta com e-mail novo a cada execução (a troca de senha não toca nas contas do seed). Faz login e guarda o refresh token antigo; pede a redefinição para o e-mail cadastrado (202 com a mensagem neutra), para um e-mail inexistente (202 com a **mesma** mensagem), de novo em menos de 1 minuto (202) e com e-mail mal formado (400, campo `email`; o e-mail muda a cada execução, para não esbarrar no limite por e-mail); tenta redefinir com token inválido (400); **lê o link no Mailpit** e confere ali que só saiu um e-mail de redefinição (o pedido repetido não mandou outro) e que o e-mail inexistente não recebeu nada; recusa uma senha curta (400, campo `password`, sem gastar o link) e troca a senha (204); reuso do link (400), login com a senha antiga (401), login com a nova (200) e refresh token emitido antes da troca (401). Antes da troca a pasta espera 1,1 s: a recusa do refresh token compara o `iat`, em segundos, com a troca truncada ao segundo, e sem a espera o teste ficaria instável |
| 9. Aluguel e período | O dono cria um aluguel (`category: rent`, `price: 800`, `period: month`) e o detalhe devolve `period == "month"`; aluguel sem preço → 400 (`price`); aluguel sem período e com período `year` → 400 (`period`); o feed `?category=rent` traz só aluguéis, com o criado; editar o aluguel (preço novo, período enviado) → 200 e o detalhe continua com `period == "month"`; editar sem período → 400 (`period`); editar trocando o período para `week` → 200 e o detalhe relê `week`; trocar o aluguel por venda (mesmo enviando `period`) → 200 sem `period`, e o detalhe confirma; por fim apaga o aluguel (204) e confere o 404. Apaga o que criou na própria pasta e não toca nos anúncios do seed |
| 10. Limite de tentativas | Pede "Esqueci minha senha" 3 vezes para um e-mail **sem conta**, novo a cada execução (3 × `202`), e a 4ª na mesma hora → `429` com "Muitas tentativas. Tente de novo em N minutos." e `Retry-After` entre 1 e 3600 segundos. Usa o limite por e-mail, que fica no padrão de produção também no local, e não gasta os limites de quem roda a collection de novo |
| 11. Minha conta | Usa uma **conta própria**, cadastrada pela pasta com e-mail novo a cada execução; os tokens do cadastro fazem o papel de outra sessão. Faz login (sessão atual) e **edita o perfil** mandando também e-mail, CEP, endereço, bairro e `is_admin`: `200` com nome, telefone, WhatsApp e complemento novos (telefones só com dígitos) e o resto igual; o `/me` confirma. Nome só com espaços → 400 (`name`); sem telefone e sem WhatsApp → 400 (`phone`); só com WhatsApp → 200; **as recusas novas**: telefone curto e telefone longo → 400 (`phone`), WhatsApp fora da regra → 400 (`whatsapp`), nome de 1 e de 81 caracteres → 400 (`name`), complemento de 101 → 400 (`complement`), todas com a mensagem exata; **os limites exatos** passam (200): nome de 80, complemento de 100, telefone `+55 (11) 98888-7777` gravado como `11988887777` e WhatsApp de 10 dígitos, e depois nome de 2 caracteres; sem login → 401. **Troca a senha:** senha atual errada → 400 (`current_password`), senha nova curta → 400 (`password`), troca válida → 200 com tokens novos; o refresh token da outra sessão → 401, o access e o refresh novos → 200, login com a senha antiga → 401 e com a nova → 200. Antes da troca a pasta espera 1,1 s, pelo mesmo motivo da pasta 8 |
| 12. Denúncias | Usa o `morador@cecap.dev` como dono de dois anúncios criados na pasta (títulos com a hora) e o `vizinho@cecap.dev` e a `miriam@cecap.dev` (seed) como quem denuncia, mais uma conta nova sem confirmar o e-mail. **Quem pode:** visitante → 401, e-mail não confirmado → 403 "Confirme seu e-mail para denunciar", dono → 403. **Denunciar:** motivo inválido ou ausente → 400 (`reason`); qualquer motivo sem texto ou só com espaços e texto de 501 caracteres → 400 (`details`); com golpe, spam (ambos com texto) e "outro" com exatos 500 caracteres → 201 `Obrigado, vamos analisar`; as recusas não gravam nada (o contador de abertas só sobe 3). **Repetida:** → 409 "Você já denunciou este anúncio. Vamos analisar.", sem duplicar. **Fila:** `GET /admin/reports` agrupada, com `count`, `by_reason`, quem denunciou (nome e e-mail, sem telefone nem WhatsApp), ordem (mais denúncias primeiro) e as denúncias do grupo da mais antiga para a mais nova; `status=open`; `status` inválido → 400 (`status`); `reports.open` na visão geral e `open-count`; 401 sem token e 403 para usuário comum em fila, contador, arquivar e remover. **Resolver:** arquivar o B com nota → 204, de novo → 404, nota de 501 → 400 (`note`), anúncio inexistente → 404; remover o A → 204; a fila volta ao número do começo; `status=procedente` traz as 2 do A (sem `listing_id`, pois a remoção apaga o anúncio, com o título como retrato), `improcedente` traz a do B com a nota, `resolved` traz as 3; o histórico tem `remove_listing` e `archive_reports` (filtro por `action`); o dono apaga o B e as 3 resolvidas ficam com `listing_id` nulo e com o dono em `listing_owner`. **Minhas denúncias:** sem token `GET /me/reports/made` e `/me/reports/received` → 401; o vizinho vê as dele (com `details`, a do A removido como `procedente` e a do C como `apagado_pelo_dono`, ambas sem `listing_id`) e o dono vê só as procedentes do A, sem `reporter` nem `details`. **Dono apaga com denúncia aberta:** o dono publica o C, o vizinho o denuncia e o dono o apaga → 204; `status=apagado_pelo_dono` traz a denúncia do C sem `listing_id` e sem `resolved_by`, com o dono em `listing_owner`, e a fila continua no número inicial. Não mexe nas 4 denúncias abertas do seed: as contagens são relativas ao número de abertas no começo |
| 13. Usuários e suspensão | Usa o `admin@cecap.dev`, o `admin2@cecap.dev`, o `morador@cecap.dev` e o `suspenso@cecap.dev` (seed) e duas contas novas: a **conta alvo**, que confirma o e-mail pelo Mailpit, publica um anúncio e passa por todas as ações, e uma **sem confirmar**, para o reenvio. **Quem pode:** sem token → 401 e morador comum → 403 em lista, detalhe, suspender e promover. **Lista:** formato, ordem e a ausência de `phone`/`whatsapp`; filtros `status=suspenso`, `admin`, `nao_confirmado` e `ativo`; `neighborhood_id` e `q` (por e-mail e por nome); busca sem resultado; 400 com `field` para `q` de 1 caractere, `status` desconhecido e `neighborhood_id` inválido. **Detalhe:** conta ativa (sem suspensão, anúncios por situação) e a suspensa do seed (motivo e duas suspensões); 404 e 400. **Suspender:** sem motivo e só com espaços → 400 (`reason`), a si mesmo e outro admin → 403, inexistente → 404, com motivo → 204 e de novo → 409; login com a senha certa → 403 com o aviso (sem o motivo) e com a errada → 401; refresh → 403; token antigo em `/me` e em `POST /listings` → 403; o anúncio some do feed, da busca e do detalhe público (404, também para outro usuário) mas segue **ativo** na lista do admin; a visão geral conta as suspensas. **Reativar:** 409 sem suspensão, 204 com nota, 409 de novo, a suspensão anterior segue no detalhe, o login volta (200), o anúncio volta ao feed e ao detalhe. **Promover e rebaixar:** conta suspensa → 409, 204, de novo → 409, `/admin/overview` com o token da conta → 200 na requisição seguinte, suspender o novo admin → 403, rebaixar a si → 403, rebaixar → 204, `/admin/overview` → 403, de novo → 409, promover inexistente → 404 e a conta rebaixada não suspende ninguém (403). **Reenviar:** conta confirmada → 409, logo após o cadastro → 429 com `Retry-After: 60`, inexistente → 404, sem token → 401; depois do minuto de intervalo (a pasta espera só o que faltar, até 61 s desde o cadastro) → 204 com nota, e outro logo em seguida → 429. **Histórico:** `suspend_user`, `reactivate_user`, `promote_user`, `demote_user` e `resend_confirmation` com motivo, `target_type` `user` e o e-mail da conta no `target_label`; as recusas não gravam nada; `DELETE` no registro → 404/405. Apaga o anúncio que criou. O 409 do último admin não entra: só uma corrida entre dois pedidos o provoca (testes do backend) |
| 14. Apagar a conta | Usa o `admin@cecap.dev` e o `vizinho@cecap.dev` (seed) e uma **conta criada só para ser apagada** (e-mail novo a cada execução): ela confirma o e-mail pelo Mailpit, publica um anúncio com uma foto (o endereço da foto responde `200`), recebe uma denúncia do vizinho, denuncia o anúncio de outra pessoa (a denúncia aparece na fila) e é **suspensa**. **Recusas:** confirmação vazia e `apagar` minúsculo → 400 (`confirmation`), senha errada → 401 "e-mail ou senha incorretos" e e-mail sem conta → a mesma resposta; a conta continua. **Exclusão:** a conta suspensa se apaga (`204`, sem token); chega o e-mail "Conta apagada"; login, `/me` com o token antigo e refresh → 401; o anúncio dá 404 e some do feed; a foto deixa de ser servida; o detalhe da conta no admin dá 404. **O que fica:** o registro `suspend_user` continua no histórico com `target_label` "Conta apagada" (sem o nome nem o e-mail), o motivo e `target_id` nulo; a denúncia do vizinho continua como `apagado_pelo_dono`, sem `listing_id`, sem anunciante e com o título; a denúncia que a conta fez saiu da fila. O mesmo e-mail cadastra de novo (`201`) e essa conta nova se apaga (limpeza). **Último admin:** rebaixa o `admin2@cecap.dev`, o `admin@cecap.dev` tenta se apagar → 409 com a mensagem, promove o `admin2@cecap.dev` de volta e confere os dois admins |
| 15. Trocar CEP e bairro | Conta nova no Parque Cecap (`07190-050`, e-mail confirmado pelo Mailpit) com dois anúncios, mais `miriam@cecap.dev` (Vila Miriam) e o admin. `POST /me/cep`: 401 sem login; senha errada, CEP curto, CEP inexistente (`00000-000`) e endereço vazio → 400 (`current_password`, `cep`, `address`); outro CEP do mesmo bairro → 200, sem `neighborhood_change_available_at`. Troca para a Vila Miriam (`07190-000`) **deixando** os anúncios (sem `move_listings` no corpo) → 200 com prazo de ~30 dias; o `/me` traz o mesmo prazo; os anúncios seguem no Parque Cecap (o dono vê o contato, a miriam não); "Meu bairro" mostra só a Vila Miriam. Segunda troca de bairro → 409 com a data (`available_at` igual ao prazo); outro CEP do mesmo bairro dentro do prazo → 200 sem mexer no prazo. `POST /listings/:id/move-to-my-neighborhood`: 401, 403 (outra pessoa), 400 (id inválido), 404, 200 (anúncio A vai à Vila Miriam; de novo → 200 como está), a miriam passa a ver o contato do A e não o do B, "Meu bairro" traz o A e não o B. Admin (`POST /admin/users/:id/neighborhood`): 403 para quem não é admin, 400 (CEP curto e inexistente), 404, 204 no meio do prazo; depois a conta está na Vila Barros, sem rua, número e complemento, com o prazo e a sessão intactos e o anúncio A onde estava; nova troca pela pessoa → 409 com a mesma data; o Histórico (`?action=change_user_neighborhood`) traz o registro com o retrato, o CEP, o bairro e a nota. **Levar os anúncios:** outra conta nova (o prazo da primeira já foi gasto) publica três anúncios (ativo, pausado e vendido) e troca para a Vila Barros com `move_listings: true`: os três passam à Vila Barros com o status de antes, e o anúncio de outra pessoa não muda. Apaga os anúncios. O ViaCEP fora do ar (503) não é forçado pela collection |
| 16. Trocar e-mail | Conta nova (confirmada pelo Mailpit) e `POST /me/email`: 401 sem login; senha errada → 400 (`current_password`); e-mail mal formado e igual ao atual → 400 (`email`); e-mail em uso → 409 (`{"error": "e-mail já cadastrado", "field": "email"}`); pedido válido → 204. No Mailpit, o e-mail novo recebe o link e o antigo o aviso, sem link nem token. Antes de confirmar, o login segue com o antigo (200) e o novo não entra (401); novo pedido logo em seguida → 429 com `Retry-After`. `POST /auth/confirm-email-change`: link inexistente e token vazio → 400. **Espera 61 s**, faz o segundo pedido (outro e-mail novo): o link do primeiro dá 400, o do segundo dá 204 e, usado de novo, 400; o login com o antigo dá 401, com o novo 200 e o `/me` traz o e-mail novo, confirmado. Uma terceira conta pede a troca e depois troca a senha (`POST /me/password`): o link pendente dá 400 |
| 17. Bairros, fronteiras e junção | Usa o `admin@cecap.dev`, o `morador@cecap.dev`, o `vizinho@cecap.dev`, a `miriam@cecap.dev` e o bairro "Jd. Cecap" do seed (só para a junção). **Quem pode:** sem token → 401, morador → 403. **Lista:** formato com `users`, `active_listings` e `borders`, busca por nome, `q` de 1 caractere → 400. **Fronteira:** adicionar Vila Miriam–Vila Barros → 204, "Bairros vizinhos" de `miriam@cecap.dev` e de `vizinho@cecap.dev` inclui o outro, par repetido nos dois sentidos → 409, consigo mesmo → 400, motivo de 501 caracteres → 400, inexistente → 404; remover → 204 e o feed volta (a fronteira de teste é removida no fim; remover de novo → 404, porque o par não existe mais). **Junção:** prévia do Jd. Cecap no Parque Cecap com os números (1 usuário, 1 anúncio), mesmo bairro → 400, Cunha (cidade toda) em Parque Cecap → 400 (`from_id`, sem efeito), execução com os mesmos números, o `jdcecap@cecap.dev` no Parque Cecap e o bairro deixa a lista; rodar de novo → 404. **Histórico:** `add_border`, `remove_border` e `merge_neighborhoods` com rótulo e motivo. Só roda uma vez por banco: depois da junção, `make reset && make up` |
| 18. Imóveis | Usa o morador criado na pasta 1. Cria um imóvel de aluguel (apartamento, por mês) e um terreno à venda (o período enviado é descartado); `400` sem finalidade e com finalidade inválida (`purpose`), sem tipo e com tipo inválido (`property_type`), sem preço (`price`) e aluguel sem período (`period`); o feed `?category=property` com `purpose` e `property_type` traz só o apartamento, só os à venda traz o terreno, combinado com `q` e `scope=todos` acha o terreno; `category=sale` e `category=rent` não trazem os imóveis criados, `category=sale&purpose=sale` vem vazio; `purpose` e `property_type` inválidos no feed → `400`; apaga os dois imóveis (204) e confere o `404`. Não toca nos anúncios do seed |
| 19. Limite de contatos | Usa uma **conta própria** (e-mail novo a cada execução, confirmado pelo Mailpit) e 4 anúncios "Todos" **só dela**, publicados por `morador@cecap.dev` (login na própria pasta) e apagado no fim: a pasta 4 remove o anúncio "Todos" da pasta 2, então a 19 não o reaproveita. Confere que o feed (logada e confirmada) não traz `contact_phone` nem `contact_whatsapp` em nenhum item, mas mantém `contact_visibility`; abre 3 anúncios diferentes (a pasta assume `RATE_CONTACT_VIEWS_PER_USER=3`, o valor local) vendo o telefone, reabre o 1 várias vezes e segue vendo; o 4º anúncio diferente é `200` sem telefone nem WhatsApp, com `contact_hidden_reason` `contact_limit`, e reabrir o 2 com a cota cheia ainda mostra o telefone. Se mudar o limite no `.env`, a pasta 19 precisa ser ajustada |
| 20. Teto de preço e título | Usa o morador da pasta 1. Cada requisição só pede e recusa, sem criar nada: venda, serviço e Procuro a R$ 100.000,01 (e venda também a R$ 100.000.000,00, acima do limite da coluna), aluguel a R$ 50.000,01, imóvel à venda a R$ 20.000.000,01 e imóvel para alugar a R$ 100.000,01 → `400` em `price` com a mensagem do teto ("O preço máximo em Venda é R$ 100.000,00."); título "gjhghjg" (palavra de 5 letras ou mais sem vogal) → `400` em `title` ("Escreva o título com palavras. Ex.: Bicicleta aro 29."). Os valores exatos de cada teto (e um centavo acima) são cobertos pelos testes do service |
| 21. Destaques | Usa o `morador@cecap.dev`, a `cunha@cecap.dev` e o `admin@cecap.dev` do seed (logins na própria pasta) e as fotos de fundo (`fixtures/foto.png`, exige MinIO). **Aviso de preço:** leitura pública; modo inválido → 400 (`mode`), morador → 403, o admin troca o texto, a leitura mostra o novo e ele devolve o original. **Pedido:** sem login → 401; link `http://` → 400 (`link_url`); divulgação sem texto curto → 400 (`summary`); o evento nasce rascunho no bairro da conta mesmo com `neighborhood_id` no corpo (201); enviar sem aceite → 400 (`accept_rules`) e sem foto de fundo → 400 (`banner_photo`); a foto de fundo (200); outra conta lê o pedido → 404; enviar com aceite (`pending`, data e `rules_version` igual à variável `highlightRulesVersion`); reenviar → 409; a página pública de quem aguarda → 404. **Aprovação:** fila sem login → 401, morador → 403, a fila traz o pedido com nome e e-mail e sem telefone; abrir o pedido guarda o `updated_at`; aprovar sem ele → 400 (`updated_at`); com um velho → 409 "O pedido mudou; abra de novo para conferir"; com o que veio → 200 com o período gravado. **Página pública:** 200 sem login, com `sponsored` e sem nada de quem pediu, da situação ou do aceite; id que não é UUID → 404; `?status=approved` lista o evento e `?status=qualquer` → 400 (`status`). **Edição do aprovado:** sem aceite → 400, com aceite nasce a revisão (`pending`, `revision_of`), o aprovado segue no ar com o título antigo, a revisão não tem página pública, recusar a revisão sem motivo → 400 e com motivo → 200 e o aprovado continua no ar. **Tirar do ar:** sem motivo → 400, com motivo → 200 (`removed`), a página some (404) e não se edita mais (409); o histórico traz `approve_highlight` e `remove_highlight` com o título. **Recusa:** uma divulgação é pedida, enviada e recusada (sem motivo → 400), quem pediu vê o motivo, a página é 404 e ela se apaga (204). **Vaga:** seis divulgações em Cunha (cidade toda, sem fronteira) são pedidas e enviadas; as cinco primeiras são aprovadas e a **sexta dá 409** com "Cunha" no texto; limpeza: as cinco são encerradas, a sexta apagada e a página pública de uma encerrada é 404 |

Antes de rodar: ambiente no ar com `make up` ou `make dev` (que sobem o Mailpit), e acesso à internet, porque o cadastro consulta o ViaCEP. A collection lê as mensagens pela API do Mailpit (`GET /api/v1/search` e `GET /api/v1/message/{id}`) para confirmar os usuários que cadastra e ler o link da redefinição de senha; o reenvio com sucesso exige esperar 1 minuto desde o cadastro, e só a pasta 13 espera (até 61 s, só o que faltar). O seed já cria o `admin@cecap.dev` promovido, que é a conta que as pastas 4, 12 e 13 usam, o `morador@cecap.dev`, que a pasta 3 usa como vizinho do mesmo bairro (e a 12, como dono dos anúncios denunciados), e o `vizinho@cecap.dev`, a `miriam@cecap.dev` e o `cunha@cecap.dev`, que a pasta 5 usa (a 12 usa os dois primeiros para denunciar). A pasta 13 usa também o `admin2@cecap.dev` e o `suspenso@cecap.dev`, sem alterá-los. A pasta 14 rebaixa o `admin2@cecap.dev` e o promove de volta logo depois (para provar a recusa do último admin); se a execução parar entre os dois, rode `make reset && make up` ou promova-o pelo painel. A pasta 5 conta com os anúncios do seed (seção 4.3): rode a collection num banco recém-criado com `make reset && make up`, ou ao menos sem 8 ou mais anúncios ativos em Vila Barros. A collection faz muitos logins, cadastros e anúncios do mesmo IP: ela depende dos limites por IP e por usuário altos do ambiente local (seção 4.2.2); com os padrões de produção no `.env`, ela recebe `429`.

**No app do Postman:**

1. Use **Import** e selecione o arquivo `.json`.
2. Na aba **Variables** da collection, confira `baseUrl` (`http://localhost:8080`), `mailpitUrl` (`http://localhost:8025`; use a porta de `MAILPIT_UI_PORT` se você a trocou no `.env`), `password`, `adminEmail`, `seedMoradorEmail`, `seedVizinhoEmail`, `seedMiriamEmail`, `seedCunhaEmail`, `seedAdmin2Email` e `seedSuspensoEmail`.
3. Em **Settings → General → Working directory**, aponte para a pasta `docs/testing/postman/` do seu clone, para os uploads acharem `fixtures/foto.png` e `fixtures/boleto.pdf` (este é só um PDF, usado para provar que o upload recusa arquivo que não é imagem). Outra opção: selecionar os arquivos à mão no campo `photos`.
4. Use **Run collection** para a sequência inteira, ou rode as pastas em ordem. Os tokens e IDs são guardados em variáveis da collection a cada passo.

**Pelo terminal (Postman CLI):**

```bash
cd docs/testing/postman
postman collection run cecap-marketplace.postman_collection.json --working-dir .
# outra porta da API:  --env-var "baseUrl=http://localhost:8090"
# outra porta do Mailpit: os scripts leem a variável da collection, então a --env-var não vale;
# troque o valor de `mailpitUrl` na collection (ou numa cópia dela) por http://localhost:8026
```

Se o CLI pedir autenticação, rode `postman login` antes.

Resultado esperado: 711 requisições, 1479 asserções, 0 falhas (as 710 e 1476 de antes somadas à requisição do `/llms.txt` na pasta 0, com 3 asserções, conferida rodando só a pasta 0 com o Postman CLI (5 requisições, 14 asserções, 0 falhas) contra a API local, sem rodar a collection inteira; as 710 e 1476, conferidos com o `newman` contra a API local numa execução após `make up`, sem `make reset`, já com o carrossel na pasta 21; os 709 e 1473 de antes, conferidos com o Postman CLI contra a API local numa execução após `make up`, sem `make reset`, com a pasta 21 de destaques, que sozinha dá 93 requisições e 177 asserções, e que roda de novo logo em seguida com o mesmo resultado; os números anteriores, de antes da pasta 21, eram 616 requisições e 1296 asserções, conferidos com o `newman`, com as rotas de prévia do link, sitemap e robots na pasta 0; antes eram 599 requisições e 1248 asserções com a pasta 19 de anúncios diferentes; num banco recém-zerado há mais asserções, pela junção da pasta 17 e por Jardim Pinhal ser bairro novo, e esse total não foi conferido). Antes eram 574 requisições (549 itens da collection mais as 25 chamadas dos scripts: 2 páginas seguintes e 23 ao Mailpit) e 1222 asserções na primeira execução após `make reset && make up` (as 1214 de antes conferidas com o Postman CLI; as 8 das três trocas de foto da pasta 6 conferidas rodando as pastas 1 e 6, não a collection inteira); nas seguintes o número de asserções é menor (sem contagem conferida desde a pasta 18), porque a junção da pasta 17 só acontece uma vez por banco (as 190 da pasta 13 conferidas com o `newman` contra a API local; a collection inteira precisa de MinIO para as pastas de fotos). A pasta 13 leva cerca de 1 minuto, pela espera do reenvio da confirmação, e a pasta 16 mais 1 minuto, pela espera entre dois links de troca de e-mail. A versão dos termos usada nos cadastros fica num lugar só, a variável `termsVersion` da collection (hoje `2026-11-26`); ao mudar a versão do backend, mude só ela. A versão das regras do destaque, `highlightRulesVersion` (hoje `2026-11-25`), é outra: ela só confere o `rules_version` gravado no pedido enviado; mudá-la no backend não muda `termsVersion`. A pasta 21 deixa para trás só o que não se apaga: o evento tirado do ar, a revisão recusada e as cinco divulgações de Cunha encerradas, e exige que **nenhum destaque de Cunha esteja no ar** ao começar (a primeira requisição de vaga avisa; se uma execução parou no meio, encerre os destaques da `cunha@cecap.dev` antes de rodar de novo). A collection pode ser rodada várias vezes seguidas: cada execução cadastra um morador do Parque Cecap, uma moradora de Jardim Pinhal, uma de Cunha, um morador para a redefinição de senha, uma conta para Minha conta e uma conta de cadastro com telefone formatado, as quatro contas das pastas 15 e 16 (troca de CEP, a que leva os anúncios, troca de e-mail e a da senha com pedido pendente) e uma conta sem e-mail confirmado para as denúncias, a conta alvo e a conta sem confirmar da pasta 13 e a conta da pasta 14 (que se apaga, e a recriada com o mesmo e-mail também), novos, confirma o e-mail dos dois primeiros (e o da conta alvo da pasta 13) e apaga os anúncios que criou (inclusive o da edição e o do aluguel, que não mexem nos anúncios do seed; a pasta 12 cria três anúncios, um removido pelo admin e dois apagados pelo dono, e resolve as denúncias que fez). Jardim Pinhal só é um bairro novo de fato na primeira execução depois de um `make reset`; nas seguintes ele já existe, e os testes valem do mesmo jeito.

## 7. Validar o banco de dados

Abra o psql:

```bash
docker compose exec postgres psql -U cecap -d cecap
```

Consultas úteis:

```sql
-- migrations aplicadas (deve ser a 18, sem dirty)
SELECT version, dirty FROM schema_migrations;

-- bairros cadastrados (kind = cidade: a cidade toda, para CEP sem bairro)
SELECT name, city, state, kind FROM neighborhoods ORDER BY city, name;

-- fronteiras entre bairros (cada par uma vez; vale nos dois sentidos)
SELECT a.name AS bairro_a, b.name AS bairro_b
FROM neighborhood_borders nb JOIN neighborhoods a ON a.id = nb.a_id JOIN neighborhoods b ON b.id = nb.b_id;

-- anúncios ativos por bairro (com menos de FEED_FILL_MIN, "Meu bairro" completa com os vizinhos)
SELECT n.name AS bairro, count(*) FROM listings l JOIN neighborhoods n ON n.id = l.neighborhood_id
WHERE l.status = 'active' GROUP BY n.name ORDER BY n.name;

-- usuários, bairro ligado e admin
SELECT u.email, u.neighborhood AS bairro_do_cep, n.name AS bairro_cadastrado, n.kind, u.is_admin
FROM users u LEFT JOIN neighborhoods n ON n.id = u.neighborhood_id ORDER BY u.created_at DESC LIMIT 10;

-- anúncios com dono, status e expiração
SELECT l.title, l.category, l.price, l.status, l.contact_visibility, n.name AS bairro, l.expires_at, l.expiry_notified_at, u.email
FROM listings l JOIN users u ON u.id = l.user_id LEFT JOIN neighborhoods n ON n.id = l.neighborhood_id
ORDER BY l.created_at DESC LIMIT 10;
```

Forçar a expiração para testar o job:

```sql
-- aviso de "expira em 3 dias" (sai uma única vez na próxima execução do job)
UPDATE listings SET expires_at = NOW() + interval '2 days', expiry_notified_at = NULL WHERE title = 'Sofá 3 lugares';
-- expiração imediata
UPDATE listings SET expires_at = NOW() - interval '1 hour' WHERE title = 'Sofá 3 lugares';
```

Depois reinicie a API, porque o job roda na subida. Confira o e-mail no Mailpit (ou no log) e veja o anúncio como "Expirado" em `/my-listings`.

Para recomeçar do zero, use `make reset`. Isso apaga os volumes do Postgres e do MinIO; depois repita a seção 2 a partir do passo 2.

## 8. Uploads e e-mails

- **Fotos:** ficam em `cecap-uploads/listings/...` (anúncios) e `cecap-uploads/highlights/...` (destaques) e são públicas. O servidor lê o arquivo e grava sem metadados (EXIF, GPS, XMP, comentários); arquivo que só imita imagem (assinatura e zeros) é recusado com `400` no campo `photos`. A URL aparece no campo `photos` do anúncio.
- **E-mails:** confirmação de e-mail (no cadastro e no reenvio, com o link `APP_URL/confirm-email?token=...`, válido por 24 h e de uso único), remoção de anúncio (com o motivo) e aviso de expiração. Eles aparecem no Mailpit (http://localhost:8025), ou no log da API quando `SMTP_HOST` está vazio. O log não imprime o token dos links (sai `token=***`): para confirmar um e-mail, use o Mailpit ou outro SMTP.

## 9. Testes automatizados

```bash
# backend: unitários, de rota e de integração com Postgres (o container precisa estar no ar)
docker compose up -d postgres
cd backend
TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable" go test ./...
```

```bash
# frontend: testes, build e lint
cd frontend
npm test -- --run
npm run build
npm run lint
```

Resultado esperado: todos os pacotes Go com `ok`, 643 testes do frontend passando e o build terminando com `✓ built`. O lint mostra 4 avisos conhecidos e nenhum erro.

Sem `TEST_DATABASE_URL`, os testes de repository são pulados. Se o banco `cecap_test` não existir (volume antigo), crie com:

```bash
docker compose exec postgres psql -U cecap -c 'CREATE DATABASE cecap_test'
```

## 10. Problemas comuns

| Sintoma | Causa e solução |
|---|---|
| `git clone` pede senha ou dá `Repository not found` | O repositório é privado: peça acesso e faça login (`gh auth login`, ou configure uma chave SSH) |
| Testes Go falham com `connection refused` na porta 5432 | O Postgres não está rodando: `make infra` (ou use `make test`) |
| Tela de erro do Vite: "trying to use `tailwindcss` directly as a PostCSS plugin" | Tailwind 4 instalado no lugar da 3. Desfaça a mudança no `package.json`/`package-lock.json` (`git checkout -- frontend/package.json frontend/package-lock.json`), rode `npm ci` e reinicie o `npm run dev` |
| `address already in use` / `port is already allocated` | Outro processo usa a porta: pare-o ou troque a porta no `.env` (seção 3.3) |
| Upload responde `503` | API sem `S3_*`/`AWS_*` no ambiente, ou MinIO parado: `docker compose up -d minio minio-init` |
| Rota de admin responde `403` | Conta não promovida (ou rebaixada): rode o `UPDATE ... is_admin = true`. Vale na próxima requisição, sem novo login, porque o backend lê `is_admin` do banco a cada chamada |
| Item Admin não aparece no menu | O menu do app usa o `is_admin` do `/me`, lido ao abrir o app e no login: recarregue a página ou saia e entre de novo (a API já aceita a rota `/admin` sem isso) |
| "Contato indisponível. Entre novamente…" logado | Sessão expirada sem refresh: faça login de novo |
| Quero os dados do seed de volta | `make seed` recria só o que falta; `make reset && make up` recomeça do zero |
| Banco local da versão com boleto: usuários sem bairro e anúncios antigos | O seed é idempotente por e-mail/título e não reescreve esses dados: recrie com `make reset && make up`. Para só apagar os boletos antigos do bucket: `docker compose run --rm --entrypoint sh minio-init -c "mc alias set local http://minio:9000 cecap cecap12345 && mc rm --recursive --force local/cecap-uploads/verifications/"` |
| `make up` parado em `load metadata for docker.io/...` | O Docker não está conseguindo baixar as imagens base: reinicie o Docker Desktop e rode `make up` de novo |
| `database "cecap_test" does not exist` | Volume criado antes do script de init: crie o banco (seção 9) |
| Migration `dirty` | Corrija o dado que bloqueou a migration, rode `UPDATE schema_migrations SET dirty = false, version = <anterior>` e suba a API de novo |
| `429` "Muitas tentativas. Tente de novo em N minutos." | Passou do limite de tentativas (seção 4.2.2). Espere o tempo do `Retry-After` ou reinicie a API, que zera as contagens (ficam em memória). Com `RATE_*` mais baixos no `.env`, a collection do Postman pode estourar os limites |
| Mailpit não sobe | Portas 1025/8025 ocupadas: troque `MAILPIT_SMTP_PORT`/`MAILPIT_UI_PORT` no `.env` (seção 3.3) |
| Service worker não aparece | Ele só existe no build de produção: use `npm run build && npm run preview` (seção 5.4) |
