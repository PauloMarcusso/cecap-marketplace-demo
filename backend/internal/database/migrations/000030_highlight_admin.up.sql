-- Aprovação dos destaques no painel (spec 2026-11-23-destaques-design): aprovar, recusar
-- e tirar do ar gravam admin_actions com target_type 'highlight'; o aviso de preço do
-- formulário "Divulgar no bairro" é uma configuração do painel, com target_type 'setting'.
-- Os registros já gravados não mudam: só a CHECK passa a aceitar os dois tipos novos.
ALTER TABLE admin_actions DROP CONSTRAINT admin_actions_target_type_check;
ALTER TABLE admin_actions ADD CONSTRAINT admin_actions_target_type_check
    CHECK (target_type IN ('user', 'listing', 'neighborhood', 'report', 'highlight', 'setting'));

-- O aviso de preço é uma linha só (id sempre TRUE). mode: 'free' ("Gratuito por enquanto")
-- ou 'negotiable' ("Valor a combinar comigo"). O texto é o que o dono escreve no painel.
-- Quem mudou e quando fica no admin_actions.
CREATE TABLE highlight_price_notice (
    id         BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    mode       TEXT NOT NULL CHECK (mode IN ('free', 'negotiable')),
    text       TEXT NOT NULL CHECK (char_length(text) BETWEEN 1 AND 300),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO highlight_price_notice (mode, text)
VALUES ('free', 'Por enquanto, divulgar no bairro é gratuito.');

-- A conferência de vaga lê os aprovados de um bairro.
CREATE INDEX highlights_approved_idx ON highlights (neighborhood_id) WHERE status = 'approved' AND revision_of IS NULL;
