# Native HTTP server

Run `go build -mod=readonly -o adminport ./cmd/adminport` on a development
machine. Production builds belong in GitHub Actions. Start the resulting
executable with `./adminport serve`. This preview requires no database,
secrets or external files. The only accepted listen addresses are literal
loopback IPs with a nonzero port. Set `ADMINPORT_LISTEN` to change the default
`127.0.0.1:8040`. Check for other listeners before choosing a port.

| Path | Current behavior |
| --- | --- |
| / | Public product page with a synthetic chart |
| /login | Sign-in when configured, otherwise an availability notice |
| /health | Process liveness only. Never reports a database or user state. |
| /dashboard and descendants | Server session required. Redirect unauthenticated visitors to /login. |
| /api/v1/admin and descendants | Require a valid session and return JSON errors |

See the [API contract](api/v1/openapi.yaml). The preview needs both
`ADMINPORT_ORIGIN` and `ADMINPORT_DATABASE_URL` unset. For authenticated
operation run migrations through 00003 and [initialize the administrator](database.md#administrator-setup)
first. Set both values on the service. Use a dedicated runtime database role
with access to the administrator record, session management and audit inserts.
Use the exact external HTTPS origin, such as `https://admin.example.invalid`,
in lower case without a path, trailing slash or default port. Forward the
same Host header. Serve the login page only through the trusted TLS endpoint.

## Sign-in and revocation

Open /login and enter the configured email and password. The email must match
the setup address. Each login issues a fresh random host-only cookie and
invalidates the old cookie on that browser. Only token digests are stored in
PostgreSQL. The device list uses separate UUIDs. Sign out one session, the
current session or all sessions on /dashboard. Configure
[two-step verification and operator recovery](recovery.md) before going
live. No remember-me option is enabled.

Sessions expire after 30 minutes of inactivity or 12 hours total. The sixth
active login revokes the oldest active session. The single service process
permits at most two password checks at once. An incorrect login triggers a
shared cooldown of 250 ms, doubling up to 32 seconds. Throttled requests
cannot extend it. The delay resets after a success or five quiet minutes.
Because this limiter is shared, unsuccessful login traffic can delay a real
operator. Add rate limits at the trusted HTTPS edge before public deployment.

State changes require the configured Origin, a matching Host, JSON content
type and `X-AdminPort-Request: 1`. The service does not grant cross-origin
access to private routes. It rejects conflicting fetch metadata. The session
cookie uses Secure, HttpOnly, SameSite=Strict and Path=/ with no Domain.
See the OWASP [session](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)
and [CSRF](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
guidance. Test the exact origin and sibling-subdomain isolation after any
proxy changes.

The theme defaults to System through a CSS media query. Explicit Dark and
Light choices are saved in local storage under `adminport.theme`. Choosing
System removes the override. No theme data goes to the server.

## Reverse proxy

Use a dedicated Nginx virtual host behind a verified HTTPS endpoint. Keep
other virtual hosts, upstream mappings and default sites unchanged. This is
a location example for the AdminPort host only. Review the upstream proxy,
TLS termination and logging policy before enabling it.

```nginx
location / {
    client_max_body_size 64k;
    proxy_pass http://127.0.0.1:8040;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Connection "";
    proxy_set_header Forwarded "";
    proxy_set_header X-Forwarded-For "";
    proxy_set_header X-Forwarded-Proto "";
    proxy_set_header X-Real-IP "";
    proxy_connect_timeout 3s;
    proxy_read_timeout 20s;
    access_log off;
}
```

The application does not trust forwarded identity or address headers. Before
using client IPs, establish a trusted proxy chain and verify the edge discards
spoofed headers. Check access and error logging separately at every proxy.
Require HTTPS at the edge and prevent direct public access to the backend.
Test Nginx configuration before any reload. Verify the exact domain mapping,
certificate and public HTTPS health response independently.

The Go server has a 16 KiB header budget, a 64 KiB body reader limit and
5/10/15/45 second header, read, write and idle timeouts. The proxy must also
limit streamed bodies. Login JSON is limited to 4 KiB. Public pages
load only embedded same-origin assets. Responses prohibit framing, disable
MIME sniffing, omit referrers and disable storage by HTTP caches. Camera,
microphone and geolocation are disabled.

Send SIGTERM or Ctrl+C to stop accepting new connections and give active
requests up to ten seconds to finish. Allow at least 15 seconds before a
service manager forces termination.

## Verification

Run `go test -race ./...`. The server tests cover direct access, forged
headers, nested paths, public files, limits and draining a request. With
Chrome, Node and playwright-core 1.55.0 available, run the server at the
default address and use `node tests/browser/public.cjs`. CI builds outside
the source directory and checks phone and desktop widths, keyboard focus,
theme changes across page loads and the response to a changing system theme.
