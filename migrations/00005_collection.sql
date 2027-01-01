-- +goose Up
ALTER TABLE analytics_sessions ADD COLUMN closed_at timestamptz;
ALTER TABLE analytics_sessions ADD COLUMN collection_origin varchar(320);
CREATE INDEX collection_events_expiry ON events (occurred_at, site_id, event_id);
CREATE INDEX collection_sessions_expiry ON analytics_sessions (started_at, site_id, id);
CREATE INDEX collection_visitors_expiry ON visitors (expires_at, site_id, id);
CREATE TABLE withdrawn_visitors (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    token_digest bytea NOT NULL CHECK (octet_length(token_digest) = 32),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (site_id, token_digest)
);
CREATE INDEX withdrawn_visitors_expiry ON withdrawn_visitors (expires_at);

-- +goose Down
DROP TABLE withdrawn_visitors;
DROP INDEX collection_visitors_expiry;
DROP INDEX collection_sessions_expiry;
DROP INDEX collection_events_expiry;
ALTER TABLE analytics_sessions DROP COLUMN collection_origin;
ALTER TABLE analytics_sessions DROP COLUMN closed_at;
