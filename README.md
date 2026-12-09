# Cecap Marketplace

[![CI](https://github.com/PauloMarcusso/cecap-marketplace-demo/actions/workflows/ci.yml/badge.svg)](https://github.com/PauloMarcusso/cecap-marketplace-demo/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-Gin-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React_19-Vite-61DAFB?logo=react&logoColor=black)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![PWA](https://img.shields.io/badge/PWA-instalável-5A0FC8)

**Classificados de bairro.** Quem mora perto anuncia e encontra o que precisa: venda, aluguel, serviço, doação, procura e imóveis. Nasceu no Parque Cecap (Guarulhos, SP) e está aberto a qualquer bairro, sem que nenhum tenha mais direitos que outro.

O projeto vai além de um CRUD: o bairro vem do CEP, o contato só aparece para quem tem direito, toda ação de admin deixa rastro e a privacidade (LGPD) está no desenho, não colada depois.

> Esta é uma cópia pública do projeto, sem histórico e sem dados pessoais. Contas, telefones e fotos são fictícios. Não há instância no ar: rode localmente em um comando (abaixo).

![Home com busca, carrossel de destaques patrocinados e filtros por categoria](docs/img/home.png)

| Anúncio visto por quem tem conta e e-mail confirmado | Painel admin |
|---|---|
| ![Detalhe do anúncio com o contato liberado e o resumo de quem anuncia](docs/img/detalhe-contato.png) | ![Visão geral do painel admin com pendências e números](docs/img/admin.png) |

Sem conta, o mesmo anúncio não mostra o contato: a regra roda no backend.

## Em 2 minutos

Pré-requisito: Docker.

```bash
make up
```

Abra http://localhost:5173 e entre com `morador@cecap.dev` / `senha12345`. O comando sobe Postgres, MinIO (S3), Mailpit (e-mails), API e frontend, e popula dados de exemplo.

| Conta (senha `senha12345`) | Para ver |
|---|---|
| `morador@cecap.dev` | Parque Cecap: vê o contato "Só do meu bairro" dos anúncios do bairro |
| `vizinho@cecap.dev` | Vila Barros: outro bairro, não vê esse contato |
| `admin@cecap.dev` | Painel admin: denúncias, anúncios, usuários, bairros, destaques e histórico |
| `cunha@cecap.dev` | Cunha, cidade com CEP único: a cidade inteira é o bairro |

E-mails enviados (confirmação, recuperação de senha) aparecem em http://localhost:8025. Todos os serviços e portas, contas e roteiro de teste: [docs/testing/GUIA-DE-TESTES.md](docs/testing/GUIA-DE-TESTES.md).

## O que o produto faz

- **Feed por escopo:** só o meu bairro, bairro e vizinhos, ou todos. As fronteiras entre bairros são dados, nunca deduzidas por código.
- **Contato protegido:** sem conta, ninguém vê telefone ou WhatsApp. A regra roda no backend; o frontend só reflete.
- **Publicar com fotos:** o servidor lê a imagem e grava sem metadados (EXIF e GPS saem); imagem falsa é recusada. O dono ajusta o enquadramento no aparelho.
- **Moderação:** denúncias com fila para o admin, suspensão de contas, fusão de bairros duplicados, tudo com motivo registrado.
- **Destaques patrocinados:** eventos e promoções aprovados por um admin, em carrossel na home, sempre marcados como "Patrocinado".
- **Compartilhar:** link com prévia (Open Graph), `sitemap.xml` e `llms.txt` para assistentes de IA.
- **PWA instalável**, com termos, política de privacidade e exclusão de conta pelo próprio usuário.

## Arquitetura

```mermaid
flowchart LR
  U[Navegador / PWA] -->|HTTPS, JWT| API
  subgraph Backend Go
    API[Handlers Gin<br/>finos] --> S[Services<br/>regras de negócio]
    S -->|interfaces em ports.go| R[(Repository<br/>PostgreSQL)]
    S --> ST[Storage<br/>S3 / MinIO]
    S --> M[E-mail<br/>SMTP]
    S --> A[Endereço<br/>ViaCEP]
  end
```

- **Backend:** Go (Gin) + PostgreSQL. Os services dependem de interfaces declaradas por quem as consome (`internal/service/ports.go`); as implementações (Postgres, S3, SMTP, ViaCEP) e um `memstore` em memória para testes ficam fora. Handlers só traduzem HTTP.
- **Frontend:** React 19, Vite e Tailwind; sessão em Zustand; testes com Vitest e MSW.
- **Dados:** 30 migrations SQL numeradas, aplicadas na subida da API. Migration aplicada nunca é editada: cria-se a próxima.
- **Números:** cerca de 15 mil linhas de Go e 11 mil de TypeScript (sem testes), ~800 funções de teste no backend e 1145 testes no frontend.

## Decisões de engenharia

| Decisão | Por quê |
|---|---|
| O bairro vem do CEP via ViaCEP, nunca do texto que o navegador envia | O cliente não pode se declarar morador de um bairro. CEP sem bairro vira "cidade toda". |
| Contato e confirmação de e-mail lidos do banco a cada requisição, não do token | Suspender, rebaixar ou confirmar vale na próxima chamada, sem esperar o token expirar. |
| Redação de contato (`redactContact`) só no backend | Mover essa checagem para o frontend seria expor o dado. A listagem nunca carrega telefone; só o detalhe, com limite por conta. |
| Ação de admin e a linha em `admin_actions` na mesma transação | Não existe ação sem rastro. Nenhuma rota apaga ou edita esse histórico. |
| Limites de tentativas por IP, e-mail e usuário, sem revelar se a conta existe | Evita enumeração de contas. Todos descritos em [docs/regras/limites-de-tentativas.md](docs/regras/limites-de-tentativas.md). |
| Fronteiras de bairro como dados (`neighborhood_borders`) | Nenhuma regra infere vizinhança por nome ou CEP; o admin edita pelo painel. |
| Exclusão de conta que preserva o histórico de admin sem identificar a pessoa | Equilibra auditoria e LGPD: o rótulo vira "Conta apagada". |

Cada regra de negócio tem seu contrato em [docs/regras/](docs/regras/) (rotas, campos, códigos de erro) e muda junto com o código.

## Como o projeto foi construído, com IA

O produto é construído **com** IA, e o que a mantém confiável está versionado aqui. O único recurso voltado a assistentes de IA no produto é o `/llms.txt`.

| Onde | O que mostra |
|---|---|
| [`AGENTS.md`](AGENTS.md) | Contexto do projeto e regras de negócio que não podem ser enfraquecidas, lidos por qualquer agente |
| [`.claude/skills/nova-historia`](.claude/skills/nova-historia/SKILL.md) | Conversa curta com o dono, rascunho e só então cria a história (issue com subtarefas) |
| [`.claude/skills/implementar-historia`](.claude/skills/implementar-historia/SKILL.md) | Implementa uma história até o PR: subtarefa por subagente, revisão, definição de pronto; nunca faz merge |
| [`.claude/agents/`](.claude/agents/) | `implementador` (testes primeiro), `revisor` (só lê, devolve aprovado ou achados), `executor` (roda comandos e devolve só a evidência) |
| [`.claude/hooks/`](.claude/hooks/) | Guarda-corpos determinísticos, por exemplo impedir a edição de migration aplicada, com testes em `testar-hooks.sh` |
| [`docs/superpowers/`](docs/superpowers/) | Specs e planos escritos antes do código; os antigos ficam marcados como obsoletos |

A IA escreve; as regras, os testes, os hooks e a revisão são o que sustenta o resultado.

## Qualidade

O CI (`.github/workflows/ci.yml`) roda em todo PR e push na `main`: `gofmt`, `go vet`, testes do backend com Postgres (sem permitir testes de repositório pulados), testes, lint e build do frontend, validador de issues, testes dos hooks e `gitleaks` no histórico inteiro.

Localmente:

```bash
make test    # backend contra Postgres + frontend
```

Para rodar só uma parte:

```bash
docker compose up -d postgres
cd backend && TEST_DATABASE_URL="postgres://cecap:cecap@localhost:5432/cecap_test?sslmode=disable" go test ./...
cd frontend && npm test -- --run
```

Sem `TEST_DATABASE_URL`, os testes de repositório são pulados; um resultado verde sem ela prova menos.

## Estado e limites

- Não há instância pública. Os guias de deploy em [docs/deploy/](docs/deploy/) descrevem o caminho para a AWS (VPC, RDS, S3), pensado para uma única instância da API (limites de tentativas e job de expiração em memória).
- Destaques: pedido, aprovação, página pública e carrossel prontos; métricas e denúncia de destaque ficam para depois.
- Sem pagamentos: o foco é aproximar vizinhos, não intermediar a venda.

## Mais documentação

- [docs/testing/GUIA-DE-TESTES.md](docs/testing/GUIA-DE-TESTES.md): contas, endpoints, coleção do Postman, consultas ao banco.
- [docs/operacional.md](docs/operacional.md): como tornar alguém admin, deploy em Railway/Render e roteiro E2E manual.
- [docs/lgpd/](docs/lgpd/): registro de operações, legítimo interesse e plano de incidentes.
- [docs/design-system.md](docs/design-system.md) e [docs/ux-ui/](docs/ux-ui/): decisões visuais.
