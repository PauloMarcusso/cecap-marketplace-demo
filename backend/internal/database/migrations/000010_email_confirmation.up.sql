-- Confirmação de e-mail. Quem já tinha conta (incluindo as do seed) fica confirmado, para
-- não perder acesso; contas criadas daqui em diante começam sem confirmação.
ALTER TABLE users ADD COLUMN email_confirmed_at TIMESTAMPTZ;
UPDATE users SET email_confirmed_at = created_at;

-- Links de uso único enviados por e-mail. O tipo separa a confirmação de e-mail de outros
-- usos futuros (ex.: redefinição de senha), que entram ampliando o CHECK numa migration nova.
-- O token nunca é gravado: só o hash SHA-256 dele.
CREATE TABLE one_time_links (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('email_confirmation')),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX one_time_links_user_kind_idx ON one_time_links (user_id, kind, created_at DESC);
