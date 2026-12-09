# Issue-driven workflow — implementation plan

> **Note (2026-11-12):** the `pronta` label (ready) was retired at the owner's request in the chat (story #151). The owner's request to implement is already the approval; the mentions of it below are historical. Issue and PR numbers refer to the original private repository.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Claude Code starts picking up stories (GitHub issues with sub-issues) and carries them on its own to the PR, guided by two project skills and contained by mechanical guardrails.

**Architecture:** The issue templates in `.github/ISSUE_TEMPLATE/` are the single source of the sections. A Python validator, triggered by a GitHub Action when the `pronta` label is received, checks the story and the sub-issues against those templates. Claude Code `PreToolUse` hooks (shell scripts in `.claude/hooks/`) block what must never happen. The skills `nova-historia` and `implementar-historia` in `.claude/skills/` describe the creation conversation and the execution flow.

**Tech Stack:** GitHub Issues (native sub-issues and dependencies), GitHub Actions, `gh` ≥ 2.102, Python 3 (standard library only), bash, `jq`, Claude Code hooks and skills.

**Spec:** `docs/superpowers/specs/2026-10-31-fluxo-por-issues-design.md`

## Global Constraints

- Text of issues, skills, comments, blocking messages and scripts in Portuguese (at the time of this plan; the documentation has since been translated to English). `AGENTS.md` stays in English.
- No new Go or npm dependency. Python with the standard library only. The shell scripts only use what already exists on the machine and the runner: `bash`, `git`, `gh`, `jq`.
- Do not touch `.remember/` nor `.superpowers/`.
- The skills are self-sufficient: no reference to plugins installed only on the owner's machine, such as superpowers.
- Exact labels: `historia`, `subtarefa`, `pronta`. Story branch: `historia/<number>-<slug>`.
- Exact story sections, in this order: `## Problema`, `## Objetivo`, `## Decisões tomadas`, `## Decisões abertas`, `## Fora do escopo`, `## Critérios de aceite`, `## Referências`, `## Subtarefas`.
- Exact subtask sections, in this order: `## O que muda`, `## Onde o fluxo passa`, `## Critérios de aceite e testes esperados`, `## Cuidados`.
- "Open decisions" ready to implement = the text "Nenhuma", ignoring case, spaces, list marker and final period.
- `pronta` goes only on the story. Only the owner adds it.
- Merging is always the owner's. Nothing in this plan merges.

## Review Focus

1. **A hook blocking legitimate reads.** `gh issue list --label pronta`, `gh issue view 12 --json labels` and `gh search issues label:pronta` must pass. Only writing `pronta` is blocked. Covered in Task 2.
2. **A disguised push to `main`.** `git push` with no arguments or `git push -u origin HEAD` while on `main`, `git push origin HEAD:main`, `git push origin main --force`: all blocked. But `git push origin historia/12-x` while on `main` passes. Covered in Task 2.
3. **A section "filled" only with the template's comment.** A section whose only content is the template's `<!-- ... -->` counts as empty, and "Nenhuma." or "- nenhuma" count as "Nenhuma". Covered in Task 1.
4. **A story with no sub-issue, or `pronta` on a subtask.** Both are refused, with the label removed and a comment. Covered in Task 1.
5. **The pre-PR check without `node_modules`.** The hook blocks with a message that says what to run (`npm ci` in `frontend/`), instead of a cryptic error. Covered in Task 2.

---

### Task 1: Issue templates, validator and Action

**Files:**
- Create: `.github/ISSUE_TEMPLATE/historia.md`
- Create: `.github/ISSUE_TEMPLATE/subtarefa.md`
- Create: `.github/scripts/validar_issue.py`
- Test: `.github/scripts/test_validar_issue.py`
- Create: `.github/workflows/validar-issue-pronta.yml`

**Interfaces:**
- Produces:
  - `secoes_do_modelo(caminho: str) -> list[str]`: the `## ` headings of the template, in order, without the `## `.
  - `problemas_da_historia(corpo: str, labels: list[str], subtarefas: list[dict]) -> list[str]`, where each subtask is `{"number": int, "body": str}`. Returns messages in Portuguese; an empty list means valid.
  - CLI `python3 .github/scripts/validar_issue.py <number>`: reads the issue and the sub-issues with `gh issue view --json body,labels,subIssues` (and the body of each sub-issue). If there are problems, it removes `pronta` (`gh issue edit --remove-label pronta`), comments the list and exits with code 1. If there are none, it comments "Validação ok" and exits with 0.

- [ ] **Step 1: Create the templates.** GitHub front matter with `name`, `about`, `labels` (`historia` or `subtarefa`) and `title: ""`. Then the exact sections from the Global Constraints. In each section, a short `<!-- ... -->` comment saying what to write, taken from the tables in `## Issue format` of the spec. In "Decisões abertas", the comment says to write "Nenhuma" when there is none. In "Onde o fluxo passa", it says "starting points to read, not code".

- [ ] **Step 2: Write the failing tests** in `test_validar_issue.py` (`unittest`, loading the repository's real templates):

```python
def test_secoes_vem_dos_modelos(self):
    self.assertEqual(secoes_do_modelo(HISTORIA)[3], "Decisões abertas")
    self.assertEqual(secoes_do_modelo(SUBTAREFA), ["O que muda", "Onde o fluxo passa",
        "Critérios de aceite e testes esperados", "Cuidados"])

def test_historia_completa_e_valida(self):
    self.assertEqual(problemas_da_historia(historia_ok(), ["historia", "pronta"], [sub_ok(13)]), [])

def test_aceita_variacoes_de_nenhuma(self):
    for texto in ["Nenhuma", "Nenhuma.", "- nenhuma", "  NENHUMA  "]:
        self.assertEqual(problemas_da_historia(historia_ok(abertas=texto), ["historia"], [sub_ok(13)]), [])

def test_decisoes_abertas_preenchidas_recusa(self):
    p = problemas_da_historia(historia_ok(abertas="- valor do limite"), ["historia"], [sub_ok(13)])
    self.assertTrue(any("Decisões abertas" in m for m in p))

def test_secao_so_com_comentario_do_modelo_conta_como_vazia(self):
    p = problemas_da_historia(historia_ok(objetivo="<!-- descreva o objetivo -->"), ["historia"], [sub_ok(13)])
    self.assertTrue(any("Objetivo" in m for m in p))

def test_secao_ausente(self):
    p = problemas_da_historia(historia_ok(sem="Fora do escopo"), ["historia"], [sub_ok(13)])
    self.assertTrue(any("Fora do escopo" in m for m in p))

def test_sem_subtarefas_recusa(self):
    self.assertTrue(problemas_da_historia(historia_ok(), ["historia"], []))

def test_subtarefa_incompleta_aponta_o_numero(self):
    p = problemas_da_historia(historia_ok(), ["historia"], [sub_ok(13, sem="Cuidados")])
    self.assertTrue(any("#13" in m and "Cuidados" in m for m in p))

def test_pronta_fora_de_historia_recusa(self):
    p = problemas_da_historia(sub_ok(13)["body"], ["subtarefa", "pronta"], [])
    self.assertEqual(p, ["A label pronta só vale para histórias (label historia)."])
```

`historia_ok(...)` and `sub_ok(n, ...)` build bodies from the templates' sections, with example content, and allow swapping the content of one section or omitting it.

- [ ] **Step 3: Run and watch it fail.** `python3 -m unittest discover -s .github/scripts -v` → FAIL (`ModuleNotFoundError` or `NameError`).

- [ ] **Step 4: Implement `validar_issue.py`.** To split the body into sections, use the `## ` headings. To judge the content, remove the HTML comments and the spaces. The templates' path is relative to the repository root (`Path(__file__).parents[2]`).

- [ ] **Step 5: Run and watch it pass.** Same command → all tests OK.

- [ ] **Step 6: Create the Action.** Trigger `on: issues: types: [labeled]`, with `if: github.event.label.name == 'pronta'`, `permissions: issues: write, contents: read`. Steps: `actions/checkout`, then `python3 .github/scripts/validar_issue.py ${{ github.event.issue.number }}` with `GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}` and `GH_REPO: ${{ github.repository }}`. A comment at the top of the file: issue events run the version of the workflow that is on the default branch, so the Action only takes effect after the merge.

- [ ] **Step 7: Commit.**

```bash
git add .github
git commit -m "feat: modelos de issue e validação da label pronta"
```

### Task 2: Claude Code hooks

**Files:**
- Create: `.claude/settings.json`
- Create: `.claude/hooks/guarda-bash.sh`
- Create: `.claude/hooks/guarda-migrations.sh`
- Test: `.claude/hooks/testar-hooks.sh`

**Interfaces:**
- Consumes: nothing from the other tasks.
- Produces: the Claude Code hooks contract. The event JSON arrives on standard input (`tool_name`; `tool_input.command` in Bash, `tool_input.file_path` in Edit and Write; `cwd`). Exit 0 lets it pass. Exit 2 blocks, and whatever goes to stderr is shown to Claude.

- [ ] **Step 1: Write the failing test** `testar-hooks.sh`. It builds the JSON of each case, calls the hook and checks the exit code. The cases use a temporary git repository when they need a current branch or `origin/main`. Required cases:

| Hook | Input | Expected |
|---|---|---|
| bash | `git push origin main` | 2 |
| bash | `git push origin HEAD:main` | 2 |
| bash | `git push --force origin main` | 2 |
| bash | `git push` while on `main` | 2 |
| bash | `git push -u origin HEAD` while on `main` | 2 |
| bash | `git push -u origin historia/12-ci` while on `main` | 0 |
| bash | `git push` while on `historia/12-ci` | 0 |
| bash | `gh pr merge 5 --squash` | 2 |
| bash | `gh api -X PUT repos/o/r/pulls/5/merge` | 2 |
| bash | `gh issue edit 12 --add-label pronta` | 2 |
| bash | `gh issue create --title x --label historia,pronta` | 2 |
| bash | `gh api -X POST repos/o/r/issues/12/labels -f "labels[]=pronta"` | 2 |
| bash | `gh issue list --label pronta` | 0 |
| bash | `gh issue view 12 --json labels` | 0 |
| bash | `gh issue edit 12 --add-label historia` | 0 |
| bash | `gh pr create ...` with checks passing (stubs) | 0 |
| bash | `gh pr create ...` with `gofmt -l` listing a file (stub) | 2 |
| bash | `gh pr create ...` without `frontend/node_modules` | 2, with stderr containing `npm ci` |
| migrations | Edit on a migration that exists on `origin/main` | 2 |
| migrations | Write of a new migration (`000010_x.up.sql`) | 0 |
| migrations | Edit outside `backend/internal/database/migrations/` | 0 |

For the `gh pr create` cases, the check commands must be replaceable by stubs. The suggested way: the hook reads the commands to run from environment variables (for example `GUARDA_GOFMT`, `GUARDA_GOVET`, `GUARDA_LINT`), with the real ones as the default.

- [ ] **Step 2: Run and watch it fail.** `bash .claude/hooks/testar-hooks.sh` → failures, because the hooks do not exist.

- [ ] **Step 3: Implement `guarda-bash.sh`.**
  - Read the command with `jq`. If the input arrives malformed, let it pass with a warning on stderr, so as not to lock the session.
  - Each block explains in Portuguese the reason and what to do. For example: "O merge é sempre do dono: abra o PR e pare" (merging is always the owner's: open the PR and stop).
  - Checks before `gh pr create`, run from the repository root:
    - `gofmt -l .` in `backend/` must come out empty;
    - `go vet ./...` in `backend/`;
    - `npm run lint` in `frontend/` must exit with code 0 (warnings do not block).

- [ ] **Step 4: Implement `guarda-migrations.sh`.** The path is relative to the repository root. Block if the file is in `backend/internal/database/migrations/` and exists on `origin/main` (`git cat-file -e origin/main:<path>`). The message recalls the `AGENTS.md` rule: create the next numbered pair.

- [ ] **Step 5: Register the hooks in `.claude/settings.json`.** `PreToolUse` with the matcher `Bash` for `guarda-bash.sh` and `Edit|Write|MultiEdit` for `guarda-migrations.sh`. The command is `"$CLAUDE_PROJECT_DIR"/.claude/hooks/<script>`, with a timeout of at least 300 s on `guarda-bash.sh` because of the lint. The scripts need `chmod +x`.

- [ ] **Step 6: Run and watch it pass.** `bash .claude/hooks/testar-hooks.sh` → all cases OK. Then, in a real Claude Code session in this checkout, try `gh pr merge 999` and confirm that the blocking message appears.

- [ ] **Step 7: Commit.**

```bash
git add .claude/settings.json .claude/hooks
git commit -m "feat: hooks que bloqueiam push na main, merge, label pronta e edição de migration aplicada"
```

### Task 3: Skill `nova-historia`

**Files:**
- Create: `.claude/skills/nova-historia/SKILL.md`

**Interfaces:**
- Consumes: the templates from Task 1 (sections and guidance comments).
- Produces: stories and subtasks on GitHub with the labels `historia` and `subtarefa`, the subtasks linked as sub-issues (`gh issue create --parent`), the dependencies (`--blocked-by`) and the story included in the "Roadmap" issue (Task 5).

- [ ] **Step 1: Write the `SKILL.md`.**
  - Front matter: `name: nova-historia` and a `description` that makes Claude load the skill when the owner asks to create, write, detail or break down a story or issue.
  - The body covers, in this order, what is in `## Story creation` of the spec:
    1. Read `AGENTS.md`, the relevant specs and the code before asking.
    2. One question at a time to the owner, only about what the repository does not answer.
    3. Fill in the sections from the templates in `.github/ISSUE_TEMPLATE/`, without copying the list of sections into the skill.
    4. Write the subtasks small enough for a subagent session, in execution order, with no ready-made code.
    5. Show the complete draft and wait for the owner's "ok".
    6. Create on GitHub in this order: the story, the subtasks as sub-issues, the dependencies, the "Subtarefas" list in the story body and the inclusion on the roadmap at the position the owner indicates.
    7. Never add `pronta`, and remind the owner that this approval is theirs.
  - Include:
    - the rule "the story is the spec when the subject fits in it" and the case in which a file in `docs/superpowers/specs/` is created;
    - the criterion to split into two stories: the PR would be too big to review at once;
    - the spec's anti-goals that apply: no code in the issue, no decision duplicated between issue and spec.

- [ ] **Step 2: Verify.** Re-read the `SKILL.md` against `## Story creation` and `## Issue format` of the spec: each step and each rule has a corresponding instruction, and no `gh` command used in the skill includes `pronta`.

- [ ] **Step 3: Commit.**

```bash
git add .claude/skills/nova-historia
git commit -m "feat: skill nova-historia"
```

### Task 4: Skill `implementar-historia`

**Files:**
- Create: `.claude/skills/implementar-historia/SKILL.md`
- Create: `.claude/skills/implementar-historia/implementador.md`
- Create: `.claude/skills/implementar-historia/revisor.md`

**Interfaces:**
- Consumes: the labels and templates from Task 1, the blocks from Task 2 (the skill does not try to get around them) and the "Roadmap" issue from Task 5.
- Produces:
  - the progress comment, which starts with the marker `<!-- progresso-historia -->` and carries the completed subtask (`#N`), the commits, the decisions made and the next subtask;
  - the PR, with `Closes #story` and `Closes #N` for each subtask, the "Critério de aceite | Evidência" table and the "Não verificado" section.

- [ ] **Step 1: Write the `SKILL.md`.**
  - Front matter: `name: implementar-historia` and a `description` that makes Claude load the skill when the request is to implement a story, an issue, a subtask or "the next one" on the roadmap.
  - The body follows the 9 steps of `## Execution flow` of the spec, with the `gh` commands of each. For example, the next story is the first one in the "Roadmap" issue that is open, with `pronta` and `blockedBy` with no open issue, checking with `gh issue view --json`.
  - Include:
    - the list of "When to stop and ask";
    - the rule of deciding and recording outside those cases;
    - resuming through the comments with the marker;
    - pushing the story's branch after each subtask;
    - the order of the subtasks, which is the order of `subIssues`;
    - the definition of done from `AGENTS.md`;
    - "never merge".
  - Make clear that, if a hook blocks something, the skill does not try to get around it: it understands the message and follows what it says, or asks the owner.

- [ ] **Step 2: Write `implementador.md`.** It is the briefing template of the subagent that implements a subtask.
  - **Inputs:** the sub-issue text, the parts of the story that apply (acceptance criteria, out of scope, decisions), what the earlier subtasks already did and the branch.
  - **Requests:** first read the flow indicated in "Onde o fluxo passa", work test-first, run the tests it touched, commit referencing `#N` and not create subagents.
  - **Report:** status (`DONE`, `DONE_WITH_CONCERNS`, `NEEDS_CONTEXT` or `BLOCKED`), commits, tests run and doubts.

- [ ] **Step 3: Write `revisor.md`.** It is the briefing template of the subagent that reviews.
  - **Inputs:** the sub-issue text, the parts of the story and the diff of the commit range.
  - **Requests:** give a verdict on each acceptance criterion with the evidence (a test or an excerpt), point out what went out of scope, `AGENTS.md` domain rules that were weakened and correctness defects, and not edit anything.
  - **Report:** `APPROVED` or a list of findings with file, line and reason.

- [ ] **Step 4: Verify.** Re-read the three files against `## Execution flow`, `### When to stop and ask` and `### By rule` of the spec: each step has an instruction, and nothing asks to merge, put `pronta` or push to `main`.

- [ ] **Step 5: Commit.**

```bash
git add .claude/skills/implementar-historia
git commit -m "feat: skill implementar-historia"
```

### Task 5: `AGENTS.md`, labels and the Roadmap issue

**Files:**
- Modify: `AGENTS.md` (section `## Boundaries`)

**Interfaces:**
- Consumes: the skill names from Tasks 3 and 4.
- Produces:
  - the labels `historia`, `subtarefa` and `pronta` in the repository;
  - the "Roadmap" issue, pinned, which both skills use.

- [ ] **Step 1: Point to the flow in `AGENTS.md`.** Two lines in `## Boundaries`, in English:
  - work is organized in stories (issues with sub-issues); creating one uses the `nova-historia` skill, implementing uses `implementar-historia`, and the order is in the pinned "Roadmap" issue;
  - work guided by a story does not need a plan in `docs/superpowers/plans/`, because the story and the subtasks fill that role.

  Adjust the line that today says to write a plan for multi-step changes, so the two rules do not contradict each other.

- [ ] **Step 2: Create the labels.** Use `gh label create` with `--force` to be idempotent, each with a color and description in Portuguese:
  - `historia`: "Necessidade de ponta a ponta; vira um branch e um PR";
  - `subtarefa`: "Pedaço de uma história; sub-issue dela";
  - `pronta`: "Aprovada pelo dono para implementar (só na história)".

  Verify with `gh label list`.

- [ ] **Step 3: Create and pin the "Roadmap" issue.**
  - **Body:** a short explanation (the order of the list is the implementation order; the next story is the first open one, with `pronta` and no blocker; changing the order is editing the list). Then a still-empty "Histórias" section and a "Próximas, ainda sem issue" section with the six projects from `## First stories` of the spec, in text and in order. Finally, a "Fora da sequência" section with the visual track (`docs/ux-ui/`).
  - Create with `gh issue create` and pin with `gh issue pin`. Verify with `gh issue view <n> --json isPinned`.

- [ ] **Step 4: Commit.**

```bash
git add AGENTS.md
git commit -m "docs: AGENTS.md aponta para o fluxo por histórias"
```

### Task 6: This project's PR and the first story (live with the owner)

This task does not go to a subagent: the controller does it with the owner present.

- [ ] **Step 1: Definition of done.** Run `python3 -m unittest discover -s .github/scripts` and `bash .claude/hooks/testar-hooks.sh`. The rest of the repository does not change, so `make test` is not required; the PR says so.
- [ ] **Step 2: Open the PR** to `main`. The `gh pr create` itself goes through the hook from Task 2, which is its first real proof. The PR body carries:
  - what was delivered;
  - a table linking each item of `## Deliverable of this project` of the spec to the evidence;
  - a warning that the Action only runs after the merge.

  Give the owner the full PR link.
- [ ] **Step 3: Create the CI story with `nova-historia`**, talking with the owner. The open points of `## First stories` are decided here, for example: Postman now or later. The owner reviews the draft before anything is created. At the end, the story goes into the "Histórias" section of the roadmap and leaves "Próximas, ainda sem issue".
- [ ] **Step 4: Validate the Action after the merge.** When the owner merges and adds `pronta` to the CI story, check in the Actions tab and in the comments that the validation ran and its result. If there is no merge yet, record in the answer to the owner that this step is pending.
