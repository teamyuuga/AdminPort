// Package analytics implements the public write-only analytics API.
package analytics

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const maxEvents = 20

var (
	uuid       = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	label      = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")
	page       = regexp.MustCompile("^/[a-z0-9/-]{0,100}$")
	host       = regexp.MustCompile("^[a-z0-9-]+([.][a-z0-9-]+)+$")
	errPolicy  = errors.New("tracking disabled or consent missing")
	errSession = errors.New("session expired")
	errVisitor = errors.New("visitor expired")
)

type Collector struct {
	db        *sql.DB
	slots     chan struct{}
	campaigns map[string]bool
}

func New(db *sql.DB) *Collector {
	campaigns := map[string]bool{}
	for _, value := range strings.Split(os.Getenv("ADMINPORT_ALLOWED_CAMPAIGNS"), ",") {
		if label.MatchString(value) && len(campaigns) < 100 {
			campaigns[value] = true
		}
	}
	return &Collector{db: db, slots: make(chan struct{}, 2), campaigns: campaigns}
}

type event struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Path   string    `json:"path"`
	Label  string    `json:"label,omitempty"`
	At     time.Time `json:"at"`
	Layout string    `json:"layout,omitempty"`
	X      int       `json:"x,omitempty"`
	Y      int       `json:"y,omitempty"`
	Value  int       `json:"value,omitempty"`
	Zone   string    `json:"zone,omitempty"`
}

type batch struct {
	Session  string  `json:"session,omitempty"`
	Visitor  string  `json:"visitor,omitempty"`
	Consent  bool    `json:"consent,omitempty"`
	Withdraw bool    `json:"withdraw,omitempty"`
	Referrer string  `json:"referrer,omitempty"`
	Events   []event `json:"events,omitempty"`
	Invite   string  `json:"invite,omitempty"`
	Device   string  `json:"device,omitempty"`
	Campaign string  `json:"campaign,omitempty"`
}

func (b batch) valid(now time.Time) bool {
	if b.Campaign != "" && (!label.MatchString(b.Campaign) || b.Withdraw || b.Invite != "") {
		return false
	}
	if b.Device != "" {
		if _, ok := trafficDigest(b.Device); !ok {
			return false
		}
	}
	if b.Invite != "" {
		_, ok := trafficDigest(b.Invite)
		return ok && b.Device != "" && b.Device != b.Invite && b.Session == "" &&
			b.Visitor == "" && !b.Consent && !b.Withdraw && b.Referrer == "" && len(b.Events) == 0
	}
	if b.Withdraw {
		return uuid.MatchString(b.Visitor) && b.Device == "" && b.Session == "" && !b.Consent && b.Referrer == "" && len(b.Events) == 0
	}
	if !uuid.MatchString(b.Session) || (b.Visitor != "" && (!b.Consent || !uuid.MatchString(b.Visitor))) ||
		len(b.Events) < 1 || len(b.Events) > maxEvents || (b.Referrer != "" && (len(b.Referrer) > 253 || !host.MatchString(b.Referrer))) {
		return false
	}
	for _, e := range b.Events {
		if !uuid.MatchString(e.ID) || !page.MatchString(e.Path) ||
			e.At.Before(now.Add(-30*time.Minute)) || e.At.After(now.Add(time.Minute)) {
			return false
		}
		switch e.Name {
		case "page_view":
			if e.Label != "" || e.Layout != "" || e.Zone != "" || e.X != 0 || e.Y != 0 || e.Value != 0 {
				return false
			}
		case "interaction":
			if !label.MatchString(e.Label) || e.Layout != "" || e.Zone != "" || e.X != 0 || e.Y != 0 || e.Value != 0 {
				return false
			}
		case "heatmap", "diagnostic":
			if !e.validObservation() {
				return false
			}
		default:
			return false
		}
	}
	return true
}

const policyQuery = `SELECT s.tracking_mode, s.visitor_days FROM sites s
JOIN site_origins o ON o.site_id = s.id
WHERE s.id = $1 AND o.origin = $2`

func (c *Collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "Origin")
	site := r.URL.Query().Get("site")
	origins := r.Header.Values("Origin")
	if !uuid.MatchString(site) || len(origins) != 1 || len(origins[0]) > 320 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	origin := origins[0]
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || origin != "https://"+u.Host {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	var mode string
	var days int
	err = c.db.QueryRowContext(r.Context(), policyQuery, site, origin).Scan(&mode, &days)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	switch r.Method {
	case http.MethodOptions:
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"mode": mode})
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<10))
	dec.DisallowUnknownFields()
	var b batch
	now := time.Now().UTC()
	if dec.Decode(&b) != nil || dec.Decode(new(any)) != io.EOF || !b.valid(now) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !c.campaigns[b.Campaign] {
		b.Campaign = ""
	}
	country := ""
	if os.Getenv("ADMINPORT_TRUST_COUNTRY_HEADER") == "1" {
		value := r.Header.Get("X-AdminPort-Country")
		if len(value) == 2 && value[0] >= 'A' && value[0] <= 'Z' && value[1] >= 'A' && value[1] <= 'Z' {
			country = value
		}
	}
	switch err := c.write(r.Context(), site, origin, b, now, r.UserAgent(), country); {
	case errors.Is(err, errPolicy):
		w.WriteHeader(http.StatusForbidden)
	case errors.Is(err, errSession):
		w.WriteHeader(http.StatusConflict)
	case errors.Is(err, errVisitor):
		w.WriteHeader(http.StatusGone)
	case err != nil:
		w.WriteHeader(http.StatusServiceUnavailable)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (c *Collector) write(ctx context.Context, site, origin string, b batch, now time.Time, agent, country string) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Lock the site and its origin so a policy edit cannot race with acceptance.
	var mode string
	var days int
	err = tx.QueryRowContext(ctx, policyQuery+" FOR UPDATE OF s FOR SHARE OF o", site, origin).Scan(&mode, &days)
	if errors.Is(err, sql.ErrNoRows) {
		return errPolicy
	}
	if err != nil {
		return err
	}
	if b.Invite != "" {
		invite, _ := trafficDigest(b.Invite)
		device, _ := trafficDigest(b.Device)
		result, err := tx.ExecContext(ctx, `UPDATE traffic_registrations
		  SET token_digest=$3, claimed_at=now(), expires_at=now()+interval '365 days'
		  WHERE site_id=$1 AND token_digest=$2 AND revoked_at IS NULL AND claimed_at IS NULL AND expires_at>now()`,
			site, invite, device)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			var recognized bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM traffic_registrations
			  WHERE site_id=$1 AND token_digest=$2 AND revoked_at IS NULL AND claimed_at IS NOT NULL AND expires_at>now())`,
				site, device).Scan(&recognized)
			if err != nil {
				return err
			}
			if !recognized {
				return errPolicy
			}
		}
		return tx.Commit()
	}
	digest := sha256.Sum256([]byte(b.Visitor))
	if b.Withdraw {
		if _, err = tx.ExecContext(ctx, `INSERT INTO withdrawn_visitors(site_id,token_digest,expires_at)
		  VALUES($1,$2,now()+interval '31 minutes')
		  ON CONFLICT (site_id,token_digest) DO UPDATE SET expires_at=EXCLUDED.expires_at`,
			site, digest[:]); err != nil {
			return err
		}
		// Delete the link and close linked sessions atomically. The existing FK
		// clears visitor_id while preserving historical session counts.
		if _, err = tx.ExecContext(ctx, `WITH withdrawn AS (
		  SELECT id FROM visitors WHERE site_id=$1 AND token_digest=$2 FOR UPDATE
		) UPDATE analytics_sessions SET closed_at=now()
		WHERE site_id=$1 AND visitor_id IN (SELECT id FROM withdrawn) AND closed_at IS NULL`, site, digest[:]); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM visitors WHERE site_id=$1 AND token_digest=$2", site, digest[:]); err != nil {
			return err
		}
		return tx.Commit()
	}
	persistent := mode == "consent" || mode == "external"
	if mode == "disabled" || b.Consent != persistent || (persistent != (b.Visitor != "")) {
		return errPolicy
	}
	// Retries must never invent a visit when every event is already stored.
	var novel bool
	for _, e := range b.Events {
		if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (
		  SELECT 1 FROM events WHERE site_id=$1 AND event_id=$2
		  UNION ALL SELECT 1 FROM observation_receipts WHERE site_id=$1 AND event_id=$2
		)`, site, e.ID).Scan(&novel); err != nil {
			return err
		}
		if novel {
			break
		}
	}
	if !novel {
		return tx.Commit()
	}
	// A standalone observation must never create a visitor or session.
	hasVisitEvent := false
	for _, e := range b.Events {
		if e.Name == "page_view" || e.Name == "interaction" {
			hasVisitEvent = true
			break
		}
	}
	if !hasVisitEvent {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM analytics_sessions WHERE site_id=$1 AND id=$2)", site, b.Session).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return errSession
		}
	}

	var visitor *string
	kind := "unidentified"
	if persistent {
		var id string
		var withdrawn bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (
		  SELECT 1 FROM withdrawn_visitors WHERE site_id=$1 AND token_digest=$2 AND expires_at > $3
		)`, site, digest[:], now).Scan(&withdrawn)
		if err != nil {
			return err
		}
		if withdrawn {
			return errPolicy
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO visitors(site_id,token_digest,consented_at,expires_at)
		  VALUES ($1,$2,$3,$4)
		  ON CONFLICT (site_id,token_digest) DO UPDATE SET token_digest=EXCLUDED.token_digest
		  WHERE visitors.expires_at > $3 RETURNING id::text`, site, digest[:], now, now.AddDate(0, 0, days)).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errVisitor
		}
		if err != nil {
			return err
		}
		visitor = &id
		err = tx.QueryRowContext(ctx, `SELECT CASE WHEN EXISTS (
		    SELECT 1 FROM analytics_sessions WHERE site_id=$1 AND visitor_id=$2
		  ) THEN 'returning' ELSE 'first' END`, site, id).Scan(&kind)
		if err != nil {
			return err
		}
	}
	device, browser, traffic := clientClass(agent)
	if b.Device != "" {
		digest, _ := trafficDigest(b.Device)
		var registered string
		err := tx.QueryRowContext(ctx, `SELECT kind FROM traffic_registrations
		  WHERE site_id=$1 AND token_digest=$2 AND revoked_at IS NULL AND claimed_at IS NOT NULL AND expires_at>now()`,
			site, digest).Scan(&registered)
		if err == nil {
			traffic = registered
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO analytics_sessions
	  (site_id,id,visitor_id,visit_kind,started_at,last_active_at,collection_origin,referrer_host,device_class,browser,traffic_class,campaign,country_code)
	  VALUES($1,$2,$3,$4,$5,$5,$6,NULLIF($7,''),$8,$9,$10,NULLIF($11,''),NULLIF($12,''))
	  ON CONFLICT (site_id,id) DO NOTHING`, site, b.Session, visitor, kind, now, origin, b.Referrer, device, browser, traffic, b.Campaign, country)
	if err != nil {
		return err
	}
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT closed_at IS NULL AND last_active_at >= $5
	  AND collection_origin=$3 AND visitor_id IS NOT DISTINCT FROM $4::uuid
	    AND ($4::uuid IS NOT NULL OR visit_kind='unidentified') AND traffic_class=$6
	  FROM analytics_sessions WHERE site_id=$1 AND id=$2 FOR UPDATE`,
		site, b.Session, origin, visitor, now.Add(-30*time.Minute), traffic).Scan(&active)
	if err != nil {
		return err
	}
	if !active {
		return errSession
	}
	for _, e := range b.Events {
		if e.Name == "heatmap" || e.Name == "diagnostic" {
			if persistent && traffic == "external" {
				if err := storeObservation(ctx, tx, site, e); err != nil {
					return err
				}
			}
			continue
		}
		properties := "{}"
		if e.Label != "" {
			data, _ := json.Marshal(map[string]string{"label": e.Label})
			properties = string(data)
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO events
		  (site_id,event_id,session_id,occurred_at,name,page_path,properties)
		  SELECT $1::uuid,$2::uuid,$3::uuid,$4::timestamptz,$5::text,$6::text,$7::jsonb
		  WHERE NOT EXISTS (SELECT 1 FROM observation_receipts WHERE site_id=$1 AND event_id=$2)
		  ON CONFLICT (site_id,event_id) DO NOTHING`,
			site, e.ID, b.Session, e.At, e.Name, e.Path, properties)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE analytics_sessions SET last_active_at=GREATEST(last_active_at,$3)
			  WHERE site_id=$1 AND id=$2`, site, b.Session, now); err != nil {
				return err
			}
		}
	}
	if persistent && traffic == "external" {
		if _, err := tx.ExecContext(ctx, "UPDATE sites SET collection_started_at=$2 WHERE id=$1 AND collection_started_at IS NULL", site, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func clientClass(agent string) (device, browser, traffic string) {
	agent = strings.ToLower(agent)
	device, browser, traffic = "desktop", "other", "external"
	switch {
	case strings.Contains(agent, "bot"), strings.Contains(agent, "crawler"), strings.Contains(agent, "spider"):
		traffic = "bot"
	}
	switch {
	case strings.Contains(agent, "ipad"), strings.Contains(agent, "tablet"):
		device = "tablet"
	case strings.Contains(agent, "mobile"):
		device = "mobile"
	}
	switch {
	case strings.Contains(agent, "edg/"):
		browser = "edge"
	case strings.Contains(agent, "firefox/"):
		browser = "firefox"
	case strings.Contains(agent, "chrome/"):
		browser = "chromium"
	case strings.Contains(agent, "safari/"):
		browser = "safari"
	}
	return
}
