---
name: nova-historia
description: Cria uma história (issue com subtarefas) no GitHub a partir de uma conversa curta com o dono. Use quando o dono pedir para criar, escrever, detalhar, especificar ou quebrar uma história, uma issue, uma tarefa ou um item do roadmap ("crie a história do CI", "detalhe a próxima do roadmap", "escreva uma issue para editar o bairro", "quebre isso em subtarefas"). Lê o repositório, pergunta uma coisa por vez, mostra o rascunho, e só depois cria a história, as subtarefas como sub-issues, as dependências e a entrada no roadmap.
---

# Nova história

Transforma uma ideia do dono em uma **história** (label `historia`) com **subtarefas** (label `subtarefa`, sub-issues nativas da história) e a coloca no **Roadmap**. Depois dela, outra skill (`implementar-historia`) pode implementar a história sozinha, então o texto tem que bastar para quem não participou da conversa.

A conversa precisa ser curta. O dono quer escrever pouco: você lê, propõe e pergunta só o que falta.

## Regras que valem o tempo todo

- **Uma pergunta por vez**, só sobre o que o repositório não responde. Sempre que der, ofereça uma recomendação e deixe o dono confirmar ou trocar.
- **Nada é criado no GitHub antes do "ok" do dono** sobre o rascunho completo.
- **A ordem da lista "Histórias" do Roadmap é a ordem de implementação.** Cada história nova revisa a prioridade da lista inteira (passo 6), nunca só entra no fim.
- **Sem código na issue.** A issue diz o quê e por quê. Como fazer é descoberto por quem implementa, lendo o fluxo atual. Nomes de arquivos, camadas e funções entram só como pontos de partida para ler.
- **Sem decisão duplicada.** Cada decisão mora em um lugar só (a história ou a spec). Se houver spec, a história aponta para ela e não repete o conteúdo.
- **Texto em português**, como o resto do produto.

## 1. Ler antes de perguntar

Antes da primeira pergunta, leia:

- `AGENTS.md` (regras de domínio, arquitetura, definição de pronto) e, do tema da história, o arquivo em `docs/regras/`;
- as specs e os planos relevantes em `docs/superpowers/` (os nomes têm data; confira se não estão obsoletos);
- o código do fluxo afetado e os testes que o cobrem;
- o que já existe de relacionado: `gh issue list --state all --label historia --json number,title,state`.

**Primeiro, ache e valide o Roadmap**, antes de conversar, de rascunhar ou de escrever qualquer coisa no GitHub. Ele é a issue **fixada** de título exato "Roadmap":

```bash
gh issue list --state open --search "Roadmap in:title" --json number,title,isPinned
```

Fique com a que tem `title` exatamente igual a `Roadmap` e `isPinned` verdadeiro. Precisa haver **exatamente uma**. Se não houver nenhuma, ou houver mais de uma, avise o dono e **pare**: não crie a issue, não escolha por semelhança e não crie nada no GitHub. Com uma só, guarde o número e leia o corpo (`gh issue view <n-do-roadmap> --json body --jq .body`) para conhecer as seções e a ordem atual.

Se o dono apontou um item de "Próximas, ainda sem issue" no Roadmap, as decisões já tomadas e as abertas daquele item são o ponto de partida.

## 2. Conversar

Pergunte, uma por vez, até a história ter **problema, objetivo, decisões tomadas, decisões abertas resolvidas, fora do escopo e critérios de aceite**. Não pergunte o que o código ou a spec já respondem; cite o que você encontrou e peça só a confirmação.

Toda decisão aberta precisa ser resolvida na conversa, ou ficar registrada como aberta (a história então não poderá ser implementada até ser resolvida). Não decida sozinho o que muda o que será construído.

## 3. A história é a spec (ou aponta para uma)

- Se o assunto cabe na história (CI, rate limit, a maioria dos casos), **a história é a spec**: ponha as decisões nela e não crie arquivo em `docs/superpowers/specs/`.
- Só crie uma spec nesse diretório para um tema grande ou com muito raciocínio a guardar. Nesse caso, a spec guarda as decisões, a história aponta para ela em "Referências" e não as repete. Combine isso com o dono antes de escrever a spec.

## 4. Dividir em duas histórias, se preciso

Se o PR ficaria **grande demais para o dono revisar de uma vez**, proponha duas (ou mais) histórias, cada uma entregando valor sozinha e com a ordem e a dependência entre elas (`--blocked-by`). Nunca resolva isso com um PR por subtarefa: uma história gera um branch e um PR.

## 5. Escrever o rascunho

**Seções: leia os modelos, não copie a lista daqui.** A fonte única são `.github/ISSUE_TEMPLATE/historia.md` e `.github/ISSUE_TEMPLATE/subtarefa.md`. Leia os dois arquivos, use exatamente os cabeçalhos `##` deles e siga o comentário de orientação de cada seção (remova os comentários `<!-- -->` no texto final). O validador confere esses cabeçalhos, então não os renomeie nem omita. **Toda seção recebe conteúdo**: o validador rejeita seção vazia, então quando não houver o que dizer escreva "Nenhum" ou "Nenhuma".

**Subtarefas:**

- pequenas o bastante para um subagente implementar numa sessão;
- na **ordem de execução**, cada uma entregando algo que se possa testar;
- com os critérios de aceite e os casos de erro dentro dela;
- sem código pronto: "Onde o fluxo passa" aponta onde ler, não o que escrever;
- toda a história precisa de ao menos uma.

**Critérios de aceite da história:** comportamentos verificáveis, cada um viável como teste ou verificação, porque o PR vai mostrar a prova de cada um. Evite critério vago ("funciona bem").

**Título:** curto, em português, descrevendo o resultado (a história) ou o pedaço entregue (a subtarefa).

## 6. Revisar a prioridade do Roadmap

A lista "Histórias" é o que o dono lê para saber o que vem a seguir. Toda história nova passa por esta revisão.

1. Parta da lista atual do Roadmap (passo 1), sem as histórias fechadas, e inclua a nova.
2. Ordene assim:
   - **Dependência primeiro:** nenhuma história fica antes da que a bloqueia.
   - **Prioridade do dono:** entre as que podem andar, a ordem que ele indicar. Sem indicação, proponha uma e diga o motivo em uma frase, por exemplo "destrava outras histórias" ou "é menor e dá para começar já".
3. Leve a ordem proposta ao rascunho (passo 7). A ordem também depende do "ok" do dono.

## 7. Mostrar o rascunho e esperar o "ok"

Mostre ao dono, no chat:

- o título e o corpo completos da história;
- o título e o corpo completos de cada subtarefa, na ordem;
- as dependências (`bloqueada por`) entre histórias e entre subtarefas;
- a lista "Histórias" do Roadmap completa, na ordem proposta pelo passo 6, com a nova marcada e as histórias que mudaram de posição;

Pergunte se aprova ou o que mudar. Ajuste e mostre de novo se mudar algo relevante. **Só continue com um "ok" claro.**

## 8. Criar no GitHub

Grave os corpos em arquivos temporários (use o diretório temporário da sessão, não o repositório) e crie nesta ordem. Anote cada número retornado.

**a) A história.** Na seção "Subtarefas" ponha provisoriamente o texto `A preencher após criar as subtarefas.`; ela é preenchida no passo (d).

```bash
gh issue create --label historia --title "<título>" --body-file <corpo-da-historia.md>
# se outra história a bloqueia, acrescente: --blocked-by <n-da-bloqueadora>
```

**b) As subtarefas, na ordem de execução**, como sub-issues da história:

```bash
gh issue create --label subtarefa --parent <n-da-historia> --title "<título>" --body-file <corpo-da-subtarefa.md>
```

**c) As dependências** que a ordem sozinha não expressa, por exemplo uma subtarefa que só pode começar depois de outra, ou uma história que depende de outra história:

```bash
gh issue edit <n> --add-blocked-by <n-da-bloqueadora>
```

**d) A lista "Subtarefas" no corpo da história.** O validador exige essa seção não vazia, então troque o texto provisório pela lista das sub-issues, na ordem de execução, e atualize o corpo:

```markdown
- #<n1> <título 1>
- #<n2> <título 2>
```

```bash
gh issue edit <n-da-historia> --body-file <corpo-da-historia-atualizado.md>
```

**e) O Roadmap** validado no passo 1. Leia o corpo de novo (outra história pode ter sido criada desde então) com `gh issue view <n-do-roadmap> --json body --jq .body` e edite uma cópia:

- a seção **"Histórias"** é uma lista ordenada `- [ ] #N título`; a **ordem é a ordem de implementação**. Reescreva a lista na **ordem aprovada no passo 6**, com a nova história incluída, e as histórias fechadas fora dela; se a seção tiver uma linha provisória (como "Nenhuma história criada ainda."), **remova-a**;
- se a história estava na seção **"Próximas, ainda sem issue"** (lista em texto), **remova essa linha**;
- não altere "Fora da sequência" nem o resto do texto.

```bash
gh issue edit <n-do-roadmap> --body-file <corpo-do-roadmap-atualizado.md>
```

## 9. Conferir e fechar

Confira o resultado sem alterar nada:

```bash
gh issue view <n-da-historia> --json number,title,labels,subIssues,blockedBy
python3 .github/scripts/validar_issue.py <n-da-historia> --somente-verificar
```

O resultado esperado é `Validação ok`. Qualquer queixa (seção ausente ou vazia, sem subtarefa, subtarefa incompleta) significa que o rascunho está incompleto: corrija o corpo com `gh issue edit` e confira de novo. A única queixa aceitável é "Decisões abertas" diferente de "Nenhuma", e só se o dono sabe que a história ainda não poderá ser implementada; diga isso a ele.

Responda ao dono com:

- o link completo da história e de cada subtarefa;
- a lista "Histórias" do Roadmap, na ordem atual, para o dono ver o que vem a seguir;
- o lembrete: **a aprovação é dele**. Quando estiver satisfeito com o texto, é só pedir para implementar a história (`implementar-historia`).
