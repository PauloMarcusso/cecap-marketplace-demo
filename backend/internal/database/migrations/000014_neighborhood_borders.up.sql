-- Fronteiras entre bairros (spec 2026-11-02-abertura-de-bairros, regra 2). Dois bairros
-- são vizinhos quando fazem fronteira; a relação vale nos dois sentidos e não é
-- transitiva. Cada par é guardado uma vez só, com o menor ID primeiro, e a consulta trata
-- A–B e B–A como a mesma fronteira. Um bairro "cidade toda" pode ter fronteiras.
CREATE TABLE neighborhood_borders (
    a_id       UUID NOT NULL REFERENCES neighborhoods(id) ON DELETE CASCADE,
    b_id       UUID NOT NULL REFERENCES neighborhoods(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (a_id, b_id),
    CHECK (a_id < b_id)
);

-- A chave primária já atende a busca por a_id; este índice atende a por b_id.
CREATE INDEX neighborhood_borders_b_id_idx ON neighborhood_borders (b_id);

-- Fronteiras conhecidas: Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima
-- (Guarulhos/SP). Os bairros são achados por nome + cidade + UF com a fold_text da 000011.
-- Eles existem desde a 000006; se algum faltar, o par correspondente simplesmente não é
-- gravado, sem falhar.
INSERT INTO neighborhood_borders (a_id, b_id)
SELECT LEAST(c.id, o.id), GREATEST(c.id, o.id)
  FROM neighborhoods c
  JOIN neighborhoods o
    ON o.kind = 'bairro'
   AND fold_text(o.name) IN (fold_text('Vila Barros'), fold_text('Vila Fátima'))
   AND fold_text(o.city) = fold_text('Guarulhos')
   AND fold_text(o.state) = fold_text('SP')
 WHERE c.kind = 'bairro'
   AND fold_text(c.name) = fold_text('Parque Cecap')
   AND fold_text(c.city) = fold_text('Guarulhos')
   AND fold_text(c.state) = fold_text('SP')
    ON CONFLICT DO NOTHING;
