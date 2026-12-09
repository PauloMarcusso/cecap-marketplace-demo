# Destaques no topo da home (eventos e divulgações)

Data: 2026-11-23. Antecipa, em versão enxuta, os itens "Eventos do bairro" (Fase 2) e "Anúncios de eventos patrocinados" / "Destaque pago" (Fase 3) do spec de 2026-07-31 e do Roadmap.

## Por quê

O dono quer uma nova forma de o app gerar receita. O caso que motivou: o Clube Recreativo do Parque Cecap vai receber um show do Zeca Pagodinho e quer que o bairro fique sabendo. Quem compra um destaque (organizador de evento, comércio) quer duas coisas: **mais gente do bairro vendo** e **mais gente clicando para comprar ou saber mais**. Os números de visualização e clique provam isso ao cliente e ajudam a vender o próximo destaque.

**Por enquanto não se cobra.** O produto nasce gratuito (ou com valor combinado por fora com o dono) para provar a demanda antes de existir qualquer pagamento no app.

## Objetivos

- Quem tem conta pede um destaque no app; o dono revisa e aprova ou recusa.
- O destaque aparece como banner patrocinado num carrossel no topo da home, para o bairro de quem pede e os vizinhos dele.
- Cada destaque tem uma página pública com os detalhes e um botão para o link do cliente.
- O cliente vê na conta quantas pessoas viram, abriram e clicaram.

## Fora do escopo

- Pagamento no app (gateway, Pix automático, nota fiscal, estorno) e tabela de preços.
- Lojinhas e a faixa "Lojas do bairro" (outra história; aqui só não se bloqueia o lugar dela no layout).
- Faixas de alcance (só bairro, cidade, etc.) com preços diferentes.
- Venda de ingresso dentro do app.

## Anti-objetivos (falhar mesmo funcionando)

- Conteúdo pago sem a marca "Patrocinado".
- Métricas que revelem ao cliente quem viu ou clicou (só totais).
- Medir visitantes por IP ou por qualquer dado que identifique a pessoa.
- Enfraquecer regras dos anúncios (teto de preço, visibilidade de contato, feed, perfil para publicar) com exceções para destaque.
- Topo da home virar parede de anúncios (o limite de 5 existe para isso).

## Abordagens consideradas

1. **Destaque como peça própria** (escolhida): tabela, rotas, fila de aprovação e métricas próprias, reaproveitando bairro e fronteiras, envio de fotos e "Ajustar", job de expiração e o padrão de admin. Não exige exceção em nenhuma regra dos anúncios; custa mais código novo.
2. Destaque como categoria de anúncio: ganha fotos, bairro e expiração de graça, mas quase toda regra de anúncio ganharia um "exceto destaque".
3. Camada genérica de "vagas pagas" apontando para anúncio, loja ou evento: prepara as lojinhas, mas é abstração para um caso que não existe, e no layout escolhido as lojas ficam numa faixa separada.

O dono escolheu a 1.

## Decisões do dono

- **Um produto, dois tipos.** *Evento*: título, data, horário, local, preço do ingresso (texto livre, ex.: "R$ 80" ou "Grátis"), descrição, link. *Divulgação*: título, texto curto, descrição, link. Ambos com foto de fundo do banner e, opcionalmente, o cartaz ou fotos em qualquer formato para a página do destaque.
- **Alcance:** o bairro do destaque e os bairros que fazem fronteira com ele (`neighborhood_borders`, não transitivo). Quem entra sem conta vê os destaques ativos de qualquer bairro.
- **Fluxo:** quem tem conta preenche "Divulgar no bairro" e envia; o dono revisa o conteúdo e aprova ou recusa; o cliente acompanha status e métricas na própria conta. Sem pagamento no app.
- **Aviso de preço controlado pelo dono.** O formulário "Divulgar no bairro" mostra um aviso que o dono define no painel, sem deploy: modo "Gratuito por enquanto" ou "Valor a combinar comigo", com um texto editável. O texto exato e onde mais ele aparece serão acertados com o dono durante a implementação.
- **Carrossel:** até **5** destaques ao mesmo tempo, num carrossel de banners com setas e pontos, **logo abaixo da busca** na home (opção B do mockup). Abaixo do carrossel fica, no futuro, a faixa "Lojas do bairro"; depois vêm os filtros e a grade de anúncios.
- **O app monta o banner:** a foto de fundo, enquadrada pelo "Ajustar" num formato de faixa, recebe por cima o selo "Patrocinado", o título, uma linha de detalhe (evento: data, hora e local; divulgação: texto curto) e "Ver detalhes". O cliente não envia arte pronta. O texto é texto de verdade (acessível), não pixel da imagem.
- **Métricas:** viram (banner exibido no carrossel), abriram (página do destaque) e clicaram (botão do link), em totais por dia.

## Propostas aceitas pelo dono (sem objeção na conversa)

- **Quem pode pedir:** quem pode publicar anúncio (perfil completo: nome, e-mail confirmado, telefone ou WhatsApp, bairro), com a mesma recusa que nomeia o primeiro item faltante.
- **Bairro do destaque:** o da conta de quem pede no momento do pedido, lido do banco, nunca do formulário (como os anúncios).
- **Status:** rascunho → aguardando aprovação → aprovado (entra no ar na data de início) → encerrado; ou recusado (com motivo) e tirado do ar pelo dono. Aprovar, recusar e tirar do ar gravam `admin_actions` na mesma transação, com snapshot do título.
- **Vaga:** o dono só consegue aprovar se, em todo o período pedido, nenhum bairro alcançado ficaria com mais de 5 destaques ativos ao mesmo tempo (contando o bairro do destaque e os vizinhos).
- **Edição depois de aprovado:** mudança de conteúdo volta para aprovação; a versão aprovada continua no ar até a nova ser aprovada.
- **Duração:** evento fica no ar da data de início aprovada até o fim do dia do evento; divulgação, entre as datas de início e fim pedidas e conferidas pelo dono. O job de hora em hora que expira anúncios também encerra destaques.
- **Página do destaque:** pública, com fotos ou cartaz em qualquer formato, todos os detalhes e o botão para o link. O link precisa ser `https://` e é visto pelo dono ao aprovar.
- **Sem telefone nem WhatsApp no destaque:** o contato é só o link; as regras de visibilidade de contato dos anúncios não se aplicam.
- **Fora do feed de anúncios:** destaque aparece só no carrossel e na própria página.
- **Ordem:** sorteada a cada carregamento; visitante sem conta vê no máximo 5, sorteados entre os ativos.
- **Contagem:** uma vez por dia por pessoa e por métrica. Com conta, pela conta; sem conta, por um identificador aleatório guardado no aparelho (nunca IP). O cliente só vê totais por dia.
- **Denúncia:** quem tem conta com e-mail confirmado pode denunciar um destaque ativo, como nos anúncios.
- **Termos de uso:** ganham uma seção sobre conteúdo patrocinado e o que é proibido divulgar.
- **Aceite no formulário (decisão do dono):** ninguém reaceita os termos. Quem pede um destaque marca "Li e aceito as regras de conteúdo patrocinado"; o destaque guarda a data e a versão dessas regras (só isso, sem IP nem user-agent, como no cadastro). Sem a marcação, o envio é recusado com 400. Mudar as regras é trocar a versão delas; destaques novos e reenviados aceitam a versão atual.

## Decisões minhas depois da revisão (o dono pode trocar)

- **Contagem sem rastro duradouro:** para contar "uma vez por dia", o servidor guarda só um hash (destaque, métrica, dia e conta ou identificador do aparelho, com um sal que muda todo dia) e apaga esses registros no dia seguinte, pelo job de hora em hora. Ficam só os totais por dia. Nada disso liga a pessoa ao destaque depois de 24 h, e a exclusão de conta não precisa tratá-lo. A política de privacidade (`docs/lgpd/`) passa a citar a contagem.
- **"Viu" = o banner apareceu na tela:** conta quando o slide fica ao menos metade visível pela primeira vez no dia (não quando o carrossel é montado). Esse número é o que se mostra ao cliente, então ele precisa ser honesto.
- **Datas:** o evento tem data e hora de início e, opcional, data e hora de fim (serve para festa de vários dias); sai do ar ao fim do último dia. Quem pede escolhe "mostrar a partir de" (evento) ou início e fim (divulgação). O admin não edita datas: aprova ou recusa com motivo, e quem pediu corrige e reenvia.
- **Depois de aprovado:** o tipo não muda; datas e conteúdo podem mudar e voltam para aprovação (mudança de datas reconfere a vaga). Se a nova versão for recusada, a aprovada segue no ar. Quem pediu pode encerrar o próprio destaque a qualquer momento (definitivo) e apagar os que nunca foram ao ar. "Tirado do ar" pelo admin é definitivo.
- **Vaga:** contam só os aprovados cujo período se sobrepõe ao pedido; pedidos aguardando não seguram vaga. Se uma fronteira nova ou uma junção de bairros fizer algum bairro passar de 5, nada é barrado: o carrossel sorteia 5 entre os ativos.

## Restrições do projeto que valem aqui

- Bairro só do CEP via banco; fronteiras são dados, nunca deduzidas.
- Toda ação de admin grava `admin_actions` (hoje `target_type` tem CHECK com `user`, `listing`, `neighborhood`, `report`: precisa de migration nova para o destaque). Ninguém edita nem apaga essas linhas.
- Conta suspensa: seus destaques somem do carrossel e da página pública, sem mudar o status.
- Exclusão de conta (`docs/regras/exclusao-de-conta.md`): os destaques da conta vão junto; `admin_actions` sobre eles perdem o vínculo e guardam o título.
- Fotos: o servidor lê e regrava sem metadados; foto falsa é recusada (`docs/regras/fotos.md`).
- Rate limit: o pedido de destaque e os registros de métrica entram em `docs/regras/limites-de-tentativas.md`.
- Migrations novas, nunca editar as aplicadas. Seed e Postman/guia de testes atualizados (definição de pronto).
- Texto ao usuário em português. Cada regra longa nova ganha seu arquivo em `docs/regras/` e um resumo no `AGENTS.md`.

## Fica com quem implementa

- Formato exato da faixa do banner (proporção) e como ela se comporta no celular e no desktop.
- Nomes de tabelas, rotas e campos, e se a "versão em revisão" de um destaque aprovado é uma linha separada ou colunas de rascunho.
- Como o carrossel avança (só manual ou também automático, respeitando `prefers-reduced-motion`).
- Onde ficam, no painel, o aviso de preço e a fila de destaques, seguindo o padrão das abas do admin.
- Quantas histórias e subtarefas: provável divisão em (1) pedido + aprovação + página, (2) carrossel na home, (3) métricas; combinar com o dono no `nova-historia`.
