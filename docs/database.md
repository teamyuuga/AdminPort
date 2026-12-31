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

## Ingestion rules for the future service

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

These policies need service code. Composite foreign keys already prevent
cross-site references. Application queries still need explicit site filters.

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

## Next ticket

**Implement the Go migration command.** The SQL passed the [isolated checks](../tests/database/README.md)
on PostgreSQL 19 locally and [PostgreSQL 16 on GitHub Actions](https://github.com/teamyuuga/AdminPort/actions/runs/52957316249)
using psql. [Issue #1](https://github.com/teamyuuga/AdminPort/issues/1) covers the
Goose runner, which remains unverified. No live database was migrated.

- Initialize the Go module and embed the migration files in the binary.
- Add `adminport migrate` using Goose and pgx. Fail cleanly on missing settings
  or an unreachable database without printing credentials.
- On disposable PostgreSQL 16, verify the first run creates the schema, a
  second run applies nothing and a failed migration does not advance the version.
- Keep rollback checks isolated. Document the command and update the README
  with the last verified outcome and next task.
