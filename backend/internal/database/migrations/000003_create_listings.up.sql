CREATE TYPE listing_category AS ENUM ('sale', 'giveaway', 'service', 'wanted');
CREATE TYPE listing_status AS ENUM ('active', 'paused', 'sold', 'expired');
CREATE TYPE contact_visibility AS ENUM ('public', 'registered_only');

CREATE TABLE listings (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title              TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    price              NUMERIC(12,2),
    category           listing_category NOT NULL,
    photos             TEXT[] NOT NULL DEFAULT '{}',
    contact_phone      TEXT,
    contact_whatsapp   TEXT,
    contact_visibility contact_visibility NOT NULL DEFAULT 'public',
    status             listing_status NOT NULL DEFAULT 'active',
    expires_at         TIMESTAMPTZ NOT NULL,
    expiry_notified_at TIMESTAMPTZ,            -- aviso de expiração já enviado (Task 9)
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_listings_feed ON listings (status, created_at DESC);
CREATE INDEX idx_listings_expires_at ON listings (expires_at) WHERE status = 'active';
CREATE INDEX idx_listings_user_id ON listings (user_id);
