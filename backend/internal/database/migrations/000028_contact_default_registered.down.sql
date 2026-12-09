-- Volta o padrão para 'neighborhood_only' sem reescrever nenhum anúncio.
ALTER TABLE listings ALTER COLUMN contact_visibility SET DEFAULT 'neighborhood_only';
