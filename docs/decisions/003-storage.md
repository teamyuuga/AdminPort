# 003 · Site-scoped analytics with a shared event log

**Accepted design.** The initial migration covers identity, sites, sessions and
events. Specialized collection and reporting tables arrive with their features.

## Context

One administrator needs to compare multiple sites on a small PostgreSQL host.
The tracker can retry a batch, and sites can disable persistent identification.
A session still needs a stable count when a visitor identifier expires.

## Decision

Use typed relational columns for common filters and a bounded JSONB object
for approved event metadata. Represent each page view as one event and expose
it through a SQL view. Enforce uniqueness by site and event ID across sessions.
Use a separate analytics session table and composite site-scoped foreign keys.
Removing a visitor clears only the reference in retained session rows.

Store high-volume heatmap samples, errors and performance observations in
separate tables once their collectors exist. Their access patterns and retention
windows differ. Keep derived rollups separate from raw data.

## Alternatives and consequences

A table per interaction would multiply ingestion paths and complicate retries.
An unrestricted JSON log would obscure relationships and common reporting
fields. A second writable page-view log would require reconciling two counts.

The shared log means common queries need a site and a bounded time window.
No per-event JSON index, partitioning or extra database service is justified
yet. Revisit after measuring query latency, write rate, storage and cleanup cost.
The database constrains relationships. Collector code still has to enforce
consent, validate properties, authorize sites and reject stale retries.
