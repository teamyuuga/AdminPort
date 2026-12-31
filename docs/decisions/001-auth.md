# 001 · Single-administrator authentication and security

**Accepted design.** CLI setup, password authentication and session management
are implemented, along with [TOTP and operator recovery](../recovery.md).
Optional remember-me support remains disabled.

Each installation serves a public product page and private analytics for one
administrator across multiple sites. The operator already has server access.
Using that access for setup and recovery avoids a public first-run race and an
email delivery dependency. Losing server access makes recovery harder.

## Access boundaries

| Surface | Access |
| --- | --- |
| Landing page, login page, tracker and minimal health response | Public |
| Login and second-factor challenge | Public entry points with throttling |
| Event collection | Public, write-only, validated and rate-limited |
| Dashboard and administrative API | Authenticated administrator only |

Check authorization on the server for every protected request. Keep analytics,
configuration and secrets out of public HTML and static bundles. A public site
ID identifies the destination of an event and grants no read access. Validate
allowed origins and payloads, limit request sizes and treat event data as untrusted
even when the origin matches. Never render submitted text as raw HTML.

## Setup and recovery

- Create the sole administrator with `adminport init`. No default credentials,
  public registration or browser setup wizard.
- Use email and password. Accept 15–128 characters without composition rules
  or scheduled changes. Use salted Argon2id hashes and bound concurrent hashing.
- Offer optional TOTP, recommended for production. Issue single-use recovery
  codes on enrollment. Store hashes of codes and protect the TOTP secret.
- Restrict `adminport admin reset-password`, `reset-mfa` and `revoke-sessions`
  to authorized server operators. Revoke sessions after recovery.
- No external identity provider, magic links or required mail service.

## Sessions and safeguards

Use PostgreSQL-backed sessions with opaque random tokens. Store token digests
server-side. Rotate the session identifier after successful authentication.
Set a host-only `__Host-` cookie with Secure, HttpOnly, Path=/ and an explicit
SameSite policy. Require HTTPS in production. Enforce CSRF protection on
state-changing browser requests, including requests from sibling subdomains.

Default to 30 minutes idle, a 12-hour absolute lifetime and five active devices.
Support individual and global revocation. Optional “remember me” lasts up to
30 days. Define its renewal and revocation behavior before implementation.

Apply login throttling and progressive delays, parameterized SQL, output
escaping, a content security policy, security headers and request limits.
Keep deployment secrets outside Git. Audit login outcomes, credential and MFA
changes, session revocations, site and settings changes, exports and deletion.
Separate the audit log from visitor analytics. Never log credentials or tokens.

Implementation references include OWASP guidance on [authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html),
[password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
and [session management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).
