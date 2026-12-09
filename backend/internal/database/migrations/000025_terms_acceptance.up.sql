-- Aceite dos termos de uso no cadastro: data (UTC) e versão do texto aceito. Sem IP nem
-- user-agent. Contas anteriores ficam com os dois vazios (sem backfill, sem novo aceite).
ALTER TABLE users ADD COLUMN terms_accepted_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN terms_version TEXT;
