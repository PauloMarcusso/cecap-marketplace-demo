-- Volta ao esquema da 000010. A situação core/satellite não foi guardada: o Parque Cecap
-- volta como core e os satélites da 000006 (Vila Barros, Vila Fátima) como satellite. Os
-- demais bairros (criados no cadastro ou pela 000011) são removidos, e seus usuários e
-- anúncios ficam sem bairro, como "other" antes da abertura.
CREATE TYPE neighborhood_tier AS ENUM ('core', 'satellite');
ALTER TABLE neighborhoods ADD COLUMN tier neighborhood_tier;

UPDATE neighborhoods SET tier = 'core'
 WHERE kind = 'bairro' AND name = 'Parque Cecap' AND city = 'Guarulhos' AND state = 'SP';
UPDATE neighborhoods SET tier = 'satellite'
 WHERE kind = 'bairro' AND name IN ('Vila Barros', 'Vila Fátima') AND city = 'Guarulhos' AND state = 'SP';

UPDATE users    SET neighborhood_id = NULL WHERE neighborhood_id IN (SELECT id FROM neighborhoods WHERE tier IS NULL);
UPDATE listings SET neighborhood_id = NULL WHERE neighborhood_id IN (SELECT id FROM neighborhoods WHERE tier IS NULL);
DELETE FROM neighborhoods WHERE tier IS NULL;

ALTER TABLE neighborhoods ALTER COLUMN tier SET NOT NULL;

DROP INDEX neighborhoods_folded_key;
ALTER TABLE neighborhoods ADD CONSTRAINT neighborhoods_name_city_state_key UNIQUE (name, city, state);
ALTER TABLE neighborhoods DROP COLUMN kind;
DROP FUNCTION fold_text(TEXT);
