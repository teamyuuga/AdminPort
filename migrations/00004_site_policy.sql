-- +goose Up
ALTER TABLE sites
    ADD COLUMN visitor_days integer NOT NULL DEFAULT 180 CHECK (visitor_days BETWEEN 1 AND 365),
    ADD COLUMN event_days integer NOT NULL DEFAULT 180 CHECK (event_days BETWEEN 1 AND 365),
    ADD COLUMN session_days integer NOT NULL DEFAULT 365 CHECK (session_days BETWEEN 1 AND 730),
    ADD CONSTRAINT event_window CHECK (event_days <= session_days);
-- +goose Down
ALTER TABLE sites DROP CONSTRAINT event_window, DROP COLUMN visitor_days,
    DROP COLUMN event_days, DROP COLUMN session_days;
