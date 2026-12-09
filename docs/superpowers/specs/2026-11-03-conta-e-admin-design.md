# Minha conta e painel do admin — Design

**Data:** 2026-11-03
**Status:** aprovada
**Relação com outras specs:** complementa `2026-11-02-abertura-de-bairros-design.md`, que continua valendo. Revoga dois não-objetivos dela: "editar perfil ou trocar de bairro" (3) e "painel admin para bairros ou fronteiras" (4). Substitui o item "Editar perfil e corrigir o bairro" do Roadmap.

---

## Intenção

Hoje o usuário não tem uma tela de conta. Ele só consegue gerenciar os próprios anúncios, e só pausando, vendendo, renovando ou apagando. O admin tem uma única ação: remover um anúncio ativo, com motivo. Todo o resto é feito por SQL: promover alguém a admin, corrigir um bairro, cadastrar fronteira e saber quantas pessoas usam o app.

Antes de o app ir para o ar, as duas pontas precisam de controle próprio:

- **O usuário** cuida dos próprios dados e anúncios sem precisar pedir nada a ninguém, inclusive para sair do app de vez.
- **O admin** modera o app pelo próprio app: vê tudo o que foi publicado, recebe denúncias, suspende quem abusa e mantém os bairros em ordem. Tudo o que ele faz fica registrado.

## Objetivos

1. Uma página **Minha conta** em que o usuário vê e edita o perfil, troca o CEP (e com ele o bairro), troca o e-mail e a senha e apaga a conta.
2. O dono de um anúncio consegue **editá-lo** (texto, preço, contato e fotos) sem apagar e criar de novo.
3. Qualquer usuário com e-mail confirmado consegue **denunciar** um anúncio.
4. Um **painel do admin** com visão geral, anúncios em qualquer status, usuários, denúncias, bairros e o histórico de ações.
5. O admin consegue **suspender** e reativar contas e **promover** ou rebaixar admins, sem SQL.
6. **Toda ação do admin fica registrada**: quem fez, quando, sobre o quê e por quê.

## Não-objetivos (agora)

1. Papéis intermediários (moderador, suporte). Só existem usuário e admin.
2. Entrar como outro usuário ("impersonar").
3. Preferências de notificação e e-mails de marketing.
4. Exportar os próprios dados (LGPD, portabilidade). Continua no item "LGPD" do Roadmap. Apagar a conta entra aqui.
5. Chat ou mensagens entre admin e usuário. O contato do admin com o usuário é sempre por e-mail.
6. Ocultar anúncios automaticamente por número de denúncias.
7. Reordenar fotos.
8. Painel de métricas com gráficos e séries no tempo. A visão geral mostra só números atuais.

## Anti-objetivos (seria fracasso mesmo funcionando)

1. O admin passar a ver o telefone ou o WhatsApp de alguém fora da regra de visibilidade do contato.
2. Trocar de CEP virar um jeito fácil de ver contatos "Só do meu bairro" de outros bairros.
3. Uma ação do admin que não deixa rastro.
4. Um admin rebaixado ou um usuário suspenso continuar agindo até o token vencer.
5. Ficar sem nenhum admin no sistema.
6. Quem denunciou ser identificado pelo dono do anúncio.
7. Um erro de digitação ao trocar o e-mail trancar a pessoa fora da própria conta.

## Regras: o usuário

### 1. Minha conta (`/account`)

1. A página mostra nome, e-mail (e se está confirmado), telefone, WhatsApp, CEP, endereço, bairro (com "(cidade toda)" quando for o caso) e a data de cadastro.
2. Mostra também se a pessoa **pode anunciar**. Quando não pode, mostra o que falta, com o mesmo texto de `publish_refusal` e um atalho para resolver (por exemplo, "Reenviar confirmação").
3. O menu ganha "Minha conta", ao lado de "Meus anúncios".

### 2. Editar o perfil

1. Campos editáveis direto: **nome**, **telefone**, **WhatsApp** e **complemento**.
2. As mesmas validações do cadastro. Nome é obrigatório e pelo menos um entre telefone e WhatsApp continua obrigatório.
3. Rua e número **não** são editados soltos: vêm do CEP, como no cadastro. Para mudar o endereço, a pessoa troca o CEP (item 3).
4. Mudar telefone ou WhatsApp **não** altera os anúncios já publicados. O contato de cada anúncio é editado no próprio anúncio (item 6).

### 3. Trocar o CEP (e o bairro)

1. A troca passa pelo mesmo caminho do cadastro: consulta ao ViaCEP, criação do bairro se ele não existir e "cidade toda" para CEP sem bairro. As mesmas recusas: CEP inexistente → 400 (`cep`), ViaCEP fora do ar → 503.
2. Para mudar de **bairro**, a pessoa precisa confirmar a senha atual.
3. **Intervalo mínimo:** uma troca de bairro a cada **30 dias**. Antes disso, a recusa diz a partir de quando a troca fica liberada. Trocar para outro CEP do **mesmo** bairro não conta e não tem limite. O admin pode corrigir o bairro de alguém a qualquer momento (regra 12.4).
4. **Os anúncios podem ir junto.** Quando a pessoa tem anúncios e o bairro muda, a tela pergunta, sem opção pré-marcada:
   1. **"Levar meus N anúncios para Parque Cecap"**: todos os anúncios dela, em qualquer status, passam para o bairro novo;
   2. **"Deixar meus anúncios em Vila Barros"**: eles continuam no bairro antigo.
   
   A tela avisa que levar os anúncios **muda quem os vê**. Eles passam a aparecer em "Meu bairro" e "Bairros vizinhos" do bairro novo e saem dos do antigo. Nos anúncios "Só do meu bairro", o contato passa a ser visto pelos moradores do bairro novo e deixa de ser visto pelos do antigo.
5. Quem deixou os anúncios no bairro antigo pode levar **cada um** depois, ao editá-lo (regra 6.6). Renovar e reativar, sozinhos, não mudam o bairro do anúncio.
6. O feed por alcance e a regra do contato passam a usar o bairro novo logo na requisição seguinte, porque os dois já leem o bairro do banco.

### 4. Trocar o e-mail

1. A pessoa informa o e-mail novo e a senha atual.
2. O e-mail novo fica **pendente**. Um link de confirmação (24 h, uso único, só o hash guardado, como os outros links) vai para o endereço novo, e um aviso sem link vai para o endereço antigo.
3. Enquanto o e-mail novo não for confirmado, **nada muda**: o login, a confirmação e os e-mails continuam no endereço antigo.
4. Ao confirmar, o e-mail novo passa a valer e já fica confirmado. Um e-mail novo que já pertence a outra conta é recusado (409 `email`), tanto ao pedir a troca quanto ao confirmar.
5. Um novo pedido de troca invalida o pedido pendente anterior.

### 5. Trocar a senha (logado)

1. A pessoa informa a senha atual e a nova, com as mesmas regras de tamanho da redefinição.
2. A troca encerra as **outras** sessões, pelo mesmo mecanismo de `password_changed_at` que a redefinição já usa. A sessão atual recebe tokens novos e continua.

### 6. Editar um anúncio

1. O dono edita título, descrição, preço, categoria, telefone e WhatsApp de contato e visibilidade do contato. As validações são as da criação, como preço obrigatório em `sale` e oculto em `giveaway`.
2. O dono também pode **remover uma foto** específica. Adicionar fotos continua como hoje, até 6.
3. Editar segue a mesma regra de publicar: exige cadastro completo (403 com `publish_refusal`). Remover foto não exige, como pausar ou apagar.
4. Editar **não** muda o status nem a data de expiração.
5. Um anúncio vendido ou expirado também pode ser editado, por exemplo antes de reativar.
6. **Mudar o bairro do anúncio:** quando o bairro do anúncio é diferente do bairro atual do dono, a edição mostra a opção "Mover para meu bairro atual (Parque Cecap)", com o mesmo aviso de mudança de público da regra 3.4. O único destino possível é o bairro atual do dono. O bairro nunca vem escolhido pelo navegador: a API só recebe o pedido "mover para o meu bairro" e lê o bairro do banco.

### 7. Apagar a conta

1. A pessoa confirma com a senha atual e digita "APAGAR" (ou algo equivalente) para evitar um clique acidental.
2. O que é apagado: o usuário, todos os anúncios dele (com as fotos no armazenamento), os links pendentes e as denúncias que ele fez.
3. O histórico do admin **fica**, mas sem o vínculo com a pessoa: o registro guarda um retrato do que era necessário (título do anúncio e motivo) e o vínculo com o usuário vira nulo.
4. Um último e-mail confirma que a conta foi apagada.
5. Conta suspensa também pode ser apagada. Depois disso, o mesmo e-mail pode criar uma conta nova. Esse risco é aceito (decisão 12 abaixo).
6. Se for o **último admin**, a exclusão é recusada (regra 13.2).

### 8. Denunciar um anúncio

1. Quem pode: um usuário logado, com e-mail confirmado, que não seja o dono do anúncio.
2. Motivos fixos: **Golpe ou fraude**, **Item proibido**, **Conteúdo ofensivo**, **Repetido ou spam**, **Outro**. Um texto opcional de até 500 caracteres; em "Outro", o texto é obrigatório.
3. Uma denúncia **aberta** por pessoa por anúncio. Repetir devolve uma mensagem amigável, sem duplicar.
4. Quem denunciou recebe "Obrigado, vamos analisar" e não recebe mais nada depois.
5. O dono do anúncio **não é avisado** de que foi denunciado. Ele só fica sabendo se o admin agir (remoção, com e-mail, como hoje).
6. A denúncia não esconde o anúncio. Só o admin decide.

## Regras: o admin

### 9. Quem é admin

1. Ser admin é o campo `is_admin` do usuário. O admin continua tendo um bairro e usa o app como qualquer pessoa.
2. **A permissão de admin é lida do banco a cada requisição em `/admin`**, e não só do token, como já é feito com a confirmação de e-mail. Rebaixar alguém vale na hora (anti-objetivo 4).
3. O primeiro admin continua sendo criado pelo seed ou por SQL. Os seguintes, pelo painel.

### 10. Painel (`/admin`)

Abas: **Visão geral**, **Denúncias**, **Anúncios**, **Usuários**, **Bairros** e **Histórico**. O item "Admin" do menu mostra quantas denúncias estão abertas.

### 11. Visão geral

Só números atuais: usuários (total, com e-mail confirmado, suspensos), anúncios por status, denúncias abertas, bairros com pelo menos um anúncio ativo, e cadastros e anúncios novos nos últimos 7 dias.

### 12. Usuários

1. Lista com busca por nome ou e-mail e filtros por bairro e situação (ativo, e-mail não confirmado, suspenso, admin).
2. O admin vê: nome, e-mail, se está confirmado, bairro, CEP, data de cadastro, número de anúncios por status, denúncias feitas e recebidas e suspensões anteriores. **Não vê telefone nem WhatsApp** (anti-objetivo 1).
3. Ações:
   1. **Suspender**, com motivo obrigatório. A pessoa recebe um e-mail com o motivo.
   2. **Reativar.** A pessoa recebe um e-mail.
   3. **Corrigir o bairro**, informando um CEP. Passa pelo mesmo caminho do item 3, sem o intervalo de 30 dias e sem a senha. Os anúncios **não** mudam de bairro nessa correção: quem decide é o dono, depois, pela regra 6.6.
   4. **Reenviar a confirmação de e-mail.**
   5. **Promover a admin** e **rebaixar** (regra 13).
4. O admin **não** edita nome, e-mail, telefone ou senha de ninguém, e **não** apaga contas. Apagar é direito do próprio usuário. Contra abuso, o admin suspende.

### 13. Suspensão e promoção

1. Conta **suspensa**:
   1. não entra (login recusado com mensagem própria, sem revelar mais do que "Conta suspensa. Fale com o suporte pelo e-mail X");
   2. não renova o token, e o token de acesso que já existe é recusado na requisição seguinte (anti-objetivo 4);
   3. tem **todos os anúncios ocultos**: somem do feed e o detalhe devolve 404. Eles não são apagados nem mudam de status;
   4. ao ser reativada, os anúncios voltam como estavam. O job de expiração continua correndo durante a suspensão.
2. **Sempre existe ao menos um admin.** Rebaixar ou apagar o último é recusado.
3. Um admin não suspende nem rebaixa a si mesmo. Para suspender outro admin, primeiro é preciso rebaixá-lo.

### 14. Anúncios

1. Uma rota própria do admin, **não** o feed público. Mostra anúncios em **qualquer status**, com busca por título e filtros por status, categoria, bairro e dono.
2. O admin vê o anúncio inteiro, inclusive o dono (nome e e-mail). O telefone e o WhatsApp de contato seguem a regra de visibilidade, como para qualquer pessoa (anti-objetivo 1).
3. Ação: **remover**, com motivo obrigatório e e-mail ao dono (comportamento de hoje), agora com registro no histórico. A remoção resolve as denúncias abertas daquele anúncio.
4. O admin **não edita** anúncios de outras pessoas.

### 15. Denúncias

1. A fila mostra as denúncias **abertas agrupadas por anúncio**, com a contagem e os motivos. Os anúncios com mais denúncias vêm primeiro e, no empate, os de denúncia mais antiga.
2. Para cada anúncio, o admin:
   1. **remove o anúncio** (regra 14.3), o que resolve todas as denúncias dele como "procedente";
   2. ou **arquiva** as denúncias como "improcedente", com uma nota opcional;
   3. e pode abrir o dono na aba Usuários para suspender.
3. O admin vê quem denunciou, para identificar quem denuncia demais ou de má-fé.
4. Denúncias resolvidas ficam consultáveis, com filtro.

### 16. Bairros e fronteiras

1. Lista dos bairros com nome, cidade, UF, tipo ("cidade toda"), número de usuários, de anúncios ativos e de fronteiras.
2. **Fronteiras:** o admin adiciona e remove pares, valendo as regras de hoje (um par guardado uma vez, nos dois sentidos, sem transitividade, sem par de um bairro com ele mesmo).
3. **Juntar bairros duplicados** (por exemplo "Jd. Cecap" com "Parque Cecap"): o admin escolhe o que fica e o que sai. Usuários e anúncios do que sai passam para o que fica, as fronteiras do que sai são somadas às do que fica (descartando pares repetidos e o par entre os dois) e o que sai é apagado. Tudo numa transação só, e o admin confirma vendo os números antes.
4. O admin **não** cria bairros à mão nem renomeia bairros. Bairros nascem do CEP.
5. Esta seção muda a regra do `AGENTS.md` que diz que fronteiras "never by the app". A regra passa a ser: fronteiras são dados, gravados por migration, script ou pelo painel do admin, **nunca** deduzidos por código. O script futuro do dono continua possível, porque grava na mesma tabela.

### 17. Histórico

1. Toda ação do admin gera um registro que não pode ser apagado: quem fez, quando, a ação, o alvo (usuário, anúncio, bairro ou denúncia), o motivo ou nota e um retrato mínimo do alvo (título do anúncio, nome do bairro), para continuar legível depois que o alvo sumir.
2. Ações registradas: remover anúncio, arquivar denúncia, suspender, reativar, corrigir bairro, reenviar confirmação, promover, rebaixar, adicionar ou remover fronteira e juntar bairros.
3. Aba com filtros por admin, ação e período.
4. Ações do próprio usuário (editar perfil, trocar CEP) **não** entram nesse histórico.

## Poder de controle, em resumo

| | Usuário (sobre si) | Admin (sobre os outros) |
|---|---|---|
| Ver dados | Todos os próprios | Nome, e-mail, bairro, CEP, datas, contagens. **Nunca** o telefone ou WhatsApp fora da regra de contato |
| Editar perfil | Nome, telefone, WhatsApp, complemento | Não |
| Bairro | Troca pelo CEP, com senha, 1 vez a cada 30 dias, e escolhe se os anúncios vão junto | Corrige pelo CEP, sem limite, com registro; não move anúncios |
| E-mail e senha | Troca os dois, com a senha atual | Só reenvia a confirmação |
| Anúncios | Cria, edita, remove fotos, pausa, vende, renova, apaga | Vê em qualquer status. Só remove, com motivo e e-mail ao dono |
| Conta | Apaga a própria | Suspende e reativa. Não apaga |
| Denúncias | Denuncia anúncios dos outros | Julga: remove ou arquiva |
| Papéis | — | Promove e rebaixa admins. Nunca fica sem nenhum |
| Bairros | — | Fronteiras e junção de duplicados |
| Rastro | — | Tudo vai para o histórico |

## Dados existentes

1. Nenhum usuário começa suspenso. Nenhuma denúncia existe.
2. O histórico começa vazio. Remoções anteriores não são reconstruídas.
3. A remoção pelo admin continua apagando o anúncio de vez. O histórico guarda o retrato.

## Seed, documentação e testes

1. **Seed:** um segundo admin, um usuário suspenso (com anúncio, que não deve aparecer no feed), denúncias abertas (um anúncio com mais de uma) e um par de bairros com grafia duplicada para testar a junção.
2. **Guia de testes e Postman:** cobrem cada ação deste documento, as recusas (último admin, intervalo de 30 dias, e-mail já em uso, denúncia repetida, denunciar o próprio anúncio, editar sem cadastro completo) e a perda de acesso imediata da conta suspensa e do admin rebaixado.
3. **`AGENTS.md`:** atualizar a regra das fronteiras (16.5) e a de que o anúncio guarda o bairro da publicação, que passa a valer "até o dono movê-lo para o bairro atual dele" (regras 3.4 e 6.6), descrever a suspensão e a checagem de admin no banco nas "Domain rules" e apontar esta spec como a atual, junto com a de abertura.

## Restrições

1. A arquitetura de sempre: portas em `internal/service/ports.go`, memstores nos testes de serviço, regras nos services, handlers finos, JSON em `snake_case`, erros `{"error","field"}`.
2. Migrations novas, numeradas a partir de `000016`. Nunca editar as aplicadas.
3. Entrada inválida nunca resulta em 500.
4. Sem novas dependências Go ou npm sem perguntar.
5. As rotas de admin ficam sob `/admin`, atrás de `RequireAdmin`, que passa a consultar o banco.
6. `make up`, `make seed`, `make test` e a collection do Postman continuam funcionando ao final.

## Histórias e ordem

Esta spec virou oito histórias. A ordem de implementação mora no Roadmap (#5), junto com as histórias que não vêm desta spec; esta lista não a repete.

- #46 Minha conta: ver e editar o perfil e trocar a senha (regras 1, 2 e 5).
- #47 Editar anúncio e remover foto (regras 6.1 a 6.5).
- #48 Trocar CEP, bairro e e-mail, mover anúncio e a correção de bairro pelo admin (regras 3, 4, 6.6 e 12.3.3). Fica para depois do lançamento.
- #49 Admin, a base: checagem de admin no banco, histórico, anúncios em qualquer status e visão geral (regras 9, 10, 11, 14 e 17).
- #50 Admin, usuários: lista, suspensão e promoção (regras 12 e 13, menos a 12.3.3).
- #51 Denúncias: o botão no anúncio e a fila no admin (regras 8 e 15).
- #52 Apagar a conta (regra 7). Depende da #49, porque precisa desvincular o histórico.
- #53 Admin, bairros: fronteiras e junção (regra 16). Fica para depois do lançamento.

A segurança (#49, #50, #51) e a exclusão da conta (#52) vêm antes de "Colocar no ar"; a troca de CEP (#48) e os bairros (#53), depois.

## Decisões tomadas pelo dono do produto

1. Ao trocar de bairro, a pessoa pode levar os anúncios para o bairro novo, sem precisar criar outros, sabendo que isso muda quem os vê (regras 3.4 e 6.6).
2. O resto desta spec foi aprovado como escrito.

## Decisões tomadas por mim (o dono pediu para eu escrever sem perguntas e depois aprovou)

1. Duas pontas numa spec só, entregues em 8 histórias.
2. Troca de bairro com senha e intervalo de 30 dias, para dificultar "visitar" outro bairro só para ver contatos. O CEP continua não verificado, então é um freio, não uma barreira.
3. A escolha de levar os anúncios não vem pré-marcada, vale para todos os anúncios de uma vez na troca e depois pode ser feita anúncio por anúncio. A correção de bairro pelo admin não move anúncios.
4. Troca de e-mail com o endereço novo pendente até ser confirmado, e um aviso para o antigo.
5. Trocar a senha logado encerra as outras sessões.
6. Editar anúncio exige cadastro completo. Remover foto não exige.
7. O admin não vê telefone nem WhatsApp, não edita perfis, não edita anúncios e não apaga contas.
8. Suspensão oculta os anúncios sem apagá-los e bloqueia o acesso na requisição seguinte.
9. Permissão de admin lida do banco a cada requisição em `/admin`.
10. Sempre ao menos um admin. Ninguém suspende ou rebaixa a si mesmo.
11. Denúncia não esconde nada sozinha. O dono do anúncio não é avisado da denúncia, e quem denunciou não é avisado do resultado.
12. Conta suspensa pode ser apagada, e o e-mail pode voltar. Risco aceito: guardar e-mails apagados contraria o objetivo de apagar.
13. Histórico de ações do admin imutável, com retrato mínimo do alvo.
14. Fronteiras e junção de bairros pelo painel, o que revoga o não-objetivo 4 da spec de abertura e muda uma regra do `AGENTS.md`.
15. Visão geral só com números atuais, sem gráficos.

## Deixado para quem construir

1. Nomes de tabelas, colunas e rotas. Sugestões: `users.suspended_at` e `users.suspension_reason`, `users.pending_email`, `users.neighborhood_changed_at`, link do tipo `email_change`, `listing_reports`, `admin_actions`, rotas `PATCH /me`, `POST /me/password`, `POST /me/email`, `POST /me/cep`, `DELETE /me`, `PATCH /listings/:id`, `DELETE /listings/:id/photos/:n`, `POST /listings/:id/reports` e `/admin/...`.
2. Onde fica a checagem de suspensão (no middleware de auth, com uma consulta por requisição autenticada, ou outra forma), desde que o anti-objetivo 4 valha.
3. Como ocultar os anúncios de contas suspensas no feed e no detalhe (JOIN, filtro ou outra forma).
4. O endereço de "fale com o suporte" na mensagem de conta suspensa (uma variável de ambiente, por exemplo).
5. O visual das telas, seguindo o da história #20.
6. Como dividir cada história em subtarefas.
