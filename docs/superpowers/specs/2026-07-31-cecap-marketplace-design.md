# Cecap Marketplace — Design Spec

**Data:** 2026-07-31
**Status:** Draft

---

## Visão Geral

Marketplace de bairro para moradores do Cecap (Guarulhos/SP) anunciarem vendas, desapegos, serviços e buscas. Resolve a fragmentação atual causada por grupos de WhatsApp isolados por condomínio, reunindo todos os moradores dos 10 condomínios (~4.800 apartamentos) em um único lugar.

---

## Roadmap de Produto

### Fase 1 — MVP: Moradores (escopo deste spec)
- Vitrine pública (sem login para visualizar)
- Cadastro de morador com verificação assíncrona por boleto
- Anúncios: venda, desapego, serviço, procuro
- Contato via WhatsApp / telefone (sem chat interno)
- Anunciante controla visibilidade dos dados de contato (público ou restrito a cadastrados)
- Admin simples: aprovar verificações e moderar anúncios

### Fase 2 — Negócios & Apartamentos
- Perfil verificado de lojista/negócio (mercado, clube poliesportivo, lojas)
- Anúncios de apartamento (moradores e imobiliárias)
- Agenda de eventos do bairro (shows, churrasco, eventos do clube)

### Fase 3 — Monetização
- Plano de assinatura mensal para lojistas (presença permanente)
- Destaque pago para moradores e imobiliárias
- Anúncios de eventos patrocinados
- Precificação variável por tipo de anúncio e perfil do anunciante (morador vs. lojista vs. imobiliária)

### Fase 4 — Expansão Geográfica
- Outros bairros de Guarulhos e cidades com perfil similar (condomínios densamente habitados)
- Modelo multi-tenant por bairro/cidade, segregado por CEP e bairro

---

## Stack Técnico

| Camada | Tecnologia |
|---|---|
| Frontend | React + Vite (PWA, mobile-first) |
| Backend | Go — API REST |
| Banco de dados | PostgreSQL |
| Armazenamento | S3-compatible (fotos de anúncios + documentos de verificação) |
| Auth | JWT (access token + refresh token) |
| Validação de CEP | API pública ViaCEP |
| Hosting (MVP) | Railway ou Render |

---

## Modelo de Dados (MVP)

### Condominium
```
id          uuid
name        string   -- ex: "Condomínio Cecap I"
created_at  timestamp
```

### User
```
id                   uuid
name                 string
email                string (unique)
phone                string
whatsapp             string

-- Endereço completo
cep                  string
street               string
number               string
complement           string   -- complemento de rua, ex: "casa 2" (distinto de block/apartment)
neighborhood         string
city                 string
state                string

-- Dados do condomínio (null se não for condômino)
condominium_id       uuid (FK → Condominium, nullable)
block                string (nullable)
apartment            string (nullable)

verification_status  enum: pending | verified | rejected
is_admin             boolean  -- true para operadores da plataforma; sem sistema de roles no MVP
created_at           timestamp
```

### VerificationRequest
```
id               uuid
user_id          uuid (FK → User)
document_url     string   -- foto do boleto no S3
status           enum: pending | approved | rejected
reviewer_notes   string (nullable)
reviewed_at      timestamp (nullable)
created_at       timestamp
```

### Listing
```
id                   uuid
user_id              uuid (FK → User)
title                string
description          text
price                decimal (nullable)
category             enum: sale | giveaway | service | wanted
photos               []string (urls S3, max 6)

contact_phone        string (nullable)
contact_whatsapp     string (nullable)
contact_visibility   enum: public | registered_only

status               enum: active | paused | sold | expired
expires_at           timestamp   -- 30 dias após criação
created_at           timestamp
```

---

## Fluxos Principais

### Navegar (sem login)
1. Usuário acessa o app
2. Vê feed de anúncios ativos ordenados por data
3. Clica em um anúncio → vê detalhes + fotos
4. Se `contact_visibility = public`: vê telefone/WhatsApp diretamente
5. Se `contact_visibility = registered_only`: vê prompt de cadastro para ver o contato (basta estar cadastrado — verificação não é exigida)

### Anunciar (com cadastro)
1. Usuário cria conta (nome, e-mail, senha, telefone, endereço completo, condomínio/bloco/apto)
2. Faz upload do boleto para verificação
3. Status fica `pending` — **já pode criar anúncios** (aparecem com badge "Verificação em andamento")
4. Admin aprova/rejeita a verificação
5. Se aprovado: badge some, anúncios permanecem normalmente
6. Se rejeitado: usuário recebe e-mail com motivo e pode reenviar

### Expiração de Anúncio
1. Anúncio expira em 30 dias
2. 3 dias antes: e-mail notifica o anunciante com link de renovação
3. Renovação = 1 clique, reinicia o contador de 30 dias

### Admin
- Rota protegida no próprio app (sem painel separado no MVP)
- Lista verificações pendentes → aprova ou rejeita com nota
- Lista anúncios → pode remover com motivo (usuário recebe notificação)

---

## Categorias de Anúncio

| Categoria | Descrição | Preço |
|---|---|---|
| `sale` | Venda de item usado | Obrigatório |
| `giveaway` | Desapego / doação | Não exibido |
| `service` | Serviço oferecido pelo morador | Opcional |
| `wanted` | Procuro / busco algo | Opcional |

---

## Moderação e Tratamento de Erros

- **Upload de documento falha:** retry automático no frontend com mensagem clara ao usuário
- **CEP inválido:** validação em tempo real via ViaCEP; campos de endereço preenchidos automaticamente
- **Foto acima do limite:** compressão automática no frontend antes do upload
- **Verificação rejeitada:** e-mail com motivo + link para reenvio
- **Anúncio removido pelo admin:** notificação por e-mail com motivo

---

## Testes

**Backend (Go):**
- Testes unitários nos handlers e camada de serviço
- Testes de integração com banco real nos fluxos críticos: cadastro, verificação, criação/expiração de anúncio

**Frontend (React):**
- Testes de componente com Vitest + Testing Library nos fluxos principais

**E2E:** não incluso no MVP — custo/benefício não justificado nessa fase.

---

## Fora do Escopo (MVP)

- Chat interno entre usuários
- Pagamentos / comissões sobre vendas
- Lojistas, imobiliárias, eventos (Fase 2+)
- Monetização (Fase 3+)
- Multi-bairro (Fase 4+)
- App nativo iOS/Android
