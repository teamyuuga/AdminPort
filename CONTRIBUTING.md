# Contributing to AdminPort

Start with the [README](README.md) and [architecture](docs/architecture.md).
For security concerns, use [private reporting](SECURITY.md). Use synthetic
examples in all public discussions.

## Pick a small change

Search [issues](https://github.com/teamyuuga/AdminPort/issues) before opening
one. The maintainer keeps one issue labeled `priority: next` as the recommended
starting point. Read its dependencies and acceptance criteria. Discuss substantial
changes before building them. A typo fix can go straight to a pull request.

Milestones describe intended outcomes, not release dates. Break a later
milestone into smaller tickets when work starts. Link each ticket to its parent.
Keep the parent open until the outcome works end to end.

## Branch and commit

Fork if you do not have write access. Start from the latest upstream main.
Use a short-lived branch named `type/issue-number-description`, for example
`feat/1-migration-runner`. Omit the number for small untracked changes.
Keep the scope narrow enough for one review. No long-lived develop branch.

Use `type(scope): summary` for commits and the PR title. Choose feat, fix,
docs, test, refactor, chore or ci. The scope is optional. Examples:

- `feat(db): embed migrations in the binary`
- `test(db): reject duplicate visitor sessions`
- `docs: explain the operator recovery process`

## Verify and review

1. Read the diff and run `git diff --check`. Never include credentials,
   analytics exports, personal data or local configuration.
2. Run tests for affected behavior. For SQL, follow the
   [disposable database guide](tests/database/README.md). The PostgreSQL 16
   foundation check exercises 00001 and cycles later migrations up, down and
   up again. [Build the dashboard](docs/server.md) and run the compiled CLI suite
   with `python tests/database/check.py --runner` as well. When schema or
   query changes affect generated code, run `sqlc generate` with sqlc 1.32.0
   from the root. Commit the query and generated files together. CI verifies
   that regeneration and `go mod tidy` produce no changes.
3. Document changed behavior and any upgrade or recovery steps. Record durable
   design changes under [docs/decisions](docs/decisions).
4. Open a PR against main. State what you tested and link the issue. Use
   `Refs #1` for partial work and `Closes #1` only when complete.
5. Resolve review threads and keep the PR up to date with main. Wait for the
   required PostgreSQL 16 foundation and embedded migration runner checks. Maintainers review
   external changes. When working alone, review the Files changed tab and
   check the acceptance criteria before merging. Main requires a squash merge
   through a PR. Force pushes and deletion of main are blocked. No second
   reviewer is required. Never publish production data as test evidence.

## Pause or finish

Leave a short update on the issue when pausing. For example:

> Verified a fresh database on PostgreSQL 16. Repeat-run coverage is missing.
> Next, run the command twice against the same disposable database and compare versions.

When finishing, verify the merge and issue status. Move `priority: next` to a
ready issue and update the README handoff if it changed. Before a release,
check the milestone against its acceptance criteria, document known limitations
and upgrade instructions, then tag the tested commit using semantic versioning.
