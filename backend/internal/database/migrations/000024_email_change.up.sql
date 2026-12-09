-- Troca de e-mail da conta: o link de tipo email_change vai para o e-mail novo, que fica
-- pendente em one_time_links.new_email até o link ser usado. Só o hash do token é guardado,
-- como nos outros links.
ALTER TABLE one_time_links ADD COLUMN new_email TEXT;

ALTER TABLE one_time_links DROP CONSTRAINT one_time_links_kind_check;
ALTER TABLE one_time_links ADD CONSTRAINT one_time_links_kind_check
    CHECK (kind IN ('email_confirmation', 'password_reset', 'email_change'));

-- Só o link de troca carrega e-mail novo, e ele sempre carrega.
ALTER TABLE one_time_links ADD CONSTRAINT one_time_links_new_email_check
    CHECK ((kind = 'email_change') = (new_email IS NOT NULL));
