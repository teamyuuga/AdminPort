# AdminPort v1.0.0 release notes draft

AdminPort is a self-hosted analytics service for multiple sites. A single
administrator can manage site origins and consent settings, view private
reports, and export site totals to CSV. The service ships as a Linux
executable with its dashboard and migrations embedded.

- The v1 tracker records page views and named interactions with consent
  controls, bounded retries, and withdrawal.
- Reports cover sessions, recognized browsers, referrers, devices,
  project engagement, and retained journeys. Site owners and testers can
  register voluntarily so their traffic is excluded from default reports.
- Optional heatmaps use coarse cells. Sampled diagnostics store rounded
  timings and error categories. Daily archive totals survive the removal
  of raw events, within the archive retention window.
- The public counter reports recognized external browsers for one explicitly
  configured site over 30 days. The count is hidden while coverage is
  incomplete or fewer than five browsers are counted.

Use [native installation](install.md) for a fresh server and [the upgrade
guide](updates.md) for an existing installation. Migration 00008 adds the
archived counts table. Check the original database backup before applying
the platform upgrade. The package and checksums belong to the same
verified GitHub Actions build.

The release candidate passed fresh installation, migration from v0.1.0,
backup restoration, and browser checks in disposable infrastructure.
[Candidate build and logs](https://github.com/teamyuuga/AdminPort/actions/runs/53125963642).

Optional campaign and country reports require the settings described in
[diagnostics](diagnostics.md). Archived totals cannot reconstruct recognized
browsers or older breakdowns. See the [release checklist](release-checklist.md)
for production verification before publishing.
