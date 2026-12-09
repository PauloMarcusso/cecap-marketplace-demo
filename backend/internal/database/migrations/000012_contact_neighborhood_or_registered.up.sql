-- Visibilidade do contato da abertura para qualquer bairro (spec 2026-11-02, regra 4):
-- 'neighborhood_only' (só quem mora no bairro do anúncio) ou 'registered' (qualquer
-- pessoa com conta). Sem conta, ninguém vê o contato.
--
-- O Postgres não remove valor de enum: o tipo é trocado. Conversão (regra 4.7):
--   cecap_only      -> neighborhood_only (o público passa a ser o bairro do anúncio,
--                      troca aceita pelo dono do produto)
--   registered_only -> registered
--   public          -> registered (fica mais fechado: passa a exigir conta)
ALTER TABLE listings ALTER COLUMN contact_visibility DROP DEFAULT;
ALTER TYPE contact_visibility RENAME TO contact_visibility_old;
CREATE TYPE contact_visibility AS ENUM ('neighborhood_only', 'registered');

ALTER TABLE listings
    ALTER COLUMN contact_visibility TYPE contact_visibility
    USING (CASE contact_visibility::text
               WHEN 'cecap_only' THEN 'neighborhood_only'
               ELSE 'registered'
           END)::contact_visibility;

ALTER TABLE listings ALTER COLUMN contact_visibility SET DEFAULT 'neighborhood_only';
DROP TYPE contact_visibility_old;
