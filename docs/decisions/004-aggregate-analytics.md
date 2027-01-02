# 004 · Aggregate analytics for the portfolio

**Accepted v2 direction.** Keep the v1 API available in the legacy mode.
The fresh portfolio installation uses the v2 collector only. It does not
serve v1 collection or recognized-browser counters. The landing page is
outside measurement. Returning visitors, journeys and heatmaps are deferred.
The fresh administrator uses a password. Authenticator setup is unavailable
in aggregate mode. The service refuses to enable aggregate mode with an
administrator who already has an authenticator.

## Collector contract

`POST /api/v2/count?site=PUBLIC_SITE_ID` requires a registered HTTPS origin.
Send one JSON object with either:

- `{"kind":"pageview"}`, optionally with a generated campaign code.
- `{"kind":"click","label":"project-open-draftly"}` with a configured label.

The collector accepts no visitor ID, page URL, location, raw referrer, or
arbitrary payload. Origin validation controls browser access. Public counters
are estimates because non-browser requests can imitate browser traffic.
Credentials are omitted. Collection writes hourly UTC aggregates and the
retention worker removes records after 365 days. There are no visitor records
or retries in this path. The browser privacy preference is respected and the
portfolio offers a way to stop collection.

## Reports and links

The protected dashboard counts page loads, not distinct people. It shows
totals for named project actions and requests for campaign links. Campaign
labels are private. Links contain an opaque group code only. The report shows
the first and last hourly buckets within the selected date range. Link previews,
scanners, repeat loads and forwarded URLs can all contribute requests.

## Deployment

After migration 00009, set `ADMINPORT_AGGREGATE_SITE` to the portfolio site
UUID and `ADMINPORT_AGGREGATE_ACTIONS` to the comma-separated labels rendered
by the portfolio. Use only its exact apex and www origins. Set the portfolio
configuration mode to `aggregate` once the collector and HTTPS route have been
verified. No live site ID is changed during development. The reset and
reprovisioning runbook belongs to the production cutover.
