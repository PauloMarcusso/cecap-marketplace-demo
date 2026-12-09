# Design system do Cecap Marketplace

Fonte da verdade dos tokens visuais. Os valores moram em `frontend/src/index.css` (variáveis CSS em `:root`) e ganham nomes do Tailwind em `frontend/tailwind.config.ts`. Os componentes usam os nomes do Tailwind, nunca hex soltos nem cores do Tailwind padrão (`gray-*`, `red-*`).

Direção visual: "modernismo de bairro" do brief (`docs/ux-ui/cecap-visual-ux-ui-brief-en.md`). O conteúdo (fotos e títulos dos anúncios) é o protagonista; a interface é calma, quente e precisa. Referências de princípio, não de layout: hierarquia tipográfica forte (Stripe, Vercel), espaçamento exato e animação discreta (Linear), cantos e componentes amigáveis (Airbnb, Notion).

## Cor

### Neutros (quentes, levemente esverdeados)

| Token | Hex | Uso |
| --- | --- | --- |
| `neutral-50` = `canvas` | #F7F6F2 | Fundo da página |
| `neutral-100` | #EFEDE7 | Fundo de área sem foto, hover sobre canvas |
| `neutral-200` | #E3E0D7 | Esqueletos, divisores suaves |
| `neutral-300` = `line` | #D8D5CB | Borda de cartão e divisor |
| `neutral-400` | #B4B5AC | Ícone desativado, decoração |
| `neutral-500` = `line-strong` | #8A9088 | Contorno de campo (3:1, mínimo para componente). **Nunca texto.** |
| `neutral-600` = `ink-muted` | #5E655E | Texto secundário, metadados |
| `neutral-700` | #454B45 | Texto secundário com mais peso |
| `neutral-800` | #333833 | Reservado |
| `neutral-900` = `ink` | #252925 | Texto principal |
| `surface` | #FFFFFF | Cartões, cabeçalho, campos |

Use os papéis (`canvas`, `surface`, `ink`, `ink-muted`, `line`, `line-strong`) no código. Os números servem para tons intermediários raros (fundo sem foto, esqueleto).

### Primária e semânticas

| Token | Hex | Uso |
| --- | --- | --- |
| `primary` | #245B46 | Ação principal, seleção, marca |
| `primary-hover` | #1B4636 | Hover/pressionado da primária |
| `primary-light` | #E6F0EB | Fundo de destaque suave, hover de botão secundário |
| `primary-soft` | #B7D2C5 | Borda de destaque, decoração |
| `success` / `success-light` | #1F6B3A / #E7F3EA | Confirmações |
| `danger` / `danger-hover` / `danger-light` | #B3261E / #8F1D17 / #FCEBEA | Erros, ações destrutivas |
| `warning` / `warning-light` / `warning-line` | #6B4200 / #FFF4DB / #E8C66A | Avisos (`warning-line` só como borda) |
| `whatsapp` / `whatsapp-hover` | #157A3B / #0F6230 | Botão de conversar no WhatsApp |
| `chart-*` | ver config | Séries dos gráficos do admin, nunca texto |

Terracota (#BC6548) e amarelo (#E8C66A) do brief só entram como acento gráfico, nunca em texto.

### Contraste (WCAG 2.1, conferido em 20/11/2026)

| Texto / fundo | Razão | AA texto normal (4,5) |
| --- | --- | --- |
| `ink` / `canvas` | 13,65 | Passa |
| `ink-muted` / `canvas` | 5,55 | Passa |
| `ink-muted` / `surface` | 6,00 | Passa |
| `ink-muted` / `neutral-100` | 5,13 | Passa |
| branco / `primary` | 7,90 | Passa |
| `primary` / `canvas` | 7,30 | Passa |
| `primary` / `primary-light` | 6,78 | Passa |
| `success` / `success-light` | 5,71 | Passa |
| `danger` / `danger-light` | 5,67 | Passa |
| `danger` / `surface` | 6,54 | Passa |
| `warning` / `warning-light` | 7,99 | Passa |
| branco / `whatsapp` | 5,41 | Passa |
| `line-strong` / `surface` | 3,27 | Só componente (3:1) |

Estado nunca é só cor: seleção leva ícone de check ou `aria-pressed`, erro leva texto.

## Tipografia

Uma família: **Inter** variável (pesos 100–900), servida pelo próprio site em `frontend/public/fonts/` (recorte latino, 47 KB, licença OFL ao lado), com `font-display: swap` e `preload` no `index.html`. Sem Google Fonts: nenhum pedido a terceiros (LGPD). Se a Inter não carregar, cai na fonte do sistema. Recurso `cv11` ligado (a de um andar).

Escala modular (~1,2) sobre 16 px; altura de linha em múltiplos de 4 px; tamanhos grandes com espaçamento negativo.

| Classe | Tamanho / linha | Uso |
| --- | --- | --- |
| `text-xs` | 12 / 16 | Contadores, selos. Evitar para frases. |
| `text-sm` | 14 / 20 | Metadados, ajuda de campo, rodapé, tabelas do admin |
| `text-base` | 16 / 24 | Corpo, campos de formulário (16 px evita zoom no iPhone), botões grandes |
| `text-lg` | 18 / 28 | Título de card, subtítulo |
| `text-xl` | 20 / 28 | Preço no card, título de seção |
| `text-2xl` | 24 / 32 | Título de página no celular, preço no detalhe |
| `text-3xl` | 30 / 36 | Título de página no desktop |
| `text-4xl` | 36 / 40 | Abertura da home no celular |
| `text-5xl` | 44 / 48 | Abertura da home no desktop |

Pesos: 400 corpo; 500 rótulos, botões e links; 600 títulos de card e seção; 700 títulos de página e preço. Números de preço com `tabular-nums`.

## Espaçamento

Grade de 4 px (a escala do Tailwind: `1` = 4 px). Layout e respiro entre blocos em múltiplos de 8 px (`2`, `4`, `6`, `8`, `12`, `16`); ajuste fino dentro de componentes em 4 px (`1`, `3`). Evitar meios passos (`0.5`, `1.5`, `2.5`) em código novo.

Ritmo: mais espaço entre seções (32–48 px) do que entre itens relacionados (8–16 px). Padding de cartão 16 px (12 px no celular estreito). Gutter da página 16 px no celular, 24 px a partir de `md`.

## Raio

| Classe | Valor | Uso |
| --- | --- | --- |
| `rounded-control` | 10 px | Botões, campos, selects, chips quadrados |
| `rounded-card` | 14 px | Cartões, painéis, imagens dentro de cartão |
| `rounded-sheet` | 20 px | Diálogos, folhas, menus grandes |
| `rounded-full` | — | Chips de filtro, selos, avatares |

As classes padrão do Tailwind (`rounded-lg`, `rounded-xl`) ainda existem no código e migram para as semânticas na Fase 3.

## Elevação

| Classe | Token | Uso |
| --- | --- | --- |
| `shadow-sm` / `shadow` | `--shadow-1` | Cartão em repouso, cabeçalho |
| `shadow-md` | `--shadow-2` | Cartão em hover, menus, toasts |
| `shadow-lg` / `shadow-xl` | `--shadow-3` | Diálogos, folhas |

Sombras em camadas, tingidas do texto (`ink`), nunca preto puro.

## Movimento

| Token | Valor | Uso |
| --- | --- | --- |
| `duration-fast` | 150 ms | Hover, cor, foco |
| `duration-base` (padrão de `transition`) | 200 ms | Elevação de cartão, abrir menu |
| `duration-slow` | 250 ms | Diálogo, toast entrando |
| `ease-standard` (padrão) | cubic-bezier(0.2, 0, 0, 1) | Quase tudo |
| `ease-emphasized` | cubic-bezier(0.3, 0, 0, 1.15) | Entrada de diálogo e toast (leve passada) |

Só anima `transform`, `opacity`, `box-shadow` e cores (sem layout). `prefers-reduced-motion: reduce` zera transições e animações no `index.css`.

## Foco

`focusRing` (`frontend/src/lib/ui.ts`): contorno de 2 px na cor `primary`, com 2 px de distância, só em `:focus-visible`. Todo elemento interativo usa.

## Componentes base

Classes em `frontend/src/lib/ui.ts`, componentes em `frontend/src/components/`. Página não remonta botão, campo ou cartão.

| Componente | Onde | Variantes e estados |
| --- | --- | --- |
| `Button` | `Button.tsx`, `buttonClass(variante, tamanho)` para `<Link>`/`<a>` | Variantes `primary`, `secondary`, `ghost`, `danger`, `whatsapp`, `link`; tamanhos `sm` 36 px, `md` 44 px (padrão), `lg` 48 px. Hover, foco visível, afunda 1 px ao pressionar, desabilitado a 55%, `loading` com ícone girando e `aria-busy`. |
| `IconButton` | `Button.tsx` | Botão só de ícone, quadrado, com `label` obrigatório (nome acessível). |
| Campo | `inputClass` / `inputClassSemMargem`, `FormField`, `Checkbox` | 16 px, 44 px de altura, `rounded-control`; hover escurece a borda, foco com borda primária e halo; erro por `aria-invalid` (borda vermelha) e `FieldError` com ícone, ligado por `aria-describedby`. Rótulo `labelClass` (14 px, peso médio, cor de texto); ajuda `hintClass`. Checkbox e rádio de 20 px na cor primária. |
| `Card` | `Card.tsx`, `surfaceClass` | Superfície branca, `rounded-card`, borda `line`, `shadow-sm`; padding 16/24 px. `cardInteractive` para cartão clicável (sobe 2 px, `shadow-md`). |
| `ConfirmDialog` | `ConfirmDialog.tsx` | Modal com `role="dialog"`, foco preso, Esc cancela, foco volta a quem abriu. Fundo escurecido com desfoque leve; folha na base da tela no celular (botões empilhados, ação em cima), centralizado a partir de `sm`. |
| Navbar | `Layout.tsx` | Cabeçalho fixo de 64 px, translúcido com desfoque. Links da conta com `aria-current="page"` marcado por fundo; menu recolhido no celular com entrada curta. |
| Tabela/lista | `admin/AdminTable.tsx` | Tabela no desktop (cabeçalho em caixa alta pequena, hover de linha), cartões no celular. |
| `Badge` | `Badge.tsx` | Tons `neutral`, `primary`, `success`, `warning`, `danger`; o texto sempre diz o estado. |
| `Toast` | `Toaster.tsx` (no `Layout`), `toast(texto)` em `store/toastStore.ts` | Só sucesso passageiro; erro fica junto do campo ou da ação. 4 s na tela, botão "Fechar aviso", no máximo dois, região `aria-live` sempre montada. Uso atual: "Dados salvos." em Minha conta. |
| `Skeleton` | `Skeleton.tsx` | Bloco decorativo (`aria-hidden`); quem o envolve tem `role="status"` e nome. Pulsa, menos com movimento reduzido. |

## Padrões de tela

- **Título de página:** `text-2xl sm:text-3xl font-bold text-ink mb-6`.
- **Abertura da home:** superfície `rounded-sheet` com degradê `primary-light → surface` e as linhas do Cecap à direita; para o visitante, título `text-3xl sm:text-5xl` e uma só ação principal ("Criar conta"); logado, versão compacta só com título e busca.
- **Linhas do Cecap** (`.bg-cecap-lines`, `index.css`): faixas horizontais finas em `neutral-200` sobre `neutral-100`, lembrança da fachada. Só decoração: área sem foto do card e abertura da home.
- **Card de anúncio:** foto 4:3 (aproxima 3% no hover), título 16 px semibold em até 2 linhas, preço 18 px bold com `tabular-nums`, categoria · bairro e data em `ink-muted`. Sem foto: linhas do Cecap e o ícone da categoria num círculo branco.
- **Detalhe:** padrão dos classificados mais usados (Airbnb, OLX, Marketplace). Coluna larga com a foto (sobre a própria foto desfocada) e, abaixo, um cartão com selos, título, preço em `primary` e a **Descrição** em 16 px com entrelinha de 28 px. Coluna estreita com o cartão "Fale com quem anuncia" (WhatsApp como ação principal, telefone discreto, dica de segurança e Compartilhar), que acompanha a rolagem. No celular a descrição vem logo após o título e o contato depois dela, com uma barra fixa "Falar com quem anuncia" que leva até ele.
- **Estados:** vazio com ícone num círculo, frase em `text-lg` semibold e ação; erro numa superfície com explicação curta e "Tentar de novo"; carregando com `Skeleton` no formato final.
- **Formulários longos:** grupos por tarefa (`fieldset` com `legend` em 16 px semibold) separados por divisor.

## Tema escuro

Ainda não existe (decisão de 20/11/2026). Os tokens já estão prontos para ele: um tema escuro redefine só o bloco de variáveis de `:root` num seletor próprio (por exemplo `@media (prefers-color-scheme: dark)`), sem tocar nos componentes, desde que eles usem os papéis (`surface` em vez de `white`, `canvas`, `ink`). Antes de ativar: migrar `bg-white` para `bg-surface`, revisar os gráficos do admin e as sobreposições `bg-black/*` das fotos, e conferir contrastes de novo.

## Regras

- Cor só por token. Nada de hex em componente nem `gray-*`/`red-*`.
- Um botão primário por área de tela.
- Componentes base (Fase 3) concentram as classes; páginas não remontam botão, campo ou cartão.
- Mudou um token: atualize esta página e a tabela de contraste.
