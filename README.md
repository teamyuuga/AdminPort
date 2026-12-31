# AdminPort

Lightweight, self-hosted analytics for developer portfolios.

AdminPort is in the design phase. The first release will focus on analytics
for multiple sites managed by a single administrator.

## Start here

**Current milestone — database design.** The architecture, tracking requirements,
authentication model and versioning policy are agreed. No application code,
migrations or runnable release exist yet.

**Next step:** [Decide how sites, visitors and sessions relate](docs/database.md).
Start with the three example visits and check what the dashboard can honestly count.

| Question | Where to look |
| --- | --- |
| What are we building? | [Analytics scope and privacy](docs/analytics.md) |
| How does it run on a small VPS? | [Architecture](docs/architecture.md) |
| Who can access what? | [Decision 001 · Authentication and security](docs/decisions/001-auth.md) |
| Can an older tracker still send events? | [Decision 002 · API and SDK versioning](docs/decisions/002-versioning.md) |
| What work is outstanding? | [Open issues](https://github.com/teamyuuga/AdminPort/issues) |
| What actually shipped? | [Commit history](https://github.com/teamyuuga/AdminPort/commits/main/) |

### Keeping this useful

Before pausing, leave a short update on the active issue with the last verified
result, any blocker and the next concrete action. When the milestone changes,
update the two paragraphs above. Link the issue from the implementing commit or PR.

When a decision changes, add a numbered record under `docs/decisions/` with the
reason, trade-off and consequences. Link the old and new records and mark the old
one superseded. Keep proposed designs clearly labeled until accepted.

## License

[MIT](LICENSE)
