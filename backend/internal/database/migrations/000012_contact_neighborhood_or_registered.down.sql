-- Volta ao tipo da 000011. 'public' não volta: não há como saber quais 'registered'
-- eram públicos, e voltar como 'registered_only' não abre contato para ninguém.
ALTER TABLE listings ALTER COLUMN contact_visibility DROP DEFAULT;
ALTER TYPE contact_visibility RENAME TO contact_visibility_new;
CREATE TYPE contact_visibility AS ENUM ('public', 'registered_only', 'cecap_only');

ALTER TABLE listings
    ALTER COLUMN contact_visibility TYPE contact_visibility
    USING (CASE contact_visibility::text
               WHEN 'neighborhood_only' THEN 'cecap_only'
               ELSE 'registered_only'
           END)::contact_visibility;

ALTER TABLE listings ALTER COLUMN contact_visibility SET DEFAULT 'public';
DROP TYPE contact_visibility_new;
