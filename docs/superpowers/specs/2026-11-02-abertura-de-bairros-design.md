# Opening to any neighborhood — Design

**Date:** 2026-11-02
**Status:** approved
**Replaces:** `2026-10-30-bairros-cecap-design.md` (Cecap/satellite/other classification, restricted publishing and `cecap_only` contact; that spec is not included in this copy). What that spec decided and is not contradicted here still holds, for example: the neighborhood comes from the CEP through ViaCEP, and the listing keeps the neighborhood of whoever published it. Story and PR numbers refer to the original private repository.

---

## Intent

The MVP was born as "the Cecap marketplace", opened little by little to the neighboring neighborhoods. That barrier ends: **anyone, from any neighborhood, uses the app in full**. Cecap becomes a neighborhood like the others.

The spirit of trade between neighbors stays, but as a **starting point, not a restriction**. The feed starts from the neighborhood of whoever is looking, fills in with the neighborhoods that border it and lets you see everything with one tap.

## Goals

1. Anyone with a complete sign-up can post, whatever the neighborhood.
2. Every user has a neighborhood, identified by the CEP (the Brazilian postal code). New neighborhoods are created automatically at sign-up.
3. The feed has three scopes: **Meu bairro** (my neighborhood, the default), **Bairros vizinhos** (neighboring neighborhoods) and **Todos** (everyone).
4. When "Meu bairro" has few listings, the feed fills in with listings from the neighboring neighborhoods.
5. The poster chooses who sees the contact: **Só do meu bairro** (my neighborhood only) or **Todos** (everyone with an account).
6. The app knows how to store and use borders between neighborhoods. Filling in those borders is left for later.

## Non-goals (for now)

1. Discovering borders automatically. The owner will write a script in the future that crosses CEPs and generates the pairs. This spec only guarantees the place where those pairs live and that the feed uses them.
2. Changing the name or the visual identity. "Cecap Marketplace", title, manifest, header and sender email stay as they are.
3. Editing the profile or changing neighborhood after sign-up. That stays on the Roadmap ("Editar perfil e corrigir o bairro").
4. An admin panel for neighborhoods or borders. For now, that is done through a migration, the seed or a script.
5. Seeing the listings of a neighborhood chosen on a map or by name. The scopes are always relative to the neighborhood of whoever is signed in.

## Anti-goals (it would be a failure even if it works)

1. Any place remaining where living in Cecap gives more rights than living in another neighborhood.
2. A contact that is restricted today becoming visible to anyone with an account without the owner choosing (the change of audience of the `cecap_only` ones in the migration is accepted; see rule 4.7).
3. Having to change code to register borders once the owner's script exists.
4. The sign-up becoming more bureaucratic than today.
5. An empty and mute feed: if there is nothing to show in the chosen scope, the app says so and offers to widen it.

## Rules

### 1. Neighborhoods

1. Each person's neighborhood comes from the CEP, through ViaCEP, as today. The neighborhood text sent by the browser never decides anything.
2. If the neighborhood returned by ViaCEP (name + city + UF, with the same normalization as today) already exists, the user is linked to it. If it does not exist, **the neighborhood is created** on the spot.
3. **A CEP with no neighborhood** (towns with a single CEP): the **whole city becomes the person's neighborhood**. That neighborhood is marked as "whole city" and shows as "Cunha (cidade toda)", for example. For all the rules below, it is a neighborhood like the others.
4. ViaCEP being down keeps refusing the sign-up (503). A nonexistent CEP stays a 400 on the `cep` field.
5. The `core`/`satellite` status and the `ResidentTier` (`cecap`/`satellite`/`other`) **cease to exist**. The only question about a user becomes "what is their neighborhood".
6. **Different spellings of the same neighborhood** (for example "Jd. Cecap" and "Parque Cecap") become separate neighborhoods. This is an accepted risk: in the new sign-up, the name comes from ViaCEP, which uses the Correios (Brazilian postal service) base and writes each neighborhood one way only. The variants come from old data typed by hand. There is no alias table now. Merging duplicates is left for the owner's future script.
7. The rule of item 1.3 applies to any CEP with no neighborhood, including in a big city (a large-user CEP, for example). This case is rare in a residential CEP and is accepted.

### 2. Borders (neighbors)

1. Two neighborhoods are neighbors when they **share a border**. The relation holds in both directions and is not transitive: my neighbor's neighbor is only my neighbor if it also touches my neighborhood.
2. The borders are data, stored as pairs of neighborhoods. Each pair is stored once, and the query treats A–B and B–A as the same thing.
3. The app is born with the known borders: Parque Cecap–Vila Barros and Parque Cecap–Vila Fátima (Guarulhos/SP).
4. A neighborhood with no registered borders is normal (it will be the case for most for a while). For it, "Bairros vizinhos" shows the same as "Meu bairro".
5. A "whole city" neighborhood can have borders with other neighborhoods, like any neighborhood.

### 3. Feed

1. Three scopes:
   1. **Meu bairro**: listings from the neighborhood of whoever is signed in.
   2. **Bairros vizinhos**: listings from their neighborhood and from the neighborhoods that border it.
   3. **Todos**: all active listings, as it is today.
2. Signed in, the feed opens on **Meu bairro**. Signed out, the app does not know the neighborhood: the feed opens on **Todos** and the scope selector does not appear.
3. The person's choice is remembered on the device. If they switched to "Todos", on the next visit it stays on "Todos".
4. **Automatic fill-in:** on "Meu bairro", if the neighborhood has fewer than **N** active listings (already considering the chosen category), the feed also shows those of the neighboring neighborhoods.
   1. The neighborhood's own come first. The neighbors' come after, and the card already shows each listing's neighborhood.
   2. The app warns that it filled in, with something like "Poucos anúncios em Vila Barros. Mostrando também bairros vizinhos." (Few listings in Vila Barros. Also showing neighboring neighborhoods.)
   3. N is a system setting (an environment variable), with an initial value of **8**, which is two rows of the grid on desktop.
   4. The fill-in only happens on "Meu bairro". "Bairros vizinhos" and "Todos" fill in nothing.
5. If the feed is still empty, the empty state offers to widen the scope ("Ver bairros vizinhos" or "Ver todos").
6. The category filter and pagination ("Carregar mais", load more) keep working together with the scope.
7. Order within each group: newest first, as today.

### 4. Contact visibility

1. Two options on the listing form:
   1. **Só do meu bairro** (the default): the contact appears to signed-in users, with a confirmed email, whose neighborhood is the **listing's neighborhood**.
   2. **Todos**: the contact appears to any signed-in user with a confirmed email.
2. Without an account, nobody sees the contact. The invitation to sign in or create an account appears.
3. Neighbors do not enter the contact rule. It is the same neighborhood, or everyone with an account.
4. The listing owner always sees their own contact.
5. The listing's neighborhood is that of whoever published it, at publishing time, as today.
6. The rule stays in the backend (`redactContact`), which returns the already-filtered contact and the reason for hiding it. The reasons become:
   1. needs to sign in (visitor);
   2. needs to confirm the email (signed in without confirmation, when confirming would solve it);
   3. only for residents of the listing's neighborhood. The message cites the neighborhood: "Contato disponível só para moradores de Vila Barros" (contact available only to residents of Vila Barros).
7. Migration of the existing listings:
   1. `cecap_only` becomes "Só do meu bairro".
   2. `registered_only` becomes "Todos".
   3. `public` becomes "Todos". Those become more closed than today, because they now require signing in, and that is accepted.
   4. No contact becomes visible to anyone with an account without the owner choosing. But the audience of a `cecap_only` changes when the listing is not from Parque Cecap: a Vila Barros listing that today only Cecap residents see becomes visible only to Vila Barros residents. The same goes for old listings with no neighborhood, which receive the owner's neighborhood. The product owner accepted this change, with no notice to the poster.

### 5. Who can post

1. To post (create, renew, reactivate and upload photos), the person needs a **complete sign-up**:
   1. name;
   2. confirmed email;
   3. phone or WhatsApp, at least one;
   4. an identified neighborhood (always true after item 1.3 of the neighborhood rules).
2. The address complement is optional and does not count toward "complete".
3. Pausing, marking as sold and deleting stay allowed always, as today.
4. The refusal says what is missing, with the first pending item: "Confirme seu e-mail para anunciar" (confirm your email to post), "Informe um telefone ou WhatsApp para anunciar" etc. The API applies the rule and `/me` returns the refusal, as today with `publish_refusal`. The app only shows it.
5. **In practice:** the sign-up already requires name, email, phone and CEP. So, for someone who signs up through the app, the only item that can be missing is the confirmed email. The full rule exists for old accounts or ones created by other means, and for when profile editing exists.

### 6. Sign-up

1. Condominium, block and apartment leave the form and the API. The complement (which already exists and is optional) covers that use.
2. The `condominiums` table and the `GET /condominiums` route go away. The user's old columns are removed by a new migration.
3. The rest of the sign-up stays as it is.

### 7. Texts

1. The texts that state the old restriction go away or change:
   1. "Por enquanto, só moradores de … podem anunciar" (for now, only residents of … can post) (disappears: there is no longer a refusal by neighborhood);
   2. "Contato disponível só para moradores do Cecap" (becomes the message with the listing's neighborhood);
   3. the option "Só moradores do Cecap" on the form;
   4. the Home subtitle "Produtos, serviços e desapegos do Cecap e dos bairros vizinhos" (becomes something with no neighborhood name, like "Produtos, serviços e desapegos perto de você").
2. The "Cecap Marketplace" brand stays.

## Existing data

1. Users with no linked neighborhood (today's `other` ones) get a neighborhood: the migration creates the missing neighborhoods from the neighborhood, city and UF already stored on the user (which came from ViaCEP at sign-up). A user with no stored neighborhood receives the "whole city" neighborhood of their city.
2. Listings with no neighborhood receive the owner's neighborhood, as was done in the earlier migration.
3. Contact visibility: according to item 4.7 of the rules.
4. The neighborhoods' status column (`tier`) and the `neighborhood_tier` type go away.

## Seed, documentation and tests

1. **Seed:** accounts in at least three neighborhoods, two of them neighbors (Parque Cecap and Vila Barros) and one non-neighbor (Vila Miriam), plus a single-CEP city account. Listings in both visibilities. A neighborhood with fewer than N listings, so the automatic fill-in shows up.
2. **Test guide and Postman:** they cover the three feed scopes, the fill-in, the contact rule (same neighborhood sees, another neighborhood does not, visitor does not) and publishing allowed for any neighborhood.
3. **`AGENTS.md`:** the "Domain rules" section and the project description are rewritten for the new model. No mention of `cecap`/`satellite`/`other` remains as a rule.
4. **Flow skills** (`nova-historia`, `implementar-historia`): review examples that cite the old rule.
5. The spec `2026-10-30-bairros-cecap-design.md` gains at the top a notice that it was replaced by this one.

## Constraints

1. Follow the current architecture: ports in `internal/service/ports.go`, memstores in the service tests, rules in the services and thin handlers, JSON in `snake_case`, errors `{"error","field"}`.
2. New migrations numbered from `000011`. Never edit the applied ones. Removing enum values in Postgres requires swapping the type (there is no `DROP VALUE`).
3. Invalid input never results in a 500.
4. `make up`, `make seed`, `make test` and the Postman collection keep working at the end.
5. No new Go or npm dependencies without asking.

## Order relative to the Roadmap

1. Story #20 (Home with a new look, PR #25) finishes first, as it is, with no new texts that cite "Cecap and neighboring neighborhoods".
2. This spec becomes one or more stories, which enter the Roadmap right after #20 and before #16.

## Decisions made by the product owner

1. The app opens to any neighborhood. Cecap stops being a rule.
2. A feed with "Meu bairro" (default), "Bairros vizinhos" and "Todos".
3. A neighbor is one that shares a border. The borders will come from a future script by the owner and are not a priority now.
4. Below N listings in the neighborhood, the feed fills in with the neighbors.
5. Contact "Só do meu bairro" or "Todos". "Todos" means everyone with an account, and without an account nobody sees it.
6. A complete sign-up: name, confirmed email, phone or WhatsApp and a CEP with a neighborhood. Complement optional.
7. A CEP with no neighborhood: the whole city becomes the neighborhood.
8. The name and identity stay for now.
9. Order: #20 first, then this one.
10. In the migration, `cecap_only` becomes "Só do meu bairro" even when that swaps the contact's audience (rule 4.7.4).

## Decisions made by me (not by the product owner)

1. Initial N = 8, configurable through an environment variable.
2. Signed out, the feed opens on "Todos" and the scope selector does not appear.
3. The scope choice is stored on the device (the browser), not in the account.
4. The automatic fill-in considers the chosen category and warns on screen that it filled in.
5. "Só do meu bairro" is the default for new listings. (Later reversed: the default became "Todos"; see `docs/regras/anuncios.md`.)
6. Condominium, block and apartment leave the sign-up and the database.
7. Initial borders: Parque Cecap–Vila Barros and Parque Cecap–Vila Fátima.
8. The hidden-contact message cites the name of the listing's neighborhood.
9. Different spellings of the same neighborhood become separate neighborhoods, with no alias table (rule 1.6).
10. A CEP with no neighborhood in a big city also becomes "whole city" (rule 1.7).

## Left to whoever builds it

1. Names of tables, columns and enum values. Suggestions: `neighborhoods.kind` (`bairro` | `cidade`), `neighborhood_borders (a_id, b_id)` with `a_id < b_id`, visibility `neighborhood_only` | `registered`.
2. The format of the scope parameter in the API (for example `GET /listings?scope=bairro|vizinhos|todos`) and how the feed reports that it filled in with neighbors.
3. How pagination works with the automatic fill-in, as long as the neighborhood's own come first and no listing repeats between pages.
4. The look of the scope selector and of the fill-in notice, following the look of #20.
5. How to divide into stories and subtasks.
