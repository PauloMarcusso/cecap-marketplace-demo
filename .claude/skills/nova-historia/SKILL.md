---
name: nova-historia
description: Creates a story (an issue with subtasks) on GitHub from a short conversation with the owner. Use when the owner asks to create, write, detail, specify or break down a story, an issue, a task or a roadmap item ("crie a história do CI", "detalhe a próxima do roadmap", "escreva uma issue para editar o bairro", "quebre isso em subtarefas"). Reads the repository, asks one thing at a time, shows the draft, and only then creates the story, the subtasks as sub-issues, the dependencies and the roadmap entry.
---

# New story

Turns an idea from the owner into a **story** (label `historia`) with **subtasks** (label `subtarefa`, native sub-issues of the story) and puts it on the **Roadmap**. Afterwards, another skill (`implementar-historia`) can implement the story on its own, so the text has to be enough for someone who was not in the conversation.

The conversation must be short. The owner wants to write little: you read, propose and ask only what is missing.

The issue templates and the Roadmap issue use Portuguese headings (the validator reads them from the template files). They are quoted below with a translation: Subtarefas = Subtasks, Referências = References, Decisões abertas = Open decisions; on the Roadmap, "Histórias" = Stories, "Próximas, ainda sem issue" = Next, still without an issue, "Fora da sequência" = Outside the sequence.

## Rules that always apply

- **One question at a time**, only about what the repository does not answer. Whenever possible, offer a recommendation and let the owner confirm or change it.
- **Nothing is created on GitHub before the owner's "ok"** on the complete draft.
- **The order of the Roadmap's "Histórias" list is the implementation order.** Every new story revises the priority of the whole list (step 6), it never just goes to the end.
- **No code in the issue.** The issue says what and why. How to do it is discovered by whoever implements, reading the current flow. File, layer and function names go in only as starting points to read.
- **No duplicated decision.** Each decision lives in one place only (the story or the spec). If there is a spec, the story points to it and does not repeat its content.
- **Text in Portuguese**, like the rest of the product.

## 1. Read before asking

Before the first question, read:

- `AGENTS.md` (domain rules, architecture, definition of done) and, for the story's topic, the file in `docs/regras/`;
- the relevant specs and plans in `docs/superpowers/` (the names are dated; check they are not obsolete);
- the code of the affected flow and the tests that cover it;
- what already exists that is related: `gh issue list --state all --label historia --json number,title,state`.

**First, find and validate the Roadmap**, before talking, drafting or writing anything on GitHub. It is the **pinned** issue titled exactly "Roadmap":

```bash
gh issue list --state open --search "Roadmap in:title" --json number,title,isPinned
```

Keep the one whose `title` is exactly `Roadmap` and `isPinned` is true. There must be **exactly one**. If there is none, or more than one, warn the owner and **stop**: do not create the issue, do not pick by similarity and do not create anything on GitHub. With just one, keep the number and read the body (`gh issue view <roadmap-number> --json body --jq .body`) to learn the sections and the current order.

If the owner pointed at an item under "Próximas, ainda sem issue" on the Roadmap, the decisions already made and the open ones of that item are the starting point.

## 2. Converse

Ask, one at a time, until the story has **problem, goal, decisions made, open decisions resolved, out of scope and acceptance criteria**. Do not ask what the code or the spec already answers; cite what you found and ask only for confirmation.

Every open decision must be resolved in the conversation, or recorded as open (the story then cannot be implemented until it is resolved). Do not decide alone what changes what will be built.

## 3. The story is the spec (or points to one)

- If the subject fits in the story (CI, rate limit, most cases), **the story is the spec**: put the decisions in it and do not create a file in `docs/superpowers/specs/`.
- Only create a spec in that directory for a large topic or one with a lot of reasoning to keep. In that case, the spec holds the decisions, the story points to it under "Referências" and does not repeat them. Agree on this with the owner before writing the spec.

## 4. Split into two stories, if needed

If the PR would be **too big for the owner to review at once**, propose two (or more) stories, each delivering value on its own, with the order and the dependency between them (`--blocked-by`). Never solve this with one PR per subtask: one story produces one branch and one PR.

## 5. Write the draft

**Sections: read the templates, do not copy the list from here.** The single source is `.github/ISSUE_TEMPLATE/historia.md` and `.github/ISSUE_TEMPLATE/subtarefa.md`. Read both files, use exactly their `##` headings and follow the guidance comment of each section (remove the `<!-- -->` comments in the final text). The validator checks those headings, so do not rename or omit them. **Every section gets content**: the validator rejects an empty section, so when there is nothing to say write "Nenhum" or "Nenhuma" (None).

**Subtasks:**

- small enough for a subagent to implement in one session;
- in **execution order**, each delivering something that can be tested;
- with the acceptance criteria and the error cases inside it;
- no ready-made code: "Where the flow passes" points to where to read, not what to write;
- every story needs at least one.

**The story's acceptance criteria:** verifiable behaviors, each feasible as a test or a check, because the PR will show the proof of each. Avoid a vague criterion ("works well").

**Title:** short, in Portuguese, describing the result (the story) or the delivered piece (the subtask).

## 6. Revise the Roadmap's priority

The "Histórias" list is what the owner reads to know what comes next. Every new story goes through this revision.

1. Start from the Roadmap's current list (step 1), without the closed stories, and include the new one.
2. Order it like this:
   - **Dependency first:** no story comes before the one that blocks it.
   - **The owner's priority:** among those that can move, the order they indicate. With no indication, propose one and give the reason in one sentence, for example "unlocks other stories" or "it is smaller and can start now".
3. Take the proposed order to the draft (step 7). The order also depends on the owner's "ok".

## 7. Show the draft and wait for the "ok"

Show the owner, in the chat:

- the complete title and body of the story;
- the complete title and body of each subtask, in order;
- the dependencies (`blocked by`) between stories and between subtasks;
- the Roadmap's complete "Histórias" list, in the order proposed by step 6, with the new one marked and the stories that changed position;

Ask whether they approve or what to change. Adjust and show again if something relevant changes. **Only continue with a clear "ok".**

## 8. Create on GitHub

Write the bodies to temporary files (use the session's temporary directory, not the repository) and create in this order. Note each number returned.

**a) The story.** In the "Subtarefas" section put provisionally the text `A preencher após criar as subtarefas.` (to be filled in after the subtasks are created); it is filled in at step (d).

```bash
gh issue create --label historia --title "<title>" --body-file <story-body.md>
# if another story blocks it, add: --blocked-by <blocking-story-number>
```

**b) The subtasks, in execution order**, as sub-issues of the story:

```bash
gh issue create --label subtarefa --parent <story-number> --title "<title>" --body-file <subtask-body.md>
```

**c) The dependencies** that the order alone does not express, for example a subtask that can only start after another, or a story that depends on another story:

```bash
gh issue edit <n> --add-blocked-by <blocking-number>
```

**d) The "Subtarefas" list in the story body.** The validator requires that section to be non-empty, so replace the provisional text with the list of the sub-issues, in execution order, and update the body:

```markdown
- #<n1> <title 1>
- #<n2> <title 2>
```

```bash
gh issue edit <story-number> --body-file <updated-story-body.md>
```

**e) The Roadmap** validated in step 1. Read the body again (another story may have been created since) with `gh issue view <roadmap-number> --json body --jq .body` and edit a copy:

- the **"Histórias"** section is an ordered list `- [ ] #N title`; the **order is the implementation order**. Rewrite the list in the **order approved in step 6**, with the new story included, and closed stories left out; if the section has a placeholder line (such as "Nenhuma história criada ainda."), **remove it**;
- if the story was in the **"Próximas, ainda sem issue"** section (a text list), **remove that line**;
- do not change "Fora da sequência" nor the rest of the text.

```bash
gh issue edit <roadmap-number> --body-file <updated-roadmap-body.md>
```

## 9. Check and close

Check the result without changing anything:

```bash
gh issue view <story-number> --json number,title,labels,subIssues,blockedBy
python3 .github/scripts/validar_issue.py <story-number> --somente-verificar
```

The expected result is `Validação ok`. Any complaint (a missing or empty section, no subtask, an incomplete subtask) means the draft is incomplete: fix the body with `gh issue edit` and check again. The only acceptable complaint is "Decisões abertas" other than "Nenhuma", and only if the owner knows the story cannot be implemented yet; tell them so.

Answer the owner with:

- the full link of the story and of each subtask;
- the Roadmap's "Histórias" list, in the current order, so the owner sees what comes next;
- the reminder: **approval is theirs**. When they are happy with the text, they only need to ask to implement the story (`implementar-historia`).
