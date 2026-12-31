-- name: LoginAccount :one
SELECT email, password_hash, (totp_ciphertext IS NOT NULL)::boolean AS mfa
FROM administrators WHERE id=1;

-- name: LockAccount :one
SELECT email, password_hash, (totp_ciphertext IS NOT NULL)::boolean AS mfa
FROM administrators WHERE id=1 FOR UPDATE;

-- name: RecordAuth :exec
INSERT INTO audit_logs (action, succeeded) VALUES ($1, $2);

-- name: TrimSessions :execrows
UPDATE admin_sessions SET revoked_at=now()
WHERE token_digest IN (
    SELECT token_digest FROM admin_sessions
    WHERE admin_id=1 AND revoked_at IS NULL AND expires_at>now()
      AND last_seen_at>now()-interval '30 minutes'
    ORDER BY created_at DESC, device_id DESC OFFSET 4
);

-- name: StartSession :exec
INSERT INTO admin_sessions (admin_id, token_digest, expires_at)
VALUES (1, $1, now()+interval '12 hours');

-- name: TouchSession :one
UPDATE admin_sessions SET last_seen_at=greatest(now(), last_seen_at)
WHERE token_digest=$1 AND admin_id=1 AND revoked_at IS NULL
    AND expires_at>now() AND last_seen_at>now()-interval '30 minutes'
RETURNING device_id::text AS device;

-- name: ActiveDevices :many
SELECT device_id::text AS device, created_at, last_seen_at, expires_at
FROM admin_sessions
WHERE admin_id=1 AND revoked_at IS NULL AND expires_at>now()
    AND last_seen_at>now()-interval '30 minutes'
ORDER BY created_at DESC, device_id DESC LIMIT 5;

-- name: RevokeDevice :execrows
UPDATE admin_sessions SET revoked_at=now()
WHERE device_id::text=$1::text AND admin_id=1 AND revoked_at IS NULL;

-- name: RevokeToken :execrows
UPDATE admin_sessions SET revoked_at=now()
WHERE token_digest=$1 AND admin_id=1 AND revoked_at IS NULL;

-- name: RevokeAll :exec
UPDATE admin_sessions SET revoked_at=now() WHERE admin_id=1 AND revoked_at IS NULL;
