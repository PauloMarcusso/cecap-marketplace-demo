# Legitimate interest assessment

Cecap Marketplace · LGPD compliance work · last reviewed: 2026-11-29

Basis: legitimate interest, art. 7, IX, and art. 10 of the LGPD (Brazil's general data protection law). The assessment follows the test from the preliminary report: purpose, necessity, balancing and safeguards. It is an analysis of the project, not legal advice; the text of the articles cited must be checked against the official one (**to be confirmed**, per section 16 of the report).

The app does not use consent as a basis. The processing below does not depend on the person "accepting": it depends on this assessment.

## 1. Moderation and reports

**Data:** `listing_reports` (who reported, reason, text of up to 500 characters, title, listing owner, resolution) and `users.suspended_at` / `suspension_reason`.

- **Purpose.** Protect users from scams, prohibited content, abuse and spam, and keep the service trustworthy. It is a legitimate interest of the controller and of the users.
- **Necessity.** Without keeping the report and the decision, the admin cannot see that the same listing or the same account was reported several times, and cannot review a decision. Only what is needed is kept: reason, short text (required), title, and who reported. Phone, WhatsApp and address never appear in the queue. A report hides nothing and notifies nobody, so as not to expose whoever reports.
- **Balancing.** The person reported has a reasonable expectation that a classifieds service moderates. The possible impact (suspension, removal) is relevant, which is why only the admin decides, and the reason for a suspension is internal. The person can ask for clarification through the contact email. Whoever reports expects their name not to reach the person reported: it does not.
- **Safeguards.** Only admins see the queue and the text; whoever reported sees their own reports, and the listing owner sees only the upheld ones (reason, date and result), never who reported nor the text; one open report per person per listing (no use as a mass weapon); free text limited to 500 characters; the Terms ask that nobody include sensitive data; decisions recorded in the admin history; the person can delete the account, which deletes the reports they made; the policy promises only analysis, with no deadline or result.

## 2. Admin history

**Data:** `admin_actions` (admin, action, date, reason, type and identifier of the target, label of the target).

- **Purpose.** Accountability: knowing who did what, when and why, and being able to correct a mistake or answer a challenge. It also protects the controller in disputes (regular exercise of rights, art. 7, VI, cited by the report; **to be confirmed**).
- **Necessity.** There is no way to prove a moderation action without a record that cannot be rewritten. That is why no route edits or deletes those rows. But the target's identity does not need to remain: the action, the date, the admin and the reason are enough for accountability.
- **Balancing.** Keeping forever the name and email of someone who deleted their account contradicts deletion and minimization (a risk pointed out by the report). That is why, when the account is deleted, `target_label` of the actions about it becomes "Conta apagada" (deleted account) and `target_id` becomes null. Actions about listings keep the title (it is not the person's data by itself; the link to the person has already been undone).
- **Safeguards.** Only admins see it; the admin does not see phone, WhatsApp or address on any screen; the reason for a suspension is never shown to the person; anonymization of the label on deletion; retention period to be defined (today none, an open point for the owner); admins are told not to write personal data in the reason, which is not rewritten.

## 3. Keeping received reports after the account is deleted

**Data:** reports by other people against listings of someone who deleted their account, with only title, reason, date and resolution.

- **Purpose.** Keep the history of how accounts behave, to recognize patterns (for example, the same person who deletes the account and signs up again after reports), and protect whoever reported from having the report undone by the deletion of the reported person's account.
- **Necessity.** Without the history, deleting the account would serve to escape moderation. What is kept is the minimum: the title, the reason and the resolution, with no link to the person (`listing_id` and `listing_owner_id` null).
- **Balancing.** For the person, the data stops being identifiable once unlinked; the effect on them is practically nil. The interest of the platform and of whoever reported is real. Caveat: the title and the free text may allow someone to recognize the listing; that is why the report text is short and the policy says so.
- **Safeguards.** Unlinking on deletion; the reports the person made themselves are deleted; the open ones are resolved as `apagado_pelo_dono` (deleted by the owner); only the admin has access; the policy says this information may remain without identification; maximum period to be defined (open for the owner).

## 4. Access logs and attempt limits

**Access logs.** Data: IP, date and time, method, route (in nginx, without the query string), status, size and response time, user-agent (see `registro-de-operacoes.md`, 3.8).

- **Purpose.** Security and operation: investigating abuse, intrusion and failures, and diagnosing the service.
- **Necessity.** Without the IP and time of each request there is no way to trace an attack or reproduce an error. No body, token, nginx query string or `Referer` is recorded.
- **Balancing.** Whoever uses a web service expects the server to record the access; the data stays with whoever operates the infrastructure, no screen of the app shows it and the period is short. Low impact.
- **Safeguards.** **30-day** retention, met by the infrastructure; access restricted to whoever operates it; no use for another purpose. The application of art. 15 of the Marco Civil da Internet (Brazil's internet law) to this app has not been confirmed by a lawyer, which is why it is not called a legal obligation.

**Attempt limits.** The use of the in-memory IP in the attempt limits (login, sign-up, password recovery) is security, legitimate interest: the data stays only in memory for minutes to 1 hour and is not used for another purpose.

## 5. First name, join month and active listing count on the listing

**Data:** the first name (`users.name`, only the first word), the month and year of `users.created_at` and the number of the person's active listings, shown on the listing detail ("Quem anuncia", who is selling) to anyone, even without an account. They do not appear in the feed.

- **Purpose.** Give confidence to whoever is negotiating: knowing who they are talking to, how long the person has been in the app and whether they have other listings.
- **Necessity.** An anonymous listing, with no sign of the person, makes the decision to make contact harder. Only the minimum appears: no surname, email, phone, address or CEP.
- **Balancing.** Whoever posts expects to be identified in some way to sell to neighbors. The first name is not very identifying on its own; the impact is low. The phone and WhatsApp remain under the contact visibility rule.
- **Safeguards.** The privacy policy (updated on 2026-11-22) declares the use; no new acceptance of the Terms because of this count (the version was raised later, to `2026-11-26`, for another reason: log retention); a person who does not want to appear can delete the listing or the account; the count considers only active listings; a suspended account has no public listing.

## 6. Review

Review this assessment when: the app has revenue or a company registration number; what the admin sees changes; a new use of reports or moderation appears (for example, an automated decision); the ANPD (Brazil's data protection authority) publishes new guidance. Who reviews: the controller.
