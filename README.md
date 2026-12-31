# AdminPort

Lightweight, self-hosted analytics for developer portfolios.

AdminPort is in early development. The first release will focus on analytics
for multiple sites managed by a single administrator.

## Start here

**Current milestone — [v0.1.0 · Foundation and authentication](https://github.com/teamyuuga/AdminPort/milestone/1).**
The [PostgreSQL schema](migrations/00001_foundation.sql) and
[isolated SQL checks](tests/database/README.md) are in place. The
[migration command](docs/database.md#migration-command) is under development.
There is no HTTP service or production deployment yet.

**Next step — [#1 · Verify the migration runner](https://github.com/teamyuuga/AdminPort/issues/1).**
Resolve and verify the Go dependencies. Run the compiled command against
disposable PostgreSQL 16, including a failed migration and repeat execution.
See the [database handoff](docs/database.md#next-ticket) before starting #2.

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
