# My account and the admin panel — Design

**Date:** 2026-11-03
**Status:** approved
**Relation to other specs:** complements `2026-11-02-abertura-de-bairros-design.md`, which remains in force. It revokes two of its non-goals: "editing the profile or changing neighborhood" (3) and "an admin panel for neighborhoods or borders" (4). It replaces the "Editar perfil e corrigir o bairro" item of the Roadmap. Story numbers refer to the original private repository.

---

## Intent

Today the user has no account screen. They can only manage their own listings, and only by pausing, selling, renewing or deleting. The admin has a single action: removing an active listing, with a reason. Everything else is done through SQL: promoting someone to admin, fixing a neighborhood, registering a border and knowing how many people use the app.

Before the app goes live, both ends need control of their own:

- **The user** takes care of their own data and listings without having to ask anyone, including leaving the app for good.
- **The admin** moderates the app through the app itself: sees everything that was published, receives reports, suspends those who abuse and keeps the neighborhoods in order. Everything they do is recorded.

## Goals

1. A **Minha conta** (my account) page where the user sees and edits the profile, changes the CEP (and with it the neighborhood), changes the email and the password and deletes the account.
2. The owner of a listing can **edit it** (text, price, contact and photos) without deleting and creating it again.
3. Any user with a confirmed email can **report** a listing.
4. An **admin panel** with an overview, listings in any status, users, reports, neighborhoods and the action history.
5. The admin can **suspend** and reactivate accounts and **promote** or demote admins, without SQL.
6. **Every admin action is recorded**: who did it, when, on what and why.

## Non-goals (for now)

1. Intermediate roles (moderator, support). Only user and admin exist.
2. Signing in as another user ("impersonating").
3. Notification preferences and marketing emails.
4. Exporting one's own data (LGPD, portability). It stays in the "LGPD" item of the Roadmap. Deleting the account enters here.
5. Chat or messages between admin and user. The admin's contact with the user is always by email.
6. Automatically hiding listings by number of reports.
7. Reordering photos.
8. A metrics panel with charts and time series. The overview shows only current numbers.

## Anti-goals (it would be a failure even if it works)

1. The admin coming to see someone's phone or WhatsApp outside the contact visibility rule.
2. Changing CEP becoming an easy way to see "Só do meu bairro" contacts of other neighborhoods.
3. An admin action that leaves no trace.
4. A demoted admin or a suspended user continuing to act until the token expires.
5. Ending up with no admin in the system.
6. Whoever reported being identified by the listing owner.
7. A typo when changing the email locking the person out of their own account.

## Rules: the user

### 1. My account (`/account`)

1. The page shows name, email (and whether it is confirmed), phone, WhatsApp, CEP, address, neighborhood (with "(cidade toda)" when it applies) and the sign-up date.
2. It also shows whether the person **can post**. When they cannot, it shows what is missing, with the same text as `publish_refusal` and a shortcut to resolve it (for example, "Reenviar confirmação", resend confirmation).
3. The menu gains "Minha conta", next to "Meus anúncios" (my listings).

### 2. Editing the profile

1. Directly editable fields: **name**, **phone**, **WhatsApp** and **complement**.
2. The same validations as sign-up. Name is mandatory and at least one of phone and WhatsApp remains mandatory.
3. Street and number are **not** edited loose: they come from the CEP, as at sign-up. To change the address, the person changes the CEP (item 3).
4. Changing phone or WhatsApp does **not** alter the listings already published. Each listing's contact is edited in the listing itself (item 6).

### 3. Changing the CEP (and the neighborhood)

1. The change goes through the same path as sign-up: a ViaCEP lookup, creating the neighborhood if it does not exist and "whole city" for a CEP with no neighborhood. The same refusals: nonexistent CEP → 400 (`cep`), ViaCEP down → 503.
2. To change **neighborhood**, the person must confirm the current password.
3. **Minimum interval:** one neighborhood change every **30 days**. Before that, the refusal says from when the change is allowed. Changing to another CEP in the **same** neighborhood does not count and has no limit. The admin can correct someone's neighborhood at any time (rule 12.3.3).
4. **The listings can go along.** When the person has listings and the neighborhood changes, the screen asks, with no pre-checked option:
   1. **"Levar meus N anúncios para Parque Cecap"** (take my N listings to Parque Cecap): all their listings, in any status, move to the new neighborhood;
   2. **"Deixar meus anúncios em Vila Barros"** (leave my listings in Vila Barros): they stay in the old neighborhood.

   The screen warns that taking the listings along **changes who sees them**. They start to appear in "Meu bairro" and "Bairros vizinhos" of the new neighborhood and leave those of the old one. On "Só do meu bairro" listings, the contact starts to be seen by residents of the new neighborhood and stops being seen by those of the old one.
5. Someone who left the listings in the old neighborhood can take **each one** later, when editing it (rule 6.6). Renewing and reactivating, on their own, do not change the listing's neighborhood.
6. The scoped feed and the contact rule start to use the new neighborhood in the very next request, because both already read the neighborhood from the database.

### 4. Changing the email

1. The person gives the new email and the current password.
2. The new email stays **pending**. A confirmation link (24 h, single use, only the hash stored, like the other links) goes to the new address, and a notice with no link goes to the old address.
3. While the new email is not confirmed, **nothing changes**: login, confirmation and emails stay on the old address.
4. On confirming, the new email takes effect and is already confirmed. A new email that already belongs to another account is refused (409 `email`), both when requesting the change and when confirming.
5. A new change request invalidates the previous pending one.

### 5. Changing the password (signed in)

1. The person gives the current and the new password, with the same length rules as the reset.
2. The change ends the **other** sessions, through the same `password_changed_at` mechanism that the reset already uses. The current session receives new tokens and continues.

### 6. Editing a listing

1. The owner edits title, description, price, category, contact phone and WhatsApp and the contact visibility. The validations are those of creation, like a mandatory price in `sale` and hidden in `giveaway`.
2. The owner can also **remove a specific photo**. Adding photos stays as today, up to 6.
3. Editing follows the same rule as publishing: it requires a complete sign-up (403 with `publish_refusal`). Removing a photo does not, like pausing or deleting.
4. Editing does **not** change the status nor the expiry date.
5. A sold or expired listing can also be edited, for example before reactivating.
6. **Changing the listing's neighborhood:** when the listing's neighborhood differs from the owner's current neighborhood, the edit shows the option "Mover para meu bairro atual (Parque Cecap)" (move to my current neighborhood), with the same audience-change warning as rule 3.4. The only possible destination is the owner's current neighborhood. The neighborhood never comes chosen by the browser: the API only receives the request "move to my neighborhood" and reads the neighborhood from the database.

### 7. Deleting the account

1. The person confirms with the current password and types "APAGAR" (or something equivalent) to avoid an accidental click.
2. What is deleted: the user, all their listings (with the photos in storage), the pending links and the reports they made.
3. The admin history **stays**, but without the link to the person: the record keeps a snapshot of what was necessary (listing title and reason) and the link to the user becomes null.
4. A last email confirms that the account was deleted.
5. A suspended account can also be deleted. After that, the same email can create a new account. This risk is accepted (decision 12 below).
6. If it is the **last admin**, the deletion is refused (rule 13.2).

### 8. Reporting a listing

1. Who can: a signed-in user, with a confirmed email, who is not the listing's owner.
2. Fixed reasons: **Golpe ou fraude** (scam or fraud), **Item proibido** (prohibited item), **Conteúdo ofensivo** (offensive content), **Repetido ou spam** (repeated or spam), **Outro** (other). An optional text of up to 500 characters; for "Outro", the text is mandatory.
3. One **open** report per person per listing. Repeating returns a friendly message, with no duplicate.
4. Whoever reported receives "Obrigado, vamos analisar" (thanks, we will review) and receives nothing more afterward.
5. The listing's owner is **not told** that they were reported. They only find out if the admin acts (removal, with an email, as today).
6. The report does not hide the listing. Only the admin decides.

## Rules: the admin

### 9. Who is an admin

1. Being an admin is the user's `is_admin` field. The admin still has a neighborhood and uses the app like anyone.
2. **The admin permission is read from the database on every request to `/admin`**, not only from the token, as is already done with email confirmation. Demoting someone applies at once (anti-goal 4).
3. The first admin is still created by the seed or by SQL. The following ones, through the panel.

### 10. Panel (`/admin`)

Tabs: **Visão geral** (overview), **Denúncias** (reports), **Anúncios** (listings), **Usuários** (users), **Bairros** (neighborhoods) and **Histórico** (history). The "Admin" menu item shows how many reports are open.

### 11. Overview

Only current numbers: users (total, with a confirmed email, suspended), listings by status, open reports, neighborhoods with at least one active listing, and new sign-ups and listings in the last 7 days.

### 12. Users

1. A list with search by name or email and filters by neighborhood and situation (active, email not confirmed, suspended, admin).
2. The admin sees: name, email, whether it is confirmed, neighborhood, CEP, sign-up date, number of listings by status, reports made and received and earlier suspensions. **They do not see phone nor WhatsApp** (anti-goal 1).
3. Actions:
   1. **Suspend**, with a mandatory reason. The person receives an email with the reason.
   2. **Reactivate.** The person receives an email.
   3. **Correct the neighborhood**, by giving a CEP. It goes through the same path as item 3, without the 30-day interval and without the password. The listings do **not** change neighborhood in this correction: the owner decides, later, by rule 6.6.
   4. **Resend the email confirmation.**
   5. **Promote to admin** and **demote** (rule 13).
4. The admin does **not** edit anyone's name, email, phone or password, and does **not** delete accounts. Deleting is the user's own right. Against abuse, the admin suspends.

### 13. Suspension and promotion

1. A **suspended** account:
   1. cannot sign in (login refused with its own message, revealing no more than "Conta suspensa. Fale com o suporte pelo e-mail X" (account suspended; talk to support at email X));
   2. does not renew the token, and the access token that already exists is refused on the next request (anti-goal 4);
   3. has **all listings hidden**: they disappear from the feed and the detail returns 404. They are not deleted nor change status;
   4. when reactivated, the listings come back as they were. The expiry job keeps running during the suspension.
2. **There is always at least one admin.** Demoting or deleting the last one is refused.
3. An admin does not suspend nor demote themselves. To suspend another admin, they must first be demoted.

### 14. Listings

1. A route of the admin's own, **not** the public feed. It shows listings in **any status**, with search by title and filters by status, category, neighborhood and owner.
2. The admin sees the whole listing, including the owner (name and email). The contact phone and WhatsApp follow the visibility rule, as for anyone (anti-goal 1).
3. Action: **remove**, with a mandatory reason and an email to the owner (today's behavior), now with a record in the history. The removal resolves the open reports of that listing.
4. The admin does **not edit** other people's listings.

### 15. Reports

1. The queue shows the **open reports grouped by listing**, with the count and the reasons. The listings with the most reports come first and, on a tie, those with the oldest report.
2. For each listing, the admin:
   1. **removes the listing** (rule 14.3), which resolves all its reports as "procedente" (upheld);
   2. or **archives** the reports as "improcedente" (dismissed), with an optional note;
   3. and can open the owner in the Users tab to suspend.
3. The admin sees who reported, to identify those who report too much or in bad faith.
4. Resolved reports stay searchable, with a filter.

### 16. Neighborhoods and borders

1. A list of neighborhoods with name, city, UF, type ("cidade toda"), number of users, of active listings and of borders.
2. **Borders:** the admin adds and removes pairs, under today's rules (a pair stored once, in both directions, with no transitivity, with no pair of a neighborhood with itself).
3. **Merging duplicate neighborhoods** (for example "Jd. Cecap" with "Parque Cecap"): the admin chooses the one that stays and the one that goes. Users and listings of the one that goes move to the one that stays, the borders of the one that goes are added to those of the one that stays (discarding repeated pairs and the pair between the two) and the one that goes is deleted. All in a single transaction, and the admin confirms seeing the numbers beforehand.
4. The admin does **not** create neighborhoods by hand nor rename neighborhoods. Neighborhoods are born from the CEP.
5. This section changes the `AGENTS.md` rule that says borders are "never by the app". The rule becomes: borders are data, written by a migration, a script or the admin panel, **never** deduced by code. The owner's future script remains possible, because it writes to the same table.

### 17. History

1. Every admin action generates a record that cannot be deleted: who did it, when, the action, the target (user, listing, neighborhood or report), the reason or note and a minimal snapshot of the target (listing title, neighborhood name), to stay readable after the target is gone.
2. Recorded actions: remove listing, archive report, suspend, reactivate, correct neighborhood, resend confirmation, promote, demote, add or remove a border and merge neighborhoods.
3. A tab with filters by admin, action and period.
4. The user's own actions (editing the profile, changing the CEP) do **not** enter this history.

## Power of control, in summary

| | User (over themselves) | Admin (over others) |
|---|---|---|
| See data | All their own | Name, email, neighborhood, CEP, dates, counts. **Never** the phone or WhatsApp outside the contact rule |
| Edit profile | Name, phone, WhatsApp, complement | No |
| Neighborhood | Changes by CEP, with password, once every 30 days, and chooses whether the listings go along | Corrects by CEP, with no limit, with a record; does not move listings |
| Email and password | Changes both, with the current password | Only resends the confirmation |
| Listings | Creates, edits, removes photos, pauses, sells, renews, deletes | Sees in any status. Only removes, with a reason and an email to the owner |
| Account | Deletes their own | Suspends and reactivates. Does not delete |
| Reports | Reports other people's listings | Judges: removes or archives |
| Roles | — | Promotes and demotes admins. Never ends up with none |
| Neighborhoods | — | Borders and merging duplicates |
| Trail | — | Everything goes to the history |

## Existing data

1. No user starts suspended. No report exists.
2. The history starts empty. Earlier removals are not reconstructed.
3. Removal by the admin keeps deleting the listing for good. The history keeps the snapshot.

## Seed, documentation and tests

1. **Seed:** a second admin, a suspended user (with a listing, which must not appear in the feed), open reports (a listing with more than one) and a pair of neighborhoods with a duplicate spelling to test the merge.
2. **Test guide and Postman:** they cover each action in this document, the refusals (last admin, the 30-day interval, email already in use, a repeated report, reporting one's own listing, editing without a complete sign-up) and the immediate loss of access of the suspended account and the demoted admin.
3. **`AGENTS.md`:** update the borders rule (16.5) and the one saying the listing keeps the neighborhood of publishing, which now holds "until the owner moves it to their current neighborhood" (rules 3.4 and 6.6), describe the suspension and the admin check in the database in the "Domain rules" and point to this spec as the current one, together with the opening one.

## Constraints

1. The usual architecture: ports in `internal/service/ports.go`, memstores in the service tests, rules in the services, thin handlers, JSON in `snake_case`, errors `{"error","field"}`.
2. New migrations, numbered from `000016`. Never edit the applied ones.
3. Invalid input never results in a 500.
4. No new Go or npm dependencies without asking.
5. The admin routes live under `/admin`, behind `RequireAdmin`, which now queries the database.
6. `make up`, `make seed`, `make test` and the Postman collection keep working at the end.

## Stories and order

This spec became eight stories. The implementation order lives in the Roadmap (#5), together with the stories that do not come from this spec; this list does not repeat it.

- #46 My account: see and edit the profile and change the password (rules 1, 2 and 5).
- #47 Edit a listing and remove a photo (rules 6.1 to 6.5).
- #48 Change CEP, neighborhood and email, move a listing and the neighborhood correction by the admin (rules 3, 4, 6.6 and 12.3.3). Left for after launch.
- #49 Admin, the base: the admin check in the database, history, listings in any status and the overview (rules 9, 10, 11, 14 and 17).
- #50 Admin, users: list, suspension and promotion (rules 12 and 13, except 12.3.3).
- #51 Reports: the button on the listing and the queue in the admin (rules 8 and 15).
- #52 Delete the account (rule 7). Depends on #49, because it needs to unlink the history.
- #53 Admin, neighborhoods: borders and merging (rule 16). Left for after launch.

Security (#49, #50, #51) and account deletion (#52) come before "going live"; the CEP change (#48) and the neighborhoods (#53), after.

## Decisions made by the product owner

1. When changing neighborhood, the person can take the listings to the new neighborhood, without having to create others, knowing that this changes who sees them (rules 3.4 and 6.6).
2. The rest of this spec was approved as written.

## Decisions made by me (the owner asked me to write without questions and then approved)

1. Two ends in one spec, delivered in 8 stories.
2. A neighborhood change with a password and a 30-day interval, to make it harder to "visit" another neighborhood just to see contacts. The CEP is still not verified, so it is a brake, not a barrier.
3. The choice of taking the listings along does not come pre-checked, applies to all listings at once on the change and later can be done listing by listing. The admin's neighborhood correction does not move listings.
4. An email change with the new address pending until confirmed, and a notice to the old one.
5. Changing the password while signed in ends the other sessions.
6. Editing a listing requires a complete sign-up. Removing a photo does not.
7. The admin does not see phone nor WhatsApp, does not edit profiles, does not edit listings and does not delete accounts.
8. Suspension hides the listings without deleting them and blocks access on the next request.
9. The admin permission is read from the database on every request to `/admin`.
10. Always at least one admin. Nobody suspends or demotes themselves.
11. A report hides nothing by itself. The listing's owner is not told of the report, and whoever reported is not told of the result.
12. A suspended account can be deleted, and the email can come back. An accepted risk: keeping deleted emails goes against the goal of deleting.
13. An immutable admin action history, with a minimal snapshot of the target.
14. Borders and merging neighborhoods through the panel, which revokes non-goal 4 of the opening spec and changes an `AGENTS.md` rule.
15. An overview with only current numbers, with no charts.

## Left to whoever builds it

1. Names of tables, columns and routes. Suggestions: `users.suspended_at` and `users.suspension_reason`, `users.pending_email`, `users.neighborhood_changed_at`, a link of type `email_change`, `listing_reports`, `admin_actions`, routes `PATCH /me`, `POST /me/password`, `POST /me/email`, `POST /me/cep`, `DELETE /me`, `PATCH /listings/:id`, `DELETE /listings/:id/photos/:n`, `POST /listings/:id/reports` and `/admin/...`.
2. Where the suspension check lives (in the auth middleware, with one query per authenticated request, or another way), as long as anti-goal 4 holds.
3. How to hide the listings of suspended accounts in the feed and the detail (a JOIN, a filter or another way).
4. The address for "talk to support" in the suspended-account message (an environment variable, for example).
5. The look of the screens, following that of story #20.
6. How to divide each story into subtasks.
