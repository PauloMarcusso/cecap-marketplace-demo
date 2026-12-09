CREATE TYPE verification_status AS ENUM ('pending', 'verified', 'rejected');

CREATE TABLE users (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT NOT NULL,
    email               TEXT NOT NULL UNIQUE,
    password_hash       TEXT NOT NULL,
    phone               TEXT NOT NULL DEFAULT '',
    whatsapp            TEXT NOT NULL DEFAULT '',
    cep                 TEXT NOT NULL DEFAULT '',
    street              TEXT NOT NULL DEFAULT '',
    number              TEXT NOT NULL DEFAULT '',
    complement          TEXT NOT NULL DEFAULT '',
    neighborhood        TEXT NOT NULL DEFAULT '',
    city                TEXT NOT NULL DEFAULT '',
    state               TEXT NOT NULL DEFAULT '',
    condominium_id      UUID REFERENCES condominiums(id),
    block               TEXT,
    apartment           TEXT,
    verification_status verification_status NOT NULL DEFAULT 'pending',
    is_admin            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
