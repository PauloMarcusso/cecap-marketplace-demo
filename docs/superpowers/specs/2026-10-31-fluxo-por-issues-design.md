# Issue-driven workflow — design

October 31, 2026 · status: draft for approval

> **Note (2026-11-12):** the `pronta` label (ready) was retired at the owner's request in the chat (story #151). The owner's request to implement is already the approval; the mentions of it below are historical.
>
> Issue, story and PR numbers in this dated document refer to the original private repository.

## Intent

The MVP is on `main`. From here until the app is "production-ready" (see `## Context`), the work will be organized in **GitHub issues** that Claude Code can pick up and carry on its own through to opening the PR, without getting lost and without making things up.

The product owner wants:

- **To always know what comes next**, in a roadmap that is easy to change.
- **To write little per task**, but with issues clear enough for the LLM to understand the problem, review the affected flow and implement it in the best way.
- **To review little**: once per delivery, not at every piece.
- **To trust the LLM**, triggering the work in natural language ("implement the next story"), but with **guardrails** that ensure the work is done the right way.

The model comes from the neighborhoods project (PR #4), which worked: small tasks, each reviewed by a subagent, several commits and **a single PR** for the owner to review. The difference is that the tasks leave the plan document and now live in the issues.

## Context

- Product goal: open the app to about 10 people (the owner's family and friends), who will go through the full flow. It needs to be ready for production, not a beta with caveats.
- Projects already agreed, in this order: CI → account (email confirmation and password reset) → OpenTelemetry → rate limit → LGPD (Brazil's data protection law). The AWS deploy was postponed. There is also a parallel visual track, with the brief in `docs/ux-ui/`, and the lack of a screen to edit one's own neighborhood, pointed out in the review of PR #3. The decisions already made about those projects are in `## First stories`.
- Executor: **only Claude Code**. There are no other agents to consider.
- A **private repository on GitHub's free plan**: branch protection and rulesets are not available (the API answers 403 asking for GitHub Pro). GitHub Actions are available, with a minutes quota.
- `gh` 2.102 installed, which creates and edits sub-issues (`--parent`, `--add-sub-issue`) and dependencies (`--blocked-by`, `--add-blocked-by`) natively.
- There is no versioned `.claude/` nor `.github/` in the repository yet. The `.gitignore` already ignores `.claude/settings.local.json`.

## Goals

1. **A two-level issue structure.** The **story** is an end-to-end need. The **subtask** is a **native sub-issue** of the story. One story produces one branch and one PR; the PR closes the story and all its subtasks.
2. **A roadmap in a pinned issue**, with the stories in implementation order. Changing the order is editing the list.
3. **A fixed issue format**, with sections that are enough for the LLM to implement without ready-made code in the text (see `## Issue format`).
4. **Execution triggered in natural language** by a project skill, loaded automatically when the request matches it ("implement the next story", "implement story #12").
5. **Story creation by a second skill**, which converses with the owner about whatever is open and creates the story and the subtasks in the agreed format.
6. **Layered guardrails**, with priority on the mechanical ones, which hold even if the LLM gets lost (see `## Guardrails`).
7. **Resuming without rework:** if the session drops or the context is summarized, another session continues from where the previous one stopped, reading the issue itself.

## Non-goals (for now)

- `/plan` (Claude Code's plan mode): **set aside by the owner's decision.** The flow does not depend on it.
- A GitHub Projects board or another visual tool.
- One PR per subtask.
- Automatic merge or automatically starting a session when an issue gets `pronta`.
- Support for agents other than Claude Code.
- CI itself: it will be the first story created by the new flow (see `## First stories`).

## Anti-goals (it would be a failure even if it worked)

- **An issue with ready-made code.** The issue says what and why; the LLM discovers how by reading the current flow.
- **The LLM inventing scope**, "taking the chance" to touch what the story does not ask for, or deciding alone something that was marked as open.
- **"Done" without proof:** a PR that claims to meet a criterion without a test or a check that shows it.
- **The same decision written in two places** (issue and spec) and then diverging.
- **A process so heavy that the owner stops using it.** Creating a new story has to be a short conversation.
- Guardrails that get in the owner's way outside Claude Code. The hooks apply only in Claude's sessions; the owner can still merge through the GitHub interface.

## Decisions made (by the owner)

- **Stories with sub-issues as subtasks; one PR per story.** If a story gets too big to review in one PR, it is split into two stories, never into PRs per subtask.
- **The roadmap in a pinned issue**, as the cheapest to maintain.
- **The issue sections** as in `## Issue format`.
- **Natural-language trigger**, with no mandatory command, with guardrails.
- **Only Claude Code** as executor.
- **Merging is always the owner's.**

## Issue format

### Story

| Section | Content |
|---|---|
| Problema (Problem) | What hurts today and for whom. |
| Objetivo (Goal) | How it looks when done, from the point of view of whoever uses it. |
| Decisões tomadas (Decisions made) | Rules already agreed with the owner. |
| Decisões abertas (Open decisions) | What is still to be decided. **Must be empty** (the text "Nenhuma") for the story to receive `pronta`. |
| Fora do escopo (Out of scope) | What not to do. |
| Critérios de aceite (Acceptance criteria) | Verifiable behaviors, in a list. Each becomes a test or a check and appears in the PR. |
| Referências (References) | Spec, sections of `AGENTS.md`, the test guide and related PRs or issues. |
| Subtarefas (Subtasks) | The sub-issues, in execution order. |

### Subtask

| Section | Content |
|---|---|
| O que muda (What changes) | The piece of the story that it delivers. |
| Onde o fluxo passa (Where the flow passes) | Layers, files and functions as starting points to read. No code to write. |
| Critérios de aceite e testes esperados (Acceptance criteria and expected tests) | Including the error cases. |
| Cuidados (Cautions) | Domain rules that must not be weakened, dependencies and what another subtask has already done or will do. |

### Story and spec

The story **is the spec** when the subject fits in it (CI, rate limit, most cases). A file in `docs/superpowers/specs/` is only justified for a large topic or one with a lot of reasoning to keep, like the neighborhoods one. In that case, the story points to the spec under "Referências" and does not repeat the decisions.

## Labels

- `historia`: the issue is a story.
- `subtarefa`: the issue is a subtask (always a sub-issue of a story).
- `pronta`: the owner approved the story, and with it the subtasks, for implementation. **Since 2026-11-03 it is optional**: the owner's request to implement is already the approval, and `implementar-historia` does not require it. **It goes only on the story**: one click approves the set. **Only the owner adds this label**; the creation skill never puts it, and a hook prevents Claude from putting it (`gh` runs with the owner's login, so GitHub does not tell who put it).

The labels that already exist in the repository (`bug`, `enhancement` etc.) remain available and are not part of the flow.

## Roadmap

- An issue called "Roadmap", **pinned** in the repository.
- The body is a task list in which each item references a story (`- [ ] #12`). GitHub shows the state of each one next to the link.
- **The order of the list is the implementation order.** Dependencies stay in the stories themselves ("blocked by").
- **The next story** is the first one in the list that is open and has no open blocker. (Until 2026-11-03 it also required `pronta`.)
- Items outside the main sequence, like the visual track, go in a separate section of the issue.

## Execution flow

A project skill, `implementar-historia` in `.claude/skills/`, with a description that makes Claude load it when the request is to implement a story, an issue or the next roadmap item. The flow:

1. **Find the story:** the one the owner indicated or the next one on the roadmap.
2. **Check it is complete:** no open blocker, "Decisões abertas" equal to "Nenhuma", at least one subtask and all with the mandatory sections. Something missing: stop and tell the owner what.
3. **Resume or start:** read the story's progress comments. If there is earlier work, continue on the existing branch from the first subtask with no completion record. Otherwise, create the branch from the up-to-date `main`.
4. **Read the context:** story, subtasks, references and `AGENTS.md`.
5. **For each subtask, in order:**
   - a subagent implements from the sub-issue text;
   - another subagent reviews against the acceptance criteria, the cautions and the story's "out of scope";
   - what the review points out is fixed;
   - the result becomes one or more commits that reference the sub-issue;
   - the branch is pushed to the remote (never to `main`), so that another session or clone can resume;
   - a **progress comment** on the story records the subtask, the commits and the next subtask.

   A trivial subtask can be done directly, without a subagent, but still goes through review and the comment.
6. **A final review** of the whole branch against the story.
7. **Definition of done** from `AGENTS.md`: tests (with Postgres), lint and build, plus the test guide and Postman when the contract changes. While there is no CI, all of this runs locally.
8. **Open the PR** to `main` with:
   - `Closes` for the story and each subtask;
   - the evidence table, with each acceptance criterion and the test or check that proves it;
   - what was not verified.

   The full PR link goes in the answer to the owner (a preference recorded in Claude's memory).
9. **Do not merge.**

### When to stop and ask, by rule

- A decision the story does not settle and that changes what will be built.
- A conflict between the issue and the code, `AGENTS.md` or a spec.
- The need for a new Go or npm dependency (`AGENTS.md` already requires asking).
- A migration that deletes or rewrites data.
- The story looks too big for one PR.

Outside these cases, the skill decides, records the decision in the progress comment and moves on. A wrong decision costs a visible rework in the PR; a session stopped waiting for an answer costs the day.

## Story creation

A second project skill, `nova-historia`, loaded when the owner asks to create, write or detail a story or an issue. It:

1. **Converses with the owner**, one question at a time, until the story has problem, goal, decisions and acceptance criteria. It reads the code and the specs before asking, so as not to ask what the repository already answers.
2. **Breaks the story into subtasks** that fit in a subagent session, in execution order.
3. **Shows the draft to the owner before creating anything** on GitHub.
4. **Creates on GitHub**, with the labels `historia` and `subtarefa`:
   - the story;
   - the subtasks as sub-issues;
   - the dependencies.

   Then it puts the story on the roadmap at the position the owner indicates. **It does not add `pronta`.**

The issue templates in `.github/ISSUE_TEMPLATE/` are the single source of the sections. The skill reads those files to build the bodies, and the owner can also use them through the GitHub interface.

## Guardrails

### Mechanical (they work even if the LLM gets lost)

| Guardrail | Where |
|---|---|
| Block `git push` to `main` | Claude Code `PreToolUse` hook |
| Block `gh pr merge` | `PreToolUse` hook |
| Block editing a migration that already exists on `origin/main` | `PreToolUse` hook on Edit and Write |
| Before `gh pr create`, run the quick checks (`gofmt -l`, `go vet`, `npm run lint`) and block if they fail | `PreToolUse` hook |
| Prevent Claude from adding `pronta` (through `gh issue create`, `gh issue edit` or `gh api`) | `PreToolUse` hook |
| Validate the story on receiving `pronta`: its mandatory sections and those of all sub-issues, "Decisões abertas" equal to "Nenhuma" and at least one subtask. If it fails, remove the label and comment what is missing | GitHub Action on `issues: labeled` |
| Tests, lint and build on every PR | CI GitHub Action (first story) |

The hooks live in `.claude/settings.json`, versioned, with the scripts in `.claude/hooks/`. They apply only in Claude Code sessions. As there is no branch protection, the lock against merging depends on these hooks and the rule; the owner can still merge through the GitHub interface.

### By rule (skill instructions)

- Check that the story is ready before starting, and stop if it is not.
- Review each subtask by a different subagent from the one that implemented.
- Comment the progress on the story after each subtask.
- Build the evidence table in the PR.
- Follow the list of when to stop and ask.

## Constraints

- User-facing text, comments, issues and skills in Portuguese (at the time of this design; the documentation has since been translated to English, while the product text stays in Portuguese). `AGENTS.md` stays in English, as the owner left it.
- No new Go or npm dependency.
- Do not touch `.remember/` nor `.superpowers/`.
- `AGENTS.md` receives only a short pointer to the flow; the detail stays in the skills.
- The skills are self-sufficient: they do not depend on plugins installed only on the owner's machine, so they work in any clone.

## Deliverable of this project

Done the traditional way (a plan in `docs/superpowers/plans/` and a PR), because the issue infrastructure does not exist yet:

1. The labels `historia`, `subtarefa` and `pronta`.
2. The templates `.github/ISSUE_TEMPLATE/historia.md` and `subtarefa.md`.
3. The Action that validates `pronta`.
4. The hooks in `.claude/settings.json` and `.claude/hooks/`.
5. The skills `implementar-historia` and `nova-historia`.
6. The pointer in `AGENTS.md`, also saying that work guided by a story does not need a plan in `docs/superpowers/plans/`: the story and the subtasks fill that role.
7. The "Roadmap" issue, created and pinned. It starts with the CI story and with a "Próximas, ainda sem issue" (next, still without an issue) section that lists in text the other projects from `## First stories`, in order. Each becomes a link when its story is created.

The project closes with the **first story created by the `nova-historia` skill: CI**, in a live conversation with the owner, to validate the format end to end. The open points of CI are decided in that conversation. Implementing CI is already the first run of the new flow.

## First stories (after the deliverable)

Created with the owner by `nova-historia`, from the decisions already made:

| Order | Story | Decisions already made | Still open |
|---|---|---|---|
| 1 | CI | GitHub Actions; backend with a service Postgres and `TEST_DATABASE_URL`; frontend with tests, lint and build; on every PR to `main` | whether to run Postman against `make up` now or later |
| 2 | Account: email confirmation and password reset | someone who has not confirmed is treated as a visitor (sees the listing, does not see contact that requires an account, does not publish); emails through the existing SMTP | validity of the links, resending, seed accounts |
| 3 | Edit profile and correct the neighborhood | changing the CEP goes through the same ViaCEP lookup as sign-up | which fields are editable |
| 4 | Observability with OpenTelemetry | OpenTelemetry; Grafana `otel-lgtm` in an `obs` profile of the compose file | what to instrument first; new dependencies need approval |
| 5 | Rate limit | sign-up, login, refresh and email sending; in memory per IP (a single instance) | values; a `429` response with `Retry-After` |
| 6 | LGPD | last; terms and policy with acceptance at sign-up | account deletion and export |

The AWS deploy stays postponed. The visual track goes in the separate roadmap section.

## Decisions made by me (not by the owner)

- **Names:** skills `implementar-historia` and `nova-historia`; labels `historia`, `subtarefa` and `pronta`; branch `historia/<number>-<slug>`.
- **Issue templates in Markdown, not YAML forms**, because the skill creates the issues through `gh` with the body ready. Forms would only help in the web interface and would generate different headings.
- **The checks before the PR are the quick ones.** The complete `make test` needs Docker and is slow; it runs in the skill's definition of done and later in CI.
- **Resuming uses the progress comments on the story**, instead of the file ledger the neighborhoods project used, so it holds in any clone and is visible to the owner.
- **The deliverable ends with the CI story created**, live with the owner, not with CI implemented.
- **`pronta` only on the story**, validating the subtasks together, and a hook that prevents Claude from putting it. That way approval costs one click and remains the owner's.
- **The story's branch is pushed to the remote after each subtask**, so resuming works from the comments.
- **With a story, there is no plan document**; `AGENTS.md` now says so.

## Left to whoever builds it

- The exact text of the skills, the templates and the comments, within what is here.
- How the hooks recognize the commands (expressions, cases like a bare `git push` while on `main`) and the message they show when blocking.
- The language of the validation Action (shell with `gh` or `actions/github-script`).
- The format of the progress comment, as long as it allows resuming without ambiguity.
- Which models to use in the implementation and review subagents.
