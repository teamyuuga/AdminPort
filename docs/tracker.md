# Install the v1 tracker

Keep a site disabled until you have tested its consent controls, allowed origins,
and retention settings. Enter each exact HTTPS origin in AdminPort. The site ID
is public. The tracker sends requests without administrator cookies.

```html
<script defer src="https://admin.example.org/tracker/v1/tracker.js"
  data-site="SITE_UUID" data-path="/" data-consent="managed"></script>
<a href="/projects" data-adminport-event="projects-open">Projects</a>
```

Choose a static route label for each page template. Never put per-user paths,
names, search strings, or URLs in that label or in event names. Omit the data
path to use `/`. The tracker records a page view and supports approved
interaction labels from `data-adminport-event` or `AdminPort.track("projects-open")`.

- Disabled mode returns the policy and drops event requests.
- Session mode uses tab storage and records unidentified sessions.
- Consent and external modes start only when the site calls
  `AdminPort.setConsent(true)`. Set `data-consent="managed"` if the tracker should
  remember that explicit choice on future pages. Omit the attribute when using
  an external consent manager and call the method from that manager.
- To withdraw, call `AdminPort.setConsent(false)`. Collection stops immediately.
  A false result means server-side unlinking is pending. The tracker retries it
  on later page loads. Historical session and event records follow site retention.
- The tracker honors Global Privacy Control and Do Not Track when present.

Pass the return value of consent withdrawal back to the site's consent UI.
The tracker reads only a referrer hostname and a configured route label. It
never reads form values, link URLs, page titles, or location query strings.
A site implementing Content Security Policy must allow the tracker origin in
script-src and connect-src. Keep access logging disabled for collection and
apply a rate limit at the HTTPS edge.

## Upgrade an installed server

Migration 00005 and the revised runtime grants are required before replacing
the executable. The v0.1.0 updater intentionally refuses this platform change.
Use a database backup and apply the owner migration and grants on the dedicated
AdminPort database. Keep collection disabled through smoke testing. Follow
[the binary update guide](updates.md) for ongoing compatible releases.
