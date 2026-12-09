# Briefing: revisar uma subtarefa ou a história inteira

<!-- Parte variável do pedido ao agente `revisor` (.claude/agents/revisor.md, que guarda como
revisar, o checklist e o formato do relatório). Troque cada {...} e passe o texto, sem este
comentário, como `prompt`. Na revisão final, o escopo é a história inteira: todos os critérios
e o intervalo origin/main...HEAD. Na de subtarefa, {CRITERIOS} = os da própria subtarefa e, dos
da história, só os que ela entrega. -->

Revise o escopo e o intervalo abaixo, no branch `{BRANCH}`.

## O que foi pedido

{TEXTO_DA_SUBTAREFA_OU_HISTORIA}

## Da história, o que se aplica

**Critérios de aceite:**
{CRITERIOS}

**Fora do escopo:**
{FORA_DO_ESCOPO}

**Decisões tomadas:**
{DECISOES}

## Escopo e intervalo

Escopo: {ESCOPO} (subtarefa #N ou história #N inteira)
Intervalo a revisar: `{INTERVALO}` (`<base>..HEAD` na subtarefa; `origin/main...HEAD` na revisão final)
