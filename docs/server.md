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
| /login | Sign-in availability page. No credentials are accepted yet. |
| /health | Process liveness only. Never reports a database or user state. |
| /dashboard and descendants | 303 to the fixed /login path |
| /api/v1/admin and descendants | 401 JSON without a login redirect |

See the [initial API contract](api/v1/openapi.yaml). Before enabling sign-in,
issue #4 must validate sessions on the server. Neither request headers nor
browser state can grant access in this preview.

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
limit streamed bodies. There are no request body consumers yet. Public pages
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
