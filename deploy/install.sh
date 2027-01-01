#!/usr/bin/env bash
# First install only. Run as a sudo-capable operator on Ubuntu 24.04.
set -euo pipefail
umask 077
fail() { echo "$*" >&2; exit 1; }
[[ $EUID -ne 0 && -t 0 ]] || fail "Use a non-root SSH terminal with sudo."
[[ $(uname -m) == x86_64 ]] || fail "Requires Linux amd64."
origin=${1:-}
[[ $origin =~ ^https://[a-z0-9]+([.-][a-z0-9]+)+$ ]] || fail "Supply the lower-case HTTPS origin without a path."
cd "$(dirname "$0")"
sha256sum --check --strict SHA256SUMS
[[ -f adminport-linux-amd64 && -f adminport.service && -f runtime.sql ]] || fail "Incomplete install bundle."
for path in /usr/local/bin/adminport /etc/adminport /etc/systemd/system/adminport.service; do
    [[ ! -e $path && ! -L $path ]] || fail "Already present: $path"
done
[[ -z $(ss -H -ltn 'sport = :8040') ]] || fail "Port 8040 is occupied."
for user in adminport adminport_owner; do
    if getent passwd "$user" >/dev/null || getent group "$user" >/dev/null; then
        fail "Existing user or group: $user"
    fi
done
sudo -v
bundle=$PWD
cd /
pg() { sudo -u postgres psql -X -v ON_ERROR_STOP=1 -d postgres -At "$@"; }
[[ $(pg -c "SHOW server_version_num") -ge 160000 ]] || fail "Requires PostgreSQL 16+."
existing=$(pg -c "SELECT 1 FROM pg_roles WHERE rolname IN ('adminport','adminport_owner')
                  UNION SELECT 1 FROM pg_database WHERE datname='adminport'")
[[ -z $existing ]] || fail "Database or roles already exist."
sudo install -o root -g root -m 0755 "$bundle/adminport-linux-amd64" /usr/local/bin/adminport
sudo install -o root -g root -m 0644 "$bundle/adminport.service" /etc/systemd/system/adminport.service
sudo systemd-analyze verify /etc/systemd/system/adminport.service
for user in adminport adminport_owner; do
    sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin "$user"
done
pg <<'SQL'
CREATE ROLE adminport_owner LOGIN;
CREATE ROLE adminport LOGIN;
CREATE DATABASE adminport OWNER adminport_owner;
SQL
dsn='postgres://adminport@localhost/adminport?host=/var/run/postgresql&sslmode=disable'
owner() { sudo -u adminport_owner env ADMINPORT_DATABASE_URL="${dsn/adminport@/adminport_owner@}" /usr/local/bin/adminport "$@"; }
owner migrate
sudo -u adminport_owner psql -X -1 -v ON_ERROR_STOP=1 -d adminport < "$bundle/runtime.sql"
sudo install -d -o root -g adminport -m 0710 /etc/adminport
sudo python3 -c 'import os,secrets
with os.fdopen(os.open("/etc/adminport/mfa.key",os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600),"wb") as f:
    f.write(secrets.token_bytes(32))'
sudo chmod 0400 /etc/adminport/mfa.key
sudo chown adminport:adminport /etc/adminport/mfa.key
sudo install -m 0600 /dev/null /etc/adminport/service.env
printf 'ADMINPORT_DATABASE_URL=%s\nADMINPORT_ORIGIN=%s\nADMINPORT_LISTEN=127.0.0.1:8040\n' "$dsn" "$origin" |
    sudo tee /etc/adminport/service.env >/dev/null
owner init
sudo systemctl daemon-reload
sudo systemctl enable --now adminport.service
curl --retry 5 --retry-connrefused --fail --silent --show-error http://127.0.0.1:8040/health
sudo systemctl --no-pager show adminport -p ActiveState -p MemoryCurrent
echo "Loopback service ready. Back up /etc/adminport/mfa.key separately. HTTPS routing is still required."
