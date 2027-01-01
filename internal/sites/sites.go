package sites

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/teamyuuga/AdminPort/internal/database/generated"
)

type Site struct {
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name"`
	Origins     []string `json:"origins"`
	Mode        string   `json:"tracking_mode"`
	VisitorDays int32    `json:"visitor_days"`
	EventDays   int32    `json:"event_days"`
	SessionDays int32    `json:"session_days"`
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var suffix = regexp.MustCompile("^[a-z][a-z0-9-]*$")

// Accept DNS names in ASCII (including punycode). Store browser-style HTTPS origins.
func normalize(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || strings.HasSuffix(u.Host, ":") || (u.Path != "" && u.Path != "/") || u.RawPath != "" || strings.ContainsAny(raw, "?#") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	parts := strings.Split(host, ".")
	if len(parts) < 2 || len(host) > 253 || !suffix.MatchString(parts[len(parts)-1]) {
		return ""
	}
	for _, part := range parts {
		if !label.MatchString(part) {
			return ""
		}
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return ""
		}
		if port != 443 {
			host += ":" + strconv.Itoa(int(port))
		}
	}
	return "https://" + host
}

func (s *Site) validate(create bool) string {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || utf8.RuneCountInString(s.Name) > 120 || strings.ContainsAny(s.Name, "\x00\n\r") {
		return "invalid_name"
	}
	if create && s.Mode == "" {
		s.Mode = "disabled"
	}
	if create && s.Mode != "disabled" {
		return "start_disabled"
	}
	switch s.Mode {
	case "disabled", "session", "consent", "external":
	default:
		return "invalid_mode"
	}
	if s.VisitorDays < 1 || s.VisitorDays > 365 || s.EventDays < 1 || s.EventDays > 365 || s.SessionDays < s.EventDays || s.SessionDays > 730 {
		return "invalid_retention"
	}
	if len(s.Origins) < 1 || len(s.Origins) > 20 {
		return "invalid_origins"
	}
	seen := map[string]bool{}
	for i, v := range s.Origins {
		o := normalize(v)
		if o == "" || seen[o] {
			return "invalid_origins"
		}
		seen[o] = true
		s.Origins[i] = o
	}
	return ""
}

func read(ctx context.Context, q *queries.Queries, id string) ([]Site, error) {
	rows, err := q.ReadSites(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Site, 0, len(rows))
	for _, r := range rows {
		out = append(out, Site{ID: r.SiteKey, Name: r.Name, Mode: r.TrackingMode, VisitorDays: r.VisitorDays, EventDays: r.EventDays, SessionDays: r.SessionDays, Origins: strings.Split(r.Origins, ",")})
	}
	return out, nil
}

var errMissing = errors.New("site not found")

// Mutations and the audit record share a transaction so the policy and origins
// always describe the same revision.
func write(ctx context.Context, db *sql.DB, action string, s Site) (Site, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return s, err
	}
	defer tx.Rollback()
	q := queries.New(tx)
	var n int64
	switch action {
	case "site.create":
		s.ID, err = q.CreateSite(ctx, queries.CreateSiteParams{Name: s.Name, VisitorDays: s.VisitorDays, EventDays: s.EventDays, SessionDays: s.SessionDays})
	case "site.update":
		n, err = q.UpdateSite(ctx, queries.UpdateSiteParams{SiteKey: s.ID, Name: s.Name, TrackingMode: s.Mode, VisitorDays: s.VisitorDays, EventDays: s.EventDays, SessionDays: s.SessionDays})
	case "site.delete":
		n, err = q.RemoveSite(ctx, s.ID)
	default:
		return s, errors.New("invalid action")
	}
	if err != nil {
		return s, err
	}
	if action != "site.create" && n == 0 {
		return s, errMissing
	}
	if action == "site.update" {
		if err = q.ClearOrigins(ctx, s.ID); err != nil {
			return s, err
		}
	}
	if action != "site.delete" {
		for _, o := range s.Origins {
			if err = q.AddOrigin(ctx, queries.AddOriginParams{SiteKey: s.ID, Origin: o}); err != nil {
				return s, err
			}
		}
	}
	if err = q.AuditSite(ctx, queries.AuditSiteParams{Action: action, SiteKey: s.ID}); err != nil {
		return s, err
	}
	return s, tx.Commit()
}
