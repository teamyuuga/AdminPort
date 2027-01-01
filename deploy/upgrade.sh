#!/usr/bin/env bash
# Upgrade an existing native installation using a verified release bundle.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
bundle=$PWD
[[ -t 0 && $EUID -ne 0 ]] || { echo "Use a non-root SSH terminal with sudo."; exit 1; }
sha256sum -c --strict SHA256SUMS
platform=$(cat platform.sha256)
[[ "$platform" =~ ^[0-9a-f]{64}$ ]]
[[ -f update.py && -f nginx.conf.in ]]
[[ -x /usr/local/bin/adminport && -f /etc/nginx/sites-enabled/adminport ]]
curl -fsS 'http://127.0.0.1:8040/health'
host=${1:?Supply the public hostname}
target=${2:?Supply the expected migration version}
[[ "$target" =~ ^[1-9][0-9]{0,3}$ ]]
[[ "$host" =~ ^[a-z0-9]+([.-][a-z0-9]+)+$ ]]
sed "s/ADMINPORT_DOMAIN/$host/g" nginx.conf.in > proxy.conf
sudo -v
cd /
sudo bash -s -- "$bundle" "$platform" "$host" "$target" <<'ROOT'
set -euo pipefail
umask 077
bundle=$1
platform=$2
host=$3
target=$4
bin=/usr/local/bin/adminport
updater=/usr/local/sbin/adminport-update.py
site=/etc/nginx/sites-enabled/adminport
pg() { runuser -u adminport_owner -- psql -X -At -v ON_ERROR_STOP=1 -d adminport "$@"; }

version=$(pg -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied')
[[ "$version" =~ ^[0-9]+$ && "$version" -ge 4 && "$version" -le "$target" ]] || { echo "Unexpected migration history."; exit 1; }
backup=$(mktemp -d /var/backups/adminport-upgrade-XXXXXXXX)
systemctl stop adminport-update.timer
# If the timer fired already, stop here and allow that update to finish.
case "$(systemctl show -p ActiveState --value adminport-update.service)" in
    inactive|failed) ;;
    *) echo "Wait for the active update before retrying."; exit 1 ;;
esac
runuser -u adminport_owner -- pg_dump -Fc adminport > "$backup/adminport.dump"
pg_restore -l "$backup/adminport.dump" >/dev/null
cp -p "$bin" "$backup/adminport"
cp -p "$updater" "$backup/update.py"
cp -Lp "$site" "$backup/nginx.conf"
echo "Verified database backup at $backup/adminport.dump"

rollback() {
    echo "Activation failed. Restoring the executable, updater and Nginx config." >&2
    install -m 0755 "$backup/adminport" "$bin.rollback"
    mv -Tf "$bin.rollback" "$bin"
    install -m 0644 "$backup/update.py" "$updater"
    install -m 0644 "$backup/nginx.conf" "$site"
    nginx -t && systemctl reload nginx
    systemctl restart adminport
    echo "The updater timer remains stopped. Database changes are additive."
}
trap rollback ERR
install -m 0755 "$bundle/adminport-linux-amd64" "$bin.next"
runuser -u adminport_owner -- env ADMINPORT_DATABASE_URL='postgres://adminport_owner@localhost/adminport?host=/var/run/postgresql&sslmode=disable' "$bin.next" migrate
runuser -u adminport_owner -- psql -X -1 -v ON_ERROR_STOP=1 -d adminport < "$bundle/runtime.sql"
[[ $(pg -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied') = "$target" ]]
install -m 0644 "$bundle/proxy.conf" "$site"
nginx -t
systemctl reload nginx
mv -Tf "$bin.next" "$bin"
systemctl restart adminport
curl -fsS --retry 5 --retry-connrefused "https://$host/health"
curl -fsS "https://$host/tracker/v1/tracker.js" >/dev/null
sed -E "s/^PLATFORM = \"[0-9a-f]{64}\"$/PLATFORM = \"$platform\"/" "$bundle/update.py" > "$backup/update.next.py"
grep -F "$platform" "$backup/update.next.py" >/dev/null
install -m 0644 "$backup/update.next.py" "$updater"
systemctl start adminport-update.timer
trap - ERR
echo "Collection server ready. Site tracking remains controlled by site policy."
ROOT
