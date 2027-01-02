package aggregate

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type campaignInput struct {
	Label  string `json:"label"`
	Source string `json:"source"`
	Medium string `json:"medium"`
}

func (c campaignInput) valid() bool {
	return c.Label != "" && utf8.RuneCountInString(c.Label) <= 100 &&
		!strings.ContainsAny(c.Label, "\r\n\x00") &&
		len(c.Source) <= 32 && len(c.Medium) <= 32 && slug.MatchString(c.Source) && slug.MatchString(c.Medium)
}

func (s *Store) CreateCampaign(w http.ResponseWriter, r *http.Request) {
	var c campaignInput
	if !decode(w, r, &c) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	c.Label = strings.TrimSpace(c.Label)
	if !c.valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var raw [12]byte
	rand.Read(raw[:])
	code := hex.EncodeToString(raw[:])
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var selected string
	if err = tx.QueryRowContext(ctx, "SELECT id::text FROM sites WHERE id=$1 FOR UPDATE", s.site).Scan(&selected); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	err = tx.QueryRowContext(ctx, `WITH made AS (
	  INSERT INTO aggregate_campaigns(site_id,code,label,source,medium)
	  SELECT $1::uuid,$2,$3,$4,$5
	  WHERE (SELECT count(*) FROM aggregate_campaigns WHERE site_id=$1) < 200
	  RETURNING site_id,code
	), audited AS (
	  INSERT INTO audit_logs(action,succeeded,target_id) SELECT 'campaign.create',true,site_id FROM made
	) SELECT code FROM made`, selected, code, c.Label, c.Source, c.Medium).Scan(&code)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		w.WriteHeader(http.StatusConflict)
	case err != nil || tx.Commit() != nil:
		w.WriteHeader(http.StatusServiceUnavailable)
	default:
		respond(w, http.StatusCreated, map[string]string{"code": code})
	}
}

type namedCount struct {
	Label string `json:"label"`
	Total int64  `json:"total"`
}

type hourCount struct {
	Hour  time.Time `json:"hour"`
	Total int64     `json:"total"`
}

type campaignRow struct {
	Code   string     `json:"code"`
	Label  string     `json:"label"`
	Source string     `json:"source"`
	Medium string     `json:"medium"`
	Total  int64      `json:"total"`
	First  *time.Time `json:"first"`
	Last   *time.Time `json:"last"`
}

func (s *Store) Report(w http.ResponseWriter, r *http.Request) {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || days < 1 || days > 90 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	from := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	reject := func() { w.WriteHeader(http.StatusServiceUnavailable) }

	var origin string
	if tx.QueryRowContext(ctx, "SELECT origin FROM site_origins WHERE site_id=$1 ORDER BY origin LIMIT 1", s.site).Scan(&origin) != nil {
		reject()
		return
	}
	data := struct {
		Origin    string        `json:"origin"`
		Pageviews int64         `json:"pageviews"`
		Timeline  []hourCount   `json:"timeline"`
		Clicks    []namedCount  `json:"clicks"`
		Campaigns []campaignRow `json:"campaigns"`
	}{Origin: origin, Timeline: []hourCount{}, Clicks: []namedCount{}, Campaigns: []campaignRow{}}

	var bucket = "hour"
	if days > 2 {
		bucket = "day"
	}
	rows, err := tx.QueryContext(ctx, `SELECT date_trunc($3,hour,'UTC'),sum(total)::bigint FROM aggregate_analytics
	  WHERE site_id=$1 AND hour >= $2 AND kind='pageview' GROUP BY 1 ORDER BY 1`, s.site, from, bucket)
	if err != nil {
		reject()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var point hourCount
		if rows.Scan(&point.Hour, &point.Total) != nil {
			reject()
			return
		}
		data.Pageviews += point.Total
		data.Timeline = append(data.Timeline, point)
	}
	if rows.Err() != nil {
		reject()
		return
	}

	rows, err = tx.QueryContext(ctx, `SELECT label,sum(total)::bigint AS n FROM aggregate_analytics
	  WHERE site_id=$1 AND hour >= $2 AND kind='click' GROUP BY label ORDER BY n DESC,label LIMIT 64`, s.site, from)
	if err != nil {
		reject()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var point namedCount
		if rows.Scan(&point.Label, &point.Total) != nil {
			reject()
			return
		}
		data.Clicks = append(data.Clicks, point)
	}
	if rows.Err() != nil {
		reject()
		return
	}

	rows, err = tx.QueryContext(ctx, `SELECT c.code,c.label,c.source,c.medium,coalesce(sum(a.total),0)::bigint,min(a.hour),max(a.hour)
	  FROM aggregate_campaigns c LEFT JOIN aggregate_analytics a
	    ON a.site_id=c.site_id AND a.campaign=c.code AND a.kind='pageview' AND a.hour >= $2
	  WHERE c.site_id=$1 GROUP BY c.code,c.label,c.source,c.medium,c.created_at ORDER BY c.created_at DESC LIMIT 200`, s.site, from)
	if err != nil {
		reject()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var point campaignRow
		if rows.Scan(&point.Code, &point.Label, &point.Source, &point.Medium, &point.Total, &point.First, &point.Last) != nil {
			reject()
			return
		}
		data.Campaigns = append(data.Campaigns, point)
	}
	if rows.Err() != nil || tx.Commit() != nil {
		reject()
		return
	}
	respond(w, http.StatusOK, data)
}
