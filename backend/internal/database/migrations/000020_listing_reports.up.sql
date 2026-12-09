-- Denúncias de anúncios (spec 2026-11-03-conta-e-admin, regras 8 e 15).
--
-- listing_id vira nulo quando o anúncio é apagado: a remoção pelo admin resolve as
-- denúncias como 'procedente' antes do DELETE, e elas continuam consultáveis, legíveis
-- pelo retrato listing_title (o título na hora da denúncia).
-- reporter_id apaga a denúncia junto com a conta de quem denunciou (regra 7.2).
-- resolved_by vira nulo quando a conta do admin for apagada; a resolução fica.
--
-- Os motivos e o limite de 500 caracteres do texto são os mesmos do service. O índice
-- único parcial garante uma denúncia aberta por pessoa por anúncio, mesmo com duas
-- requisições ao mesmo tempo.
CREATE TABLE listing_reports (
    id              UUID PRIMARY KEY,
    listing_id      UUID REFERENCES listings(id) ON DELETE SET NULL,
    listing_title   TEXT NOT NULL,
    reporter_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason          TEXT NOT NULL CHECK (reason IN ('golpe', 'proibido', 'ofensivo', 'spam', 'outro')),
    details         TEXT NOT NULL DEFAULT '' CHECK (char_length(details) <= 500),
    status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'procedente', 'improcedente')),
    resolved_at     TIMESTAMPTZ,
    resolved_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    resolution_note TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT listing_reports_resolved_at CHECK ((status = 'open') = (resolved_at IS NULL))
);

CREATE UNIQUE INDEX listing_reports_one_open_idx ON listing_reports (listing_id, reporter_id)
    WHERE status = 'open';
CREATE INDEX listing_reports_resolved_idx ON listing_reports (resolved_at DESC, id)
    WHERE status <> 'open';
CREATE INDEX listing_reports_reporter_idx ON listing_reports (reporter_id);
CREATE INDEX listing_reports_resolved_by_idx ON listing_reports (resolved_by);
