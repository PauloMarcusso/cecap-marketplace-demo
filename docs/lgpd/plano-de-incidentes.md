# Plano de incidentes de segurança com dados pessoais

Cecap Marketplace · história #84 · última revisão: 2026-11-16 · uma página

Base: Res. CD/ANPD nº 15/2024 (comunicação de incidente), art. 48 da LGPD (**a confirmar** no texto oficial). Se o regulamento mudar, valem o texto vigente e a orientação da ANPD. O relatório preliminar lembra que o prazo dobrado para agente de pequeno porte (Res. nº 2/2022) **precisa ser conferido**: este plano usa o prazo menor, três dias úteis, sem dobrar.

## Quem avalia

O controlador, que é também o encarregado (contato: `SUPPORT_EMAIL`). Ele decide, com quem opera a infraestrutura (#86), se há incidente e se há risco ou dano relevante. Um registro de cada incidente (data, o que houve, decisão e motivo) é guardado, mesmo quando a conclusão é "não comunicar". O registro tem dado sensível: fica **fora do repositório** (nem em issue, PR ou commit), com o controlador, que o guarda em local de acesso restrito.

## O que é incidente

Acesso não autorizado, perda, vazamento, alteração ou destruição de dados pessoais. Exemplos neste app: banco ou bucket de fotos exposto; segredo da API (`JWT_SECRET`, chaves AWS, senha do SMTP) vazado; conta de admin tomada; telefone ou WhatsApp mostrado a quem não podia ver (falha em `redactContact`); cópia de segurança perdida ou exposta; e-mails enviados à pessoa errada.

## Como decidir se há risco ou dano relevante

Perguntar, por escrito, e comunicar se houver "sim" em qualquer uma (na dúvida, comunicar):

1. Foram expostos telefone, WhatsApp, endereço (CEP, rua, número), e-mail ou nome de pessoas que não deveriam vê-los?
2. Foram expostas senhas ou hashes de senha, tokens, ou links de uso único ainda válidos?
3. O texto de denúncias ou o motivo de suspensões foi exposto?
4. A pessoa pode sofrer golpe, assédio, perseguição ou perda financeira por causa disso?
5. Quantas pessoas e quanto tempo? (Muitas pessoas, ou exposição longa, aumentam o risco.)
6. Há dado de pessoa vulnerável? O app é só para maiores de 18 anos, mas a pessoa pode ter dado sensível em texto livre ou foto.

Sem dado pessoal, ou com dado já cifrado/sem chance de uso (por exemplo, só hashes de token que já expiraram), não há risco relevante; anotar no registro.

## Prazo

**Três dias úteis** a partir do conhecimento do incidente para comunicar à ANPD e aos titulares afetados (Res. CD/ANPD nº 15/2024). Contar do dia em que o controlador soube, não do dia em que acabou a investigação. Se faltar informação, comunicar o que se sabe e complementar depois, na forma que a Resolução permitir (**a confirmar**).

## Primeiras horas

1. Conter: trocar segredos, revogar tokens (trocar `JWT_SECRET` invalida todas as sessões), suspender o acesso exposto, fechar o bucket ou o banco.
2. Preservar: guardar logs e cópias de segurança do período antes de apagar nada.
3. Avaliar com a lista acima e registrar a decisão.
4. Se decidir comunicar: ANPD e titulares dentro do prazo.

## Vazamento de credencial

Em todos os casos, registrar (data, o que houve, decisão e motivo), como em "Quem avalia", e avaliar o risco para os titulares pela lista acima. Comandos e console ficam nos guias da #86.

- **`JWT_SECRET`:** gerar um novo segredo (`docs/deploy/README.md`), substituí-lo no Parameter Store (#86) e reiniciar a API. Trocar o segredo derruba todas as sessões: os tokens antigos deixam de validar e todos precisam entrar de novo.
- **Chaves AWS:** revogar a chave ou o usuário/role no IAM, criar novos, atualizar no Parameter Store (#86) e auditar o CloudTrail do período.
- **Senha do SMTP:** trocar no provedor e atualizar no Parameter Store (#86).
- **`DATABASE_URL`:** trocar a senha do banco, atualizar no Parameter Store (#86) e reiniciar a API.

## Outros cenários

Valem os passos de "Primeiras horas" e, no fim, o registro e a avaliação de risco. Comandos e console ficam nos guias da #86.

- **Backup ou snapshot do banco exposto:** tirar o compartilhamento ou o acesso público da cópia e revogar quem teve acesso; tratar como banco exposto, pois a cópia tem e-mails, telefones, endereços e hashes de senha. Trocar `JWT_SECRET` e a senha do banco, e avaliar se os hashes de senha exigem pedir nova senha a todos. Conferir nos registros de auditoria da conta quem acessou a cópia e quando, e **exportar e guardar esses registros assim que o incidente for detectado**: eles vencem em 30 dias e sem eles não há como estimar o que foi baixado. Ver também a retenção de 30 dias das cópias (`docs/deploy/README.md`, "Retenção"): as cópias mais antigas não deveriam existir.
- **Bucket de fotos exposto:** as fotos já são servidas por endereço público (`docs/regras/fotos.md`), então o incidente é o bucket ter ficado com **listagem pública, escrita pública** ou conter algo além das fotos. Revisar a política e as permissões do bucket, auditar os acessos do período (logs de acesso do bucket e CloudTrail), conferir se algum objeto foi trocado ou apagado e se há objeto que não é foto de anúncio. Fotos não trazem metadados (gravadas pelo servidor), mas podem mostrar pessoas, documentos ou endereços: avaliar pela lista de risco.
- **Token de link vazado em log:** os links de uso único (`one_time_links`; ver `AGENTS.md` e `docs/regras/`) carregam o token na query. Se algum log o gravou (por exemplo o `error_log` do nginx, `docs/deploy/README.md`, "Headers de segurança"), invalidar os links do **tipo afetado** (confirmação de e-mail, recuperação de senha, troca de e-mail ou o que for) apagando-os em `one_time_links`, o que obriga a pedir novo; apagar ou redigir o log e quem o copiou; corrigir a origem do vazamento. Link já usado ou vencido não tem risco; anotar no registro.
- **Coleta em massa de contatos:** sinais são muitas contas novas abrindo contatos de anúncios diferentes, ou contas perto do limite `RATE_CONTACT_VIEWS_PER_USER` (`docs/regras/limites-de-tentativas.md`). Suspender as contas envolvidas (`docs/regras/admin-usuarios.md`), conferir nos registros de acesso o volume de `GET /listings/:id` por conta e IP, estimar quais anúncios e donos tiveram contato exposto, e avaliar baixar o limite. O contato que a pessoa viu seguindo as regras de visibilidade não é vazamento por si; a coleta em massa por quem se cadastrou para isso deve ser avaliada pela lista de risco.

## Restaurar um backup

Restaurar volta o banco a uma data antiga e **traz de volta contas que foram apagadas depois dela**, o que contraria a exclusão prometida. Depois de restaurar, antes de reabrir o app: levantar as exclusões de conta feitas desde a data da cópia (pedidos recebidos no e-mail do suporte, logs de acesso a `POST /auth/delete-account` do período, e e-mails de "conta apagada" enviados) e reaplicá-las, na forma de `docs/regras/exclusao-de-conta.md`, inclusive as fotos no bucket. Registrar a lista reaplicada no registro do incidente.

## Canal da ANPD

Comunicação de incidente de segurança pelo formulário da ANPD no site `https://www.gov.br/anpd` (página de "comunicação de incidente de segurança"). O endereço exato do formulário não foi confirmado: **conferir antes do lançamento** e anotar aqui. Para titulares: e-mail para o endereço cadastrado e aviso em destaque no app.

## O que a comunicação contém

Natureza do incidente; quais dados e quantas pessoas; riscos para elas; o que foi feito para conter e reduzir o dano; medidas que a pessoa pode tomar; contato do controlador e do encarregado; motivo de não ter comunicado a tempo, se for o caso. (Lista conforme a Res. nº 15/2024; conferir o texto oficial, **a confirmar**.)

## Modelo de aviso ao titular

> Assunto: Aviso de segurança sobre seus dados no Cecap Marketplace
>
> Olá, [nome].
>
> Em [data], percebemos que [o que aconteceu, em uma ou duas frases]. Isso pode ter afetado [quais dados: por exemplo, seu nome, e-mail e telefone].
>
> O que fizemos: [contenção, correção, comunicação à ANPD em dd/mm].
> O que você pode fazer: [trocar a senha, desconfiar de mensagens que peçam códigos ou dinheiro, apagar o link recebido, etc.].
>
> Os riscos que enxergamos são: [descrever com franqueza].
>
> Dúvidas ou pedidos: [e-mail de contato]. O mesmo endereço atende como encarregado.
>
> Cecap Marketplace

## Depois

Registrar a causa e a correção; revisar este plano e o registro das operações. Reavaliar o enquadramento como agente de pequeno porte se o app crescer ou tratar dado de alto risco (**a confirmar**, art. 4º da Res. nº 2/2022).
