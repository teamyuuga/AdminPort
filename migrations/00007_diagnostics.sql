-- +goose Up
CREATE TABLE observation_receipts (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    event_id uuid NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (site_id,event_id)
);
CREATE INDEX observation_receipt_expiry ON observation_receipts (received_at);
CREATE TABLE heatmap_daily (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    day date NOT NULL,
    page_path varchar(101) NOT NULL,
    label varchar(64) NOT NULL,
    layout text NOT NULL CHECK (layout IN ('compact','wide')),
    kind text NOT NULL CHECK (kind IN ('click','dead-click','repeat-click','scroll','attention')),
    x integer NOT NULL CHECK (x BETWEEN 0 AND 11),
    y integer NOT NULL CHECK (y BETWEEN 0 AND 11),
    samples bigint NOT NULL CHECK (samples > 0),
    PRIMARY KEY (site_id,day,page_path,label,layout,kind,x,y)
);
CREATE INDEX heatmap_expiry ON heatmap_daily (day);
CREATE TABLE diagnostics_daily (
    site_id uuid NOT NULL REFERENCES sites ON DELETE CASCADE,
    day date NOT NULL,
    metric text NOT NULL CHECK (metric IN ('navigation','largest-paint','script-error','rejection')),
    samples bigint NOT NULL CHECK (samples > 0),
    total bigint NOT NULL CHECK (total >= 0),
    PRIMARY KEY (site_id,day,metric)
);
CREATE INDEX diagnostics_expiry ON diagnostics_daily (day);

-- +goose Down
DROP TABLE diagnostics_daily;
DROP TABLE heatmap_daily;
DROP TABLE observation_receipts;
