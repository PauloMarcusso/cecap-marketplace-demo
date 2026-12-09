-- Com imóveis gravados, a volta é recusada: sem as colunas eles perderiam finalidade e tipo
-- e o código anterior não conhece a categoria 'property'. Nada é apagado nem reescrito aqui.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM listings WHERE category = 'property') THEN
        RAISE EXCEPTION 'há anúncios de imóveis; trate-os antes de desfazer a migration 000027';
    END IF;
END
$$;

ALTER TABLE listings DROP CONSTRAINT IF EXISTS listings_price_period_only_rent;
ALTER TABLE listings ADD CONSTRAINT listings_price_period_only_rent
    CHECK ((category = 'rent') = (price_period IS NOT NULL));
ALTER TABLE listings DROP CONSTRAINT IF EXISTS listings_property_fields;
ALTER TABLE listings DROP COLUMN IF EXISTS property_type;
ALTER TABLE listings DROP COLUMN IF EXISTS purpose;
DROP TYPE IF EXISTS property_type;
DROP TYPE IF EXISTS listing_purpose;
