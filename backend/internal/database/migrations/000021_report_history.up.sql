-- Histórico das denúncias: nenhuma some quando o dono apaga o anúncio (issue #51).
--
-- Antes, o DELETE do dono apagava as denúncias abertas, e o admin perdia o rastro de quem
-- apagou um anúncio denunciado. Agora elas são resolvidas como 'apagado_pelo_dono' (sem
-- admin em resolved_by) e ficam na consulta das resolvidas, como as outras.
--
-- listing_owner_id é o retrato de quem anunciou, gravado na denúncia: com o anúncio
-- apagado, é por ele que o admin sabe contra quem eram as denúncias. Vira nulo se a conta
-- do anunciante for apagada.
ALTER TABLE listing_reports
    ADD COLUMN listing_owner_id UUID REFERENCES users(id) ON DELETE SET NULL;

UPDATE listing_reports r SET listing_owner_id = l.user_id
FROM listings l WHERE l.id = r.listing_id;

CREATE INDEX listing_reports_listing_owner_idx ON listing_reports (listing_owner_id);

ALTER TABLE listing_reports DROP CONSTRAINT listing_reports_status_check;
ALTER TABLE listing_reports ADD CONSTRAINT listing_reports_status_check
    CHECK (status IN ('open', 'procedente', 'improcedente', 'apagado_pelo_dono'));
