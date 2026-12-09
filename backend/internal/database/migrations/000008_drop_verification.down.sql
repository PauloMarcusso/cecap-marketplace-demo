-- Recria o que o .up removeu, como estava nas migrations 000002, 000004 e 000005.
-- Os dados não voltam: o status dos usuários recomeça em 'pending'.
CREATE TYPE verification_status AS ENUM ('pending', 'verified', 'rejected');
ALTER TABLE users ADD COLUMN verification_status verification_status NOT NULL DEFAULT 'pending';

CREATE TYPE verification_request_status AS ENUM ('pending', 'approved', 'rejected');

CREATE TABLE verification_requests (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    document_key   TEXT NOT NULL,          -- chave privada no bucket (spec: document_url)
    status         verification_request_status NOT NULL DEFAULT 'pending',
    reviewer_notes TEXT,
    reviewed_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_verification_requests_pending ON verification_requests (created_at) WHERE status = 'pending';
CREATE INDEX idx_verification_requests_user ON verification_requests (user_id, created_at DESC);
CREATE UNIQUE INDEX uniq_verification_pending_per_user ON verification_requests (user_id) WHERE status = 'pending';
