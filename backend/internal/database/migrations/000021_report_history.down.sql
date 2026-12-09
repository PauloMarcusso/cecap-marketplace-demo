-- Volta à regra anterior, em que o dono apagar o anúncio apagava as denúncias abertas.
DELETE FROM listing_reports WHERE status = 'apagado_pelo_dono';

ALTER TABLE listing_reports DROP CONSTRAINT listing_reports_status_check;
ALTER TABLE listing_reports ADD CONSTRAINT listing_reports_status_check
    CHECK (status IN ('open', 'procedente', 'improcedente'));

DROP INDEX listing_reports_listing_owner_idx;
ALTER TABLE listing_reports DROP COLUMN listing_owner_id;
