#!/usr/bin/env bash
# Enable only the new virtual host behind a TLS-terminating reverse proxy.
set -euo pipefail
cd "$(dirname "$0")"
host=${1:?Supply the public hostname}
[[ $host =~ ^[a-z0-9]+([.-][a-z0-9]+)+$ ]] || exit 2
site=/etc/nginx/sites-enabled/adminport
[[ ! -e $site && ! -L $site ]] || { echo "Existing route left untouched."; exit 1; }
curl -fsS http://127.0.0.1:8040/health
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
sed "s/ADMINPORT_DOMAIN/$host/g" nginx.conf.in > "$tmp"
sudo -v
sudo nginx -t
sudo install -m 0644 "$tmp" "$site"
rollback() {
    echo "Validation failed. Removing only the newly installed route." >&2
    sudo rm -f "$site"
    sudo nginx -t && sudo systemctl reload nginx
}
trap rollback ERR
sudo nginx -t
sudo systemctl reload nginx
sleep 1
curl -fsS --max-time 10 "https://$host/health" | grep -F '"status":"ok"'
test "$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "https://$host/dashboard")" = 303
test "$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "https://$host/api/v1/admin")" = 401
trap - ERR
echo "HTTPS route and private access checks passed."
