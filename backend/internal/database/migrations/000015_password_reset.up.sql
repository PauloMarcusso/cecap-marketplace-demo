-- Redefinição de senha. password_changed_at é a última troca de senha: refresh tokens
-- emitidos antes dela deixam de valer (regra em service.AuthService.Refresh). Contas que
-- nunca trocaram ficam com NULL.
ALTER TABLE users ADD COLUMN password_changed_at TIMESTAMPTZ;

-- O link de redefinição reusa one_time_links, como previsto na 000010: amplia o CHECK.
ALTER TABLE one_time_links DROP CONSTRAINT one_time_links_kind_check;
ALTER TABLE one_time_links ADD CONSTRAINT one_time_links_kind_check
    CHECK (kind IN ('email_confirmation', 'password_reset'));
