-- name: ReadSites :many
SELECT s.id::text AS site_key, s.name, s.tracking_mode, s.visitor_days, s.event_days, s.session_days,
    coalesce((SELECT string_agg(o.origin, ',' ORDER BY o.origin) FROM site_origins o WHERE o.site_id=s.id),'')::text AS origins
FROM sites s WHERE sqlc.arg(filter_id)::text='' OR s.id= NULLIF(sqlc.arg(filter_id)::text,'')::uuid
ORDER BY s.name,s.id;

-- name: CreateSite :one
INSERT INTO sites(name,visitor_days,event_days,session_days)
VALUES ($1,$2,$3,$4) RETURNING id::text AS site_key;

-- name: UpdateSite :execrows
UPDATE sites SET name=$1,tracking_mode=$2,visitor_days=$3,event_days=$4,session_days=$5,
    collection_started_at=CASE WHEN tracking_mode=$2 AND visitor_days=$3 AND session_days=$5 THEN collection_started_at ELSE NULL END
WHERE id=sqlc.arg(site_key)::text::uuid;

-- name: RemoveSite :execrows
DELETE FROM sites WHERE id=sqlc.arg(site_key)::text::uuid;

-- name: ClearOrigins :exec
DELETE FROM site_origins WHERE site_id=sqlc.arg(site_key)::text::uuid;

-- name: AddOrigin :exec
INSERT INTO site_origins(site_id,origin) VALUES(sqlc.arg(site_key)::text::uuid,sqlc.arg(origin));

-- name: AuditSite :exec
INSERT INTO audit_logs(action,succeeded,target_id) VALUES(sqlc.arg(action),true,sqlc.arg(site_key)::text::uuid);
