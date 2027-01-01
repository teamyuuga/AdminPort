#!/usr/bin/env bash
# Create the first portfolio site for installations with the optional counter.
set -euo pipefail
umask 077
[[ -t 0 && $EUID -ne 0 ]] || { echo "Use a non-root SSH terminal with sudo."; exit 1; }
primary=${1:?Supply the website hostname}
alias=${2:?Supply the website alias hostname}
[[ "$primary" =~ ^[a-z0-9]+([.-][a-z0-9]+)+$ && "$alias" =~ ^[a-z0-9]+([.-][a-z0-9]+)+$ && "$primary" != "$alias" ]]
cd /
sudo -v
if sudo grep -q '^ADMINPORT_PUBLIC_COUNTER_SITE=' /etc/adminport/service.env; then
    echo "A counter site is already configured."
    exit 1
fi
site=$(sudo -u adminport_owner psql -X -qAt -v ON_ERROR_STOP=1 -v primary="https://$primary" -v alias="https://$alias" -d adminport <<'SQL'
BEGIN;
LOCK TABLE site_origins IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO sites(name)
SELECT 'Portfolio'
WHERE NOT EXISTS (SELECT 1 FROM site_origins WHERE origin IN (:'primary', :'alias'))
RETURNING id \gset
INSERT INTO site_origins(site_id,origin) VALUES (:'id',:'primary'),(:'id',:'alias');
INSERT INTO audit_logs(action,succeeded,target_id) VALUES ('site.create',true,:'id');
UPDATE sites SET tracking_mode='consent' WHERE id=:'id';
INSERT INTO audit_logs(action,succeeded,target_id) VALUES ('site.update',true,:'id');
COMMIT;
SELECT :'id';
SQL
)
[[ "$site" =~ ^[0-9a-f-]{36}$ ]]
printf 'ADMINPORT_PUBLIC_COUNTER_SITE=%s\n' "$site" | sudo tee -a /etc/adminport/service.env >/dev/null
sudo systemctl restart adminport
curl -fsS --retry 5 --retry-connrefused http://127.0.0.1:8040/health
printf '\nPortfolio site ID %s\n' "$site"
