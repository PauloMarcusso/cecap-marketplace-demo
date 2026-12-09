# Dossiê pré-deploy: casos de uso, UX/UI e engenharia

16/11/2026 · revisão como produto, UX e engenharia, antes da #86 (Colocar no ar).

Como foi feito: `make up` com o seed, navegação em 1440 × 900 e 375 × 812 como visitante, `morador@cecap.dev` e `admin@cecap.dev`, e leitura do código de `frontend/src` (páginas, componentes, `lib/ui.ts`, `tailwind.config.ts`, `index.html`, `manifest.json`). Complementa o brief `docs/ux-ui/cecap-visual-ux-ui-brief-en.md` (30/10), sem repetir o que ele já decide (paleta, tipografia, anatomia do card).

Severidade:

- **P0**: bloqueia abrir para vizinhos. Quem chega pela primeira vez sai com a impressão de app quebrado ou inacabado.
- **P1**: deve entrar antes do deploy. Atrito real num caso de uso principal.
- **P2**: depois do deploy. Melhora percebida, mas o app funciona sem.

## Diagnóstico em uma frase

As regras de negócio estão sólidas e bem testadas, mas a interface foi desenhada para um celular e esticada para o resto: **toda tela, menos a home, vive numa coluna de 512 px** (`max-w-lg` no `Layout`), então no desktop 65% da tela é fundo bege. É isso que dá a sensação de "vazio". Além disso, o app quase não mostra sinais de vida e confiança (data, quem anuncia, quantos anúncios, de onde é cada um), o que um classificado de bairro precisa para parecer vivo.

## 1. Estrutura e layout (o "vazio")

| # | Sev. | Achado | Evidência | Direção |
| --- | --- | --- | --- | --- |
| 1.1 | P0 | Todas as telas, menos a home, ficam numa coluna de 512 px. No desktop o detalhe de um anúncio ocupa ~35% da largura; formulários e listas parecem um app de celular aberto num monitor. | `Layout.tsx`: `wide ? 'max-w-[1120px]' : 'max-w-lg'`; só a `HomePage` passa `wide`. | Larguras por tipo de tela, todas alinhadas ao mesmo container de 1120 px no cabeçalho: leitura (detalhe, formulários) com duas colunas no desktop; listas (Meus anúncios, admin) na largura cheia; legais com coluna de leitura (~680 px). |
| 1.2 | P0 | O cabeçalho muda de largura entre telas: a marca e o menu "pulam" ao sair da home. | Mesma causa: o cabeçalho usa a largura da página. | Cabeçalho sempre na largura cheia do container; só o conteúdo muda. |
| 1.3 | P1 | No desktop, a navegação logada é um menu hambúrguer (padrão de celular). "Meus anúncios", "Minha conta" e "Admin" ficam escondidos. | `Layout.tsx`, comentário "No celular não cabem todos os links". | A partir de `md`, links visíveis no cabeçalho; hambúrguer só no celular. |
| 1.4 | P1 | Visitante só vê "Entrar" no cabeçalho. Não há "Criar conta" nem "Anunciar", então quem chega não descobre que pode anunciar. | `Layout.tsx`, ramo sem sessão. | "Anunciar" visível para todos (leva a entrar/criar conta com `next`) e "Criar conta" ao lado de "Entrar". |
| 1.5 | P1 | Rodapé com dois links em 12 px, colado no conteúdo; em telas curtas (login, detalhe) ele fica no meio da página. | `Layout.tsx` footer; screenshot do detalhe. | Rodapé ancorado embaixo (`min-h-screen` com flex), com marca, uma frase sobre o projeto, contato de suporte (`SUPPORT_EMAIL`) e os links legais. |

## 2. Home e feed

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 2.1 | P1 | O card não diz **quando** o anúncio foi publicado. Num classificado, "há 2 dias" é o principal sinal de que o item ainda existe. `created_at` já vem na API e não é usado no feed nem no detalhe. | "há 3 dias" / "hoje" no card (metadado secundário) e "Publicado em dd/mm" no detalhe. |
| 2.2 | P1 | Em "Meu bairro" completado com vizinhos, nada distingue o anúncio do bairro do anúncio vizinho além do texto pequeno do bairro. O aviso "Mostrando também bairros vizinhos" fica no topo e some da vista. | Separar em dois blocos ("Em Parque Cecap" / "Nos bairros vizinhos") ou marcar o card vizinho; o backend já ordena o bairro primeiro. |
| 2.3 | P1 | Alcance e categoria usam o mesmo chip, em duas linhas iguais: não fica claro que são duas perguntas diferentes (onde × o quê). | Alcance como controle segmentado (ou seletor junto ao título "Anúncios em…"), categoria como chips. |
| 2.4 | P1 | O visitante não entende o que é o app nem por que criar conta: a frase do topo é boa, mas não explica que o contato exige conta e bairro. | Uma faixa curta só para visitante, abaixo da busca: "Crie sua conta com o CEP para ver contatos e anunciar no seu bairro", com botão. Sem banner alto (o brief proíbe). |
| 2.5 | P2 | Sem contagem de resultados nem ordenação; com busca, não se sabe quanto achou. A API do feed devolve só `has_more`, sem total. | "12 anúncios" ao lado do título da lista, quando a API devolver o total. Ordenação também fica para depois. |
| 2.6 | P2 | Card sem foto ocupa a mesma área 4:3 com um ícone pequeno no meio: com o seed atual, metade da home é área cinza. | Testar a hipótese A do brief (card compacto só texto) contra a B atual com conteúdo real. |
| 2.7 | P2 | Desktop largo: 4 colunas de cards com o mesmo peso; nenhuma hierarquia ("recentes", "do seu bairro"). | Avaliar depois do deploy, com dados reais. |

## 3. Detalhe do anúncio (a tela que mais vende)

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 3.1 | P0 | No desktop é uma coluna de 512 px com foto de 256 px de altura recortada (`h-64 object-cover`): foto em retrato perde o assunto. | Desktop em duas colunas (galeria à esquerda, informações e contato à direita, contato fixo ao rolar); foto com `object-contain` sobre fundo neutro e altura proporcional. |
| 3.2 | P0 | A ação principal (contato) vem **depois** de "Enviar no WhatsApp" e "Copiar link", que são de compartilhar: dois botões com cara de primários antes do que importa. "Enviar no WhatsApp" (compartilhar) e "WhatsApp: (11)…" (falar com o vendedor) usam a mesma palavra. | Contato primeiro e com destaque; compartilhar vira ação secundária (ícone + "Compartilhar"). Renomear para "Conversar no WhatsApp" × "Compartilhar". |
| 3.3 | P1 | Sem caminho de volta: não há "Voltar aos anúncios" nem breadcrumb; quem chega por link compartilhado cai num beco. | Link "← Anúncios" no topo; quem chega de fora vai para a home. |
| 3.4 | P1 | Não diz quem anuncia nem desde quando. Comprador fala com um número de telefone sem nome. | Decisão aberta D1 (mostrar o primeiro nome). Data de publicação entra de qualquer forma (2.1). |
| 3.5 | P1 | Estados de carga e erro são texto solto ("Carregando...", "Anúncio não encontrado.") sem ação. | Esqueleto no formato do detalhe; não encontrado com "Ver outros anúncios"; erro com "Tentar de novo". |
| 3.6 | P2 | Nada abaixo do anúncio: fim da linha. | "Mais anúncios em Parque Cecap" (reusa o feed com `scope`). |
| 3.7 | P2 | "Denunciar anúncio" aparece para visitante, que ao clicar precisa entrar. | Manter, mas no rodapé do card com peso menor (já está; conferir no novo layout). |

## 4. Publicar e editar anúncio

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 4.1 | P1 | Ordem dos campos contrária à tarefa: título e descrição antes da categoria, que muda os campos seguintes (preço, período); fotos por último, depois do contato. | Ordem: fotos → categoria → título → preço/período → descrição → contato e visibilidade. |
| 4.2 | P1 | "Visibilidade do contato: Só do meu bairro / Todos" sem explicação. Quem publica não sabe que "Todos" ainda exige conta com e-mail confirmado, nem quem é "do meu bairro". | Texto de ajuda junto ao campo, com o nome do bairro da conta: "Só moradores de Parque Cecap com conta veem seu telefone". |
| 4.3 | P1 | Telefone pré-preenchido sem máscara ("11999990000"), sem limite de caracteres visível no título e na descrição. | Máscara de telefone (já existe `formatPhone`) e contador nos campos com limite. |
| 4.4 | P1 | Coluna única de 512 px no desktop: o formulário fica comprido e estreito. | No desktop, formulário à esquerda e prévia do card à direita, atualizando enquanto digita. |
| 4.5 | P2 | Nenhuma dica de boa foto ou de título ("Diga o que é, a marca e o estado"). | Microcopy curto sob fotos e título. |

## 5. Meus anúncios

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 5.1 | P1 | Até 7 botões com o mesmo peso por linha (Renovar, Pausar, Vendido, Enviar no WhatsApp, Copiar link, Editar, Remover), quebrando em duas linhas. | Uma ação principal por estado (Ativo: Editar; Pausado: Reativar; Expirado: Renovar), o resto num menu "Mais ações". |
| 5.2 | P1 | "Vendido" para "Aulas de violão" (serviço), "Procuro" ou "Desapego" não faz sentido. | Rótulo por categoria, mantendo o status `sold` da API (decisão D2). |
| 5.3 | P1 | "expira em 15/11/2026" num anúncio já expirado. | "Expirou em 15/11/2026"; perto do fim, "expira em 3 dias". |
| 5.4 | P1 | A linha não mostra preço, categoria nem bairro do anúncio (importa depois de trocar de bairro). | Linha com preço e "Categoria · Bairro", como o card. |
| 5.5 | P1 | Confirmações com `window.confirm` (nativo, sem estilo, fora do idioma do app em alguns navegadores). | Diálogo próprio acessível (2 usos). |
| 5.6 | P2 | Chips de filtro sem contagem ("Ativos 3"). | Contagem por status (a API teria de devolvê-la; avaliar). |

## 6. Minha conta

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 6.1 | P1 | 2.448 px de altura com 7 blocos empilhados; os mesmos dados aparecem duas vezes ("Seus dados" só leitura e logo abaixo "Editar dados"). | Seções com navegação lateral no desktop (Perfil, Endereço e bairro, E-mail e senha, Apagar conta); dados editáveis no próprio lugar, sem bloco duplicado. |
| 6.2 | P1 | Telefone e CEP sem máscara ("11999990000", "07190050"). | Formatar na leitura (`formatPhone`, CEP 00000-000). |
| 6.3 | P2 | "Anunciar: Você pode anunciar." ocupa um bloco inteiro quando está tudo certo. | Só mostrar quando falta algo (o `publish_refusal`). |

## 7. Entrar e criar conta

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 7.1 | P1 | Login e cadastro são caixas de 512 px sem contexto: nada diz por que o CEP é pedido nem o que a conta libera. | No desktop, coluna de valor ao lado ("Seu CEP define seu bairro; só vizinhos veem seu telefone"); no celular, uma linha acima do formulário. |
| 7.2 | P2 | Sem "mostrar senha". | Botão de mostrar/ocultar. |

## 8. Admin

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 8.1 | P1 | Painel inteiro em 512 px: a aba "Histórico" aparece cortada ("Hist"), números em 2 colunas, filas longas. É ferramenta de trabalho em desktop. | Admin na largura cheia, abas sem corte (rolagem com indicação no celular). |
| 8.2 | P2 | Fila de denúncias não mostra a foto nem link para abrir o anúncio. | Miniatura e link "Abrir anúncio". |

## 9. Estados, erros e páginas que faltam

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 9.1 | P0 | Endereço inexistente (`/qualquer-coisa`) mostra **tela branca**: não há rota `*`. | Página 404 com o layout e "Voltar aos anúncios". |
| 9.2 | P0 | Sem `ErrorBoundary`: um erro de renderização derruba o app inteiro em tela branca. | Fronteira de erro com "Algo deu errado" e recarregar. |
| 9.3 | P1 | 13 telas usam o texto "Carregando..." em cinza claro; só a home tem esqueleto. | Esqueletos nas telas principais (detalhe, Meus anúncios, conta); spinner discreto nas demais. |
| 9.4 | P1 | Toda aba do navegador se chama "Cecap Marketplace": no histórico e em várias abas abertas não se distingue um anúncio do outro. | `document.title` por página ("Bicicleta aro 29 · Cecap Marketplace"). |

## 10. Identidade e consistência visual

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 10.1 | P1 | Duas paletas misturadas: os tokens do brief (`ink`, `primary`, `canvas`) convivem com `gray-*` do Tailwind em 33 arquivos; títulos, rótulos e textos secundários variam de tom entre telas. | Migrar `gray-*` para os tokens; adicionar os que faltam (borda, sucesso, perigo). |
| 10.2 | P1 | Botões sem sistema: cada tela define o seu (`rounded-lg` × `rounded-xl`, `py-1.5` × `py-2`, verde do WhatsApp `bg-green-500` fora da paleta, `bg-gray-800` em "Ligar"). | Componentes `Button` (primário, secundário, perigo, link) e `Card` em `components/`, usados em todas as telas. |
| 10.3 | P2 | A identidade está só no nome "Cecap" em negrito; não há marca gráfica. O brief propõe linhas horizontais e janelas. | Fora deste ciclo (o brief exige aprovação para marca). |
| 10.4 | P1 | `manifest.json` descreve "Marketplace do bairro Cecap — Guarulhos", contrário à regra "aberto a qualquer bairro". `index.html` não tem `meta description`. | Corrigir a descrição; a prévia rica do link (Open Graph) já é item do Roadmap. |

## 11. Conteúdo de demonstração

| # | Sev. | Achado | Direção |
| --- | --- | --- | --- |
| 11.1 | P1 | O seed tem 8 anúncios ativos e as "fotos" são quadrados de cor sólida (rosa, verde, azul). Toda avaliação visual feita com ele mente: parece vazio e amador mesmo que o layout esteja certo. | Seed com ~24 anúncios variados (títulos longos, sem foto, preço longo, aluguel) e fotos reais de banco livre com licença registrada, para avaliar e para as capturas do PR. Não vai para produção. |
| 11.2 | P1 | O app abrirá em produção **vazio**: o primeiro vizinho verá "Ainda não há anúncios". | Estado vazio convidativo para o feed inteiro ("Seja o primeiro a anunciar no seu bairro" + botão) e plano do dono para semear anúncios reais antes de divulgar (fora do código). |

## 12. Acessibilidade e qualidade

Pontos fortes que devem ser mantidos: foco visível, `aria-pressed` nos chips, `role="alert"` montado antes do texto, alvos de 44 px no carrossel, `motion-reduce`. Pendências:

- P1: contraste do texto `ink-muted` (#5E655E) sobre `canvas` em 12 px (rodapé) e do "Carregando..." `text-gray-400`; conferir AA em todas as combinações após 10.1.
- P1: verificar 360, 768 e 1280 px e zoom de texto 200% em todas as telas refeitas (o brief pede, nada foi conferido fora da home).
- P2: testes de regressão visual (capturas por tela) para não voltar a coluna de 512 px.

## O que fica fora deste dossiê

Funcionalidades novas (chat interno, favoritos, notificações, ordenação do feed), marca gráfica e Open Graph (já no Roadmap), validação com moradores (recomendada logo após o deploy: 5 vizinhos, 3 tarefas cada — achar algo, falar com quem anuncia, publicar).

## Decisões abertas para o dono

- **D1. Mostrar o primeiro nome de quem anuncia no detalhe?** Recomendação: sim, só o primeiro nome ("Anunciado por Ana, de Parque Cecap"), visível a quem já vê o contato; não expõe telefone nem sobrenome. Pede mudança na API e na política de privacidade, então fica fora da história de UX se o dono preferir.
- **D2. Rótulo do status `sold` por categoria.** Recomendação: Venda "Vendido", Desapego "Doado", Aluguel "Alugado", Serviço e Procuro "Encerrado"; a API não muda.
