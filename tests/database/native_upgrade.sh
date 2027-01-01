#!/usr/bin/env bash
# The cluster on port 5432 belongs to this ephemeral Actions job.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} = true && ${RUNNER_ENVIRONMENT:-} = github-hosted ]]
[[ -x ${RUNNER_TEMP:?}/adminport-linux-amd64 && -n ${PG_BIN:?} ]]
cd "$GITHUB_WORKSPACE"
baseline=e6fecd600d76344f75e529da69c17e63c7f932c2
git fetch --no-tags --depth=1 https://github.com/teamyuuga/AdminPort.git "$baseline"
source=$(mktemp -d "$RUNNER_TEMP/native-source-XXXXXXXX")
git archive "$baseline" | tar -x -C "$source"
(
    cd "$source"
    CGO_ENABLED=0 go build -mod=readonly -trimpath -o "$RUNNER_TEMP/adminport-baseline" ./cmd/adminport
)
cd /
sudo install -m 0755 "$RUNNER_TEMP/adminport-baseline" /usr/local/bin/adminport-baseline-test
sudo -u postgres "$PG_BIN/createdb" -O adminport_owner native_upgrade
sudo -u postgres "$PG_BIN/createdb" -O adminport_owner native_restore
owner() { sudo -u adminport_owner "$PG_BIN/psql" -X -At -v ON_ERROR_STOP=1 "$@"; }
dsn='postgres://adminport_owner@localhost/native_upgrade?host=/var/run/postgresql&sslmode=disable'
sudo -u adminport_owner env ADMINPORT_DATABASE_URL="$dsn" /usr/local/bin/adminport-baseline-test migrate
test "$(owner -d native_upgrade -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied')" = 4
owner -d native_upgrade <<'SQL'
INSERT INTO sites(name) VALUES ('Upgrade fixture');
INSERT INTO site_origins(site_id,origin)
SELECT id,'https://upgrade.example' FROM sites WHERE name='Upgrade fixture';
SQL
backup="$RUNNER_TEMP/native-upgrade.dump"
sudo -u adminport_owner "$PG_BIN/pg_dump" -Fc native_upgrade > "$backup"
sudo -u adminport_owner "$PG_BIN/pg_restore" -e -d native_restore < "$backup"
test "$(owner -d native_restore -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied')" = 4
test "$(owner -d native_restore -c 'SELECT origin FROM site_origins')" = https://upgrade.example
sudo -u adminport_owner env ADMINPORT_DATABASE_URL="$dsn" /usr/local/bin/adminport migrate
version=$(owner -d adminport -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied')
test "$(owner -d native_upgrade -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied')" = "$version"
test "$(owner -d native_upgrade -c 'SELECT tracking_mode FROM sites')" = disabled
test "$(owner -d native_upgrade -c 'SELECT origin FROM site_origins')" = https://upgrade.example
echo "Native upgrade from v0.1.0 and separate backup restoration passed."
