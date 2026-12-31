-- name: Factor :one
SELECT totp_ciphertext, totp_last_step FROM administrators WHERE id=1;

-- name: SetFactor :exec
UPDATE administrators SET totp_ciphertext=$1, totp_last_step=$2 WHERE id=1;

-- name: ReplacePassword :exec
UPDATE administrators SET password_hash=$1 WHERE id=1;

-- name: ClearCodes :exec
DELETE FROM recovery_codes WHERE admin_id=1;

-- name: SaveCode :exec
INSERT INTO recovery_codes (admin_id, code_digest) VALUES (1, $1);

-- name: ConsumeCode :execrows
UPDATE recovery_codes SET used_at=now()
WHERE admin_id=1 AND code_digest=$1 AND used_at IS NULL;
