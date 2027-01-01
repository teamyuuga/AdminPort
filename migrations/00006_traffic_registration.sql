-- +goose Up
CREATE TABLE traffic_registrations (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    kind text NOT NULL CHECK (kind IN ('owner', 'internal')),
    token_digest bytea NOT NULL CHECK (octet_length(token_digest) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    claimed_at timestamptz,
    revoked_at timestamptz,
    PRIMARY KEY (site_id, id),
    UNIQUE (site_id, token_digest)
);
CREATE INDEX traffic_registrations_expiry ON traffic_registrations (expires_at);
ALTER TABLE sites ADD COLUMN collection_started_at timestamptz;
UPDATE sites s SET collection_started_at = recent.started_at
FROM (SELECT site_id,min(received_at) AS started_at FROM events GROUP BY site_id) recent
WHERE s.id=recent.site_id AND s.tracking_mode IN ('consent','external');

-- +goose Down
ALTER TABLE sites DROP COLUMN collection_started_at;
DROP TABLE traffic_registrations;
