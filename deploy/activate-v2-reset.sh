#!/usr/bin/env bash
# Switch to the prepared database. Retire the old database only after the
# operator verifies the new installation and portfolio integration.
set -euo pipefail
umask 077
[[ -t 0 && $EUID -ne 0 ]] || { echo "Use an interactive operator SSH terminal."; exit 1; }
cd "$(dirname "$0")"
bundle=$PWD
host=${1:?Supply the AdminPort hostname}
origin=${2:?Supply the portfolio HTTPS origin}
site=${3:?Supply the staged site UUID}
actions=${4:?Supply the approved click labels}
[[ "$host" =~ ^[a-z0-9]+([.-][a-z0-9]+)+$ ]]
[[ "$origin" =~ ^https://[a-z0-9]+([.-][a-z0-9]+)+$ ]]
[[ "$site" =~ ^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$ ]]
[[ "$actions" =~ ^[a-z][a-z0-9-]{0,63}(,[a-z][a-z0-9-]{0,63}){0,63}$ ]]
sha256sum -c --strict SHA256SUMS
platform=$(cat platform.sha256)
[[ "$platform" =~ ^[0-9a-f]{64}$ ]]
version=9
sudo -v
cd /
sudo bash -s -- "$bundle" "$host" "$origin" "$site" "$actions" "$platform" "$version" <<'ROOT'
set -Eeuo pipefail
umask 077
bundle=$1
host=$2
origin=$3
site=$4
actions=$5
platform=$6
version=$7
conf=/etc/adminport/service.env
nginx_site=/etc/nginx/sites-enabled/adminport
bin=/usr/local/bin/adminport
updater=/usr/local/sbin/adminport-update.py

pg() { runuser -u postgres -- psql -X -qAt -v ON_ERROR_STOP=1 -d postgres "$@"; }
stage() { runuser -u adminport_owner -- psql -X -qAt -v ON_ERROR_STOP=1 -d adminport_v2_stage "$@"; }

[[ $(pg -c "SELECT count(*) FROM pg_database WHERE datname IN ('adminport','adminport_v2_stage')") = 2 ]]
[[ $(pg -c "SELECT count(*) FROM pg_database WHERE datname='adminport_v1_retired'") = 0 ]]
[[ $(stage -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied') = "$version" ]]
[[ $(stage -c 'SELECT count(*) FROM administrators WHERE totp_ciphertext IS NULL') = 1 ]]
[[ $(stage -c "SELECT count(*) FROM site_origins WHERE site_id='$site' AND origin='$origin'") = 1 ]]
[[ -f "$conf" && -f "$nginx_site" && -x "$bin" && -f "$updater" ]]
grep -q '^[[:space:]]*ADMINPORT_DATABASE_URL=.*\/adminport?' "$conf"
nginx -t
systemctl is-active --quiet adminport
systemctl is-active --quiet adminport-update.timer
backup=$(mktemp -d /var/backups/adminport-v2-XXXXXXXX)
cp -p "$conf" "$backup/service.env"
cp -Lp "$nginx_site" "$backup/nginx.conf"
cp -p "$bin" "$backup/adminport"
cp -p "$updater" "$backup/update.py"
swapped=0
rollback() {
    trap - ERR
    echo "V2 verification failed. Restoring the previous installation." >&2
    systemctl stop adminport || true
    if [[ $swapped = 1 ]]; then
        pg <<'SQL'
BEGIN;
ALTER DATABASE adminport RENAME TO adminport_v2_stage;
ALTER DATABASE adminport_v1_retired RENAME TO adminport;
COMMIT;
SQL
    fi
    install -m 0755 "$backup/adminport" "$bin.rollback"
    mv -Tf "$bin.rollback" "$bin"
    install -m 0600 "$backup/service.env" "$conf"
    install -m 0644 "$backup/nginx.conf" "$nginx_site"
    install -m 0644 "$backup/update.py" "$updater"
    nginx -t && systemctl reload nginx
    systemctl start adminport adminport-update.timer
    exit 1
}
trap rollback ERR
systemctl stop adminport-update.timer
# Do not interrupt an update that is already writing the executable.
if [[ $(systemctl show adminport-update.service -p ActiveState --value) =~ ^(active|activating|deactivating)$ ]]; then
    trap - ERR
    systemctl start adminport-update.timer
    echo "An update is in progress. Retry once it finishes." >&2
    exit 1
fi
systemctl stop adminport
pg <<'SQL'
BEGIN;
ALTER DATABASE adminport RENAME TO adminport_v1_retired;
ALTER DATABASE adminport_v2_stage RENAME TO adminport;
COMMIT;
SQL
swapped=1
awk '!/^(ADMINPORT_AGGREGATE_SITE|ADMINPORT_AGGREGATE_ACTIONS|ADMINPORT_PUBLIC_COUNTER_SITE)=/' "$backup/service.env" > "$backup/service.next"
printf '\nADMINPORT_AGGREGATE_SITE=%s\nADMINPORT_AGGREGATE_ACTIONS=%s\n' "$site" "$actions" >> "$backup/service.next"
install -m 0600 "$backup/service.next" "$conf"
sed "s/ADMINPORT_DOMAIN/$host/g" "$bundle/nginx.conf.in" > "$backup/nginx.next"
install -m 0644 "$backup/nginx.next" "$nginx_site"
nginx -t
install -m 0755 "$bundle/adminport-linux-amd64" "$bin.next"
mv -Tf "$bin.next" "$bin"
systemctl reload nginx
systemctl start adminport
[[ "$(curl -fsS --retry 5 --retry-connrefused --max-time 8 http://127.0.0.1:8040/health)" = '{"status":"ok"}' ]]
http=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' -X OPTIONS -H "Origin: $origin" "https://$host/api/v2/count?site=$site")
[[ "$http" = 204 ]]
sed -E "s/^PLATFORM = \"[a-f0-9]{64}\"$/PLATFORM = \"$platform\"/" "$bundle/update.py" > "$backup/update.next.py"
grep -F "$platform" "$backup/update.next.py" >/dev/null
install -m 0644 "$backup/update.next.py" "$updater"
systemctl start adminport-update.timer
trap - ERR
echo "V2 responds on HTTPS. Rollback files: $backup"
echo "The old database is isolated as adminport_v1_retired until the portfolio is verified."
ROOT
