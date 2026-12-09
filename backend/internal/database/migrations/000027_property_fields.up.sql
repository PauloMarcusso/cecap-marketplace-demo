-- Finalidade e tipo dos anúncios de Imóveis. Nulos nas outras categorias; nenhuma linha
-- existente é tocada (anúncios antigos não são reclassificados).
CREATE TYPE listing_purpose AS ENUM ('sale', 'rent');
CREATE TYPE property_type AS ENUM ('house', 'apartment', 'room', 'land', 'commercial');

ALTER TABLE listings ADD COLUMN purpose listing_purpose;
ALTER TABLE listings ADD COLUMN property_type property_type;

ALTER TABLE listings ADD CONSTRAINT listings_property_fields
    CHECK ((category = 'property' AND purpose IS NOT NULL AND property_type IS NOT NULL)
        OR (category <> 'property' AND purpose IS NULL AND property_type IS NULL));

-- O período vale para o aluguel e para o imóvel para alugar.
ALTER TABLE listings DROP CONSTRAINT listings_price_period_only_rent;
ALTER TABLE listings ADD CONSTRAINT listings_price_period_only_rent
    CHECK ((category = 'rent' OR (category = 'property' AND purpose = 'rent')) = (price_period IS NOT NULL));
