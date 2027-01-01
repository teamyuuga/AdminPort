# Database design

[Decision 003](decisions/003-storage.md) explains why we use one event log with
typed columns and bounded JSONB. [Migration 00001](../migrations/00001_foundation.sql)
defines the nine initial tables and one reporting view. Target PostgreSQL 16+.
An installation uses its own database and roles, separate from the applications
it measures. Run migrations with a schema owner and use a restricted runtime role.

## Relationships

```mermaid
erDiagram
    administrators ||--o{ admin_sessions : authenticates
    administrators ||--o{ recovery_codes : holds
    sites ||--o{ site_origins : permits
    sites ||--o{ visitors : recognizes
    sites ||--o{ analytics_sessions : records
    visitors o|--o{ analytics_sessions : links
    analytics_sessions ||--o{ events : contains
```

Audit records are independent so a failed login can be recorded before a user
is known. The page_views view selects page_view events from the same log.

| Data | Identity and lifecycle |
| --- | --- |
| Administrator | Singleton row with ID 1. Store a password hash and optional encrypted TOTP secret. Keep the encryption key outside PostgreSQL. |
| Login sessions and recovery codes | Only digests of tokens and high-entropy codes. Expiry and revocation are checked by the service. Atomically consume a recovery code once. |
| Site | Random public UUID. New sites default to disabled. Normalize exact scheme, hostname and port before storing allowed origins. |
| Visitor | Per-site UUID with a site-specific token digest, consent time and expiry. Never reuse identifiers across sites. |
| Analytics session | Per-site UUID with an optional visitor link. Visit kind and traffic class are recorded separately. |
| Event | Site plus client-generated event UUID, linked to exactly one session on that site. Timestamps use timestamptz. |
| Page view | Read-only reporting convention over events named page_view. No second copy to reconcile. |

## Ingestion rules

1. Resolve the site and allowed origin. Reject disabled sites and respect consent
   before accepting a batch. A public site ID grants no access to reports.
2. Resolve any voluntary owner or tester registration independently of analytics
   identity. Assign the traffic class server-side. Do not trust a browser-supplied
   classification. Default reports include external sessions only.
3. End a session after 30 minutes of inactivity. A new consent state starts a
   new session. Never backfill an earlier session with a later visitor ID.
   Persistent visits use a fresh site-specific token after expiry. The first
   session for a new visitor is first, subsequent ones are returning. Serialize
   concurrent starts for the same visitor in one transaction.
4. Validate event names and allowlist fields per event. Accept a sanitized path
   without query or fragment, strip sensitive path segments, and store only a
   referrer host and approved campaign values. Reject raw URLs, form values and
   secrets. The JSON object limit of 4 KiB is a final size check, not sanitization.
5. Reuse the same event ID on retry. Insert with
   `ON CONFLICT (site_id, event_id) DO NOTHING RETURNING event_id`. Only accepted
   rows may update activity and aggregate counters. Reject stale events outside
   a bounded retry window shorter than raw retention. Never recreate expired
   sessions from a late delivery.

The v1 collector implements exact origins, explicit consent, scoped session
and visitor IDs, bounded event timestamps, and deduplication. Device
registration and finer traffic classification remain planned. Composite foreign
keys prevent cross-site references and report queries also filter by site.

## Counting visits

A browser visits on three separate days. On day one, the site permits session-only
analytics. On day two the visitor consents. On day three the token is recognized.

| Day | Visit kind | Persistent identity |
| --- | --- | --- |
| 1 | unidentified | none |
| 2 | first | A |
| 3 | returning | A |

Report three sessions, one recognized browser, one returning session and one
unidentified session. The total number of distinct people is unknown.

For a site and a half-open UTC time range, count sessions by start time. Count
page views and actions by occurrence time, joining their sessions on both site
and session ID to filter traffic. Example for historical session reports:

```sql
SELECT count(*) AS sessions,
       count(DISTINCT visitor_id) AS linked_browsers,
       count(*) FILTER (WHERE visit_kind = 'returning') AS returning_sessions,
       count(*) FILTER (WHERE visit_kind = 'unidentified') AS unidentified_sessions
FROM analytics_sessions
WHERE site_id = $1 AND started_at >= $2 AND started_at < $3
  AND traffic_class = 'external';
```

Daily unique counts are not additive. Recompute distinct IDs for the whole
range while links remain. Label incomplete ranges and suppress exact visitor
totals after expiry. Visit kind records the state at collection time even after
a link is removed. Unlinked former visitors do not become new anonymous visits.

## Retention and deletion

Use the [analytics defaults](analytics.md#privacy-and-retention). On withdrawal,
stop persistent collection, clear the browser token, close the active session
and delete the visitor row. Expiry also deletes the visitor row. PostgreSQL
clears the matching visitor references, preserving site and session counts.
Remaining timestamps and metadata can still be identifying. This is unlinking,
not erasure. For full erasure, locate and delete matching sessions and their
events **before** removing the visitor link. Once unlinked, lookup by the old
token is intentionally unavailable.

Purge in bounded per-site batches. Deleting a session cascades to events.
Archive only daily totals by site and traffic class as raw rows expire.
Retention moves counts and deletes their source rows atomically. Reports
combine archived counts with remaining rows without deriving recognized
browsers from archived data. Archived counts expire after 365 UTC days.
Deleting a site removes all its visitors, origins, sessions and events.
Reclassify owner or tester history only while records can still be matched.
Recompute affected summaries while raw rows exist. Retain only genuinely
anonymous aggregates after raw retention, suppressing small identifiable groups.

## Later migrations

- Per-site policy overrides, device registrations, single-use invitation
  digests and time-limited traffic rules belong with the settings feature.
- Add typed performance observations, sanitized error samples and normalized
  heatmap cells with independent expiry when each collector is ready.
- Add daily counts keyed by site, day and traffic class before automated
  pruning. Store sums and sample counts for averages. Never derive monthly
  unique visitors by adding daily uniques.

## Migration command

`adminport migrate` applies pending migrations in ascending order. The binary
embeds the SQL at build time. Run it from any directory. It takes no positional
arguments after `migrate` and exposes no rollback command.

Migration 00004 stores per-site retention settings. Visitor and event windows
default to 180 days each (1–365). Sessions default to 365 days (1–730)
and must cover the event window. The site, origins and audit entry change in
one transaction. Automated expiry of analytics data is future work.

For a complete executable, [build the dashboard](server.md) before Go.
Build on a development machine with Go 1.26 or newer. Run the
[disposable tests](../tests/database/README.md) first. On Windows add
`.exe` to the output name.

```sh
go build -mod=readonly -o ./adminport ./cmd/adminport
./adminport migrate
```

Before running the second command, supply `ADMINPORT_DATABASE_URL` in the
process environment from a protected source. Use a dedicated database and
schema owner. For example, the shape of a remote connection is
`postgresql://schema_owner@db.example.invalid/adminport?sslmode=verify-full`.
Configure authentication separately or inject a properly URL-encoded value
through the environment. Keep the migration role out of the runtime service.
Do not place the URL in command arguments, logs, repository files or shell history.

The runner limits its pool to two connections, sets a five-second connection
timeout and gives the command two minutes. A PostgreSQL session advisory lock
coordinates migration runners. Use a direct connection that preserves the
database session. Each transactional migration advances the Goose version only
on commit. A repeat run with no pending changes prints `migrations applied: 0`.

Exit status 2 means incorrect command syntax. Status 1 indicates configuration,
connection or migration failure. The command suppresses raw driver and SQL
errors because they can contain sensitive values. Check the target, role and
schema privileges privately. After an interruption inspect
`SELECT version_id, is_applied FROM goose_db_version ORDER BY id;` on the
intended database. Earlier migrations may already have committed. Correct the
cause and retry with the approved binary. Never edit migration history to
skip an error. Validate a restorable backup before an upgrade.

## Administrator setup

Run `adminport init` from an interactive terminal after the migrations. Use a
trusted operator account with `ADMINPORT_DATABASE_URL` set privately. The
database role needs permission to insert the administrator and audit row
and read the administrator ID. Keep setup privileges separate from ordinary
web requests. Avoid terminals that record input.

Enter a single email address, then a password of 15 to 128 Unicode characters
twice. Input is hidden for both password prompts. Spaces count. Do not paste
an entire multi-line response. There are no secret arguments, default password
or non-interactive password option.

Each password is hashed with Argon2id using a fresh 16-byte random salt, 32 MiB
of memory, three passes and one lane. The stored string includes the parameters
and salt for verification. See the [OWASP password storage guidance](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html).
Measure memory and latency on the target host before enabling login traffic.

The singleton key and a single SQL statement create the account and record
`admin.init` atomically. A conflict leaves the original credentials in place.
If a connection drops, have the operator confirm the administrator row and audit
event before retrying. Retrying cannot overwrite an existing administrator.
There is no public setup path. See [operator recovery](recovery.md).

## Verification

The foundation SQL passed [isolated checks](../tests/database/README.md)
on PostgreSQL 18 and 19 locally and [PostgreSQL 16 on GitHub Actions](https://github.com/teamyuuga/AdminPort/actions/runs/52957316249)
using psql. The [compiled runner job](https://github.com/teamyuuga/AdminPort/actions/runs/53023110626)
passed the isolated PostgreSQL 16 integration test, including repeat execution
and rollback. No live database was migrated.
