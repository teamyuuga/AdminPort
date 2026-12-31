# Database design · proposed first issue

**Decide how sites, visitors and sessions relate.** No schema or migration has
been approved. Start with PostgreSQL and test the following model on paper.

| Entity | Meaning |
| --- | --- |
| Site | One tracked website with its own privacy settings |
| Visitor | A recognized browser on one site, only with persistent tracking allowed |
| Session | One visit on one site, with an optional visitor reference |
| Event | A timestamped action in a session, with a retry-safe event ID |

Keep administrator login sessions separate from analytics sessions. Treat page
views as events initially. Use a site-scoped relationship so the database rejects
a session linked to another site's visitor.

## Example to work through

One browser visits the same site on three different days. The first visit is
session-only. On the second visit the person consents to persistent tracking.
On the third visit the same identifier is present.

Expected report: **three sessions, one recognized browser, one returning
session and one unidentified session**. The total number of distinct people
is unknown. Never attach the first session retroactively.

## Acceptance criteria

- Draw the relationships and specify keys, nullability and tenant boundaries.
- Show that two sites never share a browser identity and repeated delivery
  of the same event cannot inflate counts.
- Define session timeout, consent withdrawal, identifier expiry and deletion.
  Explain what remains available after each transition.
- Show how default reports exclude owner and tester sessions without forcing
  persistent tracking on everyone.
- Specify daily and date-range counts. Daily unique counts cannot be summed
  to recover monthly uniques.

**First open decision:** Should the initial release store all events together
with typed columns for common fields and validated JSONB for event-specific
properties, or use separate tables for high-volume data from day one?
