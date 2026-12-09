-- Os pedidos de troca pendentes não cabem no CHECK antigo e saem (são links temporários).
DELETE FROM one_time_links WHERE kind = 'email_change';
ALTER TABLE one_time_links DROP CONSTRAINT one_time_links_new_email_check;
ALTER TABLE one_time_links DROP CONSTRAINT one_time_links_kind_check;
ALTER TABLE one_time_links ADD CONSTRAINT one_time_links_kind_check
    CHECK (kind IN ('email_confirmation', 'password_reset'));
ALTER TABLE one_time_links DROP COLUMN new_email;
