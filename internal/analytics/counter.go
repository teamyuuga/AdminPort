package analytics

import (
	"encoding/json"
	"net/http"
	"time"
)

// Counter exposes one aggregate for the site explicitly configured by the operator.
func (c *Collector) Counter(w http.ResponseWriter, r *http.Request, site string) {
	c.counter(w, r, site, false)
}

func (c *Collector) RecognizedBrowsers(w http.ResponseWriter, r *http.Request, site string) {
	c.counter(w, r, site, true)
}

func (c *Collector) counter(w http.ResponseWriter, r *http.Request, site string, completeness bool) {
	w.Header().Set("Vary", "Origin")
	origin := r.Header.Get("Origin")
	if origin == "" || len(origin) > 320 || len(r.Header.Values("Origin")) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var allowed, coverage bool
	err := c.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1
	  FROM sites s JOIN site_origins o ON o.site_id=s.id
	  WHERE s.id=$1 AND o.origin=$2 AND s.tracking_mode IN ('consent','external')),
	  EXISTS (SELECT 1 FROM sites WHERE id=$1 AND visitor_days>=30 AND session_days>=30
	    AND collection_started_at<=now()-interval '30 days')`, site, origin).Scan(&allowed, &coverage)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	now := time.Now().UTC()
	var count int
	err = c.db.QueryRowContext(r.Context(), `SELECT count(DISTINCT a.visitor_id)
	  FROM analytics_sessions a JOIN visitors v ON (a.site_id,a.visitor_id)=(v.site_id,v.id)
	  WHERE a.site_id=$1 AND a.traffic_class='external' AND a.started_at >= $2
	    AND v.expires_at > $3 AND a.closed_at IS NULL`, site, now.AddDate(0, 0, -30), now).Scan(&count)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=60")
	if completeness {
		data := map[string]any{"site_id": site, "window_days": 30, "traffic_class": "external", "complete": coverage && count >= 5}
		if data["complete"] == true {
			data["count"] = count
		}
		_ = json.NewEncoder(w).Encode(data)
		return
	}
	if !coverage || count < 5 {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]int{"recognized_browsers": count, "window_days": 30})
}

func ValidSiteID(site string) bool { return uuid.MatchString(site) }
