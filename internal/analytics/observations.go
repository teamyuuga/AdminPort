package analytics

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

func (e event) validObservation() bool {
	if e.Name == "heatmap" {
		if !label.MatchString(e.Zone) || (e.Layout != "compact" && e.Layout != "wide") || e.X < 0 || e.X > 11 || e.Y < 0 || e.Y > 11 {
			return false
		}
		switch e.Label {
		case "click", "dead-click", "repeat-click":
			return e.Value == 0
		case "scroll", "attention":
			return e.Value == 0 && e.X == 0
		default:
			return false
		}
	}
	if e.Layout != "" || e.Zone != "" || e.X != 0 || e.Y != 0 {
		return false
	}
	switch e.Label {
	case "navigation", "largest-paint":
		return e.Value > 0 && e.Value <= 60000 && e.Value%50 == 0
	case "script-error", "rejection":
		return e.Value == 0
	default:
		return false
	}
}

func storeObservation(ctx context.Context, tx *sql.Tx, site string, e event) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO observation_receipts(site_id,event_id)
	  SELECT $1,$2 WHERE NOT EXISTS (SELECT 1 FROM events WHERE site_id=$1 AND event_id=$2)
	  ON CONFLICT DO NOTHING`, site, e.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	day := e.At.UTC().Format(time.DateOnly)
	if e.Name == "heatmap" {
		_, err = tx.ExecContext(ctx, `INSERT INTO heatmap_daily(site_id,day,page_path,label,layout,kind,x,y,samples)
		  VALUES($1,$2::text::date,$3,$4,$5,$6,$7,$8,1)
		  ON CONFLICT(site_id,day,page_path,label,layout,kind,x,y)
		  DO UPDATE SET samples=heatmap_daily.samples+1`, site, day, e.Path, e.Zone, e.Layout, e.Label, e.X, e.Y)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO diagnostics_daily(site_id,day,metric,samples,total)
		  VALUES($1,$2::text::date,$3,1,$4)
		  ON CONFLICT(site_id,day,metric) DO UPDATE SET samples=diagnostics_daily.samples+1,total=diagnostics_daily.total+EXCLUDED.total`,
			site, day, e.Label, e.Value)
	}
	return err
}

type heatCell struct {
	X     int `json:"x"`
	Y     int `json:"y"`
	Count int `json:"count"`
}

type metricPoint struct {
	Metric  string `json:"metric"`
	Samples int64  `json:"samples"`
	Mean    int64  `json:"mean"`
}

func (c *Collector) Observations(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	site, path, zone, layout, kind := query.Get("site"), query.Get("path"), query.Get("zone"), query.Get("layout"), query.Get("kind")
	from, fromErr := time.Parse(time.DateOnly, query.Get("from"))
	until, untilErr := time.Parse(time.DateOnly, query.Get("until"))
	if !uuid.MatchString(site) || !page.MatchString(path) || (layout != "wide" && layout != "compact") ||
		fromErr != nil || untilErr != nil || !until.After(from) || until.Sub(from) > 90*24*time.Hour ||
		!(event{Name: "heatmap", Label: kind, Layout: layout, Zone: zone}).validObservation() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	unavailable := func() { w.WriteHeader(http.StatusServiceUnavailable) }
	cells := []heatCell{}
	rows, err := c.db.QueryContext(ctx, `SELECT x,y,sum(samples)::bigint FROM heatmap_daily
	  WHERE site_id=$1 AND day >= $2::text::date AND day < $3::text::date AND page_path=$4 AND label=$5 AND layout=$6 AND kind=$7
	  GROUP BY x,y HAVING sum(samples)>=5 ORDER BY y,x`, site, query.Get("from"), query.Get("until"), path, zone, layout, kind)
	if err != nil {
		unavailable()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var cell heatCell
		if rows.Scan(&cell.X, &cell.Y, &cell.Count) != nil {
			unavailable()
			return
		}
		cells = append(cells, cell)
	}
	if rows.Err() != nil {
		unavailable()
		return
	}
	points := []metricPoint{}
	metrics, err := c.db.QueryContext(ctx, `SELECT metric,sum(samples)::bigint, (sum(total)/sum(samples))::bigint
	  FROM diagnostics_daily WHERE site_id=$1 AND day >= $2::text::date AND day < $3::text::date GROUP BY metric ORDER BY metric`,
		site, query.Get("from"), query.Get("until"))
	if err != nil {
		unavailable()
		return
	}
	defer metrics.Close()
	for metrics.Next() {
		var point metricPoint
		if metrics.Scan(&point.Metric, &point.Samples, &point.Mean) != nil {
			unavailable()
			return
		}
		points = append(points, point)
	}
	if metrics.Err() != nil {
		unavailable()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"cells": cells, "metrics": points})
}
