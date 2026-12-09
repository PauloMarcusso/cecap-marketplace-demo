# Abertura para qualquer bairro — Design

**Data:** 2026-11-02
**Status:** aprovada
**Substitui:** `2026-10-30-bairros-cecap-design.md` (classificação Cecap/satélite/outro, publicação restrita e contato `cecap_only`). O que aquela spec decidiu e não é contrariado aqui continua valendo, por exemplo o bairro vem do CEP pelo ViaCEP e o anúncio guarda o bairro de quem publicou.

---

## Intenção

O MVP nasceu como "o marketplace do Cecap", aberto aos poucos para os bairros vizinhos. Essa barreira acaba: **qualquer pessoa, de qualquer bairro, usa o app por completo**. O Cecap passa a ser um bairro como os outros.

O espírito de comércio entre vizinhos continua, mas como **ponto de partida, não como restrição**. O feed começa pelo bairro de quem está olhando, completa com os bairros que fazem fronteira com ele e deixa ver tudo com um toque.

## Objetivos

1. Qualquer pessoa com cadastro completo pode anunciar, seja qual for o bairro.
2. Todo usuário tem um bairro, identificado pelo CEP. Bairros novos são criados automaticamente no cadastro.
3. O feed tem três alcances: **Meu bairro** (padrão), **Bairros vizinhos** e **Todos**.
4. Quando "Meu bairro" tem poucos anúncios, o feed completa com anúncios dos bairros vizinhos.
5. O anunciante escolhe quem vê o contato: **Só do meu bairro** ou **Todos** (todos com conta).
6. O app sabe guardar e usar fronteiras entre bairros. Preencher essas fronteiras fica para depois.

## Não-objetivos (agora)

1. Descobrir fronteiras automaticamente. O dono vai escrever no futuro um script que cruza CEPs e gera os pares. Esta spec só garante o lugar onde esses pares ficam e que o feed os usa.
2. Mudar o nome ou a identidade visual. "Cecap Marketplace", título, manifesto, cabeçalho e e-mail remetente ficam como estão.
3. Editar perfil ou trocar de bairro depois do cadastro. Isso continua no Roadmap ("Editar perfil e corrigir o bairro").
4. Painel admin para bairros ou fronteiras. Por ora, isso é feito por migration, seed ou script.
5. Ver anúncios de um bairro escolhido no mapa ou por nome. Os alcances são sempre relativos ao bairro de quem está logado.

## Anti-objetivos (seria fracasso mesmo funcionando)

1. Sobrar algum lugar em que morar no Cecap dê mais direitos do que morar em outro bairro.
2. Um contato que hoje está restrito passar a ser visto por qualquer pessoa com conta sem o dono escolher (a troca de público dos `cecap_only` na migração é aceita; ver regra 4.7).
3. Precisar mudar código para cadastrar fronteiras quando o script do dono existir.
4. O cadastro ficar mais burocrático do que hoje.
5. Feed vazio e mudo: se não houver o que mostrar no alcance escolhido, o app diz isso e oferece ampliar.

## Regras

### 1. Bairros

1. O bairro de cada pessoa vem do CEP, pelo ViaCEP, como hoje. O texto de bairro enviado pelo navegador nunca decide nada.
2. Se o bairro devolvido pelo ViaCEP (nome + cidade + UF, com a mesma normalização de hoje) já existe, o usuário é ligado a ele. Se não existe, **o bairro é criado** na hora.
3. **CEP sem bairro** (cidades com CEP único): a **cidade inteira vira o bairro** da pessoa. Esse bairro fica marcado como "cidade toda" e aparece como "Cunha (cidade toda)", por exemplo. Para todas as regras abaixo, é um bairro como os outros.
4. ViaCEP fora do ar continua recusando o cadastro (503). CEP inexistente continua 400 no campo `cep`.
5. A situação `core`/`satellite` e o `ResidentTier` (`cecap`/`satellite`/`other`) **deixam de existir**. A única pergunta sobre um usuário passa a ser "qual é o bairro dele".
6. **Grafias diferentes do mesmo bairro** (por exemplo "Jd. Cecap" e "Parque Cecap") viram bairros separados. Isso é um risco aceito: no cadastro novo, o nome vem do ViaCEP, que usa a base dos Correios e escreve cada bairro de um jeito só. As variantes vêm de dados antigos digitados à mão. Não há tabela de apelidos agora. Unificar duplicados fica para o script futuro do dono.
7. A regra do item 1.3 vale para qualquer CEP sem bairro, inclusive em cidade grande (CEP de grande usuário, por exemplo). Esse caso é raro em CEP residencial e é aceito.

### 2. Fronteiras (vizinhos)

1. Dois bairros são vizinhos quando **fazem fronteira**. A relação vale nos dois sentidos e não é transitiva: o vizinho do meu vizinho só é meu vizinho se também encostar no meu bairro.
2. As fronteiras são dados, guardados como pares de bairros. Cada par é guardado uma vez só, e a consulta trata A–B e B–A como a mesma coisa.
3. O app nasce com as fronteiras conhecidas: Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima (Guarulhos/SP).
4. Bairro sem fronteiras cadastradas é normal (será o caso da maioria por um tempo). Para ele, "Bairros vizinhos" mostra o mesmo que "Meu bairro".
5. Um bairro "cidade toda" pode ter fronteiras com outros bairros, como qualquer bairro.

### 3. Feed

1. Três alcances:
   1. **Meu bairro**: anúncios do bairro de quem está logado.
   2. **Bairros vizinhos**: anúncios do bairro dela e dos bairros que fazem fronteira com ele.
   3. **Todos**: todos os anúncios ativos, como é hoje.
2. Logado, o feed abre em **Meu bairro**. Sem login, o app não sabe o bairro: o feed abre em **Todos** e o seletor de alcance não aparece.
3. A escolha da pessoa fica lembrada no aparelho. Se ela mudou para "Todos", na próxima visita continua em "Todos".
4. **Complemento automático:** em "Meu bairro", se o bairro tem menos de **N** anúncios ativos (já considerando a categoria escolhida), o feed mostra também os dos bairros vizinhos.
   1. Os do próprio bairro vêm primeiro. Os dos vizinhos vêm depois, e o card já mostra o bairro de cada anúncio.
   2. O app avisa que completou, com algo como "Poucos anúncios em Vila Barros. Mostrando também bairros vizinhos."
   3. N é configuração do sistema (variável de ambiente), com valor inicial **8**, que é duas linhas da grade no desktop.
   4. O complemento só acontece em "Meu bairro". "Bairros vizinhos" e "Todos" não completam nada.
5. Se mesmo assim o feed ficar vazio, o estado vazio oferece ampliar o alcance ("Ver bairros vizinhos" ou "Ver todos").
6. O filtro de categoria e a paginação ("Carregar mais") continuam funcionando junto com o alcance.
7. Ordem dentro de cada grupo: mais recentes primeiro, como hoje.

### 4. Visibilidade do contato

1. Duas opções no formulário do anúncio:
   1. **Só do meu bairro** (padrão): o contato aparece para usuários logados, com e-mail confirmado, cujo bairro é o **bairro do anúncio**.
   2. **Todos**: o contato aparece para qualquer usuário logado com e-mail confirmado.
2. Sem conta, ninguém vê o contato. Aparece o convite para entrar ou criar conta.
3. Vizinhos não entram na regra do contato. É o mesmo bairro, ou todos com conta.
4. O dono do anúncio sempre vê o próprio contato.
5. O bairro do anúncio é o de quem publicou, no momento da publicação, como hoje.
6. A regra continua no backend (`redactContact`), que devolve o contato já filtrado e o motivo da ocultação. Os motivos passam a ser:
   1. precisa entrar (visitante);
   2. precisa confirmar o e-mail (logado sem confirmação, quando confirmar resolveria);
   3. só para moradores do bairro do anúncio. A mensagem cita o bairro: "Contato disponível só para moradores de Vila Barros".
7. Migração dos anúncios existentes:
   1. `cecap_only` vira "Só do meu bairro".
   2. `registered_only` vira "Todos".
   3. `public` vira "Todos". Esses ficam mais fechados do que hoje, porque passam a exigir login, e isso é aceito.
   4. Nenhum contato passa a ser visto por qualquer pessoa com conta sem o dono escolher. Mas o público de um `cecap_only` muda quando o anúncio não é do Parque Cecap: um anúncio da Vila Barros que hoje só moradores do Cecap veem passa a ser visto só por moradores da Vila Barros. O mesmo vale para anúncios antigos sem bairro, que recebem o bairro do dono. O dono do produto aceitou essa troca, sem aviso ao anunciante.

### 5. Quem pode anunciar

1. Para anunciar (criar, renovar, reativar e enviar fotos), a pessoa precisa de **cadastro completo**:
   1. nome;
   2. e-mail confirmado;
   3. telefone ou WhatsApp, pelo menos um;
   4. bairro identificado (sempre verdade depois do item 1.3 das regras de bairros).
2. Complemento de endereço é opcional e não conta para "completo".
3. Pausar, marcar como vendido e apagar continuam liberados sempre, como hoje.
4. A recusa diz o que falta, com o primeiro item pendente: "Confirme seu e-mail para anunciar", "Informe um telefone ou WhatsApp para anunciar" etc. A API aplica a regra e o `/me` devolve a recusa, como hoje com `publish_refusal`. O app só mostra.
5. **Na prática:** o cadastro já exige nome, e-mail, telefone e CEP. Então, para quem se cadastra pelo app, o único item que pode faltar é o e-mail confirmado. A regra completa existe para contas antigas ou criadas por outros meios, e para quando existir edição de perfil.

### 6. Cadastro

1. Saem do formulário e da API: condomínio, bloco e apartamento. O complemento (que já existe e é opcional) cobre esse uso.
2. A tabela `condominiums` e a rota `GET /condominiums` saem. As colunas antigas do usuário são removidas por migration nova.
3. O resto do cadastro fica como está.

### 7. Textos

1. Saem ou mudam os textos que afirmam a restrição antiga:
   1. "Por enquanto, só moradores de … podem anunciar" (some: não há mais recusa por bairro);
   2. "Contato disponível só para moradores do Cecap" (vira a mensagem com o bairro do anúncio);
   3. a opção "Só moradores do Cecap" no formulário;
   4. o subtítulo da Home "Produtos, serviços e desapegos do Cecap e dos bairros vizinhos" (vira algo sem nome de bairro, como "Produtos, serviços e desapegos perto de você").
2. A marca "Cecap Marketplace" fica.

## Dados existentes

1. Usuários sem bairro ligado (os `other` de hoje) ganham bairro: a migration cria os bairros que faltam a partir do bairro, cidade e UF já gravados no usuário (que vieram do ViaCEP no cadastro). Usuário sem bairro gravado recebe o bairro "cidade toda" da sua cidade.
2. Anúncios sem bairro recebem o bairro do dono, como foi feito na migração anterior.
3. Visibilidade do contato: conforme o item 4.7 das regras.
4. A coluna de situação dos bairros (`tier`) e o tipo `neighborhood_tier` saem.

## Seed, documentação e testes

1. **Seed:** contas em pelo menos três bairros, sendo dois vizinhos (Parque Cecap e Vila Barros) e um não vizinho (Vila Miriam), mais uma conta de cidade com CEP único. Anúncios nas duas visibilidades. Um bairro com menos de N anúncios, para o complemento automático aparecer.
2. **Guia de testes e Postman:** cobrem os três alcances do feed, o complemento, a regra do contato (mesmo bairro vê, outro bairro não vê, visitante não vê) e a publicação liberada para qualquer bairro.
3. **`AGENTS.md`:** a seção "Domain rules" e a descrição do projeto são reescritas para o novo modelo. Não sobra menção a `cecap`/`satellite`/`other` como regra.
4. **Skills do fluxo** (`nova-historia`, `implementar-historia`): revisar exemplos que citam a regra antiga.
5. A spec `2026-10-30-bairros-cecap-design.md` ganha no topo um aviso de que foi substituída por esta.

## Restrições

1. Seguir a arquitetura atual: portas em `internal/service/ports.go`, memstores nos testes de serviço, regras nos services e handlers finos, JSON em `snake_case`, erros `{"error","field"}`.
2. Migrations novas e numeradas a partir de `000011`. Nunca editar as aplicadas. Remover valores de enum no Postgres exige trocar o tipo (não existe `DROP VALUE`).
3. Entrada inválida nunca resulta em 500.
4. `make up`, `make seed`, `make test` e a collection do Postman continuam funcionando ao final.
5. Sem novas dependências Go ou npm sem perguntar.

## Ordem em relação ao Roadmap

1. A história #20 (Home com visual novo, PR #25) termina primeiro, como está, sem textos novos que citem "Cecap e bairros vizinhos".
2. Esta spec vira uma ou mais histórias, que entram no Roadmap logo depois da #20 e antes da #16.

## Decisões tomadas pelo dono do produto

1. O app abre para qualquer bairro. O Cecap deixa de ser regra.
2. Feed com "Meu bairro" (padrão), "Bairros vizinhos" e "Todos".
3. Vizinho é quem faz fronteira. As fronteiras virão de um script futuro do dono e não são prioridade agora.
4. Abaixo de N anúncios no bairro, o feed completa com os vizinhos.
5. Contato "Só do meu bairro" ou "Todos". "Todos" quer dizer todos com conta, e sem conta ninguém vê.
6. Cadastro completo: nome, e-mail confirmado, telefone ou WhatsApp e CEP com bairro. Complemento opcional.
7. CEP sem bairro: a cidade inteira vira o bairro.
8. Nome e identidade ficam por enquanto.
9. Ordem: #20 primeiro, depois esta.
10. Na migração, `cecap_only` vira "Só do meu bairro" mesmo quando isso troca o público do contato (regra 4.7.4).

## Decisões tomadas por mim (não pelo dono do produto)

1. N inicial = 8, configurável por variável de ambiente.
2. Sem login, o feed abre em "Todos" e o seletor de alcance não aparece.
3. A escolha de alcance fica guardada no aparelho (navegador), não na conta.
4. O complemento automático considera a categoria escolhida e avisa na tela que completou.
5. "Só do meu bairro" é o padrão para anúncios novos.
6. Condomínio, bloco e apartamento saem do cadastro e do banco.
7. Fronteiras iniciais: Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima.
8. A mensagem de contato oculto cita o nome do bairro do anúncio.
9. Grafias diferentes do mesmo bairro viram bairros separados, sem tabela de apelidos (regra 1.6).
10. CEP sem bairro em cidade grande também vira "cidade toda" (regra 1.7).

## Deixado para quem construir

1. Nomes de tabelas, colunas e valores de enum. Sugestões: `neighborhoods.kind` (`bairro` | `cidade`), `neighborhood_borders (a_id, b_id)` com `a_id < b_id`, visibilidade `neighborhood_only` | `registered`.
2. O formato do parâmetro de alcance na API (por exemplo `GET /listings?scope=bairro|vizinhos|todos`) e como o feed responde que completou com vizinhos.
3. Como a paginação funciona com o complemento automático, desde que os do próprio bairro venham antes e nenhum anúncio se repita entre páginas.
4. Visual do seletor de alcance e do aviso de complemento, seguindo o visual da #20.
5. Como dividir em histórias e subtarefas.
