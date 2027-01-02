// Package aggregate collects hourly totals without visitor identifiers.
package aggregate

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	slug = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")
	code = regexp.MustCompile("^[0-9a-f]{24}$")
)

type Store struct {
	db      *sql.DB
	site    string
	actions map[string]bool
	slots   chan struct{}
}

func New(db *sql.DB, site, actionList string) *Store {
	actions := make(map[string]bool)
	for _, action := range strings.Split(actionList, ",") {
		if slug.MatchString(action) && len(actions) < 64 {
			actions[action] = true
		}
	}
	return &Store{db: db, site: site, actions: actions, slots: make(chan struct{}, 2)}
}

type observation struct {
	Kind     string `json:"kind"`
	Label    string `json:"label,omitempty"`
	Campaign string `json:"campaign,omitempty"`
}

func (s *Store) valid(input observation) bool {
	switch input.Kind {
	case "pageview":
		return input.Label == "" && (input.Campaign == "" || code.MatchString(input.Campaign))
	case "click":
		return input.Campaign == "" && s.actions[input.Label]
	default:
		return false
	}
}

func (s *Store) Collect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "Origin")
	origins := r.Header.Values("Origin")
	if r.URL.Query().Get("site") != s.site || len(origins) != 1 || len(origins[0]) > 320 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	ctx := r.Context()
	var allowed bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM site_origins WHERE site_id=$1 AND origin=$2)", s.site, origins[0]).Scan(&allowed)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origins[0])
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	var input observation
	if !decode(w, r, &input) || !s.valid(input) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := s.add(ctx, input); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Store) add(ctx context.Context, input observation) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO aggregate_analytics(site_id,hour,kind,label,campaign,total)
	  VALUES($1,$2,$3,$4,coalesce((SELECT code FROM aggregate_campaigns WHERE site_id=$1 AND code=$5),''),1)
	  ON CONFLICT(site_id,hour,kind,label,campaign) DO UPDATE SET total=aggregate_analytics.total+1`,
		s.site, time.Now().UTC().Truncate(time.Hour), input.Kind, input.Label, input.Campaign)
	return err
}

func decode(w http.ResponseWriter, r *http.Request, input any) bool {
	parser := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	parser.DisallowUnknownFields()
	return parser.Decode(input) == nil && parser.Decode(new(any)) == io.EOF
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *Store) Retain(ctx context.Context) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			work, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, _ = s.db.ExecContext(work, `WITH old AS (
			  SELECT site_id,hour,kind,label,campaign FROM aggregate_analytics
			  WHERE site_id=$1 AND hour<now()-interval '365 days'
			  ORDER BY hour LIMIT 250 FOR UPDATE SKIP LOCKED
			) DELETE FROM aggregate_analytics a USING old o WHERE
			  (a.site_id,a.hour,a.kind,a.label,a.campaign)=(o.site_id,o.hour,o.kind,o.label,o.campaign)`, s.site)
			cancel()
		}
	}
}
