-- Os links de redefinição (válidos por 1 hora) não cabem no CHECK antigo e saem.
DELETE FROM one_time_links WHERE kind = 'password_reset';
ALTER TABLE one_time_links DROP CONSTRAINT one_time_links_kind_check;
ALTER TABLE one_time_links ADD CONSTRAINT one_time_links_kind_check
    CHECK (kind IN ('email_confirmation'));
ALTER TABLE users DROP COLUMN password_changed_at;
