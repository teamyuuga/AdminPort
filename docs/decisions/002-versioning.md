# 002 · Independent API, tracker and application versions

**Accepted. The v1 tracker and API paths are implemented.**

Developers may leave a tracking snippet on their site through many AdminPort
upgrades. Keep the public contract stable so a server upgrade does not require
every tracked website to deploy at the same time.

- Use `/api/v1/` for all API groups, including authentication, administration
  and ingestion. The initial collector is `POST /api/v1/collect`.
- Serve compatible tracker updates from `/tracker/v1/tracker.js`. Exact-version
  URLs are deferred until immutable SDK releases can be distributed reliably.
- Keep `/`, `/login`, `/dashboard` and `/health` unversioned.
- Use semantic versioning for application releases and sequential database
  migrations. Neither number determines the API or tracker major version.
- Document the v1 contract in `docs/api/v1/openapi.yaml` as endpoints are
  designed. No public documentation server is required.

Additive optional fields and endpoints can stay in v1. Removing fields, changing
types or meanings, or introducing incompatible authentication requirements
needs a new major contract. Keep version-specific adapters at the HTTP boundary
and share domain logic. Implement only v1 now.

Supporting two major versions has a maintenance cost. Before introducing a
second version, define the migration path and support window for existing users.
