# Security incident plan for personal data

Cecap Marketplace · LGPD compliance work · last reviewed: 2026-11-16 · one page

Basis: ANPD Resolution CD/ANPD no. 15/2024 (incident reporting), art. 48 of the LGPD (**to be confirmed** against the official text). If the regulation changes, the current text and ANPD guidance prevail. (The ANPD is Brazil's data protection authority; the LGPD is Brazil's general data protection law.) The preliminary report notes that the doubled deadline for small-scale agents (Res. no. 2/2022) **must be checked**: this plan uses the shorter deadline, three business days, without doubling it.

## Who assesses

The controller, who is also the data protection officer (contact: `SUPPORT_EMAIL`). They decide, together with whoever operates the infrastructure, whether there is an incident and whether there is a relevant risk or harm. A record of each incident (date, what happened, decision and reason) is kept, even when the conclusion is "do not report". The record holds sensitive data: it stays **outside the repository** (not in an issue, PR or commit), with the controller, who keeps it in a restricted-access place.

## What an incident is

Unauthorized access, loss, leak, alteration or destruction of personal data. Examples in this app: an exposed database or photo bucket; a leaked API secret (`JWT_SECRET`, AWS keys, SMTP password); a taken-over admin account; a phone number or WhatsApp shown to someone who could not see it (a `redactContact` failure); a lost or exposed backup; emails sent to the wrong person.

## How to decide whether there is a relevant risk or harm

Ask, in writing, and report if any answer is "yes" (when in doubt, report):

1. Were phone numbers, WhatsApp, addresses (CEP, street, number), emails or names exposed to people who should not see them?
2. Were passwords or password hashes, tokens, or still-valid one-time links exposed?
3. Was the text of reports or the reason for suspensions exposed?
4. Could the person suffer a scam, harassment, stalking or financial loss because of it?
5. How many people and for how long? (Many people, or a long exposure, raise the risk.)
6. Is there data of a vulnerable person? The app is only for people over 18, but a person may have put sensitive data in free text or a photo.

With no personal data, or with data already encrypted or with no chance of use (for example, only hashes of tokens that have already expired), there is no relevant risk; note it in the record.

## Deadline

**Three business days** from knowing about the incident to report it to the ANPD and to the affected data subjects (Res. CD/ANPD no. 15/2024). Count from the day the controller found out, not from the day the investigation ended. If information is missing, report what is known and complete it later, in the way the Resolution allows (**to be confirmed**).

## First hours

1. Contain: rotate secrets, revoke tokens (changing `JWT_SECRET` invalidates all sessions), suspend the exposed access, close the bucket or the database.
2. Preserve: keep logs and backups from the period before deleting anything.
3. Assess with the list above and record the decision.
4. If the decision is to report: the ANPD and the data subjects within the deadline.

## Credential leak

In every case, record (date, what happened, decision and reason), as in "Who assesses", and assess the risk to data subjects with the list above. Commands and console steps are in the AWS go-live guides.

- **`JWT_SECRET`:** generate a new secret (`docs/deploy/README.md`), replace it in Parameter Store and restart the API. Changing the secret drops all sessions: the old tokens stop validating and everyone has to sign in again.
- **AWS keys:** revoke the key or the user/role in IAM, create new ones, update them in Parameter Store and audit CloudTrail for the period.
- **SMTP password:** change it at the provider and update it in Parameter Store.
- **`DATABASE_URL`:** change the database password, update it in Parameter Store and restart the API.

## Other scenarios

The "First hours" steps apply and, at the end, the record and the risk assessment. Commands and console steps are in the AWS go-live guides.

- **Exposed database backup or snapshot:** remove the sharing or public access from the copy and revoke whoever had access; treat it as an exposed database, since the copy has emails, phone numbers, addresses and password hashes. Change `JWT_SECRET` and the database password, and assess whether the password hashes require asking everyone for a new password. Check in the account's audit logs who accessed the copy and when, and **export and keep those logs as soon as the incident is detected**: they expire in 30 days and without them there is no way to estimate what was downloaded. See also the 30-day retention of backups (`docs/deploy/README.md`, "Retention"): the older copies should not exist.
- **Exposed photo bucket:** the photos are already served from a public address (`docs/regras/fotos.md`), so the incident is the bucket having **public listing, public write** or holding something besides the photos. Review the bucket policy and permissions, audit the accesses of the period (bucket access logs and CloudTrail), check whether any object was replaced or deleted and whether there is an object that is not a listing photo. Photos carry no metadata (they are written by the server), but they may show people, documents or addresses: assess with the risk list.
- **One-time link token leaked in a log:** one-time links (`one_time_links`; see `AGENTS.md` and `docs/regras/`) carry the token in the query. If some log recorded it (for example the nginx `error_log`, `docs/deploy/README.md`, "Security headers"), invalidate the links of the **affected type** (email confirmation, password recovery, email change or whichever) by deleting them from `one_time_links`, which forces asking for a new one; delete or redact the log and whoever copied it; fix the source of the leak. A link already used or expired carries no risk; note it in the record.
- **Mass collection of contacts:** signs are many new accounts opening the contacts of different listings, or accounts near the `RATE_CONTACT_VIEWS_PER_USER` limit (`docs/regras/limites-de-tentativas.md`). Suspend the accounts involved (`docs/regras/admin-usuarios.md`), check in the access logs the volume of `GET /listings/:id` per account and IP, estimate which listings and owners had their contact exposed, and consider lowering the limit. A contact the person saw by following the visibility rules is not a leak in itself; mass collection by someone who signed up for that purpose must be assessed with the risk list.

## Restoring a backup

Restoring takes the database back to an old date and **brings back accounts that were deleted after it**, which contradicts the promised deletion. After restoring, before reopening the app: list the account deletions made since the date of the copy (requests received at the support email, access logs of `POST /auth/delete-account` for the period, and "account deleted" emails sent) and reapply them, as in `docs/regras/exclusao-de-conta.md`, including the photos in the bucket. Record the reapplied list in the incident record.

## ANPD channel

Report a security incident through the ANPD form on the site `https://www.gov.br/anpd` (the "security incident reporting" page). The exact address of the form has not been confirmed: **check before launch** and note it here. For data subjects: an email to the registered address and a prominent notice in the app.

## What the report contains

The nature of the incident; which data and how many people; the risks to them; what was done to contain it and reduce the harm; measures the person can take; contact of the controller and the officer; the reason for not having reported in time, if applicable. (List per Res. no. 15/2024; check the official text, **to be confirmed**.)

## Notice template for the data subject

> Subject: Security notice about your data on Cecap Marketplace
>
> Hello, [name].
>
> On [date], we noticed that [what happened, in one or two sentences]. This may have affected [which data: for example, your name, email and phone number].
>
> What we did: [containment, fix, report to the ANPD on dd/mm].
> What you can do: [change your password, be wary of messages asking for codes or money, delete the link you received, etc.].
>
> The risks we see are: [describe candidly].
>
> Questions or requests: [contact email]. The same address serves as the data protection officer.
>
> Cecap Marketplace

## Afterwards

Record the cause and the fix; review this plan and the record of processing operations. Reassess the classification as a small-scale agent if the app grows or handles high-risk data (**to be confirmed**, art. 4 of Res. no. 2/2022).
