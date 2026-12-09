# Fluxo de trabalho por issues — plano de implementação

> **Nota (2026-11-12):** a label `pronta` foi aposentada a pedido do dono no chat (história #151). O pedido do dono para implementar já é a aprovação; as menções a ela abaixo são históricas.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** O Claude Code passa a pegar histórias (issues com sub-issues) do GitHub e levá-las sozinho até o PR, guiado por duas skills do projeto e contido por guardrails mecânicos.

**Architecture:** Os modelos de issue em `.github/ISSUE_TEMPLATE/` são a fonte única das seções. Um validador em Python, disparado por uma GitHub Action ao receber a label `pronta`, confere a história e as sub-issues contra esses modelos. Hooks `PreToolUse` do Claude Code (scripts shell em `.claude/hooks/`) bloqueiam o que nunca pode acontecer. As skills `nova-historia` e `implementar-historia` em `.claude/skills/` descrevem a conversa de criação e o fluxo de execução.

**Tech Stack:** GitHub Issues (sub-issues e dependências nativas), GitHub Actions, `gh` ≥ 2.102, Python 3 (só a biblioteca padrão), bash, `jq`, hooks e skills do Claude Code.

**Spec:** `docs/superpowers/specs/2026-10-31-fluxo-por-issues-design.md`

## Global Constraints

- Texto de issues, skills, comentários, mensagens de bloqueio e scripts em português. O `AGENTS.md` continua em inglês.
- Nenhuma dependência Go ou npm nova. Python só com a biblioteca padrão. Os scripts shell só usam o que já existe na máquina e no runner: `bash`, `git`, `gh`, `jq`.
- Não mexer em `.remember/` nem em `.superpowers/`.
- As skills são autossuficientes: nada de referência a plugins instalados só na máquina do dono, como o superpowers.
- Labels exatas: `historia`, `subtarefa`, `pronta`. Branch das histórias: `historia/<número>-<slug>`.
- Seções exatas da história, nesta ordem: `## Problema`, `## Objetivo`, `## Decisões tomadas`, `## Decisões abertas`, `## Fora do escopo`, `## Critérios de aceite`, `## Referências`, `## Subtarefas`.
- Seções exatas da subtarefa, nesta ordem: `## O que muda`, `## Onde o fluxo passa`, `## Critérios de aceite e testes esperados`, `## Cuidados`.
- "Decisões abertas" pronta para implementar = o texto "Nenhuma", ignorando caixa, espaços, marcador de lista e ponto final.
- `pronta` vai só na história. Só o dono a adiciona.
- O merge é sempre do dono. Nada neste plano faz merge.

## Review Focus

1. **Hook bloqueando leitura legítima.** `gh issue list --label pronta`, `gh issue view 12 --json labels` e `gh search issues label:pronta` precisam passar. Só escrever `pronta` é bloqueado. Coberto na Task 2.
2. **Push da `main` disfarçado.** `git push` sem argumentos ou `git push -u origin HEAD` estando na `main`, `git push origin HEAD:main`, `git push origin main --force`: todos bloqueados. Já `git push origin historia/12-x` estando na `main` passa. Coberto na Task 2.
3. **Seção "preenchida" só com o comentário do modelo.** Uma seção cujo único conteúdo é o `<!-- ... -->` do modelo conta como vazia, e "Nenhuma." ou "- nenhuma" contam como "Nenhuma". Coberto na Task 1.
4. **História sem sub-issue, ou `pronta` numa subtarefa.** As duas recebem recusa, remoção da label e comentário. Coberto na Task 1.
5. **Checagem antes do PR sem `node_modules`.** O hook bloqueia com uma mensagem que diz o que rodar (`npm ci` em `frontend/`), em vez de um erro críptico. Coberto na Task 2.

---

### Task 1: Modelos de issue, validador e Action

**Files:**
- Create: `.github/ISSUE_TEMPLATE/historia.md`
- Create: `.github/ISSUE_TEMPLATE/subtarefa.md`
- Create: `.github/scripts/validar_issue.py`
- Test: `.github/scripts/test_validar_issue.py`
- Create: `.github/workflows/validar-issue-pronta.yml`

**Interfaces:**
- Produces:
  - `secoes_do_modelo(caminho: str) -> list[str]`: os títulos `## ` do modelo, em ordem, sem o `## `.
  - `problemas_da_historia(corpo: str, labels: list[str], subtarefas: list[dict]) -> list[str]`, em que cada subtarefa é `{"number": int, "body": str}`. Devolve mensagens em português; lista vazia significa válida.
  - CLI `python3 .github/scripts/validar_issue.py <número>`: lê a issue e as sub-issues com `gh issue view --json body,labels,subIssues` (e o corpo de cada sub-issue). Se houver problemas, remove `pronta` (`gh issue edit --remove-label pronta`), comenta a lista e sai com código 1. Se não houver, comenta "Validação ok" e sai com 0.

- [ ] **Step 1: Criar os modelos.** Front matter do GitHub com `name`, `about`, `labels` (`historia` ou `subtarefa`) e `title: ""`. Depois, as seções exatas das Global Constraints. Em cada seção, um comentário `<!-- ... -->` curto dizendo o que escrever, tirado das tabelas de `## Formato das issues` da spec. Em "Decisões abertas", o comentário diz para escrever "Nenhuma" quando não houver. Em "Onde o fluxo passa", diz "pontos de partida para ler, não código".

- [ ] **Step 2: Escrever os testes que falham** em `test_validar_issue.py` (`unittest`, carregando os modelos reais do repositório):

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

`historia_ok(...)` e `sub_ok(n, ...)` montam corpos a partir das seções dos modelos, com conteúdo de exemplo, e permitem trocar o conteúdo de uma seção ou omiti-la.

- [ ] **Step 3: Rodar e ver falhar.** `python3 -m unittest discover -s .github/scripts -v` → FAIL (`ModuleNotFoundError` ou `NameError`).

- [ ] **Step 4: Implementar `validar_issue.py`.** Para dividir o corpo em seções, usar os títulos `## `. Para julgar o conteúdo, remover os comentários HTML e os espaços. O caminho dos modelos é relativo à raiz do repositório (`Path(__file__).parents[2]`).

- [ ] **Step 5: Rodar e ver passar.** Mesmo comando → todos os testes OK.

- [ ] **Step 6: Criar a Action.** Disparo `on: issues: types: [labeled]`, com `if: github.event.label.name == 'pronta'`, `permissions: issues: write, contents: read`. Passos: `actions/checkout`, depois `python3 .github/scripts/validar_issue.py ${{ github.event.issue.number }}` com `GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}` e `GH_REPO: ${{ github.repository }}`. Comentário no topo do arquivo: eventos de issue rodam a versão do workflow que está na branch padrão, então a Action só vale depois do merge.

- [ ] **Step 7: Commit.**

```bash
git add .github
git commit -m "feat: modelos de issue e validação da label pronta"
```

### Task 2: Hooks do Claude Code

**Files:**
- Create: `.claude/settings.json`
- Create: `.claude/hooks/guarda-bash.sh`
- Create: `.claude/hooks/guarda-migrations.sh`
- Test: `.claude/hooks/testar-hooks.sh`

**Interfaces:**
- Consumes: nada das outras tasks.
- Produces: o contrato dos hooks do Claude Code. O JSON do evento chega pela entrada padrão (`tool_name`; `tool_input.command` no Bash, `tool_input.file_path` no Edit e no Write; `cwd`). Saída 0 deixa passar. Saída 2 bloqueia, e o que sair em stderr é mostrado ao Claude.

- [ ] **Step 1: Escrever o teste que falha** `testar-hooks.sh`. Ele monta o JSON de cada caso, chama o hook e confere o código de saída. Os casos usam um repositório git temporário quando precisam de branch atual ou de `origin/main`. Casos obrigatórios:

| Hook | Entrada | Esperado |
|---|---|---|
| bash | `git push origin main` | 2 |
| bash | `git push origin HEAD:main` | 2 |
| bash | `git push --force origin main` | 2 |
| bash | `git push` estando na `main` | 2 |
| bash | `git push -u origin HEAD` estando na `main` | 2 |
| bash | `git push -u origin historia/12-ci` estando na `main` | 0 |
| bash | `git push` estando em `historia/12-ci` | 0 |
| bash | `gh pr merge 5 --squash` | 2 |
| bash | `gh api -X PUT repos/o/r/pulls/5/merge` | 2 |
| bash | `gh issue edit 12 --add-label pronta` | 2 |
| bash | `gh issue create --title x --label historia,pronta` | 2 |
| bash | `gh api -X POST repos/o/r/issues/12/labels -f "labels[]=pronta"` | 2 |
| bash | `gh issue list --label pronta` | 0 |
| bash | `gh issue view 12 --json labels` | 0 |
| bash | `gh issue edit 12 --add-label historia` | 0 |
| bash | `gh pr create ...` com checagens passando (stubs) | 0 |
| bash | `gh pr create ...` com `gofmt -l` listando arquivo (stub) | 2 |
| bash | `gh pr create ...` sem `frontend/node_modules` | 2, com stderr contendo `npm ci` |
| migrations | Edit em migration que existe na `origin/main` | 2 |
| migrations | Write de migration nova (`000010_x.up.sql`) | 0 |
| migrations | Edit fora de `backend/internal/database/migrations/` | 0 |

Para os casos de `gh pr create`, os comandos de checagem precisam poder ser trocados por stubs. O jeito sugerido: o hook lê de variáveis de ambiente (por exemplo `GUARDA_GOFMT`, `GUARDA_GOVET`, `GUARDA_LINT`) os comandos a rodar, com os reais como padrão.

- [ ] **Step 2: Rodar e ver falhar.** `bash .claude/hooks/testar-hooks.sh` → falhas, porque os hooks não existem.

- [ ] **Step 3: Implementar `guarda-bash.sh`.**
  - Ler o comando com `jq`. Se a entrada vier malformada, deixar passar com um aviso em stderr, para não travar a sessão.
  - Cada bloqueio explica em português o motivo e o que fazer. Por exemplo: "O merge é sempre do dono: abra o PR e pare".
  - Checagens antes do `gh pr create`, rodadas a partir da raiz do repositório:
    - `gofmt -l .` em `backend/` deve sair vazio;
    - `go vet ./...` em `backend/`;
    - `npm run lint` em `frontend/` deve sair com código 0 (avisos não bloqueiam).

- [ ] **Step 4: Implementar `guarda-migrations.sh`.** O caminho é relativo à raiz do repositório. Bloquear se o arquivo estiver em `backend/internal/database/migrations/` e existir em `origin/main` (`git cat-file -e origin/main:<caminho>`). A mensagem lembra a regra do `AGENTS.md`: criar o próximo par numerado.

- [ ] **Step 5: Registrar os hooks em `.claude/settings.json`.** `PreToolUse` com o matcher `Bash` para `guarda-bash.sh` e `Edit|Write|MultiEdit` para `guarda-migrations.sh`. O comando é `"$CLAUDE_PROJECT_DIR"/.claude/hooks/<script>`, com um timeout de pelo menos 300 s no `guarda-bash.sh` por causa do lint. Os scripts precisam de `chmod +x`.

- [ ] **Step 6: Rodar e ver passar.** `bash .claude/hooks/testar-hooks.sh` → todos os casos OK. Depois, numa sessão real do Claude Code nesse checkout, tentar `gh pr merge 999` e confirmar que vem a mensagem de bloqueio.

- [ ] **Step 7: Commit.**

```bash
git add .claude/settings.json .claude/hooks
git commit -m "feat: hooks que bloqueiam push na main, merge, label pronta e edição de migration aplicada"
```

### Task 3: Skill `nova-historia`

**Files:**
- Create: `.claude/skills/nova-historia/SKILL.md`

**Interfaces:**
- Consumes: os modelos da Task 1 (seções e comentários de orientação).
- Produces: histórias e subtarefas no GitHub com as labels `historia` e `subtarefa`, as subtarefas ligadas como sub-issues (`gh issue create --parent`), as dependências (`--blocked-by`) e a história incluída na issue "Roadmap" (Task 5).

- [ ] **Step 1: Escrever o `SKILL.md`.**
  - Front matter: `name: nova-historia` e uma `description` que faça o Claude carregar a skill quando o dono pedir para criar, escrever, detalhar ou quebrar uma história ou issue.
  - O corpo cobre, nesta ordem, o que está em `## Criação de histórias` da spec:
    1. Ler o `AGENTS.md`, as specs relevantes e o código antes de perguntar.
    2. Uma pergunta por vez ao dono, só sobre o que o repositório não responde.
    3. Preencher as seções a partir dos modelos em `.github/ISSUE_TEMPLATE/`, sem copiar a lista de seções para dentro da skill.
    4. Escrever as subtarefas pequenas o bastante para uma sessão de subagente, na ordem de execução, sem código pronto.
    5. Mostrar o rascunho completo e esperar o "ok" do dono.
    6. Criar no GitHub nesta ordem: a história, as subtarefas como sub-issues, as dependências, a lista "Subtarefas" no corpo da história e a inclusão no roadmap na posição que o dono indicar.
    7. Nunca adicionar `pronta`, e lembrar o dono de que essa aprovação é dele.
  - Incluir:
    - a regra "a história é a spec quando o assunto cabe nela" e o caso em que se cria um arquivo em `docs/superpowers/specs/`;
    - o critério para dividir em duas histórias: o PR ficaria grande demais para revisar de uma vez;
    - os anti-objetivos da spec que se aplicam: nada de código na issue, nada de decisão duplicada entre issue e spec.

- [ ] **Step 2: Verificar.** Reler o `SKILL.md` contra `## Criação de histórias` e `## Formato das issues` da spec: cada passo e cada regra têm uma instrução correspondente, e nenhum comando `gh` usado na skill inclui `pronta`.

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
- Consumes: as labels e os modelos da Task 1, os bloqueios da Task 2 (a skill não tenta contorná-los) e a issue "Roadmap" da Task 5.
- Produces:
  - o comentário de progresso, que começa com o marcador `<!-- progresso-historia -->` e traz a subtarefa concluída (`#N`), os commits, as decisões tomadas e a próxima subtarefa;
  - o PR, com `Closes #história` e `Closes #N` de cada subtarefa, a tabela "Critério de aceite | Evidência" e a seção "Não verificado".

- [ ] **Step 1: Escrever o `SKILL.md`.**
  - Front matter: `name: implementar-historia` e uma `description` que faça o Claude carregar a skill quando o pedido for implementar uma história, uma issue, uma subtarefa ou "a próxima" do roadmap.
  - O corpo segue os 9 passos de `## Fluxo de execução` da spec, com os comandos `gh` de cada um. Por exemplo, a próxima história é a primeira da issue "Roadmap" que esteja aberta, com `pronta` e `blockedBy` sem issue aberta, conferindo com `gh issue view --json`.
  - Incluir:
    - a lista de "Quando parar e perguntar";
    - a regra de decidir e registrar fora desses casos;
    - a retomada pelos comentários com o marcador;
    - o push do branch da história depois de cada subtarefa;
    - a ordem das subtarefas, que é a ordem de `subIssues`;
    - a definição de pronto do `AGENTS.md`;
    - "nunca fazer merge".
  - Deixar claro que, se um hook bloquear algo, a skill não tenta contornar: ela entende a mensagem e segue o que ela diz, ou pergunta ao dono.

- [ ] **Step 2: Escrever `implementador.md`.** É o modelo de briefing do subagente que implementa uma subtarefa.
  - **Entradas:** o texto da sub-issue, os trechos da história que se aplicam (critérios de aceite, fora do escopo, decisões), o que as subtarefas anteriores já fizeram e o branch.
  - **Pedidos:** ler primeiro o fluxo indicado em "Onde o fluxo passa", trabalhar com testes primeiro, rodar os testes que tocou, fazer commit referenciando `#N` e não criar subagentes.
  - **Relatório:** status (`FEITO`, `FEITO_COM_RESSALVAS`, `PRECISA_DE_CONTEXTO` ou `BLOQUEADO`), commits, testes rodados e dúvidas.

- [ ] **Step 3: Escrever `revisor.md`.** É o modelo de briefing do subagente que revisa.
  - **Entradas:** o texto da sub-issue, os trechos da história e o diff do intervalo de commits.
  - **Pedidos:** dar um veredito sobre cada critério de aceite com a evidência (teste ou trecho), apontar o que saiu do escopo, regras do domínio do `AGENTS.md` enfraquecidas e defeitos de correção, e não editar nada.
  - **Relatório:** `APROVADO` ou uma lista de achados com arquivo, linha e motivo.

- [ ] **Step 4: Verificar.** Reler os três arquivos contra `## Fluxo de execução`, `### Quando parar e perguntar` e `### Por regra` da spec: cada passo tem uma instrução, e nada pede para fazer merge, colocar `pronta` ou dar push na `main`.

- [ ] **Step 5: Commit.**

```bash
git add .claude/skills/implementar-historia
git commit -m "feat: skill implementar-historia"
```

### Task 5: `AGENTS.md`, labels e issue Roadmap

**Files:**
- Modify: `AGENTS.md` (seção `## Boundaries`)

**Interfaces:**
- Consumes: os nomes das skills das Tasks 3 e 4.
- Produces:
  - as labels `historia`, `subtarefa` e `pronta` no repositório;
  - a issue "Roadmap", fixada, que as duas skills usam.

- [ ] **Step 1: Apontar o fluxo no `AGENTS.md`.** Duas linhas em `## Boundaries`, em inglês:
  - o trabalho é organizado em histórias (issues com sub-issues); criar uma usa a skill `nova-historia`, implementar usa `implementar-historia`, e a ordem está na issue "Roadmap" fixada;
  - trabalho guiado por uma história não precisa de plano em `docs/superpowers/plans/`, porque a história e as subtarefas cumprem esse papel.

  Ajustar a linha que hoje manda escrever um plano para mudanças de vários passos, para que as duas regras não se contradigam.

- [ ] **Step 2: Criar as labels.** Usar `gh label create` com `--force` para ser idempotente, cada uma com cor e descrição em português:
  - `historia`: "Necessidade de ponta a ponta; vira um branch e um PR";
  - `subtarefa`: "Pedaço de uma história; sub-issue dela";
  - `pronta`: "Aprovada pelo dono para implementar (só na história)".

  Verificar com `gh label list`.

- [ ] **Step 3: Criar e fixar a issue "Roadmap".**
  - **Corpo:** uma explicação curta (a ordem da lista é a ordem de implementação; a próxima história é a primeira aberta, com `pronta` e sem bloqueio; mudar a ordem é editar a lista). Depois, uma seção "Histórias" ainda vazia e uma seção "Próximas, ainda sem issue" com os seis projetos de `## Primeiras histórias` da spec, em texto e na ordem. Por fim, uma seção "Fora da sequência" com a trilha visual (`docs/ux-ui/`).
  - Criar com `gh issue create` e fixar com `gh issue pin`. Verificar com `gh issue view <n> --json isPinned`.

- [ ] **Step 4: Commit.**

```bash
git add AGENTS.md
git commit -m "docs: AGENTS.md aponta para o fluxo por histórias"
```

### Task 6: PR deste projeto e primeira história (ao vivo com o dono)

Esta task não vai para um subagente: o controlador a faz com o dono presente.

- [ ] **Step 1: Definição de pronto.** Rodar `python3 -m unittest discover -s .github/scripts` e `bash .claude/hooks/testar-hooks.sh`. O resto do repositório não muda, então `make test` não é obrigatório; o PR diz isso.
- [ ] **Step 2: Abrir o PR** para a `main`. O próprio `gh pr create` passa pelo hook da Task 2, que é a primeira prova real dele. O corpo do PR traz:
  - o que foi entregue;
  - uma tabela ligando cada item de `## Entregável deste projeto` da spec à evidência;
  - um aviso de que a Action só roda depois do merge.

  Passar o link completo do PR ao dono.
- [ ] **Step 3: Criar a história do CI com a `nova-historia`**, conversando com o dono. Os pontos abertos de `## Primeiras histórias` são decididos aqui, por exemplo: Postman agora ou depois. O dono revisa o rascunho antes de qualquer criação. No fim, a história entra na seção "Histórias" do roadmap e sai de "Próximas, ainda sem issue".
- [ ] **Step 4: Validar a Action depois do merge.** Quando o dono fizer o merge e adicionar `pronta` à história do CI, conferir na aba Actions e nos comentários que a validação rodou e o resultado. Se não houver merge ainda, deixar registrado na resposta ao dono que este passo fica pendente.
