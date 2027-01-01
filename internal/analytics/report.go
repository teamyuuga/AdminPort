package analytics

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/teamyuuga/AdminPort/internal/database/generated"
)

type totals struct {
	Sessions     int `json:"sessions"`
	Recognized   int `json:"recognized"`
	Returning    int `json:"returning"`
	Unidentified int `json:"unidentified"`
	PageViews    int `json:"page_views"`
	Interactions int `json:"interactions"`
}

type breakdown struct {
	Dimension string `json:"dimension"`
	Label     string `json:"label"`
	Count     int    `json:"count"`
}

type report struct {
	Totals     totals      `json:"totals"`
	Breakdowns []breakdown `json:"breakdowns"`
	Archived   bool        `json:"includes_archived_counts"`
}

// Report is called only after validating the administrator session.
func (c *Collector) Report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	site := q.Get("site")
	from, fromErr := time.Parse(time.DateOnly, q.Get("from"))
	until, untilErr := time.Parse(time.DateOnly, q.Get("until"))
	if !uuid.MatchString(site) || fromErr != nil || untilErr != nil ||
		!until.After(from) || until.Sub(from) > 90*24*time.Hour {
		http.Error(w, "invalid site or date range", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sites WHERE id=$1)", site).Scan(&exists); err != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	if !exists {
		http.NotFound(w, r)
		return
	}
	data := report{Breakdowns: []breakdown{}}
	t := &data.Totals
	err = tx.QueryRowContext(ctx, `SELECT count(*), count(DISTINCT visitor_id),
	     count(*) FILTER (WHERE visit_kind='returning'),
	     count(*) FILTER (WHERE visit_kind='unidentified')
	   FROM analytics_sessions
	   WHERE site_id=$1 AND started_at >= $2 AND started_at < $3 AND traffic_class='external'`,
		site, from, until).Scan(&t.Sessions, &t.Recognized, &t.Returning, &t.Unidentified)
	if err != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE e.name='page_view'),
	     count(*) FILTER (WHERE e.name='interaction')
	   FROM events e JOIN analytics_sessions a ON (e.site_id,e.session_id)=(a.site_id,a.id)
	   WHERE e.site_id=$1 AND e.occurred_at >= $2 AND e.occurred_at < $3 AND a.traffic_class='external'`,
		site, from, until).Scan(&t.PageViews, &t.Interactions)
	if err != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	var archived totals
	err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(sessions),0),coalesce(sum(returning_sessions),0),coalesce(sum(unidentified),0),
	    coalesce(sum(page_views),0),coalesce(sum(interactions),0),count(*)>0
	  FROM archived_daily_counts WHERE site_id=$1 AND day >= $2::text::date AND day < $3::text::date AND traffic_class='external'`,
		site, q.Get("from"), q.Get("until")).Scan(&archived.Sessions, &archived.Returning, &archived.Unidentified, &archived.PageViews, &archived.Interactions, &data.Archived)
	if err != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	t.Sessions += archived.Sessions
	t.Returning += archived.Returning
	t.Unidentified += archived.Unidentified
	t.PageViews += archived.PageViews
	t.Interactions += archived.Interactions
	rows, err := tx.QueryContext(ctx, `WITH dimensions AS (
	    SELECT dimension,label,count(*) AS n
	    FROM analytics_sessions a CROSS JOIN LATERAL (VALUES
	      ('referrer',coalesce(a.referrer_host,'Direct or unknown')),
	      ('campaign',coalesce(a.campaign,'Unknown')),
	      ('country',coalesce(a.country_code,'Unknown')),
	      ('device',coalesce(a.device_class,'Unknown')),
	      ('browser',coalesce(a.browser,'Unknown'))
	    ) d(dimension,label)
	    WHERE a.site_id=$1 AND a.started_at >= $2 AND a.started_at < $3 AND a.traffic_class='external'
	    GROUP BY dimension,label
	    UNION ALL
	    SELECT 'interaction',e.properties->>'label',count(*)
	    FROM events e JOIN analytics_sessions a ON (e.site_id,e.session_id)=(a.site_id,a.id)
	    WHERE e.site_id=$1 AND e.occurred_at >= $2 AND e.occurred_at < $3
	      AND a.traffic_class='external' AND e.name='interaction' AND e.properties->>'label' IS NOT NULL
	    GROUP BY e.properties->>'label'
	  ), ranked AS (
	    SELECT *, row_number() OVER (PARTITION BY dimension ORDER BY n DESC,label) AS position
	    FROM dimensions
	  )
	  SELECT dimension,label,n FROM ranked WHERE position <= 20 ORDER BY dimension,position`, site, from, until)
	if err != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var row breakdown
		if err := rows.Scan(&row.Dimension, &row.Label, &row.Count); err != nil {
			http.Error(w, "report unavailable", http.StatusServiceUnavailable)
			return
		}
		data.Breakdowns = append(data.Breakdowns, row)
	}
	if rows.Err() != nil || tx.Commit() != nil {
		http.Error(w, "report unavailable", http.StatusServiceUnavailable)
		return
	}
	if q.Get("format") == "csv" {
		if err := queries.New(c.db).AuditSite(ctx, queries.AuditSiteParams{Action: "report.export", SiteKey: site}); err != nil {
			http.Error(w, "export unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=adminport-report.csv")
		out := csv.NewWriter(w)
		_ = out.Write([]string{"dimension", "label", "count"})
		for _, row := range []breakdown{
			{"total", "sessions", t.Sessions}, {"total", "recognized browsers", t.Recognized},
			{"total", "returning sessions", t.Returning}, {"total", "unidentified sessions", t.Unidentified},
			{"total", "page views", t.PageViews}, {"total", "interactions", t.Interactions},
		} {
			_ = out.Write([]string{row.Dimension, row.Label, strconv.Itoa(row.Count)})
		}
		for _, row := range data.Breakdowns {
			label := row.Label
			if strings.HasPrefix(label, "=") || strings.HasPrefix(label, "+") ||
				strings.HasPrefix(label, "-") || strings.HasPrefix(label, "@") {
				label = "'" + label
			}
			_ = out.Write([]string{row.Dimension, label, strconv.Itoa(row.Count)})
		}
		out.Flush()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}
