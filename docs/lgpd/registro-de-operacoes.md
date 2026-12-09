# Registro das operações de tratamento de dados pessoais

Cecap Marketplace · história #84 · última revisão: 2026-11-26

Este é o registro simples das operações de tratamento (formato de tabela no repositório, como o relatório preliminar sugere). Ele é a fonte da Política de privacidade: cada linha da política vem daqui. Não substitui parecer jurídico. Pontos marcados **a confirmar** vêm do relatório preliminar (`docs/superpowers/LGPD para o Cecap Marketplace (história #84)_ rela.pdf`) e devem ser conferidos no texto oficial antes do lançamento.

Quando o código mudar o que é guardado, mostrado ou apagado, esta página muda no mesmo PR.

## 1. Quem trata

- **Controlador:** "Cecap Marketplace", contato no e-mail de `SUPPORT_EMAIL` (padrão `suporte@cecap.example`). O mesmo contato atende como encarregado e recebe os pedidos de direitos dos titulares. Quando houver CNPJ, a identificação muda (fica para a #86 ou depois).
- **Operadores e terceiros:**
  - **AWS**, região São Paulo (`sa-east-1`): hospedagem do sistema, do banco e das fotos (S3). A região e a infraestrutura vêm da #86.
  - **Provedor de e-mail** (SMTP): recebe o endereço do destinatário e o texto de cada e-mail enviado. O provedor ainda não foi escolhido; a política cita a categoria. A #86 nomeia o provedor e declara a transferência internacional, se houver (art. 33 da LGPD e Res. CD/ANPD nº 19/2024, **a confirmar**).
  - **ViaCEP**: recebe só o CEP digitado. Se é operador ou terceiro, **a confirmar**.
- **Tratamento entre usuários:** quem anuncia escolhe quem vê seu telefone e WhatsApp, mas é o app que decide exibir (ver 3). A responsabilidade pela exibição é do app. Ponto **a confirmar** com advogado.

## 2. Bases legais usadas

| Sigla | Base | Onde vale |
|---|---|---|
| **C** | Execução de contrato, art. 7º, V | Cadastro, login, anúncios, contato, e-mails do serviço |
| **LI** | Legítimo interesse, art. 7º, IX e art. 10 | Moderação, denúncias, histórico do admin e registros de acesso (ver `legitimo-interesse.md`) |

Observação: o art. 15 do Marco Civil (guarda de registros de acesso) não foi confirmado por advogado como aplicável a este app (o relatório lembra que, para pessoa física sem fins econômicos, a obrigação é discutível). Por isso os registros de acesso **não** são tratados como obrigação legal: a base é legítimo interesse (segurança e operação), com prazo de 30 dias.

O app **não usa consentimento** como base. Aceitar os Termos é contrato, não consentimento. Se um dia houver marketing ou analytics, será pedido consentimento separado e este registro muda.

## 3. Registro por dado

"Onde" aponta a tabela e coluna, conferidas nas migrations em `backend/internal/database/migrations/`. "Quem vê" é quem pode ver o dado pelo app ou pela API.

### 3.1 Conta (`users`)

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Nome | `users.name` | Identificar a conta e personalizar e-mails | C | A própria pessoa; o admin (lista e detalhe de contas, fila de denúncias como autor da denúncia). Outros usuários veem só o primeiro nome, no detalhe dos anúncios da pessoa, junto com o mês de entrada e a contagem de anúncios ativos (legítimo interesse, ver `legitimo-interesse.md`, 5); o sobrenome não aparece | AWS (guarda); provedor de e-mail (nome vai em e-mails) | Enquanto a conta existir; apagado com a conta |
| E-mail | `users.email` | Login, confirmação, avisos, recuperação de senha, contato do suporte | C | A própria pessoa; o admin (lista, detalhe, fila de denúncias). Outros usuários não veem | AWS; provedor de e-mail (destinatário) | Enquanto a conta existir; apagado com a conta. Pode permanecer em cópias de segurança por até 30 dias |
| Hash da senha | `users.password_hash` | Autenticar. Só o hash é guardado, nunca a senha | C | Ninguém pela aplicação | AWS | Enquanto a conta existir |
| Telefone e WhatsApp do perfil | `users.phone`, `users.whatsapp` | Perfil completo, exigido para anunciar; origem da cópia usada nos anúncios | C | A própria pessoa. O admin não vê (telas do admin não trazem telefone, WhatsApp nem endereço). Outros usuários só veem a cópia que está no anúncio (3.2) | AWS | Enquanto a conta existir |
| CEP | `users.cep` | Descobrir o bairro e validar o endereço | C | A própria pessoa. O admin não vê | **ViaCEP** (recebe só o CEP); AWS | Enquanto a conta existir |
| Rua, número, complemento | `users.street`, `users.number`, `users.complement` | Endereço do perfil. O complemento não conta para o perfil completo | C | A própria pessoa. O admin não vê. Não aparecem nos anúncios | AWS | Enquanto a conta existir. Trocar de bairro apaga o complemento; a correção do admin apaga rua, número e complemento |
| Bairro, cidade e UF em texto | `users.neighborhood`, `users.city`, `users.state` | Cópia do que o ViaCEP devolveu para o CEP (nunca vem do navegador) | C | A própria pessoa | ViaCEP (origem); AWS | Enquanto a conta existir |
| Vínculo com o bairro | `users.neighborhood_id` → `neighborhoods` (`name`, `city`, `state`, `kind`) | Definir o feed e a visibilidade do contato | C | A própria pessoa e o admin. O nome do bairro aparece nos anúncios para todos | AWS | Enquanto a conta existir. O bairro (nome, cidade, UF) não é dado da pessoa e permanece |
| Datas da conta | `users.created_at`, `users.email_confirmed_at`, `users.password_changed_at`, `users.neighborhood_changed_at` | Confirmação do e-mail (exigida para anunciar), invalidar sessões antigas após troca de senha, limite de uma troca de bairro a cada 30 dias | C | A própria pessoa (data da próxima troca de bairro); o admin vê criação e confirmação | AWS | Enquanto a conta existir |
| Administrador | `users.is_admin` | Controle de acesso ao painel | C | O admin e a própria pessoa (menu Admin) | AWS | Enquanto a conta existir |
| Suspensão: data e motivo | `users.suspended_at`, `users.suspension_reason` | Moderação: impedir o acesso e esconder os anúncios | LI | O admin. O motivo **nunca** é mostrado à pessoa (a mensagem de conta suspensa não o traz); a data não é mostrada a outros usuários | AWS; provedor de e-mail (aviso de suspensão e de reativação, sem o motivo) | Enquanto a conta existir; apagado com a conta. O histórico no admin (3.4) segue regra própria |

Colunas que existiram e saíram: `condominium_id`, `block`, `apartment`, a tabela `condominiums` (migration 000013) e `verification_status` e `verification_requests` (000004, 000005 e 000008) foram removidos; não são tratados hoje.

### 3.2 Anúncios (`listings`)

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Título, descrição, preço, categoria, período do preço (aluguel) | `listings.title`, `description`, `price`, `category`, `price_period` | Publicar o anúncio | C | **Qualquer pessoa, mesmo sem conta** (o feed e o detalhe são públicos), enquanto o anúncio estiver ativo e a conta não estiver suspensa | AWS | Enquanto a conta existir, ou até o dono apagar o anúncio. Anúncios expirados, pausados ou vendidos ficam na conta (não são apagados sozinhos) |
| Telefone e WhatsApp do anúncio (cópia) | `listings.contact_phone`, `listings.contact_whatsapp` | Permitir que interessados entrem em contato | C | Conforme `listings.contact_visibility`, aplicada no servidor: sem conta, ninguém vê. "Todos" (padrão): qualquer usuário logado com e-mail confirmado. "Só do meu bairro" (escolha de quem quer mais privacidade): usuário logado, com e-mail confirmado, do mesmo bairro do anúncio. O dono sempre vê. O admin segue a mesma regra de qualquer pessoa | AWS | Igual ao anúncio |
| Escolha de visibilidade | `listings.contact_visibility` (`neighborhood_only` ou `registered`) | Dar à pessoa o controle de quem vê o contato | C | O dono; o valor é exibido com o anúncio | AWS | Igual ao anúncio |
| Fotos (endereço do arquivo) e o arquivo | `listings.photos`, arquivo no S3 | Ilustrar o anúncio | C | Quem vê o anúncio. O arquivo é servido por endereço público: quem tiver o endereço abre a foto. As fotos são gravadas pelo servidor **sem metadados** (EXIF, XMP, GPS, comentários); fotos gravadas antes dessa mudança não foram reprocessadas, porque o app ainda não está no ar | AWS (S3, `sa-east-1`) | Até o dono remover a foto ou o anúncio, ou a conta ser apagada (os arquivos são apagados depois do commit; se falhar, só gera log). Cópias de segurança: até 30 dias |
| Vínculo com o bairro do anúncio | `listings.neighborhood_id` | Bairro do anúncio ao publicar; só muda quando o dono move o anúncio | C | Todos (nome do bairro) | AWS | Igual ao anúncio |
| Status e datas | `listings.status`, `expires_at`, `expiry_notified_at`, `created_at` | Expirar anúncios, avisar antes, ordenar o feed | C | O dono; `status` e datas aparecem no anúncio | AWS; provedor de e-mail (aviso de expiração) | Igual ao anúncio |

Observação: `listings.user_id` liga o anúncio ao dono, mas o detalhe público do anúncio traz do dono só o primeiro nome, o mês e o ano de entrada e a contagem de anúncios ativos, nunca o sobrenome nem o e-mail.

### 3.3 Denúncias (`listing_reports`)

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Quem denunciou, motivo, texto livre (até 500 caracteres), data | `reporter_id`, `reason`, `details`, `created_at` | Moderar anúncios e conter golpes e abusos | LI | O admin (nome e e-mail de quem denunciou, nunca telefone, WhatsApp). Quem denunciou vê as próprias denúncias, com texto e situação. O dono do anúncio vê só as procedentes, com título, motivo, data e resultado, nunca quem denunciou nem o texto. Ninguém é avisado do resultado (não há notificação) | AWS | Apagado quando a conta de quem denunciou é apagada |
| Título do anúncio e dono do anúncio (cópia) | `listing_title`, `listing_owner_id`, `listing_id` | Manter o histórico do comportamento de cada conta mesmo depois que o anúncio some | LI | O admin; o dono do anúncio vê o título só nas procedentes | AWS | Ver depois da exclusão (3.5) |
| Resolução | `status`, `resolved_at`, `resolved_by`, `resolution_note` | Registrar o resultado da análise e quem decidiu | LI | O admin; o dono do anúncio vê só o resultado das procedentes | AWS | Ver 3.5 |

O texto livre pode trazer dado sensível por acidente (o relatório alerta para isso); os Termos pedem que ninguém inclua esse tipo de dado em anúncio, foto ou denúncia.

### 3.4 Histórico do admin (`admin_actions`)

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Quem fez (admin), o quê, quando, motivo | `admin_id`, `action`, `created_at`, `reason`, `target_type`, `target_id` | Prestar contas das ações de moderação e permitir revisão | LI | Os admins | AWS | Mantido. Ao apagar o admin, `admin_id` vira nulo |
| Rótulo do alvo | `target_label`: nome e e-mail da conta (ações sobre usuários), título do anúncio (anúncios), bairros (bairros) | Saber sobre quem ou o que foi a ação | LI | Os admins | AWS | Ações sobre uma conta: quando a conta é apagada, `target_id` vira nulo e `target_label` passa a "Conta apagada"; ação, data, admin e motivo continuam. Ações sobre anúncios mantêm o título. Se o motivo citar a pessoa, ele continua como foi escrito (ver 3.5) |

### 3.5 O que permanece depois que a conta é apagada

A conta é apagada pela própria pessoa (`/account`, `/apagar-conta`, `POST /auth/delete-account`) ou a pedido por e-mail. O admin não apaga contas.

| O que | Fica? | Como fica | Por quanto tempo |
|---|---|---|---|
| Conta, anúncios, fotos, links de uso único, denúncias que a pessoa fez | Não | Apagados no banco, numa transação; arquivos de foto apagados depois do commit | Cópias de segurança: até 30 dias |
| Denúncias de outras pessoas contra os anúncios dela | Sim | Sem vínculo com a pessoa: ficam o título do anúncio, o motivo e a resolução; `listing_id` e `listing_owner_id` ficam nulos. As abertas viram `apagado_pelo_dono` | Sem prazo de apagamento definido hoje. **Decisão em aberto para o dono**: definir um prazo e anotar aqui |
| Histórico do admin sobre a conta | Sim, anonimizado | `target_label` = "Conta apagada"; `target_id` nulo; motivo continua | Sem prazo de apagamento definido (mesmo ponto acima) |
| Histórico do admin sobre os anúncios dela | Sim | Mantém o título; `target_id` nulo | Idem |
| Registros de acesso | Sim | Ver 3.8 | 30 dias |
| E-mail de "conta apagada" enviado | Sim, no provedor de e-mail | Depende da política do provedor (a #86 define) | A confirmar na #86 |

Limite a admitir na política: o campo `reason` do histórico é texto livre escrito pelo admin e pode citar a pessoa; o histórico anonimiza o rótulo, não reescreve o motivo. Orientar os admins a não escrever dado pessoal no motivo.

### 3.6 Links de uso único (`one_time_links`)

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Hash do token, tipo (confirmação de e-mail, recuperação de senha, troca de e-mail), validade, uso | `token_hash`, `kind`, `expires_at`, `used_at`, `created_at` | Confirmar o e-mail, redefinir a senha, trocar o e-mail | C | Ninguém pelo app (só o hash é guardado; o link vai por e-mail) | AWS; provedor de e-mail (leva o link) | Validade de 24 h (recuperação de senha, 1 h) e uso único. Os vencidos, usados ou não, são apagados pela rotina horária da API até uma hora depois de vencerem. O uso apaga o link; novos pedidos invalidam os anteriores; trocar a senha cancela a troca de e-mail pendente; apagados com a conta |
| E-mail novo pendente | `new_email` (troca de e-mail) | Guardar o endereço a confirmar | C | Ninguém pelo app | AWS; provedor de e-mail (o link vai para o novo endereço e um aviso sem link para o antigo) | Igual ao link |

Limpeza: a rotina horária da API (a mesma que expira anúncios, também na subida) apaga todo link com prazo vencido, de qualquer tipo e conta, usado ou não, então nenhum link vencido fica mais de uma hora. Uma troca de e-mail pendente cujo link venceu some junto. Se a limpeza falhar, só gera log e tenta de novo na hora seguinte.

### 3.7 Aceite dos Termos (colunas novas da história #84, subtarefa #91)

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Data do aceite (UTC) e versão aceita; a mesma data prova a declaração de ter 18 anos ou mais, porque o cadastro exige as duas juntas | `users.terms_accepted_at` e `users.terms_version` (migration 000025) | Provar qual texto a pessoa aceitou e quando; só maiores de 18 anos | C | Ninguém pelo app: os campos não entram no JSON da API (nem em `/me`, nem nas telas do admin); ficam só no banco | AWS | Enquanto a conta existir |

Não se grava IP nem user-agent no aceite, nem hash do texto: os textos vivem no repositório e o histórico do git prova o que cada versão dizia. Contas existentes antes da mudança contam como aceitas e maiores de idade (o app ainda não está no ar; o seed idem). Esta linha descreve o comportamento da #91; se ela mudar, corrigir aqui.

### 3.8 Endereço IP, registros de acesso e limite de tentativas

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| IP, data e hora, rota, status e tempo de resposta de cada requisição | Saída do `gin.Logger()` da API (`router.go`); o log de acesso do nginx do `web` (`frontend/nginx/00-log.conf`): IP, data e hora, método, caminho **sem a query string**, protocolo, status, tamanho da resposta, user-agent e `X-Forwarded-For`; **sem `Referer`** | Segurança, diagnóstico e guarda de registros de acesso | LI (ver `legitimo-interesse.md`, seção 4) | Quem opera a infraestrutura; nenhuma tela do app | AWS (onde os logs forem guardados; a #86 define) | **30 dias**, prometido na política. O prazo e o descarte são cumpridos pela infraestrutura da **#86**; sem ela, o código sozinho não apaga logs |
| IP e e-mail nos contadores de limite de tentativas | Memória da API (`internal/ratelimit`) | Frear força bruta, spam e abuso (login, cadastro, recuperação de senha, e outros) | LI (segurança) | Ninguém | Nenhum | Só em memória, janelas de minutos a 1 hora; some ao reiniciar a API. Não vai para o banco |
| IP do cliente via `X-Forwarded-For` | Cabeçalho que o nginx repassa à API | Ver o IP real atrás do proxy | LI | Idem | Nenhum | Idem ao log |

O e-mail é usado como chave dos limites (por conta), mas o contador guarda apenas o número de tentativas e fica em memória.

Registro HTTP da API: o `gin.Logger()` grava IP, data e hora, método, rota, status e tempo de resposta de cada requisição; nunca o corpo nem o token. Base: legítimo interesse (segurança e operação). Em dev, o log vai para o console e some. Em prod, a retenção decidida na #191 é de **30 dias**.

Registro HTTP do nginx: grava só o caminho, nunca a query string, que é onde vão os tokens dos links de uso único (seção 3.6), nem o `Referer`; assim nenhum token fica no log de acesso. Exceção: o log de erros do nginx grava a linha da requisição, com a query, em falhas (upstream fora do ar, 400, 413); o descarte ou a redação dele cabe à infraestrutura da **#86**. O nginx também envia `Referrer-Policy: no-referrer`, para o navegador não repassar a URL com o token a outro site. Finalidade: segurança e diagnóstico. Retenção: **30 dias**, a mesma do log da API.

Sem `SMTP_HOST` (desenvolvimento), a API imprime os e-mails no log, com os links ocultados; isso não vale em produção.

### 3.9 Navegador

| Dado | Onde | Finalidade | Base | Quem vê | Terceiro | Retenção |
|---|---|---|---|---|---|---|
| Sessão (dados da conta e os tokens de acesso, 15 minutos, e de renovação, 7 dias) | `localStorage`, chave `cecap-auth` | Manter a pessoa logada | C | Só o navegador da pessoa | Nenhum | Até sair da conta, expirar ou limpar o navegador |
| Escolha do escopo do feed | `localStorage`, chave `cecap-feed-scope` | Lembrar "Meu bairro", "Bairros vizinhos" ou "Todos" | C | Só o navegador | Nenhum | Até limpar o navegador. Não vai para a conta |
| Cópia dos arquivos do app | Cache do service worker (`public/sw.js`) | Abrir o app instalado e funcionar offline na casca (telas e arquivos do app; chamadas à API não entram) | C | Só o navegador | Nenhum | Troca a cada nova versão do app |

O app não usa cookies de rastreamento nem analytics, por isso não tem banner de cookies (armazenamento necessário ao serviço; o Guia de Cookies da ANPD não foi consultado no relatório, **a confirmar**).

### 3.10 E-mails enviados (provedor de e-mail)

Mensagens do serviço, base C: confirmação de e-mail, recuperação de senha, troca de e-mail (link para o novo e aviso ao antigo), aviso de expiração de anúncio, suspensão e reativação, conta apagada. Cada uma passa pelo provedor de e-mail com o endereço do destinatário e o texto. Não há e-mail de marketing.

## 4. Conferência contra as migrations

| Migration | O que tem | Linha do registro |
|---|---|---|
| 000001, 000013 | `condominiums` (removida) | 3.1 (nota "colunas que saíram") |
| 000002 | `users` (nome, e-mail, hash, telefone, WhatsApp, CEP, rua, número, complemento, bairro/cidade/UF, `is_admin`, `created_at`) | 3.1 |
| 000003, 000012, 000017, 000018 | `listings` (título, descrição, preço, fotos, contatos, visibilidade, status, datas, categoria, período) | 3.2 |
| 000004, 000005, 000008 | verificação (removida) | 3.1 (nota) |
| 000006, 000009, 000011 | `neighborhoods`, `neighborhood_id` | 3.1 e 3.2 |
| 000007, 000016 | valor de enum e extensão `unaccent` | sem dado pessoal |
| 000010, 000015, 000024 | `email_confirmed_at`, `password_changed_at`, `one_time_links` | 3.1 e 3.6 |
| 000014 | `neighborhood_borders` | Dado de bairros, sem dado pessoal |
| 000019 | `admin_actions` | 3.4 |
| 000020, 000021 | `listing_reports` | 3.3 e 3.5 |
| 000022 | `suspended_at`, `suspension_reason` | 3.1 |
| 000023 | `neighborhood_changed_at` | 3.1 |
| 000025 | `terms_accepted_at`, `terms_version` | 3.7 |

Migrations posteriores entram aqui quando forem criadas.

## 5. Pendências que este registro assume

- **#86**: infraestrutura que cumpre logs por 30 dias e cópias de segurança por 30 dias (os mecanismos que ela precisa criar estão em `docs/deploy/README.md`, seção "Retenção"), nomeia o provedor de e-mail e declara a transferência internacional, se houver.
- **#91, #170, #171**: aceite com data UTC e versão, sem IP; fotos sem metadados gravadas pelo servidor; "Conta apagada" no histórico. As linhas acima já descrevem o resultado delas.
- **Para o dono**: prazo de guarda das denúncias recebidas e do histórico do admin depois da exclusão (hoje sem prazo).
- **Para um advogado**: os pontos marcados "a confirmar" e as lacunas da seção 16 do relatório.
