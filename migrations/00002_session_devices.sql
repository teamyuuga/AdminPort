-- +goose Up
ALTER TABLE admin_sessions ADD COLUMN device_id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;
CREATE INDEX admin_active_devices ON admin_sessions (admin_id, created_at DESC) WHERE revoked_at IS NULL;

-- +goose Down
DROP INDEX admin_active_devices;
ALTER TABLE admin_sessions DROP COLUMN device_id;
