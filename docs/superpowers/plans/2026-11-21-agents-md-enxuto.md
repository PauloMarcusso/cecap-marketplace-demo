# Plano: AGENTS.md enxuto

**Objetivo:** cortar o `AGENTS.md` (25 KB, lido em toda sessão e por todo subagente) sem perder nenhuma regra.

**Como:**

1. Cada regra de domínio longa vai, com o texto sem mudança, para um arquivo em `docs/regras/`, um por tema. A única mudança é trocar referências relativas ("above", "below") pelo nome do arquivo.
2. No `AGENTS.md` fica, por tema, o que não pode ser enfraquecido (de onde vem o dado, quem pode, o que nunca aparece) e um link para o arquivo. As regras curtas e centrais ficam inteiras: bairro pelo CEP, perfil completo, bairro do anúncio, visibilidade de contato, fronteiras, confirmação de e-mail e histórico do admin.
3. O detalhe dos limites de tentativas, rota por rota, vai para `docs/regras/limites-de-tentativas.md`.
4. Skills e agentes que mandam ler ou atualizar "as regras do `AGENTS.md`" passam a apontar também para `docs/regras/`.

**Conferência:** cada parágrafo tirado do `AGENTS.md` aparece igual em algum arquivo de `docs/regras/` (script de comparação), e o dono revisa o diff do `AGENTS.md` regra por regra.

**Fora do escopo:** mudar regra, traduzir o texto movido, mexer em código.
