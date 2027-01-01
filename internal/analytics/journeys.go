package analytics

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type journey struct {
	ID      string    `json:"id"`
	Start   time.Time `json:"started_at"`
	Kind    string    `json:"kind"`
	Traffic string    `json:"traffic"`
	Device  string    `json:"device"`
}

func (c *Collector) Reclassify(w http.ResponseWriter, r *http.Request) {
	site, session := r.URL.Query().Get("site"), r.URL.Query().Get("session")
	var input struct {
		Traffic string `json:"traffic"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	dec.DisallowUnknownFields()
	if !uuid.MatchString(site) || !uuid.MatchString(session) || dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch input.Traffic {
	case "external", "owner", "internal":
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// Historical matching is allowed only while a consented visitor link exists.
	var changed int
	err := c.db.QueryRowContext(r.Context(), `WITH linked AS (
	    SELECT v.id FROM analytics_sessions a JOIN visitors v ON (a.site_id,a.visitor_id)=(v.site_id,v.id)
	    WHERE a.site_id=$1 AND a.id=$2 AND v.expires_at>now() FOR SHARE OF v
	  ), changed AS (
	    UPDATE analytics_sessions SET traffic_class=$3
	    WHERE site_id=$1 AND visitor_id IN (SELECT id FROM linked)
	      AND traffic_class IN ('external','owner','internal') AND traffic_class<>$3
	    RETURNING id
	  ), audit AS (
	    INSERT INTO audit_logs(action,succeeded,target_id)
	    SELECT 'traffic.reclassify',true,$2 WHERE EXISTS(SELECT 1 FROM changed)
	  ) SELECT count(*) FROM changed`, site, session, input.Traffic).Scan(&changed)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{"changed": changed})
}

type journeyEvent struct {
	At    time.Time `json:"at"`
	Name  string    `json:"name"`
	Path  string    `json:"path"`
	Label string    `json:"label,omitempty"`
}

func (c *Collector) Journeys(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	site, id := query.Get("site"), query.Get("session")
	traffic := query.Get("traffic")
	if traffic == "" {
		traffic = "external"
	}
	switch traffic {
	case "external", "owner", "internal", "bot", "suspicious":
	default:
		http.Error(w, "invalid traffic filter", http.StatusBadRequest)
		return
	}
	if !uuid.MatchString(site) || (id != "" && !uuid.MatchString(id)) {
		http.Error(w, "invalid site or session", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	unavailable := func() { http.Error(w, "journeys unavailable", http.StatusServiceUnavailable) }
	if id == "" {
		rows, err := c.db.QueryContext(ctx, `SELECT id::text,started_at,visit_kind,traffic_class,coalesce(device_class,'Unknown')
		  FROM analytics_sessions WHERE site_id=$1 AND traffic_class=$2
		  ORDER BY started_at DESC,id DESC LIMIT 50`, site, traffic)
		if err != nil {
			unavailable()
			return
		}
		defer rows.Close()
		result := []journey{}
		for rows.Next() {
			var item journey
			if err := rows.Scan(&item.ID, &item.Start, &item.Kind, &item.Traffic, &item.Device); err != nil {
				unavailable()
				return
			}
			result = append(result, item)
		}
		if rows.Err() != nil {
			unavailable()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		unavailable()
		return
	}
	defer tx.Rollback()
	var visitor sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT v.id::text FROM analytics_sessions a
	  LEFT JOIN visitors v ON (a.site_id,a.visitor_id)=(v.site_id,v.id) AND v.expires_at>now()
	  WHERE a.site_id=$1 AND a.id=$2 AND a.traffic_class=$3`, site, id, traffic).Scan(&visitor)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		unavailable()
		return
	}
	events := []journeyEvent{}
	rows, err := tx.QueryContext(ctx, `SELECT occurred_at,name,page_path,coalesce(properties->>'label','')
	  FROM events WHERE site_id=$1 AND session_id=$2 ORDER BY occurred_at,event_id LIMIT 101`, site, id)
	if err != nil {
		unavailable()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item journeyEvent
		if err := rows.Scan(&item.At, &item.Name, &item.Path, &item.Label); err != nil {
			unavailable()
			return
		}
		events = append(events, item)
	}
	if rows.Err() != nil {
		unavailable()
		return
	}
	related := []journey{}
	if visitor.Valid {
		rows, err := tx.QueryContext(ctx, `SELECT id::text,started_at,visit_kind,traffic_class,coalesce(device_class,'Unknown')
		  FROM analytics_sessions WHERE site_id=$1 AND visitor_id=$2 AND id<>$3 AND traffic_class=$4
		  ORDER BY started_at DESC,id DESC LIMIT 10`, site, visitor.String, id, traffic)
		if err != nil {
			unavailable()
			return
		}
		defer rows.Close()
		for rows.Next() {
			var item journey
			if err := rows.Scan(&item.ID, &item.Start, &item.Kind, &item.Traffic, &item.Device); err != nil {
				unavailable()
				return
			}
			related = append(related, item)
		}
		if rows.Err() != nil {
			unavailable()
			return
		}
	}
	if tx.Commit() != nil {
		unavailable()
		return
	}
	more := len(events) > 100
	if more {
		events = events[:100]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"events": events, "related": related, "more": more})
}
