# Heatmaps and diagnostics

Heatmaps and diagnostics are off by default in the tracker. They require a
consented external visit and separate tracker attributes. Add
`data-heatmaps="true"` for heatmaps and `data-performance="true"` for
sampled diagnostics. Disclose both features in the site's consent controls.

Use `data-adminport-zone="projects"` on a stable page region. The tracker
normalizes coordinates relative to that region into a 12 by 12 grid. Wide and
compact layouts are grouped separately. Change the zone label when the layout
changes materially. The tracker ignores forms, editable elements and regions
marked `data-adminport-ignore`. It tracks clicks, clicks outside interactive
elements and the third consecutive click in the same cell within a second of
the previous click. These counts are signals. They cannot establish intent.

Scroll depth uses 12 bands. Active time uses five-second samples, capped at
60 seconds per page, while the page is visible and focused and there has been
recent input. The server stores only counts by day, route label, zone, layout,
observation type and cell. The dashboard suppresses cells with fewer than
five observations. Full coordinates, rendered page contents and recordings
are never captured.

Diagnostics use a ten-percent page sample. Navigation and largest-contentful
paint timings are rounded to 50 ms and bounded at 60 seconds. Error samples
only record that a script error or an unhandled rejection occurred. Error
messages, stacks, request URLs and resource names stay out of both payloads
and reports. Unsupported APIs leave those measurements empty.

The server stores independent daily diagnostics summaries and heatmap
aggregates and removes them after 30 days. Duplicate receipts expire after
the collection retry window. These tables have no visitor or session key.
They cannot be traced back to a visitor token after aggregation.

Campaigns require the same operator allowlist in `ADMINPORT_ALLOWED_CAMPAIGNS`
and in the tracker's `data-campaigns` attribute. Both use comma-separated
static labels. Other query values are discarded. Country reports are
optional. Supply `X-AdminPort-Country` only from a trusted GeoIP edge that
replaces client input and set `ADMINPORT_TRUST_COUNTRY_HEADER=1`.
The provided Nginx configuration strips this header. Country remains unknown
until the operator configures a trusted source.
