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
configured=$(sudo awk -F= '$1=="ADMINPORT_PUBLIC_COUNTER_SITE" {print $2}' /etc/adminport/service.env)
site=$(sudo -u adminport_owner psql -X -qAt -v ON_ERROR_STOP=1 -v primary="https://$primary" -v alias="https://$alias" -v configured="$configured" -d adminport <<'SQL'
BEGIN;
LOCK TABLE site_origins IN SHARE ROW EXCLUSIVE MODE;
SELECT count(DISTINCT site_id)=0 AS new_site, count(DISTINCT site_id)=1 AS single_site
FROM site_origins WHERE origin IN (:'primary', :'alias') \gset
\if :new_site
    SELECT :'configured'='' AS can_create \gset
    \if :can_create
        INSERT INTO sites(name) VALUES ('Portfolio') RETURNING id \gset
        INSERT INTO audit_logs(action,succeeded,target_id) VALUES ('site.create',true,:'id');
    \else
        \warn A public counter is already configured for a different site.
        SELECT 1/0;
    \endif
\elif :single_site
    SELECT id FROM sites
    WHERE id=(SELECT DISTINCT site_id FROM site_origins WHERE origin IN (:'primary', :'alias'))
      AND (:'configured'='' OR id::text=:'configured')
      AND tracking_mode IN ('disabled','consent')
      AND NOT EXISTS (SELECT 1 FROM site_origins o WHERE o.site_id=sites.id AND o.origin NOT IN (:'primary', :'alias'))
    FOR UPDATE \gset
\else
    \warn The portfolio origins belong to multiple sites.
    SELECT 1/0;
\endif
INSERT INTO site_origins(site_id,origin) VALUES (:'id',:'primary'),(:'id',:'alias')
ON CONFLICT (site_id,origin) DO NOTHING;
WITH changed AS (
    UPDATE sites SET tracking_mode='consent' WHERE id=:'id' AND tracking_mode='disabled' RETURNING id
)
INSERT INTO audit_logs(action,succeeded,target_id) SELECT 'site.update',true,id FROM changed;
COMMIT;
SELECT :'id';
SQL
)
[[ "$site" =~ ^[0-9a-f-]{36}$ ]]
if [[ -z "$configured" ]]; then
    printf '\nADMINPORT_PUBLIC_COUNTER_SITE=%s\n' "$site" | sudo tee -a /etc/adminport/service.env >/dev/null
fi
sudo systemctl restart adminport
curl -fsS --retry 5 --retry-connrefused http://127.0.0.1:8040/health
printf '\nPortfolio site ID %s\n' "$site"
