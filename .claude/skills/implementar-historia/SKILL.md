---
name: implementar-historia
description: Implements a GitHub story (an issue with the label historia and subtasks as sub-issues) end to end, through opening the PR, running /code-review medium on it and commenting the validated findings. Use when the owner asks to implement, do, pick up, start or continue a story, issue, subtask or the next roadmap item ("implemente a próxima história", "continue a história 12", "pegue o próximo do roadmap", "faça a issue 15"). Resumes from the progress comments, implements and reviews each subtask with subagents, meets the definition of done and opens a single PR. Never merges, never pushes to main.
---

# Implement a story

Takes a **story** (label `historia`) to a PR ready for review. The **subtasks** are the story's native sub-issues (label `subtarefa`). One story = one branch `historia/<number>-<slug>` = one PR, which closes it and its subtasks.

The owner wants to review little and trust the result: no invented scope, no "done" without proof, with progress on the issue so another session can continue.

The issue templates (`.github/ISSUE_TEMPLATE/`) are in Portuguese, and the validator reads their headings from the files. Heading map: Problema = Problem, Objetivo = Goal, Decisões tomadas = Decisions made, Decisões abertas = Open decisions, Fora do escopo = Out of scope, Critérios de aceite = Acceptance criteria, Referências = References, Subtarefas = Subtasks, Cuidados = Cautions.

## Rules that always apply

- **Never merge** (not `gh pr merge`, not `--auto`, not `gh api`). Merging is always the owner's.
- **Never push to `main`.** All work goes on the story's branch.
- **Do not rewrite history that was already pushed** (no `--force`, no rebasing published commits): resuming depends on the commits cited.
- **If a hook blocks a command, do not work around it.** Do what the message says; if that does not solve it, stop and ask the owner.
- **What the story asks, plus the small fixes that show up along the way.** What is under "Out of scope" is not done: the owner took it out. Found something worth fixing? If it is small (no change to a domain rule, the API contract or a migration, and no new dependency), solve it here: a separate commit with `Refs #<story-number>`, a test that proves it, and a record under "Decisions made" (progress comment and PR). If it needs a session of its own, note it in the PR and put the proposal in the summary. Every valid finding has a destination: a fix, a story proposal or "Not verified".
- **Proof for every acceptance criterion**: a test or a check you ran. Without proof, it goes to "Not verified".
- **Portuguese text** in commits, comments and PRs (the repository's convention).
- **Temporary files** (comment and PR bodies) stay in the session's temporary directory.

## When to stop and ask

Stop and ask the owner, in the chat, only in these cases (besides the blocks in the steps):

- a decision the story does not settle and that **changes what will be built**;
- a **conflict** between the issue and the code, `AGENTS.md` or a spec;
- the need for a **new Go or npm dependency** (`AGENTS.md` already requires asking);
- a **migration that deletes or rewrites data**;
- the story looks **too big for one PR** (the owner solves it by splitting into two stories, never with one PR per subtask).

**Outside these cases, decide, record and move on.** Pick the simplest option that respects the story and `AGENTS.md`, record it in the progress comment and in the PR, and continue: a stalled session costs more than rework.

## Cost: tokens and time

The owner's usage limit is short. The coordinator's context is the most expensive (every turn rereads it): it stays lean and the heavy work runs in subagents:

- **Limit:** work of more than **3 tool calls** goes to a subagent.
- **The coordinator only does** `gh` and `git`, dispatches, reads reports and comments. It does **not**: edit code or docs, explore code, run tests or the definition of done, fix findings, check the whole, run `/code-review`, except within the limit above.

- **Before dispatching, only pointers (names and positions); whoever reads the code is the implementer.** The briefing carries the issue, the criteria and the pointers. A `grep` for the names the issue cites is enough; `Explore` only when the issue names no files and the search is broad (its cost has not been measured yet). `{CONTEXT}` records the origin of each pointer (issue, `grep`, `Explore`, the previous one's diff). `AGENTS.md` is already in context: do not reread or paste it.

- **Model:** `sonnet` by default (implement, review, fix, diagnose); `opus` only for the implementer, if the first attempt failed or the subtask combines a migration with concurrency or with contact visibility, and for the reviewer, for a migration, concurrency or contact visibility (for `opus`, pass `model` in the Agent tool, which takes precedence over the agent's). The other steps (the final check in step 6, the fixes in steps 7 and 8, the `/code-review` in step 9) also use `sonnet`. The local mechanical steps (tests, lint, build: step 7) go to the `executor` agent (`haiku`; `subagent_type: executor`), which always returns exit code, last line and SKIP count. An executor result without that evidence, wrong or ambiguous sends the step back to `sonnet`.

- **One review per change:** per subtask only the one in step 5b; the whole, once, by `/code-review` (step 9).

## 1. Find the story

**The owner pointed at an issue** ("story #12"):

```bash
gh issue view <n> --json number,title,state,labels,parent,blockedBy,subIssues
```

- Label `historia`: that is it.
- Label `subtarefa`: the unit of work is the parent story (`parent`). Go on with it; if the requested subtask is not the next one by order (step 3), ask the owner first.
- Neither: say it is not in the story format (`nova-historia` creates it) and stop.

**The owner asked for "the next one"**: it comes from the Roadmap, the **pinned** issue titled exactly "Roadmap".

```bash
gh issue list --state open --search "Roadmap in:title" --json number,title,isPinned
```

Use the one with `title` exactly `Roadmap` and `isPinned` true; if there is not exactly one, warn and stop.

```bash
gh issue view <roadmap-number> --json body --jq .body
```

The **"Histórias"** section is an ordered list `- [ ] #N title`; the order is the implementation order. For each item, in order:

```bash
gh issue view <N> --json number,title,state,labels,blockedBy
```

The next one is the **first** `OPEN` one with no open issue in `blockedBy.nodes`. Ignore the other sections. If none qualifies, tell the owner why and stop.

## 2. Check that it is complete

Say which story you are going to implement and go on. The owner's request in the chat is the approval. Check, otherwise stop and say what is missing:

- `state` equal to `OPEN` and the label `historia` (from step 1);
- no open issue in `blockedBy.nodes`;
- the validator with no complaints:

```bash
python3 .github/scripts/validar_issue.py <story-number> --somente-verificar
```

It must print `Validação ok` (exit 0). Exit 1 lists what is missing. Exit 2 is a failure to query GitHub: try once more; if it persists, stop and warn (it is never "ok"). **Always with `--somente-verificar`**: without the flag it removes the label and comments on the issue, which is the Action's job. Do not fix the issue: it is the owner's.

## 3. Resume or start

The tree must be clean (`git status --porcelain` empty); if not, stop and ask, without discarding or stashing the owner's changes.

**The order of the subtasks is the order of `subIssues`:**

```bash
gh issue view <story-number> --json subIssues --jq '.subIssues.nodes[] | "#\(.number) \(.state) \(.title)"'
```

**The progress comments** start with the marker `<!-- progresso-historia -->`:

```bash
gh issue view <story-number> --json comments --jq '.comments[] | select(.body | startswith("<!-- progresso-historia -->")) | .body'
```

And the branch, if it already exists:

```bash
git fetch origin
git branch -r --list "origin/historia/<n>-*"
git branch --list "historia/<n>-*"
gh pr list --state open --head historia/<n>-<slug> --json url
```

- **There is already an open PR** for the branch: do not open another. Give the owner the link and stop (if they asked for adjustments, make them on the same branch).
- **There are progress comments or a branch (remote or local)**: continue on it (`git switch historia/<n>-<slug>`, then `git pull --ff-only` if there is a remote branch; if local and remote diverged, ask the owner). The completed subtasks are the ones that appear in some `Subtask completed: #N` line. Resume at the **first subtask, in `subIssues` order, without that line**. Check with `git log --oneline origin/main..HEAD`. Then look for **partial work** from a session that dropped (see below).
- **None of that**: `main` must always be up to date, so every new branch starts from the freshly fetched `origin/main` (`fetch` right before), never from a stale local `main`. Slug: title in lowercase, no accents, with hyphens, up to about 40 characters.

```bash
git fetch origin
git switch --no-track -c historia/<n>-<slug> origin/main
```

**Partial work when resuming.** The **resume base** is the last sha on the `Commits:` line of the last progress comment; with no comment yet, it is `git merge-base origin/main HEAD`. The partial commits are:

```bash
git log --oneline <resume-base>..HEAD
```

Empty list: the subtask starts from zero. With commits: they are its own (check the `Refs #N`; if they point to another, it is a conflict: ask the owner). This covers a drop in the middle of the subtask or between the push (5e) and the comment (5f). In step 5 the base is the resume base and the commits go into `{PREVIOUS_WORK}` (5a).

A subtask closed with no completion record, or a `blockedBy` that contradicts the order of `subIssues`: ask the owner.

## 4. Read the context

Before the first subtask, read only what belongs to the issue:

- the whole story and the body of each subtask (`gh issue view <N> --json number,title,body`);
- what is under "References": PRs and issues (`gh pr view <N>`, `gh issue view <N>`). Specs and `AGENTS.md` become pointers.

Do not read the code or `AGENTS.md`: a conflict with them shows up in the reports (`NEEDS_CONTEXT`, `BLOCKED`) and falls under "When to stop and ask".

The story plays the role of the plan. Judge whether it fits in one PR.

## 5. For each subtask, in order

For subtask `#N`, note the **base** (`git rev-parse HEAD`) before starting; when resuming with partial commits (step 3), the resume base, never `HEAD`, so the review includes the earlier work. Keep each subtask's base: the previous one's diff is `<previous-base>..<current-base>`.

**a) Implement.** Read `implementador.md` (in this folder), replace each `{...}` and pass the text as the `prompt` of the `implementador` agent (`subagent_type: implementador`). `{STORY_CRITERIA}` takes only the story's criteria that this subtask delivers (those of other subtasks stay out). `{CONTEXT}` takes the issue text and the **pointers** (sections of `AGENTS.md`, files in `docs/regras/`, the API contract of the previous ones) and the starting files: from a previous subtask, `git diff --name-only <previous-base>..<current-base>` (when resuming, without the bases, the shas from the `Commits:` line of the previous subtask's progress comment, oldest to newest: `git diff --name-only <first-sha>^..<last-sha>`); otherwise, `file:line` and the neighboring test found by `grep` of names cited in the issue or by an `Explore` (see "Cost"). A pointer, never a summary of the code. `{PREVIOUS_WORK}` takes the subtasks already completed with their shas and, when resuming, this subtask's partial commits (sha and subject) with the request to **continue from them, without redoing**. If the partial work already covers all the criteria, skip to the review. Model: see "Cost".

**Reusing the implementer, only on work on skills, agents and flow docs** (text tasks, small context). Keep the agent id that comes in the dispatch result; for the following subtasks of the same kind, continue the same one by `SendMessage` (a deferred tool: `ToolSearch` with `select:SendMessage`; it also reaches background agents, by id) only if the previous subtask touched few files (up to about 5 in `git diff --name-only <previous-base>..<current-base>`) and the agent answered in few turns (provisional heuristic, until there is measurement); otherwise, a new agent. A mixed subtask (skill text and code) counts as backend/frontend: new agent; when in doubt, new agent. **In backend and frontend, a new agent per subtask**, with the briefing's pointers: a reused agent rereads the accumulated context every turn and, in backend, that cost more than a fresh discovery; until there is measurement in backend, it is not reused. The continuation message repeats the briefing with what changes: number (`Refs #N`), the new subtask's text and criteria, the "Out of scope" and the decisions that apply, and what the previous one touched (files by the interval above). If the agent no longer exists, dispatch again with `{PREVIOUS_WORK}` and the partial commits. The reviewer is always another agent and is never reused. According to the report's status (it also applies to the reused one):

- `DONE`: go on to the review.
- `DONE_WITH_CONCERNS`: read the caveats; solve what is simple or take it to the review.
- `NEEDS_CONTEXT`: give the missing context (by `SendMessage` to the reused agent; a new dispatch, to the new agent). If the doubt is a case of "When to stop and ask", ask the owner.
- `BLOCKED`: understand the reason. Change something (more context, a more capable model, a smaller piece) before dispatching again; do not repeat the same request. If it is a case for asking, ask.

**A trivial subtask** (up to 3 tool calls, no domain rule or migration) can be done by you, following `.claude/agents/implementador.md`; it continues with the review and the comment.

**b) Review.** Dispatch a reviewer only when the subtask's diff touches a domain rule, authentication, contact visibility, a migration, backend logic, session/token in the frontend, or a skill, agent, hook or CI (they change the flow's own gates). In that case, read `revisor.md` (in this folder), fill it with the subtask, the story's excerpts and the `<base>..HEAD` range (`{CRITERIA}` = the subtask's criteria plus the story's criteria that it delivers; what another subtask covers does not go in), and dispatch a **new** subagent (`subagent_type: revisor`), never the one that implemented nor a previous reviewer. Model: see "Cost".

In the other cases (frontend only with no session/token, seed, docs), check from the report that each criterion has a test or a check that was run and note `Review: checked by the coordinator`. The `/code-review` in step 9 reviews the whole.

**c) Fix.** If the review brings findings, fix them (directly only if it fits in up to 3 calls; otherwise, in subtasks where reuse applies (skills, agents, docs), the reused agent, with the findings in the message; in backend and frontend, a new agent with the findings in the briefing, in `{PREVIOUS_WORK}`) and review the subtask's whole range again. Whoever fixes a finding and already implemented carries their own reasoning: in any branch (including the direct fix) the re-review is always by a new reviewer. Only discard a finding with evidence (step 9) and record it in the comment.

**d) Commits.** Each commit references the subtask with the line `Refs #N` in the message (closing is left to the PR). Check with `git log --oneline <base>..HEAD`.

**e) Push the branch** to the remote, so another session or another clone can resume. Only the story's branch, never `main`:

```bash
git push -u origin historia/<n>-<slug>
```

**f) Comment the progress on the story.** Write the body to a temporary file and publish:

```bash
gh issue comment <story-number> --body-file <temporary-file.md>
```

The format is fixed, so that resuming has no ambiguity:

```markdown
<!-- progresso-historia -->
Subtask completed: #N <title>
Branch: historia/<n>-<slug>
Commits: <short sha> <subject>, <short sha> <subject>
Review: approved (<findings fixed, on one line, or "no findings">) | checked by the coordinator
Decisions made: <each decision and the reason, or "None">
Next subtask: #M <title> (or "None: final check and PR remain")
```

In `Commits:`, all of the subtask's (`git log --reverse --oneline <base>..HEAD`), oldest to newest: the last sha is the resume base.

## 6. Final check

With all subtasks completed, dispatch **one subagent** to check the whole, with the story, the criteria and the progress comments. It returns only "criterion -> evidence" and what it fixed:

- **Each acceptance criterion of the story has evidence**, taken from the reports and the progress comments. A criterion without evidence: solve it before the PR or take it to "Not verified".
- **`AGENTS.md` follows the story:** a new domain rule, a route with or without a limit, the list of finished designs. The detailed contract goes in the topic file in `docs/regras/` (or a new one) and the summary of what must not be weakened goes in `AGENTS.md`. If it is missing, it updates it.
- **The rules in `docs/regras/`** match the final API contract, when it changed.

What it fixes: a commit with `Refs #<story-number>` and push.

## 7. Definition of done

CI owns the whole suite ("Definition of done", item 4 of `AGENTS.md`). Locally run only what catches cheap errors, by **one `executor` subagent** (`subagent_type: executor`, see "Cost"), which returns `Result: passed | failed` and, per command, exit code, last line and SKIP (or `did not run: <reason>`). The request to the executor lists the complete commands; for Go tests it **always** runs with `-v` (or `-json`) to count the SKIP, and for repository tests it includes `docker compose up -d --wait postgres` (at the root) and `TEST_DATABASE_URL="postgres://cecap:cecap@localhost:<POSTGRES_PORT from .env, default 5432>/cecap_test?sslmode=disable"` (without both, those tests are skipped silently); it stops the containers it started. You check the SKIP: `passed` with SKIP > 0 in repository tests, or `SKIP: n/a` (count not obtained, never zero), does not count as verified and goes to "Not verified":

- **Focused tests** of what changed: the touched Go package or the Vitest files.
- **Backend changed:** `gofmt -l .` empty and `go vet ./...` clean in `backend/` (the `gh pr create` hook checks anyway).
- **Frontend changed:** `npm run lint` and `npm run build` in `frontend/`, with no new errors.
- **API contract, seed accounts or neighborhoods changed:** update the matching file in `docs/regras/`.

**Exception, full local suite** (`make test`, or `go test ./...` with `TEST_DATABASE_URL` and `npm test -- --run`): the story has a **migration**, **concurrency** (locks, simultaneous transactions) or changes the **API contract**. Without `TEST_DATABASE_URL` repository tests are skipped: it is **not** verified (a skipped test does not count).

**One heavy step at a time** (suite, build, containers), never in parallel. The subagents stop the containers they started (`docker compose stop`, no `make reset`); at the end, check with `docker compose ps` and stop whatever is left.

Something failed (or the executor came back without the evidence): a fix or a new round by a subagent (model: see "Cost"); commit, push, run again. What did not run goes to "Not verified" in the PR.

## 8. Open the PR

Template (body in a temporary file):

```markdown
Closes #<story-number>
Closes #<subtask-1-number>
Closes #<subtask-2-number>

## What changes

<two to five lines, from the point of view of whoever uses it>

## Acceptance criteria

| Acceptance criterion | Evidence |
|---|---|
| <criterion, as in the story> | <test (name and file) or check (command and result)> |

## Decisions made during implementation

<those from the progress comments, or "None">

## Not verified

<what was not run or proven, and why; or "Nothing">
```

A `Closes` line for the story and for **each** subtask; the table carries the story's criteria and those of the subtasks it does not cover.

```bash
gh pr create --base main --head historia/<n>-<slug> --title "<story title>" --body-file <temporary-file.md>
```

If the hook blocks it, follow the rule at the top.

Watch CI yourself, after the `/code-review` and at each push, with a single command: `gh pr checks <pr-number> --json name,state,bucket`. `pending` is not passed: wait with `gh pr checks <pr-number> --watch` (if it hits the 10-minute foreground limit of Bash, run again or in the background) or look again; never count `pending` as passed. Red CI is not done: diagnose and fix by subagent (model: see "Cost"). If it is still running at the summary: "Not verified".

**Begin the answer with the full PR link** and repeat it in the final summary, with the "Not verified" and the decisions.

## 9. Review the PR with `/code-review medium`

After opening the PR, dispatch **a new subagent** that runs the `code-review` skill with the arguments `medium <pr-number>`, without `--comment` and without `--fix`, and returns **only the findings** (file, line, defect, failure scenario). Validating, fixing and commenting is up to you, below.

**Validate each finding before fixing.** Every `/code-review` finding is real until you prove otherwise by reading the code: none is discarded by assumption, by the file it is in or because it looks like another story's. Being outside the diff is not a reason to skip validating nor to skip applying. For each one, open the snippet, reproduce the failure scenario and note the evidence. Classify:

- **Apply:** the problem exists and fits in this session without changing a domain rule, the API contract or a migration, and with no new dependency. It also applies to code outside the diff.
- **New story:** the problem exists, but the fix is too big for this session or changes a domain rule, the API contract or a migration. Record it in the PR comment (defect, evidence, why it is big) and propose the story in the summary (`nova-historia`). If it changes a domain rule, ask the owner first.
- **Does not hold:** only with evidence (record it in the comment) that the problem does not exist (the snippet that prevents it, the test that passes, the commit that already fixed it) or that the finding contradicts `AGENTS.md` or a spec (cite the rule), or that it is under the story's "Out of scope" (cite the line). "Outside the diff", "looks like another PR's" and "I did not check" are not reasons. Without validating, the finding goes to "Not verified" in the PR and the summary, with the reason.

**Apply the "Apply" findings** as in step 5 (implementer; directly only within the limit; the re-review is by a new reviewer, see 5c): a commit with `Refs #<story-number>`, tests again, `git push`. If it falls under "When to stop and ask", ask first.

**Comment on the PR** after the push, so the shas exist on the remote, with `gh pr comment <pr-number> --body-file <temporary-file.md>`. A single comment, with:

- each finding, with file and line;
- for the applied ones: the solution applied and the commit sha;
- for the "New story" ones: the defect, the evidence and why it does not fit here;
- for the "Does not hold" ones: the evidence, in one or two sentences. State only what you verified.

**If the review does not run** (error, GitHub unreachable), record the reason in "Not verified" of the PR and the summary.

## 10. Do not merge

The work ends with the PR open and reviewed: no merge, no auto-merge, no closing issues by hand. The PR closes them when the owner merges.
