-- Synthetic data. Run only through the temporary-cluster test.
DO $checks$
DECLARE
    a uuid := gen_random_uuid();
    b uuid := gen_random_uuid();
    v uuid := gen_random_uuid();
    s uuid := gen_random_uuid();
    e uuid := gen_random_uuid();
    digest bytea := decode(repeat('42', 32), 'hex');
BEGIN
    INSERT INTO administrators (email, password_hash) VALUES ('admin@example.invalid','fixture');
    BEGIN
        INSERT INTO administrators (id, email, password_hash) VALUES (2,'second@example.invalid','fixture');
        RAISE EXCEPTION 'second administrator accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    INSERT INTO sites (id, name, tracking_mode) VALUES (a,'A','consent'),(b,'B','session');
    INSERT INTO visitors (site_id, id, token_digest, consented_at, expires_at)
        VALUES (a, v, digest, now() - interval '2 days', now() + interval '178 days');
    INSERT INTO analytics_sessions (site_id, id, visitor_id, visit_kind, started_at, last_active_at)
        VALUES (a, gen_random_uuid(), NULL, 'unidentified', now()-interval '3 days', now()-interval '3 days'),
               (a, gen_random_uuid(), v, 'first', now()-interval '2 days', now()-interval '2 days'),
               (a, s, v, 'returning', now(), now());
    INSERT INTO analytics_sessions (site_id, traffic_class) VALUES (a, 'owner'), (a, 'internal');
    IF NOT (SELECT count(*) = 3 AND count(DISTINCT visitor_id) = 1
              AND count(*) FILTER (WHERE visit_kind = 'returning') = 1
              AND count(*) FILTER (WHERE visitor_id IS NULL) = 1
            FROM analytics_sessions WHERE site_id = a AND traffic_class = 'external') THEN
        RAISE EXCEPTION 'three-visit report failed';
    END IF;
    BEGIN
        INSERT INTO analytics_sessions (site_id, visitor_id, visit_kind) VALUES (b,v,'first');
        RAISE EXCEPTION 'cross-site visitor accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO events (site_id,event_id,session_id,occurred_at,name,page_path)
            VALUES (b,e,s,now(),'page_view','/');
        RAISE EXCEPTION 'cross-site session accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    INSERT INTO events (site_id,event_id,session_id,occurred_at,name,page_path)
        VALUES (a,e,s,now(),'page_view','/'), (a,e,s,now(),'page_view','/'),
               (a,gen_random_uuid(),s,now(),'project-open','/')
        ON CONFLICT (site_id,event_id) DO NOTHING;
    IF (SELECT count(*) FROM page_views WHERE site_id=a) <> 1
       OR (SELECT count(*) FROM events WHERE site_id=a) <> 2 THEN
        RAISE EXCEPTION 'page view or retry counted incorrectly';
    END IF;
    BEGIN
        INSERT INTO events (site_id,event_id,session_id,occurred_at,name,page_path)
            VALUES (a,gen_random_uuid(),s,now(),'page_view','/?token=example');
        RAISE EXCEPTION 'query string accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    DELETE FROM visitors WHERE site_id=a AND id=v;
    IF EXISTS (SELECT FROM analytics_sessions WHERE site_id=a AND visitor_id IS NOT NULL)
       OR (SELECT count(*) FROM analytics_sessions WHERE site_id=a) <> 5
       OR (SELECT count(*) FROM events WHERE site_id=a) <> 2 THEN
        RAISE EXCEPTION 'unlinking changed retained counts';
    END IF;
    DELETE FROM sites WHERE id=a;
    IF EXISTS (SELECT FROM events WHERE site_id=a) OR NOT EXISTS (SELECT FROM sites WHERE id=b) THEN
        RAISE EXCEPTION 'site deletion crossed boundaries or left events';
    END IF;
END $checks$;
