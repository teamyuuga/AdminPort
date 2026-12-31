-- name: CreateAdministrator :execrows
-- The audit record and account succeed together. A concurrent loser inserts
-- nothing and cannot replace the winner's email or password.
WITH created AS (
    INSERT INTO administrators (email, password_hash)
    VALUES ($1, $2)
    ON CONFLICT (id) DO NOTHING
    RETURNING id
)
INSERT INTO audit_logs (action, succeeded)
SELECT 'admin.init', true FROM created;
