-- +goose Up
CREATE TABLE archived_daily_counts (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    day date NOT NULL,
    traffic_class text NOT NULL CHECK (traffic_class IN ('external','owner','internal','bot','suspicious')),
    sessions bigint NOT NULL DEFAULT 0 CHECK (sessions >= 0),
    returning_sessions bigint NOT NULL DEFAULT 0 CHECK (returning_sessions >= 0),
    unidentified bigint NOT NULL DEFAULT 0 CHECK (unidentified >= 0),
    page_views bigint NOT NULL DEFAULT 0 CHECK (page_views >= 0),
    interactions bigint NOT NULL DEFAULT 0 CHECK (interactions >= 0),
    PRIMARY KEY(site_id,day,traffic_class)
);
CREATE INDEX archived_counts_expiry ON archived_daily_counts (day);

-- +goose Down
DROP TABLE archived_daily_counts;
