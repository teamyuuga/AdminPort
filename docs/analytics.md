# Analytics scope

**Agreed product direction.** Analytics is the first product scope. Multiple
sites can share one installation, with separate tracking settings and identities.
The list below captures intended capabilities across releases.

## Questions the dashboard should answer

- How many sessions, page views, recognized visitors and active visitors were
  there? How often do recognized browsers return?
- Where did traffic originate? Show referrers, campaigns, landing and exit
  pages, approximate geography, languages, devices, browsers and viewports.
- What held attention? Show active time, scroll depth, section visibility,
  session timelines and, where permitted, cross-session journeys.
- Which projects, live demos, source links, downloads, credentials and contact
  links received interactions?
- Where do visitors struggle? Include aggregated click, scroll and attention
  maps, dead or repeated clicks, page performance and sanitized error reports.
  Build heatmaps after the core reporting path.

## Collection

Support automatic tracking, HTML attributes and a JavaScript API in one tracker.
Send page views, session starts and important actions promptly. Batch less urgent
events. Attempt a final flush on page hide. Treat delivery as fallible.

Default reports should separate external traffic from voluntarily registered
owner and tester devices, known bots and suspicious activity. Allow revocable
device registration, temporary exclusion links, optional IP rules, manual
classification and historical filtering where identifiers still exist.
An external browser is not proof of a particular person's identity or intent.

## Privacy and retention

Support disabled, session-only and consent-based persistent tracking, with a
customizable consent banner or external consent integration. Respect opt-outs.
Use random, site-specific identifiers only when permitted. No fingerprinting,
keystrokes, form contents, session recordings, credentials or sensitive URLs.

Use local IP processing for exclusion rules, rate limiting and approximate
country, region and city, with optional ISP data. Discard raw IPs from analytics
storage. Check proxy and server logs separately. Use normalized coordinates and
approved element labels for heatmaps.

Configure retention per data type. Starting defaults are 180 days for visitor
identifiers, 12 months for sessions, six months for raw events and journeys,
30 days for raw heatmap points and errors, and 12 months for heatmap aggregates,
performance data and internal registrations. Expiring identification must also
address linkability in retained records. Keep only genuinely anonymous historical
statistics indefinitely. Review small groups before retaining detailed breakdowns.
