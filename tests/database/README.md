# Foundation SQL checks

Use Python 3.10+ and PostgreSQL 16+ development tools on a non-root account.
Put initdb, pg_ctl and psql on PATH or set PG_BIN to their directory. Run
`python tests/database/check.py` from the repository root.

The script initializes a password-protected cluster in a temporary directory,
listens only on loopback on an ephemeral port and stops it after testing.
It ignores existing PostgreSQL environment settings except PG_BIN. No running
database or production credentials are needed.

This exercises the SQL bodies in migration 00001 with psql, including rollback
and reapplication. On Windows the harness starts postgres directly under the
current account. It uses pg_ctl for shutdown on every platform.

## Compiled runner

Use Go 1.26+ on a development machine. When dependencies change, run
`go mod tidy` and review go.mod and go.sum together. On a clean checkout,
`go mod tidy -diff` should produce no output.

```sh
go mod tidy -diff
go mod verify
go vet ./...
go test -race ./...
python tests/database/check.py --runner
```

The race detector requires a supported platform and C toolchain. The Linux
CI job runs it. Run `go test ./...` for the plain unit suite. Use PostgreSQL
16 for issue #1. On Ubuntu set `PG_BIN=/usr/lib/postgresql/16/bin` in the
environment when multiple versions are installed.

The runner suite creates a separate disposable cluster. It builds two
executables in a temporary directory and removes their source copy before
running them from an empty directory. The second build contains one extra
transactional migration that creates a table, advances a test sequence and
divides by zero. Sequence increments survive rollback, so the test can
distinguish a failure inside the migration from a failure to connect.
It requires the table to disappear and the recorded version history to stay
unchanged. Other checks cover missing settings, authentication failure,
credential redaction, the foundation constraints and repeat runs.

Neither suite accepts a database URL. Do not run failure fixtures or Down
migrations against an existing installation.

On POSIX, `--runner` also needs `createdb` and Python's standard pseudo-terminal
support. It provisions a second database inside the disposable cluster for
`adminport init`. Two independent processes reach confirmation together.
The test checks hidden entry, password mismatch, rejection of piped input,
redacted authentication failure, rollback on a failed audit insert, a single
successful account, a matching audit event and rejection of a repeat attempt.
On Windows the runner skips terminal setup and the server, browser and MFA
tests that depend on it. Linux CI runs them with a restricted database role
for the service and a separate owner connection for operator commands.
The suite revokes and restores session update access to test service errors.
Two synthetic sites exercise exact origins, policy isolation, disabled
defaults, deletion and rollback when an audit insert fails.

The SQL harness also applies, reverses and reapplies each subsequent migration.
The POSIX suite starts the server on an ephemeral loopback port with the
second disposable database and tests login, throttling, cross-origin
rejection, token replacement, session expiry, device limits and revocation.
It creates a temporary MFA key and exercises enrollment, time-step replay,
concurrent one-time code use and all three operator recovery commands.
In CI, `TEST_BROWSER=1` adds a Chrome test through a temporary loopback
HTTPS proxy. Build the dashboard before starting the runner as described in
[the server guide](../../docs/server.md). Chrome creates, edits and deletes
a site at phone and desktop widths. It needs OpenSSL, Node and playwright-core on NODE_PATH.
The self-signed certificate is scoped to the disposable test directory.

The runner checks site persistence and logout across a process restart.
It verifies expected audit outcomes and scans full audit records for the
synthetic credentials, session values, MFA secret, ticket and recovery codes.
On Linux it prints [service memory measurements](../../docs/install.md).

The packaged installer test in native.py is for a disposable GitHub-hosted
Ubuntu VM only. It uses the job's new PostgreSQL cluster and installs system
accounts and a service on that ephemeral VM. Do not run it on a workstation
or existing server.
