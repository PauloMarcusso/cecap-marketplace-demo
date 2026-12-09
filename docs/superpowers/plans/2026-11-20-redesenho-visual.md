# Redesenho visual (acabamento profissional)

20/11/2026 · branch `ux/redesenho-visual`. Só a camada visual/UX do frontend: nenhuma regra de negócio, rota, contrato de API ou lógica muda.

Base: auditoria `docs/ux-ui/2026-11-20-auditoria-visual.md`, brief de 30/10 e dossiê de 16/11. Tokens em `docs/design-system.md`.

Decisões do dono (20/11): branch novo a partir da `main`; Inter auto-hospedada (sem Google Fonts, sem dependência npm); tokens prontos para tema escuro, sem ativá-lo; abertura da home compacta com uma só ação principal para o visitante (o brief proíbe banner alto); toast só para sucessos passageiros.

Fases (o dono valida cada uma; um commit por fase):

1. Auditoria: `docs/ux-ui/2026-11-20-auditoria-visual.md`.
2. Design system: tokens de cor (neutros em escala, semânticas), tipografia (Inter, escala modular), raio, sombra em 3 níveis, movimento; `docs/design-system.md`.
3. Componentes base: Button (tamanhos, ícone, carregando), Input/Select/Textarea (16 px, erro), Card, Modal (`ConfirmDialog`), Navbar (`Layout`), Table/List do admin, Badge, Toast, Skeleton.
4. Telas: home (abertura, filtros, card), detalhe, formulários (criar conta, anunciar), estados vazio/erro/carregando.
5. Polimento: microinterações, 360/768/1280 px, performance de fonte e imagem, checklist de acessibilidade.

Definição de pronto por fase: `npm test -- --run`, `npm run lint` e `npm run build` sem erros novos; conferência visual nas três larguras.
