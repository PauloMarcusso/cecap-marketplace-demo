# Avaliação de legítimo interesse

Cecap Marketplace · história #84 · última revisão: 2026-11-29

Base: legítimo interesse, art. 7º, IX, e art. 10 da LGPD. A avaliação segue o teste do relatório preliminar: finalidade, necessidade, balanceamento e salvaguardas. É uma análise do projeto, não parecer jurídico; o texto dos artigos citados deve ser conferido no oficial (**a confirmar**, conforme a seção 16 do relatório).

O app não usa consentimento como base. Os tratamentos abaixo não dependem de a pessoa "aceitar": dependem desta avaliação.

## 1. Moderação e denúncias

**Dados:** `listing_reports` (quem denunciou, motivo, texto de até 500 caracteres, título, dono do anúncio, resolução) e `users.suspended_at` / `suspension_reason`.

- **Finalidade.** Proteger os usuários de golpes, conteúdo proibido, ofensas e spam, e manter o serviço confiável. É interesse legítimo do controlador e dos usuários.
- **Necessidade.** Sem guardar a denúncia e a decisão, o admin não vê que o mesmo anúncio ou a mesma conta foi denunciado várias vezes, e não revisa uma decisão. Só o necessário é guardado: motivo, texto curto (obrigatório), título, e quem denunciou. Telefone, WhatsApp e endereço nunca aparecem na fila. A denúncia não esconde nada e não avisa ninguém, para não expor quem denuncia.
- **Balanceamento.** Quem é denunciado tem a expectativa razoável de que um serviço de classificados modere. O impacto possível (suspensão, remoção) é relevante, por isso só o admin decide, e o motivo da suspensão é interno. A pessoa pode pedir esclarecimento pelo e-mail de contato. Quem denuncia espera que o nome não vá ao denunciado: não vai.
- **Salvaguardas.** Só admins veem a fila e o texto; quem denunciou vê as próprias denúncias, e o dono do anúncio vê só as procedentes (motivo, data e resultado), nunca quem denunciou nem o texto; uma denúncia aberta por pessoa por anúncio (sem uso como arma em massa); texto livre limitado a 500 caracteres; Termos pedem que ninguém inclua dado sensível; decisões registradas no histórico do admin; a pessoa pode apagar a conta, o que apaga as denúncias que ela fez; a política promete só análise, sem prazo nem resultado.

## 2. Histórico do admin

**Dados:** `admin_actions` (admin, ação, data, motivo, tipo e identificador do alvo, rótulo do alvo).

- **Finalidade.** Prestação de contas: saber quem fez o quê, quando e por quê, e poder corrigir um erro ou responder a uma contestação. Também protege o controlador em disputas (exercício regular de direitos, art. 7º, VI, citado pelo relatório; **a confirmar**).
- **Necessidade.** Não há como provar uma ação de moderação sem um registro que não possa ser reescrito. Por isso nenhuma rota edita ou apaga essas linhas. Mas a identidade do alvo não precisa permanecer: a ação, a data, o admin e o motivo bastam para a prestação de contas.
- **Balanceamento.** Guardar para sempre nome e e-mail de quem apagou a conta contradiz a exclusão e a minimização (risco apontado pelo relatório). Por isso, ao apagar a conta, `target_label` das ações sobre ela vira "Conta apagada" e `target_id` fica nulo. As ações sobre anúncios mantêm o título (não é dado da pessoa por si só; a ligação à pessoa já foi desfeita).
- **Salvaguardas.** Só admins veem; o admin não vê telefone, WhatsApp nem endereço em nenhuma tela; o motivo de uma suspensão nunca é mostrado à pessoa; anonimização do rótulo na exclusão; prazo de guarda a definir (hoje sem prazo, ponto em aberto para o dono); orientar admins a não escrever dado pessoal no motivo, que não é reescrito.

## 3. Manter as denúncias recebidas depois que a conta é apagada

**Dados:** denúncias de outras pessoas contra anúncios de quem apagou a conta, só com título, motivo, data e resolução.

- **Finalidade.** Manter o histórico de como as contas se comportam, para reconhecer padrões (por exemplo, a mesma pessoa que apaga a conta e volta a se cadastrar depois de denúncias), e proteger quem denunciou de ter a denúncia desfeita pelo apagamento da conta do denunciado.
- **Necessidade.** Sem o histórico, apagar a conta serviria para fugir da moderação. O que se mantém é o mínimo: o título, o motivo e a resolução, sem vínculo com a pessoa (`listing_id` e `listing_owner_id` nulos).
- **Balanceamento.** Para a pessoa, o dado deixa de ser identificável ao ser desvinculado; o efeito sobre ela é praticamente nulo. O interesse da plataforma e de quem denunciou é real. Ressalva: o título e o texto livre podem permitir que alguém reconheça o anúncio; por isso o texto da denúncia é curto e a política declara isso.
- **Salvaguardas.** Desvínculo na exclusão; as denúncias que a própria pessoa fez são apagadas; as abertas são resolvidas como `apagado_pelo_dono`; só o admin acessa; a política diz que essas informações podem permanecer sem identificação; prazo máximo a definir (em aberto para o dono).

## 4. Registros de acesso e limites de tentativa

**Registros de acesso.** Dados: IP, data e hora, método, rota (no nginx, sem a query string), status, tamanho e tempo de resposta, user-agent (ver `registro-de-operacoes.md`, 3.8).

- **Finalidade.** Segurança e operação: investigar abuso, invasão e falhas, e diagnosticar o serviço.
- **Necessidade.** Sem o IP e a hora de cada requisição não há como rastrear um ataque nem reproduzir um erro. Não se grava corpo, token, query string do nginx nem `Referer`.
- **Balanceamento.** Quem usa um serviço web espera que o servidor registre o acesso; o dado fica com quem opera a infraestrutura, nenhuma tela do app o mostra e o prazo é curto. Impacto baixo.
- **Salvaguardas.** Retenção de **30 dias**, cumprida pela infraestrutura (#86); acesso restrito a quem opera; sem uso para outra finalidade. A aplicação do art. 15 do Marco Civil a este app não foi confirmada por advogado; por isso não se chama de obrigação legal.

**Limites de tentativa.** O uso do IP em memória nos limites de tentativa (login, cadastro, recuperação de senha) é segurança, legítimo interesse: o dado fica só em memória por minutos a 1 hora e não é usado para outra finalidade.

## 5. Primeiro nome, mês de entrada e contagem de anúncios ativos no anúncio

**Dados:** o primeiro nome (`users.name`, só a primeira palavra), o mês e o ano de `users.created_at` e o número de anúncios ativos da pessoa, mostrados no detalhe do anúncio ("Quem anuncia") para qualquer pessoa, mesmo sem conta. Não aparecem no feed.

- **Finalidade.** Dar confiança a quem negocia: saber com quem fala, há quanto tempo a pessoa está no app e se tem outros anúncios.
- **Necessidade.** Um anúncio anônimo, sem nenhum sinal da pessoa, dificulta a decisão de contatar. Só o mínimo aparece: nada de sobrenome, e-mail, telefone, endereço ou CEP.
- **Balanceamento.** Quem anuncia espera ser identificado de algum modo para vender a vizinhos. O primeiro nome é pouco identificador sozinho; o impacto é baixo. O telefone e o WhatsApp continuam sob a regra de visibilidade do contato.
- **Salvaguardas.** A política de privacidade (atualizada em 22/11/2026) declara o uso; sem novo aceite dos Termos por causa desta contagem (a versão subiu depois, para `2026-11-26`, por outro motivo: a retenção de logs); a pessoa que não quer aparecer pode apagar o anúncio ou a conta; a contagem só considera anúncios ativos; conta suspensa não tem o anúncio público.

## 6. Revisão

Revisar esta avaliação quando: o app tiver receita ou CNPJ; mudar o que o admin vê; aparecer novo uso de denúncias ou de moderação (por exemplo, decisão automática); a ANPD publicar orientação nova. Quem revisa: o controlador.
