# Fluxo de trabalho por issues — design

31 de outubro de 2026 · estado: rascunho para aprovação

> **Nota (2026-11-12):** a label `pronta` foi aposentada a pedido do dono no chat (história #151). O pedido do dono para implementar já é a aprovação; as menções a ela abaixo são históricas.

## Intenção

O MVP está na `main`. Daqui até o app ficar "pronto para produção" (ver `## Contexto`), o trabalho será organizado em **issues do GitHub** que o Claude Code consegue pegar e levar sozinho até a abertura do PR, sem se perder e sem inventar.

O dono do produto quer:

- **Saber sempre o que vem depois**, num roadmap fácil de alterar.
- **Escrever pouco por tarefa**, mas com issues claras o bastante para a LLM entender o problema, revisar o fluxo afetado e implementar da melhor forma.
- **Revisar pouco**: uma vez por entrega, não a cada pedaço.
- **Confiar na LLM**, disparando o trabalho em linguagem natural ("implemente a próxima história"), mas com **guardrails** que garantam que o trabalho é feito do jeito certo.

O modelo vem do projeto dos bairros (PR #4), que funcionou: tasks pequenas, cada uma revisada por um subagente, vários commits e **um PR só** para o dono revisar. A diferença é que as tasks saem do documento de plano e passam a viver nas issues.

## Contexto

- Objetivo do produto: abrir o app para cerca de 10 pessoas (família e amigos do dono), que vão fazer o fluxo completo. Ele precisa estar pronto para produção, não ser um beta com ressalvas.
- Projetos já combinados, nesta ordem: CI → conta (confirmação de e-mail e redefinição de senha) → OpenTelemetry → rate limit → LGPD. O deploy na AWS foi adiado. Há ainda uma trilha visual paralela, com o brief em `docs/ux-ui/`, e a falta de uma tela para editar o próprio bairro, apontada no review do PR #3. As decisões já tomadas sobre esses projetos estão em `## Primeiras histórias`.
- Executor: **só o Claude Code**. Não há outros agentes a considerar.
- Repositório **privado no plano gratuito** do GitHub: proteção de branch e rulesets não estão disponíveis (a API responde 403 pedindo GitHub Pro). As GitHub Actions estão disponíveis, com cota de minutos.
- `gh` 2.102 instalado, que cria e edita sub-issues (`--parent`, `--add-sub-issue`) e dependências (`--blocked-by`, `--add-blocked-by`) nativamente.
- Ainda não existe `.claude/` versionado nem `.github/` no repositório. O `.gitignore` já ignora `.claude/settings.local.json`.

## Objetivos

1. **Estrutura de issues em dois níveis.** A **história** é uma necessidade de ponta a ponta. A **subtarefa** é uma **sub-issue nativa** da história. Uma história gera um branch e um PR; o PR fecha a história e todas as subtarefas.
2. **Roadmap numa issue fixada**, com as histórias na ordem de implementação. Mudar a ordem é editar a lista.
3. **Formato fixo de issue**, com seções que bastem para a LLM implementar sem código pronto no texto (ver `## Formato das issues`).
4. **Execução disparada em linguagem natural** por uma skill do projeto, carregada automaticamente quando o pedido combina com ela ("implemente a próxima história", "implemente a história #12").
5. **Criação de histórias por uma segunda skill**, que conversa com o dono sobre o que estiver em aberto e cria a história e as subtarefas no formato combinado.
6. **Guardrails em camadas**, com prioridade para os mecânicos, que valem mesmo se a LLM se perder (ver `## Guardrails`).
7. **Retomada sem retrabalho:** se a sessão cair ou o contexto for resumido, outra sessão continua de onde a anterior parou, lendo a própria issue.

## Não-objetivos (agora)

- `/plan` (plan mode do Claude Code): **deixado de lado por decisão do dono.** O fluxo não depende dele.
- Quadro do GitHub Projects ou outra ferramenta visual.
- Um PR por subtarefa.
- Merge automático ou disparo automático de sessão quando uma issue recebe `pronta`.
- Suporte a outros agentes além do Claude Code.
- O CI em si: ele será a primeira história criada pelo fluxo novo (ver `## Primeiras histórias`).

## Anti-objetivos (seria fracasso mesmo funcionando)

- **Issue com código pronto.** A issue diz o quê e por quê; a LLM descobre o como lendo o fluxo atual.
- **A LLM inventando escopo**, "aproveitando" para mexer no que a história não pede, ou decidindo sozinha algo que estava marcado como aberto.
- **"Pronto" sem prova:** PR que afirma cumprir um critério sem um teste ou uma verificação que mostre isso.
- **A mesma decisão escrita em dois lugares** (issue e spec) e depois divergindo.
- **Um processo tão pesado que o dono pare de usar.** Criar uma história nova tem que ser uma conversa curta.
- Guardrails que atrapalhem o dono fora do Claude Code. Os hooks valem só nas sessões do Claude; o dono continua podendo fazer merge pela interface do GitHub.

## Decisões tomadas (pelo dono)

- **Histórias com sub-issues como subtarefas; um PR por história.** Se uma história ficar grande demais para revisar num PR, divide-se em duas histórias, nunca em PRs por subtarefa.
- **Roadmap numa issue fixada**, por ser o mais barato de manter.
- **Seções das issues** como em `## Formato das issues`.
- **Disparo em linguagem natural**, sem comando obrigatório, com guardrails.
- **Só o Claude Code** como executor.
- **O merge é sempre do dono.**

## Formato das issues

### História

| Seção | Conteúdo |
|---|---|
| Problema | O que dói hoje e para quem. |
| Objetivo | Como fica quando estiver pronto, do ponto de vista de quem usa. |
| Decisões tomadas | Regras já combinadas com o dono. |
| Decisões abertas | O que ainda falta decidir. **Precisa estar vazia** (texto "Nenhuma") para a história receber `pronta`. |
| Fora do escopo | O que não fazer. |
| Critérios de aceite | Comportamentos verificáveis, em lista. Cada um vira teste ou verificação e aparece no PR. |
| Referências | Spec, seções do `AGENTS.md`, guia de testes e PRs ou issues relacionados. |
| Subtarefas | As sub-issues, na ordem de execução. |

### Subtarefa

| Seção | Conteúdo |
|---|---|
| O que muda | O pedaço da história que ela entrega. |
| Onde o fluxo passa | Camadas, arquivos e funções como pontos de partida para ler. Nada de código a escrever. |
| Critérios de aceite e testes esperados | Inclusive os casos de erro. |
| Cuidados | Regras de domínio que não podem ser enfraquecidas, dependências e o que outra subtarefa já fez ou fará. |

### História e spec

A história **é a spec** quando o assunto cabe nela (CI, rate limit, a maioria dos casos). Um arquivo em `docs/superpowers/specs/` só se justifica para um tema grande ou com muito raciocínio a guardar, como o dos bairros. Nesse caso, a história aponta para a spec em "Referências" e não repete as decisões.

## Labels

- `historia`: a issue é uma história.
- `subtarefa`: a issue é uma subtarefa (sempre sub-issue de uma história).
- `pronta`: o dono aprovou a história, e com ela as subtarefas, para implementação. **Desde 2026-11-03 ela é opcional**: o pedido do dono para implementar já é a aprovação, e a `implementar-historia` não a exige. **Vai só na história**: um clique aprova o conjunto. **Só o dono adiciona essa label**; a skill de criação nunca a coloca, e um hook impede o Claude de colocá-la (o `gh` roda com o login do dono, então o GitHub não distingue quem pôs).

As labels já existentes no repositório (`bug`, `enhancement` etc.) continuam disponíveis e não fazem parte do fluxo.

## Roadmap

- Uma issue chamada "Roadmap", **fixada** no repositório.
- O corpo é uma lista de tarefas em que cada item referencia uma história (`- [ ] #12`). O GitHub mostra o estado de cada uma ao lado do link.
- **A ordem da lista é a ordem de implementação.** As dependências ficam nas próprias histórias ("bloqueada por").
- **A próxima história** é a primeira da lista que estiver aberta e sem nenhuma bloqueadora aberta. (Até 2026-11-03 também exigia `pronta`.)
- Itens de fora da sequência principal, como a trilha visual, ficam numa seção separada da issue.

## Fluxo de execução

Uma skill do projeto, `implementar-historia` em `.claude/skills/`, com uma descrição que faça o Claude carregá-la quando o pedido for implementar uma história, uma issue ou o próximo item do roadmap. O fluxo:

1. **Achar a história:** a indicada pelo dono ou a próxima do roadmap.
2. **Conferir se está completa:** nenhuma bloqueadora aberta, "Decisões abertas" igual a "Nenhuma", ao menos uma subtarefa e todas com as seções obrigatórias. Faltou algo: parar e dizer ao dono o quê.
3. **Retomar ou começar:** ler os comentários de progresso da história. Se houver trabalho anterior, continuar no branch existente a partir da primeira subtarefa sem registro de conclusão. Senão, criar o branch a partir da `main` atualizada.
4. **Ler o contexto:** história, subtarefas, referências e o `AGENTS.md`.
5. **Para cada subtarefa, em ordem:**
   - um subagente implementa a partir do texto da sub-issue;
   - outro subagente revisa contra os critérios de aceite, os cuidados e o "fora do escopo" da história;
   - o que a revisão apontar é corrigido;
   - o resultado vira um ou mais commits que referenciam a sub-issue;
   - o branch é enviado ao remoto (nunca a `main`), para que outra sessão ou outro clone consiga retomar;
   - um **comentário de progresso** na história registra a subtarefa, os commits e a próxima subtarefa.

   Uma subtarefa trivial pode ser feita direto, sem subagente, mas continua com revisão e com o comentário.
6. **Revisão final** do branch inteiro contra a história.
7. **Definição de pronto** do `AGENTS.md`: testes (com Postgres), lint e build, além do guia de testes e do Postman quando o contrato mudar. Enquanto não houver CI, tudo isso roda localmente.
8. **Abrir o PR** para a `main` com:
   - `Closes` da história e de cada subtarefa;
   - a tabela de evidências, com cada critério de aceite e o teste ou a verificação que o comprova;
   - o que não foi verificado.

   O link completo do PR vai na resposta ao dono (preferência registrada na memória do Claude).
9. **Não fazer merge.**

### Quando parar e perguntar, por regra

- Uma decisão que a história não resolve e que muda o que será construído.
- Conflito entre a issue e o código, o `AGENTS.md` ou uma spec.
- Necessidade de uma dependência Go ou npm nova (o `AGENTS.md` já exige perguntar).
- Migration que apaga ou reescreve dados.
- A história parece grande demais para um PR.

Fora desses casos, a skill decide, registra a decisão no comentário de progresso e segue. Uma decisão errada custa um retrabalho visível no PR; uma sessão parada esperando resposta custa o dia.

## Criação de histórias

Uma segunda skill do projeto, `nova-historia`, carregada quando o dono pede para criar, escrever ou detalhar uma história ou uma issue. Ela:

1. **Conversa com o dono**, uma pergunta por vez, até a história ter problema, objetivo, decisões e critérios de aceite. Ela lê o código e as specs antes de perguntar, para não perguntar o que o repositório já responde.
2. **Quebra a história em subtarefas** que caibam numa sessão de subagente, na ordem de execução.
3. **Mostra o rascunho ao dono antes de criar qualquer coisa** no GitHub.
4. **Cria no GitHub**, com as labels `historia` e `subtarefa`:
   - a história;
   - as subtarefas como sub-issues;
   - as dependências.

   Depois, coloca a história no roadmap na posição que o dono indicar. **Não adiciona `pronta`.**

Os modelos de issue em `.github/ISSUE_TEMPLATE/` são a fonte única das seções. A skill lê esses arquivos para montar os corpos, e o dono também pode usá-los pela interface do GitHub.

## Guardrails

### Mecânicos (funcionam mesmo se a LLM se perder)

| Guardrail | Onde |
|---|---|
| Bloquear `git push` para a `main` | hook `PreToolUse` do Claude Code |
| Bloquear `gh pr merge` | hook `PreToolUse` |
| Bloquear edição de migration que já existe na `origin/main` | hook `PreToolUse` em Edit e Write |
| Antes de `gh pr create`, rodar as checagens rápidas (`gofmt -l`, `go vet`, `npm run lint`) e bloquear se falharem | hook `PreToolUse` |
| Impedir o Claude de adicionar `pronta` (por `gh issue create`, `gh issue edit` ou `gh api`) | hook `PreToolUse` |
| Validar a história ao receber `pronta`: seções obrigatórias dela e de todas as sub-issues, "Decisões abertas" igual a "Nenhuma" e ao menos uma subtarefa. Se falhar, remover a label e comentar o que falta | GitHub Action em `issues: labeled` |
| Testes, lint e build em todo PR | GitHub Action de CI (primeira história) |

Os hooks ficam em `.claude/settings.json`, versionado, com os scripts em `.claude/hooks/`. Valem só nas sessões do Claude Code. Como não há proteção de branch, a trava contra merge depende desses hooks e da regra; o dono continua podendo fazer merge pela interface do GitHub.

### Por regra (instruções da skill)

- Conferir se a história está pronta antes de começar, e parar se não estiver.
- Revisar cada subtarefa por um subagente diferente do que implementou.
- Comentar o progresso na história depois de cada subtarefa.
- Montar a tabela de evidências no PR.
- Seguir a lista de quando parar e perguntar.

## Restrições

- Texto voltado ao usuário, comentários, issues e skills em português. O `AGENTS.md` continua em inglês, como o dono o deixou.
- Nenhuma dependência Go ou npm nova.
- Não mexer em `.remember/` nem em `.superpowers/`.
- O `AGENTS.md` recebe só um apontamento curto para o fluxo; o detalhe fica nas skills.
- As skills são autossuficientes: não dependem de plugins instalados só na máquina do dono, para funcionar em qualquer clone.

## Entregável deste projeto

Feito do jeito tradicional (plano em `docs/superpowers/plans/` e um PR), porque a infraestrutura de issues ainda não existe:

1. As labels `historia`, `subtarefa` e `pronta`.
2. Os modelos `.github/ISSUE_TEMPLATE/historia.md` e `subtarefa.md`.
3. A Action que valida `pronta`.
4. Os hooks em `.claude/settings.json` e `.claude/hooks/`.
5. As skills `implementar-historia` e `nova-historia`.
6. O apontamento no `AGENTS.md`, dizendo também que trabalho guiado por uma história não precisa de um plano em `docs/superpowers/plans/`: a história e as subtarefas cumprem esse papel.
7. A issue "Roadmap", criada e fixada. Ela começa com a história do CI e com uma seção "Próximas, ainda sem issue" que lista em texto os outros projetos de `## Primeiras histórias`, na ordem. Cada um vira link quando sua história for criada.

O projeto fecha com a **primeira história criada pela skill `nova-historia`: o CI**, numa conversa ao vivo com o dono, para validar o formato de ponta a ponta. Os pontos abertos do CI são decididos nessa conversa. A implementação do CI já é a primeira execução do fluxo novo.

## Primeiras histórias (depois do entregável)

Criadas com o dono pela `nova-historia`, a partir das decisões já tomadas:

| Ordem | História | Decisões já tomadas | Ainda abertas |
|---|---|---|---|
| 1 | CI | GitHub Actions; backend com Postgres de serviço e `TEST_DATABASE_URL`; frontend com testes, lint e build; em todo PR para a `main` | rodar o Postman contra o `make up` agora ou depois |
| 2 | Conta: confirmação de e-mail e redefinição de senha | quem não confirmou é tratado como visitante (vê o anúncio, não vê contato que exige conta, não publica); e-mails pelo SMTP existente | validade dos links, reenvio, contas do seed |
| 3 | Editar perfil e corrigir o bairro | mudar o CEP passa pela mesma consulta ao ViaCEP do cadastro | quais campos são editáveis |
| 4 | Observabilidade com OpenTelemetry | OpenTelemetry; Grafana `otel-lgtm` num profile `obs` do compose | o que instrumentar primeiro; dependências novas precisam de aprovação |
| 5 | Rate limit | cadastro, login, refresh e envio de e-mails; em memória por IP (uma instância só) | valores; resposta `429` com `Retry-After` |
| 6 | LGPD | por último; termos e política com aceite no cadastro | exclusão e exportação da conta |

O deploy na AWS continua adiado. A trilha visual entra na seção separada do roadmap.

## Decisões tomadas por mim (não pelo dono)

- **Nomes:** skills `implementar-historia` e `nova-historia`; labels `historia`, `subtarefa` e `pronta`; branch `historia/<número>-<slug>`.
- **Modelos de issue em Markdown, não formulários YAML**, porque a skill cria as issues pelo `gh` com o corpo pronto. Os formulários só ajudariam na interface web e gerariam cabeçalhos diferentes.
- **As checagens antes do PR são as rápidas.** O `make test` completo precisa do Docker e é lento; ele roda na definição de pronto da skill e depois no CI.
- **A retomada usa os comentários de progresso na história**, no lugar do ledger em arquivo que o projeto dos bairros usava, para valer em qualquer clone e ficar visível ao dono.
- **O entregável termina com a história do CI criada**, ao vivo com o dono, não com o CI implementado.
- **`pronta` só na história**, validando as subtarefas junto, e um hook que impede o Claude de colocá-la. Assim a aprovação custa um clique e continua sendo do dono.
- **O branch da história é enviado ao remoto depois de cada subtarefa**, para a retomada funcionar a partir dos comentários.
- **Com uma história, não há documento de plano**; o `AGENTS.md` passa a dizer isso.

## Deixado para quem construir

- O texto exato das skills, dos modelos e dos comentários, dentro do que está aqui.
- Como os hooks reconhecem os comandos (expressões, casos como `git push` sem argumentos estando na `main`) e a mensagem que mostram ao bloquear.
- A linguagem da Action de validação (shell com `gh` ou `actions/github-script`).
- O formato do comentário de progresso, desde que permita retomar sem ambiguidade.
- Quais modelos usar nos subagentes de implementação e revisão.
