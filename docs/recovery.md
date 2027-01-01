# Two-step verification and operator recovery

Run migrations through 00004 before this build. Keep the web server behind
the trusted HTTPS proxy. An administrator needs a configured login, an
authenticator and a separate safe place to store recovery codes.

## Operator key

Use Linux or WSL with a Linux filesystem for key-backed MFA. Native Windows
file modes cannot establish the POSIX permissions this check requires.
The Windows migration test alone does not verify MFA or terminal setup.

Configure `ADMINPORT_MFA_KEY_FILE` with the path to a private regular file
containing exactly 32 random bytes. A systemd credential readable by the
service account is suitable. The service rejects group and other permission
bits. To create a **new** key in a protected operator directory on Linux,
use an exclusive create. Never replace an existing key during upgrades.

```sh
python3 - <<'PY'
import os, secrets
with os.fdopen(os.open("adminport-mfa.key", os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as f:
    f.write(secrets.token_bytes(32))
PY
```

Back up this key securely and separately from PostgreSQL. The service uses
AES-256-GCM with random nonces for stored seeds and short-lived setup tickets.
A missing key disables enrollment and prevents TOTP verification. It does
not disable MFA on the account. Single-use recovery codes remain usable
with the correct password. A wrong key will not decrypt earlier seeds.
Restore the matching key or use the operator reset procedure. There is no
automatic key rotation. Never put keys, seeds or codes in Git, logs, support
messages or shell arguments.

## Enrollment and sign-in

1. Sign in at /login. Under Two-step verification, re-enter the password.
2. Scan the QR code with your authenticator app. For manual setup, use the
   displayed key with six digits, SHA-1 and a 30-second period. Enter the current code
   within five minutes in the original browser session.
3. Enrollment signs out all devices. Save all ten one-time codes in a
   password manager before leaving the page. Each code has 128 random bits.
   Only digests are kept. Lost codes cannot be displayed again.
4. At the next login enter email and password. After the challenge, re-enter
   the password and supply the authenticator code or one recovery code. The
   enrollment code has already been used. Wait for the next code if needed.

Synchronize the server and authenticator clocks. The server allows one step
on either side of the current time and rejects a previously consumed step
or any earlier step. See [RFC 6238](https://www.rfc-editor.org/rfc/rfc6238).
A successful recovery-code login revokes prior sessions and leaves MFA enabled.
If the authenticator was lost, ask the operator to reset MFA and enroll again.

## Operator commands

Use a trusted terminal on the server and a separately protected
`ADMINPORT_OPERATOR_DATABASE_URL` for the intended installation. Do not put
that variable in the web service environment. Restrict the operator database
role and OS access. There is no HTTP route for the following operations.

| Command | Result |
| --- | --- |
| `adminport admin reset-password` | Prompts twice with echo off. Changes the password and leaves MFA in place. |
| `adminport admin reset-mfa` | Clears the encrypted seed, replay counter and recovery codes. Requires fresh enrollment. |
| `adminport admin revoke-sessions` | Ends every login while preserving both credentials. |

Every command locks the administrator row and records the change in the same
transaction as session revocation. Verify the login and relevant audit event.
If both factors are lost or compromised, restrict access at the proxy first,
reset the password and MFA, then re-enroll before restoring ordinary access.
A database restore can revive an old credential or session. Revoke sessions
and reset any potentially reused factors before reopening access.
