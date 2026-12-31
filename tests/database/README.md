# Foundation SQL checks

Use Python 3.10+ and PostgreSQL 16+ development tools on a non-root account.
Put initdb, pg_ctl and psql on PATH or set PG_BIN to their directory. Run
`python tests/database/check.py` from the repository root.

The script initializes a password-protected cluster in a temporary directory,
listens only on loopback on an ephemeral port and stops it after testing.
It ignores existing PostgreSQL environment settings except PG_BIN. No running
database or production credentials are needed.

This exercises the SQL bodies in migration 00001 with psql, including rollback
and reapplication. It does not run Goose itself or verify runtime API policies.
Add a separate Goose integration test when the Go runner is implemented.
