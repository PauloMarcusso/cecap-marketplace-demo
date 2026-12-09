CREATE TABLE condominiums (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO condominiums (name) VALUES
    ('Condomínio Cecap I'),
    ('Condomínio Cecap II'),
    ('Condomínio Cecap III'),
    ('Condomínio Cecap IV'),
    ('Condomínio Cecap V'),
    ('Condomínio Cecap VI'),
    ('Condomínio Cecap VII'),
    ('Condomínio Cecap VIII'),
    ('Condomínio Cecap IX'),
    ('Condomínio Cecap X');

ALTER TABLE users
    ADD COLUMN condominium_id UUID REFERENCES condominiums(id),
    ADD COLUMN block          TEXT,
    ADD COLUMN apartment      TEXT;
