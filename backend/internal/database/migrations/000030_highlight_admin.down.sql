DROP INDEX highlights_approved_idx;
DROP TABLE highlight_price_notice;
-- NOT VALID: os registros de destaque e de configuração já gravados ficam como estão (nada
-- de admin_actions é apagado nem reescrito); só os novos voltam a ser barrados.
ALTER TABLE admin_actions DROP CONSTRAINT admin_actions_target_type_check;
ALTER TABLE admin_actions ADD CONSTRAINT admin_actions_target_type_check
    CHECK (target_type IN ('user', 'listing', 'neighborhood', 'report')) NOT VALID;
