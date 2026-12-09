-- Destaques no topo da home (spec 2026-11-23-destaques-design): o pedido de quem tem conta,
-- do rascunho ao encerramento. A aprovação, a vaga e a página pública vêm em outras
-- subtarefas e usam as colunas que já ficam aqui (approved_*, live_*, rejection_reason).
--
-- kind: 'event' (evento) ou 'promo' (divulgação). Não muda depois de criado (o service não
-- deixa). starts_at/ends_at são a data do evento (fim opcional) ou o período da divulgação
-- (os dois obrigatórios); show_from é o "mostrar a partir de" do evento.
--
-- A versão em revisão de um destaque aprovado é uma linha separada: revision_of aponta
-- para o aprovado, tem fotos e conteúdo próprios e no máximo uma por aprovado. Apagar o
-- aprovado leva a revisão junto. A conta apagada leva os destaques (ON DELETE CASCADE).
--
-- O aceite das regras guarda só a data e a versão (sem IP nem user-agent), como o cadastro
-- faz com os termos.
CREATE TABLE highlights (
    id               UUID PRIMARY KEY,
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    revision_of      UUID REFERENCES highlights(id) ON DELETE CASCADE,
    kind             TEXT NOT NULL CHECK (kind IN ('event', 'promo')),
    status           TEXT NOT NULL DEFAULT 'draft'
                     CHECK (status IN ('draft', 'pending', 'approved', 'rejected', 'ended', 'removed')),
    title            TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    summary          TEXT NOT NULL DEFAULT '' CHECK (char_length(summary) <= 140),
    location         TEXT NOT NULL DEFAULT '' CHECK (char_length(location) <= 120),
    ticket_price     TEXT NOT NULL DEFAULT '' CHECK (char_length(ticket_price) <= 60),
    description      TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    link_url         TEXT NOT NULL CHECK (link_url LIKE 'https://%' AND char_length(link_url) <= 500),
    starts_at        TIMESTAMPTZ NOT NULL,
    ends_at          TIMESTAMPTZ,
    show_from        TIMESTAMPTZ,
    neighborhood_id  UUID NOT NULL REFERENCES neighborhoods(id),
    banner_photo     TEXT,
    photos           TEXT[] NOT NULL DEFAULT '{}',
    rules_accepted_at TIMESTAMPTZ,
    rules_version    TEXT,
    submitted_at     TIMESTAMPTZ,
    rejection_reason TEXT NOT NULL DEFAULT '',
    approved_at      TIMESTAMPTZ,
    approved_by      UUID REFERENCES users(id) ON DELETE SET NULL,
    live_from        TIMESTAMPTZ,
    live_until       TIMESTAMPTZ,
    ended_at         TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT highlights_period CHECK (
        (kind = 'promo' AND ends_at IS NOT NULL AND ends_at > starts_at AND show_from IS NULL)
        OR (kind = 'event' AND (ends_at IS NULL OR ends_at >= starts_at))
    ),
    CONSTRAINT highlights_rules_pair CHECK ((rules_accepted_at IS NULL) = (rules_version IS NULL))
);

CREATE UNIQUE INDEX highlights_one_revision_idx ON highlights (revision_of) WHERE revision_of IS NOT NULL;
CREATE INDEX highlights_user_idx ON highlights (user_id, created_at DESC);
CREATE INDEX highlights_neighborhood_idx ON highlights (neighborhood_id);
CREATE INDEX highlights_status_idx ON highlights (status);
CREATE INDEX highlights_approved_by_idx ON highlights (approved_by);
