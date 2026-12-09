# Checklist final do redesenho (Fase 5)

21/11/2026 · branch `ux/redesenho-visual`. Complementa `docs/design-system.md` e a auditoria de 20/11.

## Microinterações

- [x] Botão afunda 1 px ao pressionar; primário ganha sombra no hover (`lib/ui.ts`).
- [x] Card de anúncio sobe 2 px no hover, a foto aproxima 3% e o título fica verde; volta ao lugar ao pressionar.
- [x] Menu "Mais ações" e menu da conta entram com deslocamento curto; a seta de "Mais ações" gira ao abrir.
- [x] Diálogo entra com escala leve; toast sobe da base.
- [x] Hover só em aparelho com mouse (`future.hoverOnlyWhenSupported` no Tailwind): no celular o estado não fica preso depois do toque.
- [x] `prefers-reduced-motion: reduce` zera transições e animações (`index.css`), e o card não se move.

## Responsividade

Varredura automática (iframe em cada largura, logado como `morador@cecap.dev`): sem rolagem lateral, um `h1` por página, imagens com `alt`, botões e links com nome, campos com rótulo. Rotas: `/`, detalhe com foto, `/login`, `/register`, `/forgot-password`, `/my-listings`, `/account`, `/listings/new`, `/privacidade`, `/termos`, 404, `/apagar-conta`. Resultado na seção "Resultado da varredura".

Conferência visual feita nas fases 3 e 4: home (visitante e logado), detalhe, cadastro, Meus anúncios, Minha conta, diálogo e menu em 360, 768 e 1280 px.

## Performance

- [x] Inter auto-hospedada, 47 KB, `font-display: swap`, `preload`.
- [x] Fonte reserva "Inter Fallback" (Arial local com as medidas da Inter): a troca de fonte não move o texto (sem layout shift).
- [x] Imagens do feed com `loading="lazy"` e `decoding="async"`; área 4:3 reservada antes de a foto chegar.
- [x] Foto principal do detalhe com `fetchpriority="high"`; o fundo desfocado reaproveita a mesma URL (cache do navegador, nenhum download a mais).
- [x] Telas fora do caminho principal (conta, admin, publicar/editar, Meus anúncios, legais, confirmações) carregam sob demanda (`React.lazy`): o JavaScript da primeira visita caiu de 523 KB para ~385 KB (sem gzip), e o aviso de chunk acima de 500 KB do Vite sumiu. Enquanto o pedaço chega, o cabeçalho fica e o conteúdo é um esqueleto.
- [ ] Fotos são servidas no tamanho original enviado (até 2 MB). Gerar miniaturas é mudança de backend/armazenamento, fora do escopo visual.

## Acessibilidade

- [x] Contraste AA de todos os pares de texto (tabela em `docs/design-system.md`); `line-strong` só em bordas (3:1).
- [x] Foco visível em todo elemento interativo (`focusRing`); no toast escuro, contorno branco.
- [x] Estado nunca só por cor: chips e alcance com check e `aria-pressed`, status com texto no selo, erro com texto e ícone.
- [x] `alt` com o título na foto do detalhe; `alt=""` na foto do card (o título já é o nome do link) e no fundo desfocado (`aria-hidden`).
- [x] Rótulo visível em todos os campos; erro ligado por `aria-describedby` e `aria-invalid`; grupos do cadastro em `fieldset`/`legend`.
- [x] Alvos de toque: botões padrão e campos com 44 px; chips com 40 px.
- [x] Toast numa região `aria-live` sempre montada; diálogo com foco preso, Esc e retorno do foco.
- [x] Campos com 16 px: sem zoom automático no iPhone.
- [ ] Teste com leitor de tela real (VoiceOver/TalkBack) e zoom de texto 200%: não feitos nesta rodada.

## Fora do escopo (decisões abertas)

- Tema escuro: tokens prontos, não ativado (decisão de 20/11).
- Marca gráfica (símbolo): pede aprovação do dono (brief §4).
- ~~Formulário de anunciar e admin só com os tokens~~: redesenhados na Fase 4b (21/11), junto com Minha conta, telas de entrada, páginas legais, 404 e tela de erro.

## Resultado da varredura

36 combinações (12 rotas × 360, 768 e 1280 px), 21/11/2026: todas sem problema (nenhuma rolagem lateral, um `h1` por página, nenhuma imagem sem `alt`, nenhum botão ou link sem nome, nenhum campo sem rótulo). Testes do frontend (988), lint e build passando.

Observação: as telas carregadas sob demanda entram no cache do service worker só depois da primeira visita; sem rede, uma tela nunca aberta mostra o esqueleto e não carrega. O comportamento offline das telas já visitadas não muda.
