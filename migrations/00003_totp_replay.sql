-- +goose Up
ALTER TABLE administrators ADD COLUMN totp_last_step bigint NOT NULL DEFAULT -1;

-- +goose Down
ALTER TABLE administrators DROP COLUMN totp_last_step;
