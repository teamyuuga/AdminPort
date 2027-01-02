# AdminPort

Lightweight, self-hosted analytics for developer portfolios.

AdminPort collects consent-aware analytics for multiple sites managed by
a single administrator. It runs as a native Go service backed by PostgreSQL.

## Start here

The v2 portfolio mode is in development. See the [aggregate analytics decision](docs/decisions/004-aggregate-analytics.md)
and [cutover checklist](docs/v2-cutover.md). Existing v1 deployments use
the legacy mode until the operator configures the replacement site.

Install the [Linux service](docs/install.md), create a site in the dashboard,
and follow the [tracker integration guide](docs/tracker.md). New sites start
disabled. The dashboard supports traffic and engagement reports, journeys,
owner and tester exclusions, and optional aggregate heatmaps and diagnostics.
It includes CSV exports, System, Dark and Light themes, optional TOTP, and
operator recovery. Native updates use verified GitHub builds.

See [native installation and memory measurements](docs/install.md) for
the Linux package, service limits, audit checks and known limitations.

Review the [stable release checklist](docs/release-checklist.md) and
[known limitations](docs/diagnostics.md) before enabling live collection.
The portfolio's public count is optional and counts recognized browsers
over a rolling window. It stays hidden until the window has enough data.

| Question | Where to look |
| --- | --- |
| What are we building? | [Analytics scope and privacy](docs/analytics.md) |
| How does it run on a small VPS? | [Architecture](docs/architecture.md) |
| Who can access what? | [Decision 001 · Authentication and security](docs/decisions/001-auth.md) |
| Can an older tracker still send events? | [Decision 002 · API and SDK versioning](docs/decisions/002-versioning.md) |
| How are visits counted and isolated? | [Database design](docs/database.md) and [Decision 003](docs/decisions/003-storage.md) |
| How should a coding agent resume? | [Agent instructions](AGENTS.md) |
| What work is outstanding? | [Open issues](https://github.com/teamyuuga/AdminPort/issues) |
| What is planned for each release? | [Milestones](https://github.com/teamyuuga/AdminPort/milestones) |
| How can I contribute? | [Contributor guide](CONTRIBUTING.md) and [private security reporting](SECURITY.md) |
| What changed? | [Commit history](https://github.com/teamyuuga/AdminPort/commits/main/) |

### Keeping this useful

Before pausing, leave a short update on the active issue with the last verified
result, any blocker and the next concrete action. When the milestone changes,
update the two paragraphs above. Link the issue from the implementing commit or PR.

When a decision changes, add a numbered record under `docs/decisions/` with the
reason, trade-off and consequences. Link the old and new records and mark the old
one superseded. Keep proposed designs clearly labeled until accepted.

## License

[MIT](LICENSE)
