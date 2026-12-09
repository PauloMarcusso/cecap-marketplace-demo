# Auditoria visual e de UX (Fase 1 do redesenho)

20/11/2026 · leitura de `frontend/src` e navegação em 360, 768 e 1280 px com o stack local (`make up`, seed atual), como visitante.

Complementa o brief (`cecap-visual-ux-ui-brief-en.md`, 30/10) e o dossiê pré-deploy (`2026-11-16-dossie-pre-deploy.md`). Boa parte do dossiê já foi resolvida (larguras por tipo de tela, 404, ErrorBoundary, título por página, data no card, segmentado de alcance, detalhe em duas colunas, menu no desktop). O que sobra é sobretudo **acabamento**: o app está correto e acessível, mas não tem um sistema visual, e é isso que o faz parecer genérico.

## 1. Mapa

### Telas (rotas em `src/App.tsx`)

| Grupo | Telas | Largura (`Layout width`) |
| --- | --- | --- |
| Descoberta | Home/feed `/`, Detalhe `/listings/:id` | lista, leitura |
| Publicar | Novo `/listings/new`, Editar `/my-listings/:id/edit`, Meus anúncios `/my-listings` | formulário, lista |
| Conta | Entrar, Criar conta, Esqueci a senha, Redefinir, Confirmar e-mail, Confirmar troca de e-mail, Minha conta (4 abas), Apagar conta | formulário, leitura |
| Admin | `/admin` com 6 abas (Visão geral, Denúncias, Anúncios, Usuários, Bairros, Histórico) | lista |
| Institucional | Privacidade, Termos, 404 | legal |

### Componentes

- Estrutura: `Layout` (cabeçalho fixo, aviso de e-mail, rodapé), `RouteTitle`, `ErrorBoundary`, `RequireAuth`.
- Base: `Button` (5 variantes), `Card`, `FormField`, `Checkbox`, `ConfirmDialog`, `MoreMenu`.
- Domínio: `ListingCard`, `ListingForm`, `ImageUploader`, `PhotoEditor`, `ContactSection`, `ShareButton`, `ReportListing`, formulários da conta.
- Admin: `AdminTable`, `AdminList`, `AdminFilterBar`, `AdminActions`, `AdminSkeleton`, `AdminThumb`, `FilterTag`, gráficos.

### Estilos

- Tailwind 3, sem CSS próprio (`index.css` tem 10 linhas). Nenhuma fonte carregada: usa a pilha do sistema (`ui-sans-serif, system-ui`), ou seja, San Francisco no Mac, Roboto no Android, Segoe no Windows.
- Tokens só de **cor**, em `tailwind.config.ts` (primary, ink, canvas, line, success, danger, warning, whatsapp, chart). Já validados para contraste.
- Classes compartilhadas em `src/lib/ui.ts` (`focusRing`, `inputClass`, `cardShell`, `buttonVariants`).
- Sem tokens de tipografia, raio, sombra ou movimento. Sem dark mode.

## 2. Números do código (fora dos testes)

| Medida | Valor | Leitura |
| --- | --- | --- |
| `text-sm` / `text-xs` / `text-xl` / `text-2xl` | 159 / 50 / 17 / 7 | Quase tudo em 14 px; a hierarquia depende só de negrito. |
| Título de página | 11 telas com o mesmo `text-xl font-bold mb-4` (20 px) | O h1 tem quase o tamanho do corpo; nenhuma tela tem um título de impacto. |
| Pesos | 57 medium, 30 semibold, 24 bold | Três pesos sem regra de quando usar cada um. |
| Raios | 45 `rounded-xl`, 32 `rounded-lg`, 18 `rounded`, 1 `rounded-2xl` | Busca e card em 12 px, botões e campos em 8 px, chips redondos: famílias misturadas. |
| Sombras | 25 `shadow-sm`, quase nada acima | Sem níveis de elevação; card, menu e diálogo parecem do mesmo plano. |
| Transições | 8 usos, uma só duração explícita | Interações sem resposta visual (hover quase só muda cor). |
| `<Button>` | importado em 9 arquivos; ~45 `<button>` com classes próprias | HomePage refaz o botão primário duas vezes (busca, tentar de novo) com outro raio. |
| Cores fora dos tokens | 8 `text-red-600`, 5 `text-green-700` | Pequeno, mas escapa da paleta validada. |
| "Carregando..." em texto | 12 arquivos (a maioria no admin) | As telas principais já têm esqueleto; o admin e alguns estados ainda não. |
| `window.confirm` | 1 | Resto já usa `ConfirmDialog`. |
| Toast | nenhum | Sucessos aparecem como texto no lugar; não há padrão para "Link copiado", "Anúncio pausado". |

## 3. Problemas visuais e de UX

### A. Fundação (é o que mais pesa no "genérico")

1. **Tipografia sem voz.** Fonte do sistema + escala achatada (14 px para quase tudo, h1 de 20 px). Nenhum contraste de tamanho entre título, preço e metadado. É o principal motivo da sensação de template.
2. **Campos com 14 px de texto.** `inputClass` usa `text-sm`: o Safari do iPhone dá zoom na página ao focar qualquer campo com fonte menor que 16 px. Bug real de UX no celular, em todos os formulários.
3. **Sem escala de raio, sombra e movimento.** Cada componente escolhe o seu; o resultado é "quase igual" em vez de "igual", que é o que o olho lê como amador.
4. **Botões sem tamanhos.** O `Button` só tem variantes; quem precisa de um botão menor sobrescreve `px-3 py-1.5` (cabeçalho, chips, admin). Faltam `sm`/`md`/`lg` e um botão só de ícone.
5. **Superfícies planas.** Fundo bege + cards brancos com borda + sombra mínima: sem profundidade nem ritmo. Não há uma superfície de destaque (hero, faixa) que quebre a monotonia.

### B. Home e feed

6. **Três ações primárias na primeira dobra.** "+ Anunciar" (cabeçalho), "Buscar" (verde cheio) e "Criar conta" (verde cheio, largura total no celular). Nenhuma se destaca; o visitante não sabe o que fazer primeiro.
7. **A abertura não lê como abertura.** A frase "Entre vizinhos, tudo fica mais perto." tem 20 px no celular e 24 px no desktop, no mesmo fundo do resto. Funciona como subtítulo, não como proposta de valor.
8. **Card sem foto ainda é um quadro cinza 4:3 com um ícone de 40 px** (item 2.6 do dossiê, aberto). Com o seed atual, metade da grade é área vazia.
9. **Card com 4 linhas de texto do mesmo peso visual** (título, preço, categoria · bairro, data). Preço em `text-lg bold` compete com o título; o metadado em duas linhas (`text-sm` + `text-xs`) parece ruído.
10. **Hover só aumenta a sombra**, sem leve elevação nem destaque da imagem: o clique parece "morto".
11. **Chips de categoria em contorno cinza sobre bege**: baixo contraste visual (passam AA, mas somem); o selecionado verde cheio pesa tanto quanto um botão primário.

### C. Detalhe do anúncio

12. **Foto com `object-contain` sobre fundo branco** deixa faixas brancas dentro do card (foto em retrato no desktop); parece imagem mal enquadrada.
13. **Título e preço pequenos para a tela que mais vende**: título ~18 px na mesma linha do preço, sem respiro. A coluna da direita fica com muito espaço vazio abaixo.
14. **"Denunciar anúncio" sublinhado** logo abaixo do compartilhar, no mesmo nível visual das ações.

### D. Formulários (Criar conta, Anunciar, Minha conta)

15. **Criar conta é uma coluna de 12+ campos sem grupos** (Dados, Contato, Endereço, Senha). O painel lateral "Por que pedimos o CEP" é bom e deve ficar.
16. **Rótulos, ajudas e erros quase do mesmo tamanho** (`text-sm`/`text-xs`); a regra de senha em verde e cinza parece aviso, não ajuda.

### E. Navegação, rodapé, estados

17. **Marca só em texto** ("Cecap" bold + "Marketplace" cinza). Sem símbolo; ícone do app e favicon à parte. Mudança de marca exige aprovação (brief §4).
18. **Rodapé de 12 px centralizado**, só suporte e dois links: termina a página sem fechamento.
19. **Estados vazios** são texto centralizado + botões; sem ilustração/ícone nem hierarquia (título curto + orientação + ação).
20. **Erro do feed** usa o botão primário recriado à mão; mesma ideia, visual diferente do resto.
21. **Feedback de ações** (copiar link, pausar, salvar) sem padrão comum; não há toast.

### F. Responsividade e outros

22. **360 px**: cabeçalho e grade de 2 colunas cabem, mas o card estreito quebra título e bairro em muitas linhas ("Venda · Parque / Cecap"); avaliar 1 coluna com foto lateral ou ajustes de texto.
23. **768 px**: Criar conta com formulário + painel lateral funciona; campos de 14 px ficam pequenos para o toque.
24. **Dark mode**: o app ignora `prefers-color-scheme` (a máquina usada na auditoria está em modo escuro e o app abre claro). Não é bug, mas é uma decisão.
25. **Seed local**: há um anúncio de teste "sdasdassa" com foto recortada no banco local, e vários sem foto. Toda avaliação visual com esse conteúdo fica pior do que o layout é (dossiê 11.1).

### O que já está bom e deve ser preservado

Contraste dos tokens (AA documentado), foco visível em tudo, `aria-pressed` nos filtros, alvos de 44 px, `motion-reduce`, esqueletos na home/detalhe/Meus anúncios, larguras por tipo de tela, cabeçalho único de 1120 px, `ConfirmDialog` acessível, títulos por rota.

## 4. Prioridades (impacto visual × esforço)

| # | Item | Impacto | Esforço | Fase |
| --- | --- | --- | --- | --- |
| 1 | Fonte própria (Inter, auto-hospedada) + escala tipográfica com line-heights | Alto | Baixo | 2 |
| 2 | Tokens de raio, sombra (3 níveis) e movimento; tirar as cores cruas | Alto | Baixo | 2 |
| 3 | `Button` com tamanhos e variante só ícone; `Input`/`Select`/`Textarea` com 16 px e estado de erro | Alto | Médio | 3 |
| 4 | Card de anúncio: hierarquia preço/título, hover com elevação, variante sem foto intencional | Alto | Médio | 3–4 |
| 5 | Home: abertura com proposta de valor e **uma** ação principal; busca em peso secundário | Alto | Baixo | 4 |
| 6 | Detalhe: título/preço maiores, fundo neutro na foto, ações agrupadas | Alto | Baixo | 4 |
| 7 | Estados vazio/erro/carregando num só componente visual; toast leve para sucessos | Médio | Médio | 3–4 |
| 8 | Formulários agrupados por tarefa (Criar conta, Anunciar) | Médio | Médio | 4 |
| 9 | Rodapé e cabeçalho refinados | Médio | Baixo | 4 |
| 10 | Microinterações e checagem 360/768/1280 | Médio | Baixo | 5 |
| 11 | Admin com os novos componentes (sai quase de graça depois da fase 3) | Baixo | Médio | 5 |
| 12 | Dark mode | Médio | Alto (toda tela, gráficos, fotos, testes) | Opcional, depois |
| 13 | Marca gráfica (símbolo) | Alto | Depende de aprovação | Fora deste ciclo |
