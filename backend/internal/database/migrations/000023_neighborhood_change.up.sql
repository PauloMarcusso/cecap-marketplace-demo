-- Troca de CEP e de bairro pela própria pessoa (spec 2026-11-03-conta-e-admin, regra 3;
-- issue #60).
--
-- neighborhood_changed_at é a data da última troca de BAIRRO feita pela pessoa (nulo = nunca
-- trocou, então a primeira troca é livre). Serve ao intervalo mínimo de 30 dias entre
-- trocas. Trocar para outro CEP do mesmo bairro não mexe nela, e a correção feita pelo admin
-- também não. Nenhum dado existente é reescrito.
ALTER TABLE users ADD COLUMN neighborhood_changed_at TIMESTAMPTZ;
