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
