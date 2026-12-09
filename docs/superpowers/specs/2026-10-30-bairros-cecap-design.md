# Bairros (foco no Cecap) — Design

**Data:** 2026-10-30
**Status:** substituída por `2026-11-02-abertura-de-bairros-design.md` (o app abre para qualquer bairro; a classificação Cecap/satélite/outro e o `cecap_only` deixam de valer)
**Substitui no spec original:** a verificação de morador por boleto (Fase 1 de `2026-07-31-cecap-marketplace-design.md`).

---

## Intenção

O app existe para favorecer o pequeno empreendedor e as trocas entre vizinhos do próprio bairro. A verificação por boleto se mostrou burocrática demais para algo que deveria ser de acesso fácil. Ela sai, e no lugar dela o app passa a entender **bairros**, identificados pelo CEP que a pessoa informa no cadastro.

Por enquanto o produto continua sendo "o marketplace do Cecap", mas a estrutura já fica pronta para abrir outros bairros no futuro, sem reescrita.

## Objetivos

1. Remover por completo a verificação por boleto, tanto no backend quanto no frontend.
2. Classificar cada usuário pelo bairro do CEP que ele informou no cadastro:
   - **Cecap**: bairro principal;
   - **Satélite**: Vila Barros e Vila Fátima;
   - **Outro**: qualquer outro bairro.
3. Só moradores do Cecap e dos bairros satélites podem publicar anúncios. Quem é de outro bairro pode se cadastrar, navegar e ver anúncios, mas não publica.
4. Dar ao anunciante três níveis de visibilidade do contato (tabela na seção "Regras"), incluindo "Só moradores do Cecap".
5. Mostrar no anúncio o bairro de quem anuncia, como "Parque Cecap" ou "Vila Barros", no lugar do selo de verificação.
6. Modelar o bairro como um dado do sistema (cadastro de bairros com sua situação), de modo que abrir um novo bairro ou promover um satélite seja uma mudança de dados, não de código.

## Não-objetivos (agora)

- Seletor de bairro, filtro por bairro ou busca por outros bairros e endereços na interface. Isso fica para quando o escopo abrir. O feed continua mostrando todos os anúncios ativos.
- Edição do endereço ou do bairro depois do cadastro (não existe edição de perfil hoje).
- Página de loja ou perfil de empreendedor (Fase 2). "Anúncio/loja" aqui é o anúncio de hoje.
- Confirmação de e-mail. Ela é do projeto seguinte ("Prontidão para produção"). Neste projeto, "ter conta" significa qualquer conta logada.
- Painel admin para gerenciar bairros. O cadastro de bairros é feito por migration ou seed.

## Anti-objetivos (seria fracasso mesmo funcionando)

- O cadastro ficar mais burocrático do que hoje. A pessoa só informa o CEP, como já faz, e o resto é automático.
- Um anúncio sumir para quem é de fora. Quem é de fora **sempre vê o anúncio inteiro**. O que muda por visibilidade é **só o contato**.
- Precisar mexer em código para abrir um bairro ou mudar a situação de um bairro no futuro.
- Quebrar as contas e os anúncios que já existem no banco local.

## Regras

### Situação dos bairros

| Bairro (nome devolvido pelo ViaCEP, cidade Guarulhos/SP) | Situação |
|---|---|
| Parque Cecap | Cecap (principal) |
| Vila Barros | Satélite |
| Vila Fátima | Satélite |
| qualquer outro | Outro |

Isso foi confirmado no ViaCEP em 2026-10-30:
- os CEPs do Cecap (faixa `07190-015` a `07190-080`, por exemplo `07190-050`, Av. Odair Santanelli) voltam com o bairro "Parque Cecap";
- `07192-000` volta como "Vila Barros";
- `07191-040` volta como "Vila Fátima";
- `07190-000` é **Vila Miriam**, ou seja, não é Cecap (é o CEP usado hoje no seed).

### O que cada pessoa pode fazer

| Situação de quem está logado | Publicar anúncio | Ver contato "Qualquer pessoa" | "Quem tem conta" | "Só moradores do Cecap" |
|---|---|---|---|---|
| Visitante sem conta | — | ✅ | ❌ | ❌ |
| Outro bairro | ❌ | ✅ | ✅ | ❌ |
| Satélite (Vila Barros, Vila Fátima) | ✅ | ✅ | ✅ | ❌ |
| Cecap | ✅ | ✅ | ✅ | ✅ |

- O nível "Só moradores do Cecap" vale para **qualquer** anúncio, inclusive os publicados por moradores de bairros satélites. Mesmo nesse caso, só moradores do Cecap veem o contato. Isso segue a regra dita: "o satélite só difere do resto na publicação".
- O dono do anúncio sempre vê o próprio contato, como hoje.
- Quando o contato não está disponível, o anúncio aparece inteiro e, no lugar do contato, uma mensagem diz o que falta:
  - visitante sem conta, anúncio "Quem tem conta": "Crie uma conta para ver o contato";
  - logado de fora do Cecap, anúncio `cecap_only`: "Contato disponível só para moradores do Cecap";
  - visitante sem conta, anúncio `cecap_only`: "Contato disponível só para moradores do Cecap. Se você mora no Cecap, crie sua conta".
- O backend continua devolvendo o contato já filtrado. Junto, devolve o motivo de ocultação (por exemplo `contact_hidden_reason`: `login_required` | `cecap_only`), para o frontend escolher a mensagem sem repetir a regra.
- Quem não pode publicar não vê o botão "+ Anunciar". Se acessar a tela de criação ou a API mesmo assim, recebe uma recusa clara: "Por enquanto, só moradores do Cecap, Vila Barros e Vila Fátima podem anunciar". A API aplica a regra; a interface só reflete.
- Os três níveis no formulário de anúncio, com o padrão marcado:
  1. "Qualquer pessoa";
  2. "Quem tem conta";
  3. "Só moradores do Cecap" (**padrão** — decisão minha, alinhada ao objetivo de favorecer o próprio bairro).

### Classificação no cadastro

- No cadastro, o backend consulta o ViaCEP com o CEP informado e usa o bairro e a cidade **que o ViaCEP devolve** para classificar a pessoa. Ele não confia no bairro enviado pelo navegador.
  - **ViaCEP indisponível** (erro de rede ou timeout): usa o bairro e a cidade que vieram no formulário. O frontend já os preenche pelo ViaCEP. Decisão minha: não bloquear o cadastro por instabilidade de um serviço externo.
  - **CEP inexistente** (o ViaCEP responde `erro`): o cadastro é recusado com erro de validação no campo `cep`.
- A correspondência é por **nome + cidade + UF** (Guarulhos/SP). Um "Vila Barros" de outra cidade é "Outro". A comparação ignora maiúsculas, acentos e espaços nas pontas ("Vila Fatima" = "Vila Fátima").
- **Risco aceito:** com o ViaCEP fora do ar, ou digitando um CEP do Cecap sem morar lá, qualquer pessoa pode passar por moradora do Cecap. O app é de acesso aberto por escolha; não há comprovação de endereço.
- O usuário fica ligado ao bairro cadastrado quando houver correspondência. Sem correspondência, ele é "Outro".
- **A situação é lida do cadastro de bairros, não gravada no usuário nem no token.** O `/me` e o filtro de contato consultam o banco a cada requisição. Assim, promover um bairro no futuro vale na hora para todos os moradores dele, inclusive para quem já está logado.
- **Condomínio, bloco e apartamento** continuam no cadastro como estão hoje: opcionais. A tabela `condominiums` e o `GET /condominiums` ficam.

### Bairro do anúncio

- Cada anúncio guarda o bairro de quem publicou, no momento da publicação. É esse bairro que aparece no card e no detalhe, e é o que permitirá filtrar por bairro no futuro.
- Como só Cecap e satélites publicam, todo anúncio novo tem um bairro cadastrado.
- A regra de publicação vale **só para criar** anúncio. Quem é de "Outro" e já tem anúncios (dados antigos) continua podendo pausar, reativar, marcar como vendido, renovar, enviar fotos e apagar os próprios anúncios.
- Anúncio sem bairro (só pode existir em dados antigos) aparece sem o rótulo de bairro.

## O que sai (verificação por boleto)

- **Backend:**
  - rotas `POST/GET /me/verification` e `GET/PATCH /admin/verifications...`;
  - `VerificationService`, o repositório e o memstore de verificação;
  - os e-mails de aprovação e rejeição;
  - o uso de `verification_requests` e de `users.verification_status`;
  - o campo `owner_verification_status` do JSON do anúncio, que é substituído pelo bairro.
- **Frontend:**
  - bloco de boleto no cadastro;
  - página "Minha conta" (`/account`), que hoje só serve para a verificação;
  - fila de verificações no `/admin`;
  - selos "Verificação em andamento" e "Não verificado";
  - tipos e chamadas de API da verificação.
- **Dados:** uma migration nova remove a tabela e a coluna. As migrations antigas não são editadas.
- **Mantém:** a moderação de anúncios pelo admin (remoção com motivo e e-mail ao dono), o upload de fotos e o MinIO, que continua servindo às fotos.

## Dados existentes

- Os usuários atuais já têm `neighborhood` e `city` gravados. A migration os liga ao bairro cadastrado pelo nome (mesma regra de correspondência), e quem não corresponder fica como "Outro".
- O seed antigo gravou o bairro como o texto "Cecap" (CEP `07190-000`). A migration trata esse valor exato como "Parque Cecap", para as contas de exemplo existentes continuarem podendo publicar. O CEP antigo (`07190-000`) dessas contas fica como está; só a ligação com o bairro é corrigida.
- Os anúncios atuais recebem o bairro do dono.
- Anúncios atuais com contato `registered_only` continuam "Quem tem conta". Nenhum anúncio antigo é promovido para `cecap_only` sem o dono escolher.

## Seed, documentação e testes de integração

- **Seed:**
  - As contas passam a usar CEPs reais do bairro certo:
    - morador e admin no Cecap (`07190-050`);
    - uma conta de Vila Barros (`07192-000`);
    - uma conta de outro bairro (`07190-000`, Vila Miriam).
  - As contas pendente e rejeitado deixam de existir.
  - Os anúncios cobrem os três níveis de visibilidade e incluem um anúncio de morador satélite.
- **Documentação:**
  - Atualizar o guia `docs/testing/GUIA-DE-TESTES.md` (contas, regras e roteiro).
  - Atualizar o README.
  - Atualizar a collection do Postman: tirar as pastas de verificação e cobrir as regras de bairro (outro bairro recebe recusa ao publicar; contato `cecap_only` oculto para satélite e outro, visível para Cecap).

## Restrições

- Seguir a arquitetura atual:
  - services dependem de interfaces em `internal/service/ports.go`;
  - memstores para os testes;
  - rotas Gin;
  - JSON em `snake_case`;
  - erros no formato `{"error","field"}`;
  - migrations novas e numeradas.
- A consulta ao ViaCEP no backend fica atrás de uma interface, para que os testes rodem sem rede. Ela tem timeout curto.
- Entrada inválida nunca resulta em 500.
- `make up`, `make seed`, `make test` e a collection do Postman continuam funcionando ao final.

## Revisão após o code review (2026-10-31)

O review do PR #3 mudou quatro pontos desta spec:

- **O formulário nunca classifica.** Antes, com o ViaCEP fora do ar ou sem bairro no retorno, valia o bairro digitado; isso deixava qualquer pessoa virar morador do Cecap digitando "Parque Cecap". Agora ViaCEP fora do ar recusa o cadastro (503, "tente de novo em alguns minutos") e CEP geral sem bairro cadastra como "outro".
- **Quem não pode anunciar também não mantém anúncio no ar.** Antes a regra valia só para criar. Agora renovar, reativar e enviar fotos também recebem o 403; pausar, marcar como vendido e apagar continuam liberados.
- **A mensagem de recusa vem da API.** O `/me` devolve `publish_refusal` e o app mostra esse texto, sem repetir a lista de bairros no frontend.
- **Backfill mais amplo.** A migration `000009` liga ao Parque Cecap os cadastros antigos de Guarulhos/SP com qualquer grafia que contenha "cecap" ("Conjunto Cecap", "Jd. Cecap").

O padrão `cecap_only` para anúncio sem `contact_visibility` foi mantido de propósito: é o padrão que mais protege o contato, e o guia de testes agora avisa isso na API.

## Decisões tomadas por mim (não pelo dono do produto)

- Padrão "Só moradores do Cecap" para anúncios novos.
- Usar o bairro do formulário quando o ViaCEP está fora do ar.
- O texto antigo "Cecap" do seed vira "Parque Cecap" na migration.
- Regra de publicação só na criação; quem já tem anúncios continua podendo geri-los.
- A mensagem para visitante em anúncio `cecap_only`.
- Situação do bairro lida do banco a cada requisição, não do token.

## Deixado para quem construir

- Nomes de tabela, colunas e enums. Sugestões:
  - tabela `neighborhoods` com nome, cidade, UF e situação (`core` | `satellite`);
  - `users.neighborhood_id` e `listings.neighborhood_id`, que podem ser nulos para "Outro";
  - novo valor `cecap_only` em `contact_visibility`.
- Onde a regra de publicação e de visibilidade mora dentro dos services. Ela não deve ficar espalhada nos handlers.
- O formato exato do bairro no JSON do anúncio, por exemplo `neighborhood: {name}` ou `neighborhood_name`, e no `/me`.
- Como o frontend sabe se o usuário pode publicar: um campo no `/me` como `can_publish`, ou a situação do bairro.
- Visual do rótulo do bairro no card e no detalhe.
