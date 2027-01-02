-- +goose Up
CREATE TABLE aggregate_campaigns (
    site_id uuid NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    code varchar(24) NOT NULL CHECK(code ~ '^[0-9a-f]{24}$'),
    label varchar(100) NOT NULL,
    source varchar(32) NOT NULL,
    medium varchar(32) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(site_id,code)
);

CREATE TABLE aggregate_analytics (
    site_id uuid NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    hour timestamptz NOT NULL,
    kind text NOT NULL CHECK(kind IN ('pageview','click')),
    label varchar(64) NOT NULL,
    campaign varchar(24) NOT NULL DEFAULT '',
    total bigint NOT NULL CHECK(total > 0),
    PRIMARY KEY(site_id,hour,kind,label,campaign)
);

-- +goose Down
DROP TABLE aggregate_analytics;
DROP TABLE aggregate_campaigns;
