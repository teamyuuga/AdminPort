#!/usr/bin/env bash
# Prepare a fresh v2 database without touching the running installation.
set -euo pipefail
umask 077
[[ -t 0 && $EUID -ne 0 ]] || { echo "Use an interactive operator SSH terminal."; exit 1; }
cd "$(dirname "$0")"
bundle=$PWD
sha256sum -c --strict SHA256SUMS
candidate=/usr/local/bin/adminport-v2-candidate
database=adminport_v2_stage
dsn='postgres://adminport_owner@localhost/adminport_v2_stage?host=/var/run/postgresql&sslmode=disable'
primary=${1:?Supply the portfolio HTTPS origin}
alternate=${2:?Supply the second portfolio HTTPS origin}
[[ "$primary" =~ ^https://[a-z0-9]+([.-][a-z0-9]+)+$ ]]
[[ "$alternate" =~ ^https://[a-z0-9]+([.-][a-z0-9]+)+$ && "$primary" != "$alternate" ]]
sudo -v
cd /
pg() { sudo -u adminport_owner psql -X -qAt -v ON_ERROR_STOP=1 -d "$database" "$@"; }
exists=$(sudo -u postgres psql -X -qAt --dbname=postgres -c "SELECT 1 FROM pg_database WHERE datname='adminport_v2_stage'")
if [[ -z "$exists" ]]; then
    sudo -u postgres createdb --owner=adminport_owner "$database"
fi
sudo install -m 0755 "$bundle/adminport-linux-amd64" "$candidate"
sudo -u adminport_owner env ADMINPORT_DATABASE_URL="$dsn" "$candidate" migrate
# Only the database-level grants name a database. The table grants execute
# inside the already selected staging database.
sed -E 's/ON DATABASE adminport /ON DATABASE adminport_v2_stage /g' "$bundle/runtime.sql" | pg -1 -f -
if [[ $(pg -c 'SELECT count(*) FROM administrators') == 0 ]]; then
    sudo -u adminport_owner env ADMINPORT_DATABASE_URL="$dsn" "$candidate" init
fi
[[ $(pg -c 'SELECT count(*) FROM administrators WHERE totp_ciphertext IS NULL') == 1 ]]
site=$(pg -v primary="$primary" -v alternate="$alternate" <<'SQL'
BEGIN;
LOCK TABLE sites IN SHARE ROW EXCLUSIVE MODE;
SELECT EXISTS (SELECT 1 FROM sites) AS already_provisioned \gset
\if :already_provisioned
    SELECT id FROM sites s WHERE s.name='Portfolio'
      AND (SELECT count(*) FROM site_origins o WHERE o.site_id=s.id)=2
      AND EXISTS (SELECT 1 FROM site_origins o WHERE o.site_id=s.id AND o.origin=:'primary')
      AND EXISTS (SELECT 1 FROM site_origins o WHERE o.site_id=s.id AND o.origin=:'alternate')
    \gset
\else
    INSERT INTO sites(name) VALUES ('Portfolio') RETURNING id \gset
    INSERT INTO site_origins(site_id,origin) VALUES (:'id',:'primary'),(:'id',:'alternate');
    INSERT INTO audit_logs(action,succeeded,target_id) VALUES ('site.create',true,:'id');
\endif
COMMIT;
SELECT :'id';
SQL
)
[[ "$site" =~ ^[0-9a-f-]{36}$ ]]
printf 'Portfolio v2 site ID %s\n' "$site"
echo "Fresh administrator and portfolio site are ready. The live database and service are untouched."
