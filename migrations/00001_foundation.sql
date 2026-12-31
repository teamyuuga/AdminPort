-- +goose Up
-- Installation-wide authentication is distinct from per-site analytics.
CREATE TABLE administrators (
    id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    email text NOT NULL CHECK (btrim(email) <> ''),
    password_hash text NOT NULL CHECK (password_hash <> ''),
    totp_ciphertext bytea,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_sessions (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    admin_id smallint NOT NULL REFERENCES administrators ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CHECK (last_seen_at >= created_at AND expires_at > created_at)
);

CREATE TABLE recovery_codes (
    admin_id smallint NOT NULL REFERENCES administrators ON DELETE CASCADE,
    code_digest bytea NOT NULL CHECK (octet_length(code_digest) = 32),
    used_at timestamptz,
    PRIMARY KEY (admin_id, code_digest)
);

CREATE TABLE audit_logs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    action varchar(80) NOT NULL CHECK (btrim(action) <> ''),
    succeeded boolean NOT NULL,
    target_id uuid
);

CREATE TABLE sites (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name varchar(120) NOT NULL CHECK (btrim(name) <> ''),
    tracking_mode text NOT NULL DEFAULT 'disabled'
        CHECK (tracking_mode IN ('disabled', 'session', 'consent', 'external')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE site_origins (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    origin varchar(320) NOT NULL CHECK (btrim(origin) <> ''),
    PRIMARY KEY (site_id, origin)
);

CREATE TABLE visitors (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    token_digest bytea NOT NULL CHECK (octet_length(token_digest) = 32),
    consented_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (site_id, id),
    UNIQUE (site_id, token_digest),
    CHECK (expires_at > consented_at)
);
CREATE INDEX visitors_expiry ON visitors (site_id, expires_at);

CREATE TABLE analytics_sessions (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    visitor_id uuid,
    visit_kind text NOT NULL DEFAULT 'unidentified'
        CHECK (visit_kind IN ('unidentified', 'first', 'returning')),
    traffic_class text NOT NULL DEFAULT 'external'
        CHECK (traffic_class IN ('external', 'owner', 'internal', 'bot', 'suspicious')),
    started_at timestamptz NOT NULL DEFAULT now(),
    last_active_at timestamptz NOT NULL DEFAULT now(),
    referrer_host varchar(253),
    source varchar(100),
    medium varchar(100),
    campaign varchar(150),
    country_code varchar(2),
    device_class varchar(32),
    browser varchar(64),
    PRIMARY KEY (site_id, id),
    FOREIGN KEY (site_id, visitor_id) REFERENCES visitors (site_id, id)
        ON DELETE SET NULL (visitor_id),
    CHECK (last_active_at >= started_at),
    CHECK (visitor_id IS NULL OR visit_kind <> 'unidentified')
);
CREATE INDEX sessions_by_time ON analytics_sessions (site_id, started_at);
CREATE INDEX sessions_by_visitor ON analytics_sessions (site_id, visitor_id, started_at)
    WHERE visitor_id IS NOT NULL;
CREATE UNIQUE INDEX sessions_first_visit ON analytics_sessions (site_id, visitor_id)
    WHERE visit_kind = 'first' AND visitor_id IS NOT NULL;

CREATE TABLE events (
    site_id uuid NOT NULL,
    event_id uuid NOT NULL,
    session_id uuid NOT NULL,
    occurred_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    name varchar(80) NOT NULL CHECK (name ~ '^[a-z][a-z0-9_.-]*$'),
    page_path varchar(1024) NOT NULL CHECK (page_path ~ '^/[^?#]*$'),
    properties jsonb NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (site_id, event_id),
    FOREIGN KEY (site_id, session_id) REFERENCES analytics_sessions (site_id, id)
        ON DELETE CASCADE,
    CHECK (jsonb_typeof(properties) = 'object'
           AND octet_length(properties::text) <= 4096)
);
CREATE INDEX events_by_time ON events (site_id, occurred_at);
CREATE INDEX events_by_session ON events (site_id, session_id, occurred_at);

CREATE VIEW page_views AS
    SELECT site_id, session_id, event_id, occurred_at, page_path
    FROM events WHERE name = 'page_view';

-- +goose Down
DROP VIEW page_views;
DROP TABLE events;
DROP TABLE analytics_sessions;
DROP TABLE visitors;
DROP TABLE site_origins;
DROP TABLE sites;
DROP TABLE audit_logs;
DROP TABLE recovery_codes;
DROP TABLE admin_sessions;
DROP TABLE administrators;
