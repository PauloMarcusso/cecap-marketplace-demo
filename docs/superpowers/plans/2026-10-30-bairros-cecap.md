# Bairros (foco no Cecap) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Trocar a verificação por boleto por bairros identificados pelo CEP. Só Cecap e satélites publicam, o contato ganha o nível "Só moradores do Cecap" e o anúncio mostra o bairro de quem anuncia.

**Architecture:** Bairros viram dados (`neighborhoods`, com situação `core` | `satellite`). O cadastro classifica o usuário consultando o ViaCEP no backend, atrás da interface `AddressLookup`. A situação do usuário é lida do banco por JOIN a cada consulta. As regras de publicar e de ver contato ficam no `ListingService`. A verificação por boleto é removida por inteiro, com uma migration de limpeza.

**Tech Stack:** Go 1.27 + Gin + pgx + golang-migrate | React 19 + TS + Vitest + MSW 3 | Postman CLI

**Spec:** `docs/superpowers/specs/2026-10-30-bairros-cecap-design.md`

**Base:** branch `feat/bairros-cecap`, criada a partir de `feat/setup-um-comando` (PR #3). O seed e o Makefile vêm dela.

## Global Constraints

- Bairros cadastrados (Guarulhos/SP):
  - `Parque Cecap` → `core`;
  - `Vila Barros` → `satellite`;
  - `Vila Fátima` → `satellite`.
- Correspondência por nome + cidade + UF, ignorando maiúsculas, acentos e espaços nas pontas.
- Situação do usuário exposta como `resident_tier`: `cecap` | `satellite` | `other`. Publicar exige `cecap` ou `satellite`.
- `contact_visibility`: `public` | `registered_only` | `cecap_only`. Padrão de anúncio novo, na API e no formulário: `cecap_only`.
- Quem é de fora sempre vê o anúncio inteiro. Só o contato é ocultado, com `contact_hidden_reason`: `login_required` | `cecap_only`.
- A regra de publicação vale só para criar anúncio.
- O dono sempre vê o próprio contato.
- A situação vem do banco a cada requisição, nunca do JWT.
- Erros de API no formato `{"error","field"}`; entrada inválida nunca dá 500.
- Textos fixados pelo spec:
  - "Crie uma conta para ver o contato";
  - "Contato disponível só para moradores do Cecap";
  - "Contato disponível só para moradores do Cecap. Se você mora no Cecap, crie sua conta";
  - "CEP não encontrado";
  - labels do formulário: "Qualquer pessoa", "Quem tem conta", "Só moradores do Cecap".
- Mensagem de recusa ao publicar: montada a partir dos bairros cadastrados (`core` + `satellite`, ordenados com o `core` primeiro): "Por enquanto, só moradores de Parque Cecap, Vila Barros e Vila Fátima podem anunciar". O spec citava "do Cecap", mas a lista dinâmica evita mexer em código ao abrir um bairro.
- CEPs de referência:
  - `07190-050`: Parque Cecap;
  - `07192-000`: Vila Barros;
  - `07191-040`: Vila Fátima;
  - `07190-000`: Vila Miriam (outro).
- Migrations novas a partir de `000006`; as antigas não são editadas.
- Ao final, continuam funcionando: `make up`, `make seed`, `make test` e `postman collection run`.

## Review Focus

1. **ViaCEP devolve o bairro com acento ou caixa diferente** (por exemplo "VILA FATIMA") → classifica como satélite. Teste em T1: `TestMatchNeighborhood_IgnoresCaseAndAccents`.
2. **"Vila Barros" de outra cidade** → `other`. Teste em T1: `TestMatchNeighborhood_RequiresSameCity`.
3. **Usuário de outro bairro chamando `POST /listings` direto pela API** → 403 com a mensagem, nunca 500. Teste em T2: `TestListingRoutes_OutsiderCannotPublish403`.
4. **Anúncio `cecap_only` visto por morador satélite** → sem contato, `contact_hidden_reason: "cecap_only"`. Teste em T2: `TestFeed_CecapOnlyHiddenFromSatellite`.
5. **Dono de outro bairro com anúncio antigo** consegue renovar e pausar. Teste em T2: `TestRenew_AllowedForOutsiderOwner`.

---

### Task 1: Bairros e classificação no cadastro

**Files:**
- Create:
  - `backend/internal/database/migrations/000006_neighborhoods.up.sql` / `.down.sql`
  - `backend/internal/domain/neighborhood.go`
  - `backend/internal/service/neighborhood.go`
  - `backend/internal/service/neighborhood_test.go`
  - `backend/internal/repository/neighborhood_repo.go`
  - `backend/internal/service/memstore/neighborhoods.go`
  - `backend/internal/address/viacep.go`
  - `backend/internal/address/viacep_test.go`
- Modify:
  - `backend/internal/domain/user.go`
  - `backend/internal/repository/user_repo.go` + `user_repo_test.go`
  - `backend/internal/service/ports.go`
  - `backend/internal/service/errors.go`
  - `backend/internal/service/auth_service.go` + `auth_service_test.go`
  - `backend/internal/service/memstore/users.go`
  - `backend/internal/config/config.go`

**Interfaces:**
- Produces:
  - `domain.NeighborhoodTier` (`NeighborhoodCore = "core"`, `NeighborhoodSatellite = "satellite"`)
  - `domain.Neighborhood{ID uuid.UUID; Name, City, State string; Tier NeighborhoodTier}` (JSON snake_case)
  - `domain.ResidentTier` (`ResidentCecap = "cecap"`, `ResidentSatellite = "satellite"`, `ResidentOther = "other"`) com `(ResidentTier) CanPublish() bool`
  - `domain.User` ganha `NeighborhoodID *uuid.UUID` (`json:"-"`) e `ResidentTier ResidentTier` (`json:"resident_tier"`, somente leitura, vem do JOIN)
  - `service.NeighborhoodStore` (`List(ctx) ([]domain.Neighborhood, error)`)
  - `service.Address{Neighborhood, City, State string}`
  - `service.AddressLookup` (`Lookup(ctx, cep string) (Address, error)`)
  - `service.ErrCEPNotFound`
  - `service.MatchNeighborhood(all []domain.Neighborhood, name, city, state string) *domain.Neighborhood`
  - `AuthService` ganha os campos exportados `Lookup AddressLookup` e `Neighborhoods NeighborhoodStore`. Nil = sem consulta e sem classificação, para os testes atuais seguirem valendo.
  - `repository.NewNeighborhoodRepo(pool)`
  - `memstore.NewNeighborhoods(n ...domain.Neighborhood) *Neighborhoods`
  - `memstore.CecapNeighborhoods() *Neighborhoods`: os 3 bairros cadastrados
  - `memstore.NewUsersIn(n *Neighborhoods) *Users`: calcula `ResidentTier` como o JOIN
  - `address.NewViaCEP(baseURL string) *address.ViaCEP`, timeout de 3 s
  - `config.Config.ViaCEPURL` (`VIACEP_URL`, padrão `https://viacep.com.br`)

- [ ] **Step 1: Migration `000006_neighborhoods`**
  - Cria o tipo `neighborhood_tier` (`core`, `satellite`).
  - Cria a tabela `neighborhoods` com `id`, `name`, `city`, `state`, `tier` e `created_at`, e `UNIQUE (name, city, state)`.
  - Insere os 3 bairros da seção Global Constraints.
  - Adiciona `users.neighborhood_id` e `listings.neighborhood_id` (UUID nulo, FK).
  - Faz o backfill:
    - usuários: `lower(trim(u.neighborhood)) = lower(n.name) AND lower(u.city) = lower(n.city)`, e o texto exato `'Cecap'` também vale como `Parque Cecap`;
    - anúncios: `listings.neighborhood_id` = o do dono.
  - O `.down` desfaz tudo na ordem inversa.

- [ ] **Step 2: Testes do matcher (devem falhar)**

`backend/internal/service/neighborhood_test.go`:
```go
func TestMatchNeighborhood_IgnoresCaseAndAccents(t *testing.T) {
	all := memstore.CecapNeighborhoods().All()
	n := service.MatchNeighborhood(all, "  VILA FATIMA ", "guarulhos", "sp")
	require.NotNil(t, n)
	assert.Equal(t, domain.NeighborhoodSatellite, n.Tier)
}
func TestMatchNeighborhood_RequiresSameCity(t *testing.T) {
	all := memstore.CecapNeighborhoods().All()
	assert.Nil(t, service.MatchNeighborhood(all, "Vila Barros", "São Paulo", "SP"))
}
func TestMatchNeighborhood_UnknownIsNil(t *testing.T) {
	assert.Nil(t, service.MatchNeighborhood(memstore.CecapNeighborhoods().All(), "Vila Miriam", "Guarulhos", "SP"))
}
```
O helper `(*Neighborhoods).All() []domain.Neighborhood` é só para teste.

- [ ] **Step 3: Implementar o matcher, o domínio, as ports e os memstores**
  - A normalização usa `golang.org/x/text/unicode/norm` (NFD), remove as marcas `unicode.Mn`, aplica `strings.ToLower` e `TrimSpace`.
  - `x/text` já está no `go.sum`; promover a dependência direta com `go mod tidy`.
  - `memstore.Users` guarda o `NeighborhoodID` recebido em `Create` e preenche `ResidentTier` na leitura (`core` → `cecap`, `satellite` → `satellite`, sem bairro → `other`).
  - `NewUsers()` continua existindo, sem bairros (todo usuário é `other`).

- [ ] **Step 4: Testes do cadastro (devem falhar)** em `auth_service_test.go`

O fake de lookup:
```go
type fakeLookup struct{ addr service.Address; err error }
func (f fakeLookup) Lookup(context.Context, string) (service.Address, error) { return f.addr, f.err }
```

Os testes:
- `TestRegister_ClassifiesByLookup`: lookup `{Parque Cecap, Guarulhos, SP}`, formulário com bairro "Errado" → `Me(...).ResidentTier == domain.ResidentCecap`, e o `Neighborhood` gravado é "Parque Cecap".
- `TestRegister_LookupUnavailableUsesForm`: lookup devolve `errors.New("timeout")`, formulário com `Vila Barros/Guarulhos/SP` → `ResidentSatellite`.
- `TestRegister_CEPNotFound`: lookup devolve `service.ErrCEPNotFound` → `*ValidationError` com `Field == "cep"` e `Message == "CEP não encontrado"`.
- `TestRegister_OutsideNeighborhoodIsOther`: lookup `{Vila Miriam, Guarulhos, SP}` → `ResidentOther`, e o cadastro funciona.

- [ ] **Step 5: Implementar no `AuthService.Register`**
  - A consulta ao endereço acontece depois da validação e antes do bcrypt.
  - Com lookup bem-sucedido, `Neighborhood`, `City` e `State` são sobrescritos pelo resultado.
  - Qualquer erro que não seja `ErrCEPNotFound` é logado e o formulário é usado.
  - O `NeighborhoodID` vem de `MatchNeighborhood`. Se `Neighborhoods` for nil, fica nil.

- [ ] **Step 6: `UserRepo`**
  - `Create` grava o `neighborhood_id`.
  - `GetByEmail` e `GetByID` fazem `LEFT JOIN neighborhoods` e calculam o `resident_tier` com `CASE n.tier WHEN 'core' THEN 'cecap' WHEN 'satellite' THEN 'satellite' ELSE 'other' END`.
  - Teste de integração `TestUserRepo_ResidentTierFromNeighborhood`: cria um usuário com o id do bairro `Vila Barros`, buscado no repo → `ResidentSatellite`; sem id → `ResidentOther`.

- [ ] **Step 7: Cliente ViaCEP** (`internal/address/viacep.go`), com testes `httptest`:
  - `TestViaCEP_ReturnsAddress`: 200 com JSON `{"bairro":"Parque Cecap","localidade":"Guarulhos","uf":"SP"}` → `Address` correspondente; a URL chamada é `/ws/07190050/json/` (só dígitos).
  - `TestViaCEP_ErroIsNotFound`: `{"erro": true}` (e também `"erro": "true"`) → `service.ErrCEPNotFound`.
  - `TestViaCEP_ServerErrorIsError`: 500 → erro diferente de `ErrCEPNotFound`.

- [ ] **Step 8: Rodar e commitar**

```bash
cd backend && TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable" go test ./...
```
Expected: PASS.

Commit: `feat: bairros cadastrados e classificação do morador pelo CEP`

---

### Task 2: Publicação por bairro, bairro do anúncio e contato `cecap_only`

**Files:**
- Create: `backend/internal/database/migrations/000007_contact_cecap_only.up.sql` / `.down.sql`
- Modify:
  - `backend/internal/domain/listing.go`
  - `backend/internal/service/listing_service.go` + `listing_service_test.go`
  - `backend/internal/service/errors.go`
  - `backend/internal/handler/respond.go`
  - `backend/internal/repository/listing_repo.go` + `listing_repo_test.go`
  - `backend/internal/service/memstore/listings.go`
  - `backend/internal/router/api_test.go` + `listing_test.go`
  - `backend/cmd/api/main.go`

**Interfaces:**
- Consumes (de T1): `domain.ResidentTier`, `CanPublish()`, `NeighborhoodStore`, `memstore.CecapNeighborhoods()`, `memstore.NewUsersIn`, `User.NeighborhoodID`
- Produces:
  - `domain.ContactCecapOnly = "cecap_only"`; `Valid()` aceita os 3 valores
  - `domain.ContactHiddenReason` (`HiddenLoginRequired = "login_required"`, `HiddenCecapOnly = "cecap_only"`)
  - `domain.Listing` ganha:
    - `NeighborhoodID *uuid.UUID` (`json:"-"`);
    - `NeighborhoodName *string` (`json:"neighborhood_name,omitempty"`);
    - `ContactHiddenReason ContactHiddenReason` (`json:"contact_hidden_reason,omitempty"`).
  - `domain.Listing` perde `OwnerVerificationStatus`. A remoção completa da verificação é em T3; aqui só o campo e o JOIN.
  - `service.ListingDeps` ganha `Neighborhoods NeighborhoodStore`
  - `service.PublishNotAllowedError{Message string}` (`Error()` devolve `Message`); `writeServiceError` o reconhece com `errors.As` e responde 403 `{"error": Message}`

- [ ] **Step 1: Migration `000007_contact_cecap_only`**
  - Contém só `ALTER TYPE contact_visibility ADD VALUE 'cecap_only';`, sozinho no arquivo, para não usar o valor na mesma transação.
  - O `.down` não remove valor de enum. Deixar um comentário explicando.

- [ ] **Step 2: Testes do service (devem falhar)** em `listing_service_test.go`
  - A fixture passa a usar `memstore.CecapNeighborhoods()`, com usuários criados por helper `f.userIn(t, tier)`.
  - Testes:
    - `TestCreate_OutsiderCannotPublish`: dono `other` → `*service.PublishNotAllowedError` com `Message == "Por enquanto, só moradores de Parque Cecap, Vila Barros e Vila Fátima podem anunciar"`.
    - `TestCreate_SatelliteCanPublishAndListingGetsOwnerNeighborhood`: `NeighborhoodName == "Vila Barros"`.
    - `TestCreate_DefaultVisibilityIsCecapOnly`: input sem `ContactVisibility` → `ContactCecapOnly`.
    - `TestFeed_CecapOnlyHiddenFromSatellite`: viewer satélite → contato nil e `ContactHiddenReason == HiddenCecapOnly`.
    - `TestFeed_CecapOnlyHiddenFromAnonymousWithReason`: viewer nil → contato nil e `HiddenCecapOnly`.
    - `TestFeed_CecapOnlyVisibleToCecap`: viewer `cecap` → contato presente e motivo vazio.
    - `TestGet_RegisteredOnlyAnonymousReasonLoginRequired`: viewer nil → `HiddenLoginRequired`.
    - `TestGet_OwnerAlwaysSeesContact`: dono satélite do próprio anúncio `cecap_only` → contato presente.
    - `TestRenew_AllowedForOutsiderOwner`: anúncio antigo de dono `other`, criado direto no store → `Renew` e `SetStatus(paused)` sem erro.

- [ ] **Step 3: Implementar no `ListingService`**
  - `Create`:
    - lê o dono (`Users.GetByID`);
    - recusa se `!ResidentTier.CanPublish()`, montando a mensagem com `Neighborhoods.List` (`core` primeiro, depois os satélites em ordem alfabética, juntados com ", " e " e ");
    - grava `NeighborhoodID` do dono.
  - `normalizeListing`: o padrão vazio passa a ser `ContactCecapOnly`.
  - `Feed`/`Get`: resolvem o tier do viewer uma vez por chamada (`Users.GetByID`; viewer nil → anônimo).
  - `redactContact(l *domain.Listing, viewerID *uuid.UUID, tier domain.ResidentTier)` segue a tabela da spec e preenche `ContactHiddenReason`. O dono nunca é redigido.

- [ ] **Step 4: `ListingRepo` e memstore**
  - `listingSelect` troca `u.verification_status` por `LEFT JOIN neighborhoods n ON n.id = l.neighborhood_id` e `n.name`.
  - `Create` grava `neighborhood_id`.
  - O memstore preenche `NeighborhoodName` pela lista de bairros.
  - Teste de integração `TestListingRepo_NeighborhoodName`.

- [ ] **Step 5: Testes de rota**
  - O `newTestAPI` usa `memstore.CecapNeighborhoods()`. O `AuthService` dos testes recebe um fake de lookup indexado por CEP:
    - `07190050` → Parque Cecap;
    - `07192000` → Vila Barros;
    - `07190000` → Vila Miriam;
    - qualquer outro → `ErrCEPNotFound`.
  - O `validRegisterBody(email)` passa a usar `cep: "07190050"`, então o `signUp` atual cria morador do Cecap.
  - Novo helper `signUpIn(t, email, cep string)` para os outros bairros.
  - Testes:
    - `TestListingRoutes_OutsiderCannotPublish403`: status 403, `error` com a mensagem, sem `field`.
    - `TestListingRoutes_CecapOnlyContact`: anônimo → sem `contact_phone` e `contact_hidden_reason == "cecap_only"`; satélite → mesmo; Cecap → `contact_phone` presente.
    - `TestAuthRoutes_MeHasResidentTier`: o `/me` traz `resident_tier`.

- [ ] **Step 6: `main.go`**
  - Monta `address.NewViaCEP(cfg.ViaCEPURL)` e `repository.NewNeighborhoodRepo(pool)`.
  - Passa os dois ao `AuthService` (campos `Lookup` e `Neighborhoods`) e o repo de bairros ao `ListingDeps`.

- [ ] **Step 7: Rodar e commitar**

Run: o mesmo `go test ./...` de T1. Expected: PASS.

Commit: `feat: só Cecap e satélites publicam; contato só para moradores do Cecap`

---

### Task 3: Remover a verificação por boleto e refazer o seed

**Files:**
- Create: `backend/internal/database/migrations/000008_drop_verification.up.sql` / `.down.sql`
- Delete:
  - `backend/internal/domain/verification.go`
  - `service/verification_service.go` + teste
  - `repository/verification_repo.go` + teste
  - `memstore/verifications.go`
  - `handler/verification_handler.go`
  - `router/verification_test.go`
- Modify:
  - `domain/user.go`: sai `VerificationStatus`
  - `service/ports.go`: sai `UpdateVerificationStatus` de `UserStore`; saem `VerificationApproved`/`VerificationRejected` de `Notifier`
  - `email/email.go` + teste
  - `memstore/notifier.go`, `memstore/users.go`
  - `repository/user_repo.go` + teste
  - `router/router.go`, `router/api_test.go`
  - `cmd/api/main.go`
  - `internal/seed/seed.go` + `seed_test.go`
  - `cmd/seed/main.go`

**Interfaces:**
- Consumes: T1 e T2
- Produces:
  - `seed.Accounts` passa a ser:
    - `admin@cecap.dev` (admin, Cecap);
    - `morador@cecap.dev` (Cecap);
    - `vizinho@cecap.dev` (Vila Barros);
    - `visitante@cecap.dev` (Vila Miriam, outro).
  - `seed.Role` vira texto descritivo da situação, usado só no resumo impresso.
  - `seed.Deps` perde `Verifications` e ganha `Lookup` opcional. O seed registra com `Neighborhood`, `City` e `State` corretos no formulário, então funciona sem rede.

- [ ] **Step 1: Migration `000008_drop_verification`**
  - Remove a tabela `verification_requests`, a coluna `users.verification_status` e os tipos `verification_request_status` e `verification_status`.
  - O `.down` recria a tabela, a coluna (padrão `pending`) e os tipos, como estavam nas migrations 000002, 000004 e 000005.

- [ ] **Step 2: Remover o código listado acima**
  - O `go build ./...` guia o que ainda referencia a verificação.
  - O admin mantém só `POST /admin/listings/:id/remove`.

- [ ] **Step 3: Atualizar `seed_test.go` (deve falhar)**
  - `TestRun_CreatesAccountsWithTheirTiers`:
    - `admin` e `morador` → `ResidentCecap`;
    - `vizinho` → `ResidentSatellite`;
    - `visitante` → `ResidentOther`;
    - `admin.IsAdmin`;
    - todos fazem login com `seed.Password`.
  - `TestRun_CreatesListingsInEveryStateAndVisibility`:
    - 8 anúncios;
    - os 3 valores de `contact_visibility` presentes;
    - um anúncio do `vizinho` com `NeighborhoodName == "Vila Barros"`;
    - um pausado e um expirado do `morador`;
    - feed com 6 ativos cobrindo as 4 categorias;
    - nenhum anúncio do `visitante`.
  - `TestRun_IsIdempotent`: mantém como está (a segunda execução devolve `seed.Report{}`).
  - `TestRun_WithoutStorageStillSeedsAndWarns`: mantém, sem as asserções de verificação.

- [ ] **Step 4: Reescrever `seed.go`**
  - CEPs das contas:
    - Cecap: `07190050`, Avenida Odair Santanelli, Parque Cecap;
    - vizinho: `07192000`, Rua José Gomes Otero, Vila Barros;
    - visitante: `07190000`, Avenida Monteiro Lobato, Vila Miriam.
  - Os 6 anúncios de `pendente@` e `rejeitado@` passam para o `vizinho@` (Roupas de bebê, Procuro bicicleta infantil, Conserto de celulares).
  - Visibilidades:
    - Sofá: `cecap_only`;
    - Bicicleta: `public`;
    - Roupas de bebê: `registered_only`;
    - os demais: `cecap_only`.
  - O resumo impresso lista e-mail e situação.

- [ ] **Step 5: Rodar e commitar**

Run: `go test ./...` (com `TEST_DATABASE_URL`) e `go vet ./...`. Expected: PASS.

Commit: `feat!: remove a verificação por boleto e refaz o seed por bairro`

---

### Task 4: Frontend

**Files:**
- Delete:
  - `frontend/src/api/verifications.ts`
  - `components/VerificationBadge.tsx`
  - `components/admin/VerificationQueue.tsx` + teste
  - `components/DocumentUploader.tsx` + teste (se existirem)
  - `pages/AccountPage.tsx` + teste
- Modify:
  - `api/types.ts`, `api/admin.ts`
  - `components/ListingCard.tsx`, `ContactSection.tsx`, `ListingForm.tsx`, `Layout.tsx`
  - `pages/ListingDetailPage.tsx`, `CreateListingPage.tsx`, `RegisterPage.tsx`, `AdminPage.tsx`
  - `App.tsx`, `test/fixtures.ts`
  - os testes afetados

**Interfaces:**
- Consumes (API de T1–T3):
  - `Me.resident_tier: 'cecap' | 'satellite' | 'other'`
  - `Listing.neighborhood_name?: string`
  - `Listing.contact_hidden_reason?: 'login_required' | 'cecap_only'`
  - `ContactVisibility = 'public' | 'registered_only' | 'cecap_only'`
- Produces: `canPublish(me: Me | null): boolean` em `src/lib/residency.ts`

- [ ] **Step 1: Testes (devem falhar)**
  - `ContactSection.test.tsx`:
    - motivo `login_required` → "Crie uma conta para ver o contato";
    - `cecap_only` logado → "Contato disponível só para moradores do Cecap";
    - `cecap_only` anônimo → "Contato disponível só para moradores do Cecap. Se você mora no Cecap, crie sua conta", com link para `/register`;
    - sem motivo e com telefone → link `tel:`.
  - `ListingCard.test.tsx`: mostra `neighborhood_name` ("Vila Barros"); não existe mais o texto "Verificação em andamento".
  - `ListingForm.test.tsx`: as 3 opções com os labels exatos; o padrão vindo de `CreateListingPage` é `cecap_only`.
  - `Layout.test.tsx`: "+ Anunciar" aparece para `resident_tier` `cecap` e `satellite` e não aparece para `other`; o menu não tem "Minha conta".
  - `CreateListingPage.test.tsx`: usuário `other` vê "Por enquanto, só moradores de Parque Cecap, Vila Barros e Vila Fátima podem anunciar" (mesmo texto da API) e não vê o formulário.
  - `RegisterPage.test.tsx`: não há campo de boleto; o cadastro não chama `/me/verification`.

- [ ] **Step 2: Implementar**
  - O `ContactSection` recebe `hiddenReason?: ContactHiddenReason` e escolhe a mensagem por ele. O caso "sem contato e sem motivo" mantém a mensagem atual de sessão.
  - O rótulo do bairro no card e no detalhe é um texto pequeno com o nome. Sem bairro, nada aparece.
  - Removidos:
    - a rota e o link `/account`;
    - a seção de verificações do `/admin`;
    - o bloco de boleto e o `withRetry` de boleto no cadastro.

- [ ] **Step 3: Rodar e commitar**

Run: `cd frontend && npm test -- --run && npm run build && npm run lint`. Expected: PASS; o lint sem erros novos.

Commit: `feat: frontend mostra bairro, contato por bairro e remove a verificação`

---

### Task 5: Collection do Postman, documentação e validação de ponta a ponta

**Files:**
- Modify:
  - `docs/testing/postman/cecap-marketplace.postman_collection.json`
  - `docs/testing/GUIA-DE-TESTES.md`
  - `README.md`

- [ ] **Step 1: Collection** (editar o JSON com um script descartável, sem commitá-lo)
  - O cadastro do morador passa a usar `cep: 07190-050` e `neighborhood: Parque Cecap`. O do admin, idem.
  - Remover a pasta "3. Verificação" e as requisições de verificação da pasta "4. Admin". Ficam o 403 para morador, o login do admin e a remoção de anúncio.
  - Nova pasta "3. Bairros":
    1. cadastrar um visitante com CEP `07190-000` e `/me` com `resident_tier == "other"`;
    2. o visitante tenta `POST /listings` → 403 com a mensagem de recusa;
    3. cadastrar um vizinho com CEP `07192-000` → `satellite` e consegue publicar;
    4. anúncio `cecap_only` do morador visto por anônimo, visitante e vizinho → sem `contact_phone`, `contact_hidden_reason == "cecap_only"`, e visto pelo morador → com contato;
    5. o anúncio do vizinho mostra `neighborhood_name == "Vila Barros"`.
  - Atualizar as asserções que usavam `owner_verification_status`.

- [ ] **Step 2: Guia e README**
  - Contas e situações do seed, a tabela de "quem pode o quê" da spec e o roteiro de teste por bairro.
  - Tirar menções a boleto, "Minha conta" e verificação.

- [ ] **Step 3: Validação de ponta a ponta** (projeto isolado, sem tocar nos dados locais)

```bash
export COMPOSE_PROJECT_NAME=cecap-validacao WEB_PORT=15173 API_PORT=18080 POSTGRES_PORT=15432 MINIO_API_PORT=19000 MINIO_CONSOLE_PORT=19001 MAILPIT_SMTP_PORT=11025 MAILPIT_UI_PORT=18025
make up
cd docs/testing/postman && postman collection run cecap-marketplace.postman_collection.json --working-dir . --env-var "baseUrl=http://localhost:18080"
cd ../../.. && make seed && make reset
```
Expected:
- o `make up` termina imprimindo as 4 contas;
- a collection roda com 0 falhas;
- o `make seed` cria 0 registros;
- o `make reset` remove os volumes de `cecap-validacao`.

Também conferir que a migração não quebra um banco antigo: subir o projeto isolado pela branch `feat/setup-um-comando`, rodar `make up` e, sem reset, trocar para esta branch e rodar `make up` de novo. As contas antigas do seed `morador@` e `admin@` (bairro "Cecap") devem continuar publicando.

- [ ] **Step 4: Commit**

`docs: guia, README e collection do Postman com as regras de bairro`
