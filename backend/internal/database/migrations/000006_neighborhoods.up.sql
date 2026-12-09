CREATE TYPE neighborhood_tier AS ENUM ('core', 'satellite');

CREATE TABLE neighborhoods (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL,
    city       TEXT NOT NULL,
    state      TEXT NOT NULL,
    tier       neighborhood_tier NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (name, city, state)
);

INSERT INTO neighborhoods (name, city, state, tier) VALUES
    ('Parque Cecap', 'Guarulhos', 'SP', 'core'),
    ('Vila Barros',  'Guarulhos', 'SP', 'satellite'),
    ('Vila Fátima',  'Guarulhos', 'SP', 'satellite');

ALTER TABLE users    ADD COLUMN neighborhood_id UUID REFERENCES neighborhoods(id);
ALTER TABLE listings ADD COLUMN neighborhood_id UUID REFERENCES neighborhoods(id);

-- Backfill dos usuários: nome + cidade + UF, ignorando caixa, espaços nas pontas e
-- acentos do português. O texto exato 'Cecap' (gravado pelo seed antigo) vale como
-- 'Parque Cecap'.
UPDATE users u
   SET neighborhood_id = n.id
  FROM neighborhoods n
 WHERE lower(trim(u.city)) = lower(n.city)
   AND upper(trim(u.state)) = n.state
   AND (translate(lower(trim(u.neighborhood)), 'áàâãäéèêëíìîïóòôõöúùûüç', 'aaaaaeeeeiiiiooooouuuuc')
        = translate(lower(n.name), 'áàâãäéèêëíìîïóòôõöúùûüç', 'aaaaaeeeeiiiiooooouuuuc')
        OR (u.neighborhood = 'Cecap' AND n.name = 'Parque Cecap'));

-- Os anúncios existentes recebem o bairro do dono.
UPDATE listings l
   SET neighborhood_id = u.neighborhood_id
  FROM users u
 WHERE u.id = l.user_id;
