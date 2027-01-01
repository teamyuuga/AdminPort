package analytics

import (
	"context"
	"log/slog"
	"time"
)

// Retain removes expired records in limited batches and stops with the server.
func (c *Collector) Retain(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		work, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.purge(work)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("Analytics retention could not finish")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *Collector) purge(ctx context.Context) error {
	for _, statement := range []string{
		`WITH expired AS (
		  SELECT site_id,event_id FROM observation_receipts WHERE received_at < now()-interval '31 minutes'
		  ORDER BY received_at LIMIT 250 FOR UPDATE SKIP LOCKED
		) DELETE FROM observation_receipts r USING expired x WHERE (r.site_id,r.event_id)=(x.site_id,x.event_id)`,
		`WITH expired AS (
		  SELECT site_id,day,page_path,label,layout,kind,x,y FROM heatmap_daily WHERE day < now()::date-30
		  ORDER BY day LIMIT 250 FOR UPDATE SKIP LOCKED
		) DELETE FROM heatmap_daily h USING expired x WHERE (h.site_id,h.day,h.page_path,h.label,h.layout,h.kind,h.x,h.y)=
		  (x.site_id,x.day,x.page_path,x.label,x.layout,x.kind,x.x,x.y)`,
		`WITH expired AS (
		  SELECT site_id,day,metric FROM diagnostics_daily WHERE day < now()::date-30
		  ORDER BY day LIMIT 250 FOR UPDATE SKIP LOCKED
		) DELETE FROM diagnostics_daily d USING expired x WHERE (d.site_id,d.day,d.metric)=(x.site_id,x.day,x.metric)`,
		`WITH expired AS (
		    SELECT site_id,id FROM traffic_registrations WHERE expires_at <= now()
		    ORDER BY expires_at LIMIT 250 FOR UPDATE SKIP LOCKED
		  ) DELETE FROM traffic_registrations d USING expired x WHERE (d.site_id,d.id)=(x.site_id,x.id)`,
		`WITH expired AS (
		    SELECT e.site_id,e.event_id,a.traffic_class FROM events e JOIN sites s ON s.id=e.site_id
		    JOIN analytics_sessions a ON (e.site_id,e.session_id)=(a.site_id,a.id)
		    WHERE e.occurred_at < now()-make_interval(days=>s.event_days)
		    ORDER BY e.occurred_at LIMIT 250 FOR UPDATE OF e SKIP LOCKED
		  ), archived AS (
		    DELETE FROM events e USING expired x WHERE (e.site_id,e.event_id)=(x.site_id,x.event_id)
		    RETURNING e.site_id,(e.occurred_at AT TIME ZONE 'UTC')::date AS day,x.traffic_class,e.name
		  ) INSERT INTO archived_daily_counts(site_id,day,traffic_class,page_views,interactions)
		    SELECT site_id,day,traffic_class,count(*) FILTER(WHERE name='page_view'),count(*) FILTER(WHERE name='interaction')
		    FROM archived WHERE day >= (now() AT TIME ZONE 'UTC')::date-365 GROUP BY site_id,day,traffic_class
		    ON CONFLICT(site_id,day,traffic_class) DO UPDATE SET
		      page_views=archived_daily_counts.page_views+EXCLUDED.page_views,
		      interactions=archived_daily_counts.interactions+EXCLUDED.interactions`,
		`WITH expired AS (
		    SELECT v.site_id,v.id FROM visitors v JOIN sites s ON s.id=v.site_id
		    WHERE v.expires_at <= now() OR v.consented_at < now()-make_interval(days=>s.visitor_days)
		    ORDER BY v.expires_at LIMIT 250 FOR UPDATE OF v SKIP LOCKED
		  ) DELETE FROM visitors v USING expired x WHERE (v.site_id,v.id)=(x.site_id,x.id)`,
		`WITH expired AS (
		    SELECT a.site_id,a.id FROM analytics_sessions a JOIN sites s ON s.id=a.site_id
		    WHERE a.started_at < now()-make_interval(days=>s.session_days)
		    AND NOT EXISTS(SELECT 1 FROM events e WHERE (e.site_id,e.session_id)=(a.site_id,a.id))
		    ORDER BY a.started_at LIMIT 250 FOR UPDATE OF a SKIP LOCKED
		  ), archived AS (
		    DELETE FROM analytics_sessions a USING expired x WHERE (a.site_id,a.id)=(x.site_id,x.id)
		    RETURNING a.site_id,(a.started_at AT TIME ZONE 'UTC')::date AS day,a.traffic_class,a.visit_kind
		  ) INSERT INTO archived_daily_counts(site_id,day,traffic_class,sessions,returning_sessions,unidentified)
		    SELECT site_id,day,traffic_class,count(*),count(*) FILTER(WHERE visit_kind='returning'),
		      count(*) FILTER(WHERE visit_kind='unidentified')
		    FROM archived WHERE day >= (now() AT TIME ZONE 'UTC')::date-365 GROUP BY site_id,day,traffic_class
		    ON CONFLICT(site_id,day,traffic_class) DO UPDATE SET
		      sessions=archived_daily_counts.sessions+EXCLUDED.sessions,
		      returning_sessions=archived_daily_counts.returning_sessions+EXCLUDED.returning_sessions,
		      unidentified=archived_daily_counts.unidentified+EXCLUDED.unidentified`,
		`WITH expired AS (
		    SELECT site_id,day,traffic_class FROM archived_daily_counts
		    WHERE day < (now() AT TIME ZONE 'UTC')::date-365 ORDER BY day LIMIT 250 FOR UPDATE SKIP LOCKED
		  ) DELETE FROM archived_daily_counts a USING expired x
		  WHERE (a.site_id,a.day,a.traffic_class)=(x.site_id,x.day,x.traffic_class)`,
		`WITH expired AS (
		    SELECT site_id,token_digest FROM withdrawn_visitors WHERE expires_at <= now()
		    ORDER BY expires_at LIMIT 250 FOR UPDATE SKIP LOCKED
		  ) DELETE FROM withdrawn_visitors v USING expired x WHERE (v.site_id,v.token_digest)=(x.site_id,x.token_digest)`,
	} {
		if _, err := c.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
