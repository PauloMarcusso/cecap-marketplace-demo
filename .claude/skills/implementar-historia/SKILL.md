---
name: implementar-historia
description: Implementa uma história do GitHub (issue com label historia e subtarefas como sub-issues) de ponta a ponta até abrir o PR, rodar /code-review medium nele e comentar os achados validados. Use quando o dono pedir para implementar, fazer, pegar, começar ou continuar uma história, issue, subtarefa ou o próximo item do roadmap ("implemente a próxima história", "continue a história 12", "pegue o próximo do roadmap", "faça a issue 15"). Retoma pelos comentários de progresso, implementa e revisa cada subtarefa com subagentes, cumpre a definição de pronto e abre um PR só. Nunca faz merge, nunca dá push na main.
---

# Implementar história

Leva uma **história** (label `historia`) até um PR pronto para revisão. As **subtarefas** são as sub-issues nativas da história (label `subtarefa`). Uma história = um branch `historia/<número>-<slug>` = um PR, que fecha ela e as subtarefas.

O dono quer revisar pouco e confiar: sem escopo inventado, sem "pronto" sem prova, com progresso na issue para outra sessão continuar.

## Regras que valem o tempo todo

- **Nunca faça merge** (nem `gh pr merge`, nem `--auto`, nem `gh api`). O merge é sempre do dono.
- **Nunca dê push na `main`.** Todo trabalho vai no branch da história.
- **Não reescreva histórico já enviado** (nada de `--force` nem rebase de publicados): a retomada depende dos commits citados.
- **Se um hook bloquear um comando, não contorne.** Faça o que a mensagem diz; se não resolver, pare e pergunte ao dono.
- **O que a história pede, e os consertos pequenos que aparecerem no caminho.** O que estiver em "Fora do escopo" não se faz: foi o dono que tirou. Achou algo que merece conserto? Se for pequeno (sem mudar regra de domínio, contrato da API ou migration, e sem dependência nova), resolva aqui: commit separado com `Refs #<n-da-historia>`, teste que prove, registro em "Decisões tomadas" (comentário de progresso e PR). Se precisar de sessão própria, anote no PR e leve a proposta ao resumo. Todo achado válido tem destino: correção, proposta de história ou "Não verificado".
- **Prova para cada critério de aceite**: um teste ou uma verificação que você rodou. Sem prova, vai para "Não verificado".
- **Texto em português** em commits, comentários e PR.
- **Arquivos temporários** (corpos de comentário e de PR) ficam no diretório temporário da sessão.

## Quando parar e perguntar

Pare e pergunte ao dono, no chat, só nestes casos (além dos bloqueios dos passos):

- uma decisão que a história não resolve e que **muda o que será construído**;
- **conflito** entre a issue e o código, o `AGENTS.md` ou uma spec;
- necessidade de uma **dependência Go ou npm nova** (o `AGENTS.md` já exige perguntar);
- **migration que apaga ou reescreve dados**;
- a história parece **grande demais para um PR** (o dono resolve dividindo em duas histórias, nunca com um PR por subtarefa).

**Fora desses casos, decida, registre e siga.** Escolha a opção mais simples que respeita a história e o `AGENTS.md`, registre no comentário de progresso e no PR e continue: sessão parada custa mais que retrabalho.

## Custo: tokens e tempo

O limite de uso do dono é curto. O contexto do coordenador é o mais caro (cada turno o relê): ele fica magro e o trabalho pesado roda em subagentes:

- **Limite:** trabalho de mais de **3 chamadas de ferramenta** vai para um subagente.
- **O coordenador só faz** `gh` e `git`, despacha, lê relatórios e comenta. **Não faz:** editar código, docs ou Postman, explorar código, rodar testes ou a definição de pronto, corrigir achados, conferir o conjunto, rodar o `/code-review`, salvo dentro do limite acima.

- **Antes de despachar, só ponteiros (nomes e posições); quem lê o código é o implementador.** O briefing leva a issue, os critérios e os ponteiros. Um `grep` dos nomes que a issue cita basta; `Explore` só quando a issue não nomeia arquivos e a busca é ampla (o custo dele ainda não foi medido). O `{CONTEXTO}` registra a origem de cada ponteiro (issue, `grep`, `Explore`, diff da anterior). O `AGENTS.md` já está no contexto: não o releia nem o cole.

- **Modelo:** `sonnet` por padrão (implementar, revisar, corrigir, diagnosticar); `opus` só no implementador, se a primeira tentativa falhou ou a subtarefa junta migration com concorrência ou com visibilidade de contato, e no revisor, para migration, concorrência ou visibilidade de contato (para `opus`, passe `model` na ferramenta Agent, que precede o do agente). Os demais passos (conferência final do passo 6, correções dos passos 7 e 8, `/code-review` do passo 9) também usam `sonnet`. Os passos mecânicos locais (testes, lint, build, Postman: passo 7) vão para o agente `executor` (`haiku`; `subagent_type: executor`), que devolve sempre código de saída, última linha e contagem de SKIP. Resultado do executor sem essa evidência, errado ou ambíguo volta o passo para `sonnet`.

- **Uma revisão por mudança:** por subtarefa só o do passo 5b; o conjunto, uma vez, pelo `/code-review` (passo 9).

## 1. Achar a história

**O dono indicou uma issue** ("história #12"):

```bash
gh issue view <n> --json number,title,state,labels,parent,blockedBy,subIssues
```

- Label `historia`: é ela.
- Label `subtarefa`: a unidade de trabalho é a história-mãe (`parent`). Siga com ela; se a subtarefa pedida não for a próxima pela ordem (passo 3), pergunte ao dono antes.
- Nenhuma das duas: diga que não está no formato de história (`nova-historia` cria) e pare.

**O dono pediu "a próxima"**: ela vem do Roadmap, a issue **fixada** de título exato "Roadmap".

```bash
gh issue list --state open --search "Roadmap in:title" --json number,title,isPinned
```

Use a de `title` exato `Roadmap` e `isPinned` verdadeiro; se não houver exatamente uma, avise e pare.

```bash
gh issue view <n-do-roadmap> --json body --jq .body
```

A seção **"Histórias"** é uma lista ordenada `- [ ] #N título`; a ordem é a de implementação. Para cada item, em ordem:

```bash
gh issue view <N> --json number,title,state,labels,blockedBy
```

A próxima é a **primeira** `OPEN` sem issue aberta em `blockedBy.nodes`. Ignore as outras seções. Se nenhuma servir, diga ao dono por quê e pare.

## 2. Conferir se está completa

Diga qual história vai implementar e siga. O pedido do dono no chat é a aprovação. Confira, senão pare e diga o que falta:

- `state` igual a `OPEN` e a label `historia` (do passo 1);
- nenhuma issue aberta em `blockedBy.nodes`;
- o validador sem queixas:

```bash
python3 .github/scripts/validar_issue.py <n-da-historia> --somente-verificar
```

Precisa dar `Validação ok` (saída 0). Saída 1 lista o que falta. Saída 2 é falha ao consultar o GitHub: tente de novo uma vez; se persistir, pare e avise (nunca é "ok"). **Sempre com `--somente-verificar`**: sem a flag ele remove a label e comenta na issue, papel da Action. Não corrija a issue: é do dono.

## 3. Retomar ou começar

A árvore precisa estar limpa (`git status --porcelain` vazio); se não, pare e pergunte, sem descartar nem guardar mudanças do dono.

**A ordem das subtarefas é a ordem de `subIssues`:**

```bash
gh issue view <n-da-historia> --json subIssues --jq '.subIssues.nodes[] | "#\(.number) \(.state) \(.title)"'
```

**Os comentários de progresso** começam com o marcador `<!-- progresso-historia -->`:

```bash
gh issue view <n-da-historia> --json comments --jq '.comments[] | select(.body | startswith("<!-- progresso-historia -->")) | .body'
```

E o branch, se já existir:

```bash
git fetch origin
git branch -r --list "origin/historia/<n>-*"
git branch --list "historia/<n>-*"
gh pr list --state open --head historia/<n>-<slug> --json url
```

- **Já há PR aberto** para o branch: não abra outro. Diga ao dono o link e pare (se ele pediu ajustes, faça-os no mesmo branch).
- **Há comentários de progresso ou branch (remoto ou local)**: continue nele (`git switch historia/<n>-<slug>`, depois `git pull --ff-only` se houver branch remoto; se o local e o remoto divergiram, pergunte ao dono). As subtarefas concluídas são as que aparecem em alguma linha `Subtarefa concluída: #N`. Retome na **primeira subtarefa, na ordem de `subIssues`, sem essa linha**. Confira com `git log --oneline origin/main..HEAD`. Depois, procure **trabalho parcial** de uma sessão que caiu (veja abaixo).
- **Nada disso**: a `main` tem de estar sempre atualizada, então todo branch novo nasce da `origin/main` recém-buscada (`fetch` logo antes), nunca de uma `main` local atrasada. Slug: título em minúsculas, sem acentos, com hífens, até uns 40 caracteres.

```bash
git fetch origin
git switch --no-track -c historia/<n>-<slug> origin/main
```

**Trabalho parcial ao retomar.** A **base de retomada** é o último sha da linha `Commits:` do último comentário de progresso; sem comentário ainda, é `git merge-base origin/main HEAD`. Os commits parciais são:

```bash
git log --oneline <base-de-retomada>..HEAD
```

Lista vazia: a subtarefa começa do zero. Com commits: são dela (confira o `Refs #N`; se apontarem para outra, é conflito: pergunte ao dono). Cobre queda no meio da subtarefa ou entre o push (5e) e o comentário (5f). No passo 5 a base é a de retomada e os commits entram no `{TRABALHO_ANTERIOR}` (5a).

Subtarefa fechada sem registro de conclusão, ou `blockedBy` que contradiz a ordem de `subIssues`: pergunte ao dono.

## 4. Ler o contexto

Leia, antes da primeira subtarefa, só o que é da issue:

- a história inteira e o corpo de cada subtarefa (`gh issue view <N> --json number,title,body`);
- o que estiver em "Referências": PRs e issues (`gh pr view <N>`, `gh issue view <N>`). Specs, guia de testes e `AGENTS.md` viram ponteiros.

Não leia o código nem o `AGENTS.md`: conflito com eles aparece nos relatórios (`PRECISA_DE_CONTEXTO`, `BLOQUEADO`) e cai em "Quando parar e perguntar".

A história faz o papel de plano. Avalie se cabe num PR.

## 5. Para cada subtarefa, em ordem

Para a subtarefa `#N`, anote a **base** (`git rev-parse HEAD`) antes de começar; na retomada com commits parciais (passo 3), a base de retomada, nunca o `HEAD`, para a revisão incluir o trabalho anterior. Guarde a base de cada subtarefa: o diff da anterior é `<base-da-anterior>..<base-atual>`.

**a) Implementar.** Leia `implementador.md` (nesta pasta), troque cada `{...}` e passe o texto como `prompt` do agente `implementador` (`subagent_type: implementador`). Em `{CRITERIOS_DA_HISTORIA}` vão só os critérios da história que esta subtarefa entrega (os de outras subtarefas ficam de fora). Em `{CONTEXTO}` vão o texto da issue e os **ponteiros** (seções do `AGENTS.md`, arquivos de `docs/regras/` e do guia, contrato da API das anteriores) e os arquivos de partida: de uma subtarefa anterior, `git diff --name-only <base-da-anterior>..<base-atual>` (na retomada, sem as bases, os shas da linha `Commits:` do comentário de progresso da subtarefa anterior, do mais antigo ao mais recente: `git diff --name-only <primeiro-sha>^..<último-sha>`); senão, `arquivo:linha` e teste vizinho achados por `grep` de nomes citados na issue ou por um `Explore` (veja "Custo"). Ponteiro, nunca resumo do código. Em `{TRABALHO_ANTERIOR}` vão as subtarefas já concluídas com seus shas e, na retomada, os commits parciais desta subtarefa (sha e assunto) com o pedido de **continuar a partir deles, sem refazer**. Se os parciais já cobrem todos os critérios, pule para a revisão. Modelo: ver "Custo".

**Reuso do implementador, só em trabalho de skills, agentes e docs do fluxo** (tarefas de texto, contexto pequeno). Guarde o id do agente que vem no resultado do despacho; nas subtarefas seguintes do mesmo tipo, continue o mesmo por `SendMessage` (ferramenta adiada: `ToolSearch` com `select:SendMessage`; alcança também agentes em segundo plano, pelo id) só se a subtarefa anterior tocou poucos arquivos (até uns 5 em `git diff --name-only <base-da-anterior>..<base-atual>`) e o agente respondeu em poucos turnos (heurística provisória, até haver medição); senão, agente novo. Subtarefa mista (texto de skill e código) conta como backend/frontend: agente novo; na dúvida, agente novo. **Em backend e frontend, um agente novo por subtarefa**, com os ponteiros do briefing: um agente reaproveitado relê o contexto acumulado a cada turno e, em backend, isso custou mais que uma descoberta nova; até haver medição em backend, não se reaproveita. A mensagem de continuação repete o briefing com o que muda: número (`Refs #N`), texto e critérios da nova subtarefa, o "Fora do escopo" e as decisões que valem, e o que a anterior tocou (arquivos pelo intervalo acima). Se o agente não existir mais, despache de novo com `{TRABALHO_ANTERIOR}` e os commits parciais. O revisor é sempre outro agente e nunca é reaproveitado. Conforme o status do relatório (vale também para o reaproveitado):

- `FEITO`: siga para a revisão.
- `FEITO_COM_RESSALVAS`: leia as ressalvas; resolva o que for simples ou leve à revisão.
- `PRECISA_DE_CONTEXTO`: dê o contexto que falta (por `SendMessage` ao agente reaproveitado; despacho novo, ao agente novo). Se a dúvida for um caso de "Quando parar e perguntar", pergunte ao dono.
- `BLOQUEADO`: entenda o motivo. Mude algo (mais contexto, modelo mais capaz, pedaço menor) antes de despachar de novo; não repita o mesmo pedido. Se for caso de perguntar, pergunte.

**Subtarefa trivial** (até 3 chamadas de ferramenta, sem regra de domínio nem migration) pode ser feita por você, seguindo o `.claude/agents/implementador.md`; segue com revisão e comentário.

**b) Revisar.** Despache um revisor só quando o diff da subtarefa tocar regra de domínio, autenticação, visibilidade de contato, migration, lógica de backend, sessão/token no frontend ou skill, agente, hook ou CI (mudam os portões do próprio fluxo). Nesse caso, leia `revisor.md` (nesta pasta), preencha com a subtarefa, os trechos da história e o intervalo `<base>..HEAD` (`{CRITERIOS}` = os critérios da subtarefa mais os critérios da história que ela entrega; o que outra subtarefa cobre não entra), e despache um subagente **novo** (`subagent_type: revisor`), nunca o que implementou nem um revisor anterior. Modelo: ver "Custo".

Nos demais casos (só frontend sem sessão/token, seed, docs, Postman), confira pelo relatório que cada critério tem teste ou verificação rodada e anote `Revisão: conferida pelo coordenador`. O `/code-review` do passo 9 revê o conjunto.

**c) Corrigir.** Se a revisão trouxer achados, corrija (direto só se couber em até 3 chamadas; senão, nas subtarefas em que o reuso vale (skills, agentes, docs), o agente reaproveitado, com os achados na mensagem; em backend e frontend, agente novo com os achados no briefing, em `{TRABALHO_ANTERIOR}`) e revise de novo o intervalo inteiro da subtarefa. Quem corrige um achado e já implementou carrega o raciocínio dele: em qualquer ramo (inclusive a correção direta) a re-revisão é sempre por revisor novo. Só descarte achado com evidência (passo 9) e registre-a no comentário.

**d) Commits.** Cada commit referencia a subtarefa com a linha `Refs #N` na mensagem (o fechamento fica para o PR). Confira com `git log --oneline <base>..HEAD`.

**e) Enviar o branch** ao remoto, para outra sessão ou outro clone conseguir retomar. Só o branch da história, nunca a `main`:

```bash
git push -u origin historia/<n>-<slug>
```

**f) Comentar o progresso na história.** Grave o corpo num arquivo temporário e publique:

```bash
gh issue comment <n-da-historia> --body-file <arquivo-temporario.md>
```

O formato é fixo, para a retomada não ter ambiguidade:

```markdown
<!-- progresso-historia -->
Subtarefa concluída: #N <título>
Branch: historia/<n>-<slug>
Commits: <sha curto> <assunto>, <sha curto> <assunto>
Revisão: aprovada (<achados corrigidos, em uma linha, ou "sem achados">) | conferida pelo coordenador
Decisões tomadas: <cada decisão e o motivo, ou "Nenhuma">
Próxima subtarefa: #M <título> (ou "Nenhuma: falta conferência final e PR")
```

Em `Commits:`, todos os da subtarefa (`git log --reverse --oneline <base>..HEAD`), do mais antigo ao mais recente: o último sha é a base de retomada.

## 6. Conferência final

Com todas as subtarefas concluídas, despache **um subagente** para conferir o conjunto, com a história, os critérios e os comentários de progresso. Ele devolve só "critério -> evidência" e o que corrigiu:

- **Cada critério de aceite da história tem evidência**, tirada dos relatórios e dos comentários de progresso. Critério sem evidência: resolva antes do PR ou leve a "Não verificado".
- **O `AGENTS.md` acompanha a história:** regra de domínio nova, rota com ou sem limite, a lista de designs prontos. O contrato detalhado vai no arquivo do tema em `docs/regras/` (ou num novo) e o resumo do que não pode ser enfraquecido vai no `AGENTS.md`. Se faltar, ele atualiza.
- **Guia de testes e Postman** batem com o contrato final da API, quando ele mudou.

O que ele corrigir: commit com `Refs #<n-da-historia>` e push.

## 7. Definição de pronto

O CI é dono da suíte inteira ("Definition of done", item 4 do `AGENTS.md`). Localmente roda só o que pega erro barato, por **um subagente `executor`** (`subagent_type: executor`, veja "Custo"), que devolve `Resultado: passou | falhou` e, por comando, código de saída, última linha e SKIP (ou `não rodou: <motivo>`). O pedido ao executor lista os comandos completos; em teste Go ele roda **sempre** com `-v` (ou `-json`) para contar o SKIP, e em teste de repositório inclui `docker compose up -d --wait postgres` (na raiz) e `TEST_DATABASE_URL="postgres://cecap:cecap@localhost:<POSTGRES_PORT do .env, padrão 5432>/cecap_test?sslmode=disable"` (sem os dois, esses testes são pulados em silêncio); ele para os containers que subiu. Você confere o SKIP: `passou` com SKIP > 0 em testes de repositório, ou `SKIP: n/d` (contagem não obtida, nunca zero), não conta como verificado e vai para "Não verificado":

- **Testes focados** do que mudou: o pacote Go ou os arquivos do Vitest tocados.
- **Backend alterado:** `gofmt -l .` vazio e `go vet ./...` limpo em `backend/` (o hook do `gh pr create` confere de qualquer forma).
- **Frontend alterado:** `npm run lint` e `npm run build` em `frontend/`, sem erros novos.
- **Contrato da API, contas do seed ou bairros mudaram:** atualize `docs/testing/GUIA-DE-TESTES.md` e a collection do Postman em `docs/testing/postman/`. O CI não roda o Postman: rode a collection só se o contrato mudou, uma vez.

**Exceção, suíte completa local** (`make test`, ou `go test ./...` com `TEST_DATABASE_URL` e `npm test -- --run`): a história tem **migration**, **concorrência** (travas, transações simultâneas) ou muda o **contrato da API**. Sem `TEST_DATABASE_URL` os testes de repositório são pulados: **não** é verificado (teste pulado não conta).

**Um passo pesado por vez** (suíte, build, Postman, containers), nunca em paralelo. Os subagentes param os containers que subiram (`docker compose stop`, sem `make reset`); ao fim, confira com `docker compose ps` e pare o que sobrou.

Falhou algo (ou o executor veio sem a evidência): correção ou nova rodada por subagente (modelo: ver "Custo"); commit, push, rode de novo. O que não rodou vai para "Não verificado" no PR.

## 8. Abrir o PR

Modelo (corpo em arquivo temporário):

```markdown
Closes #<n-da-historia>
Closes #<n-subtarefa-1>
Closes #<n-subtarefa-2>

## O que muda

<duas a cinco linhas, do ponto de vista de quem usa>

## Critérios de aceite

| Critério de aceite | Evidência |
|---|---|
| <critério, como está na história> | <teste (nome e arquivo) ou verificação (comando e resultado)> |

## Decisões tomadas durante a implementação

<as dos comentários de progresso, ou "Nenhuma">

## Não verificado

<o que não foi rodado ou comprovado, e por quê; ou "Nada">
```

Uma linha `Closes` para a história e para **cada** subtarefa; a tabela traz os critérios da história e os das subtarefas que ela não cobre.

```bash
gh pr create --base main --head historia/<n>-<slug> --title "<título da história>" --body-file <arquivo-temporario.md>
```

Se o hook bloquear, siga a regra do início.

Acompanhe o CI você mesmo, depois do `/code-review` e a cada push, com um comando só: `gh pr checks <n-do-pr> --json name,state,bucket`. `pending` não é passou: aguarde com `gh pr checks <n-do-pr> --watch` (se estourar o limite de 10 min do Bash em primeiro plano, rode de novo ou em segundo plano) ou olhe de novo; nunca conte `pending` como passou. CI vermelho não é pronto: diagnostique e corrija por subagente (modelo: ver "Custo"). Se ainda rodar no resumo: "Não verificado".

**Comece a resposta com o link completo do PR** e repita-o no resumo final, com o "Não verificado" e as decisões.

## 9. Revisar o PR com `/code-review medium`

Após abrir o PR, despache **um subagente novo** que roda a skill `code-review` com os argumentos `medium <n-do-pr>`, sem `--comment` e sem `--fix`, e devolve **só os achados** (arquivo, linha, defeito, cenário de falha). Validar, corrigir e comentar é com você, abaixo.

**Validar cada achado antes de corrigir.** Todo achado do `/code-review` é real até você provar o contrário lendo o código: nenhum é descartado por suposição, pelo arquivo em que está ou por parecer de outra história. Estar fora do diff não é motivo para deixar de validar nem de aplicar. Para cada um, abra o trecho, reproduza o cenário de falha e anote a evidência. Classifique:

- **Aplicar:** o problema existe e cabe nesta sessão sem mudar regra de domínio, contrato da API ou migration, e sem dependência nova. Vale também para código fora do diff.
- **História nova:** o problema existe, mas a correção é grande demais para esta sessão ou muda regra de domínio, contrato da API ou migration. Registre no comentário do PR (defeito, evidência, por que é grande) e proponha a história no resumo (`nova-historia`). Se mudar regra de domínio, pergunte ao dono antes.
- **Não procede:** só com evidência (registre-a no comentário) de que o problema não existe (o trecho que o impede, o teste que passa, o commit que já o corrigiu) ou de que o achado contraria o `AGENTS.md` ou uma spec (cite a regra), ou de que está em "Fora do escopo" da história (cite a linha). "Fora do diff", "parece de outro PR" e "não conferi" não são motivos. Sem validar, o achado vai para "Não verificado" do PR e do resumo, com o motivo.

**Aplique os achados "Aplicar"** como no passo 5 (implementador; direto só dentro do limite; a re-revisão é por revisor novo, veja 5c): commit com `Refs #<n-da-historia>`, testes de novo, `git push`. Se cair em "Quando parar e perguntar", pergunte antes.

**Comentar no PR** depois do push, para os shas existirem no remoto, com `gh pr comment <n-do-pr> --body-file <arquivo-temporario.md>`. Um único comentário, com:

- cada achado, com arquivo e linha;
- para os aplicados: a solução aplicada e o sha do commit;
- para os de "História nova": o defeito, a evidência e por que não cabe aqui;
- para os "Não procede": a evidência, em uma ou duas frases. Afirme só o que verificou.

**Se a revisão não rodar** (erro, GitHub inacessível), registre o motivo em "Não verificado" do PR e do resumo.

## 10. Não fazer merge

O trabalho termina com o PR aberto e revisado: sem merge, sem auto-merge, sem fechar issues à mão. O PR as fecha no merge do dono.
