package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/teamyuuga/AdminPort/internal/aggregate"
	"github.com/teamyuuga/AdminPort/internal/analytics"
	"github.com/teamyuuga/AdminPort/internal/auth"
	"github.com/teamyuuga/AdminPort/web"
)

const cookieName = "__Host-adminport"

type accessControl struct {
	origin      string
	sessions    *auth.Sessions
	sites       http.Handler
	collector   *analytics.Collector
	counterSite string
	aggregate   *aggregate.Store
}

func validOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		u.Port() != "443" && !strings.HasSuffix(u.Host, ":") && origin == "https://"+strings.ToLower(u.Host)
}

func token(r *http.Request) string {
	cookies := r.CookiesNamed(cookieName)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

func sessionCookie(value string) *http.Cookie {
	c := &http.Cookie{
		Name: cookieName, Value: value, Path: "/", Secure: true,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
	if value == "" {
		c.MaxAge = -1
	}
	return c
}

func (a *accessControl) allowed(r *http.Request) bool {
	if a == nil || "https://"+r.Host != a.origin {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) > 0 && (len(origins) != 1 || origins[0] != a.origin) {
		return false
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	return len(origins) == 1 && r.Header.Get("X-AdminPort-Request") == "1" &&
		r.Header.Get("Content-Type") == "application/json"
}

func failure(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":"`+code+`"}`)
}

func (a *accessControl) login(w http.ResponseWriter, r *http.Request) {
	if !a.allowed(r) {
		failure(w, 403, "forbidden")
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		failure(w, 400, "invalid_request")
		return
	}
	fresh, err := a.sessions.Login(r.Context(), strings.TrimSpace(input.Email), []byte(input.Password), token(r), input.Code)
	switch {
	case errors.Is(err, auth.ErrFactor):
		failure(w, 401, "factor_required")
	case errors.Is(err, auth.ErrLimited):
		failure(w, 429, "try_later")
	case errors.Is(err, auth.ErrInvalid):
		failure(w, 401, "invalid_credentials")
	case err != nil:
		failure(w, 503, "unavailable")
	default:
		http.SetCookie(w, sessionCookie(fresh))
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *accessControl) redirectSignedIn(w http.ResponseWriter, r *http.Request) bool {
	raw := token(r)
	if raw == "" || !a.allowed(r) {
		return false
	}
	_, err := a.sessions.Check(r.Context(), raw)
	if errors.Is(err, auth.ErrSession) {
		return false
	}
	if err != nil {
		failure(w, 503, "unavailable")
		return true
	}
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	return true
}

func (a *accessControl) private(page bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := token(r)
		if a == nil || raw == "" {
			deny(w, r, page)
			return
		}
		if !a.allowed(r) {
			failure(w, 403, "forbidden")
			return
		}
		device, err := a.sessions.Check(r.Context(), raw)
		if errors.Is(err, auth.ErrSession) {
			deny(w, r, page)
			return
		}
		if err != nil {
			failure(w, 503, "unavailable")
			return
		}
		if page {
			if r.Method == "GET" {
				file, media := "", ""
				switch r.URL.Path {
				case "/dashboard/sites", "/dashboard/analytics":
					file, media = "index.html", "text/html"
				case "/dashboard/sites/app.js":
					file, media = "app.js", "text/javascript"
				case "/dashboard/sites/app.css":
					file, media = "app.css", "text/css"
				}
				if file != "" {
					body, err := web.Public.ReadFile("ui/dist/" + file)
					if err != nil {
						failure(w, 503, "dashboard_build_missing")
						return
					}
					w.Header().Set("Content-Type", media+"; charset=utf-8")
					_, _ = w.Write(body)
					return
				}
			}
			if r.Method != "GET" || (r.URL.Path != "/dashboard" && r.URL.Path != "/dashboard/") {
				http.NotFound(w, r)
				return
			}
			body, err := web.Public.ReadFile("devices.html")
			if err != nil {
				failure(w, 503, "unavailable")
				return
			}
			w.Header().Set("Content-Security-Policy", strings.Replace(contentPolicy, "img-src 'self';", "img-src 'self' data:;", 1))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(body)
			return
		}
		if r.URL.Path == "/api/v1/admin/sites" || strings.HasPrefix(r.URL.Path, "/api/v1/admin/sites/") {
			a.sites.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v2/admin/") {
			switch {
			case a.aggregate != nil && r.Method == http.MethodGet && r.URL.Path == "/api/v2/admin/aggregate":
				a.aggregate.Report(w, r)
			case a.aggregate != nil && r.Method == http.MethodPost && r.URL.Path == "/api/v2/admin/campaigns":
				a.aggregate.CreateCampaign(w, r)
			default:
				http.NotFound(w, r)
			}
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/analytics" && a.collector != nil {
			a.collector.Report(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/journeys" && a.collector != nil {
			a.collector.Journeys(w, r)
			return
		}
		if r.Method == http.MethodPatch && r.URL.Path == "/api/v1/admin/journeys" && a.collector != nil {
			a.collector.Reclassify(w, r)
			return
		}
		if r.URL.Path == "/api/v1/admin/traffic" && a.collector != nil {
			a.collector.Traffic(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/observations" && a.collector != nil {
			a.collector.Observations(w, r)
			return
		}
		a.admin(w, r, device, raw)
	})
}

func deny(w http.ResponseWriter, r *http.Request, page bool) {
	if page {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	} else {
		failure(w, 401, "unauthorized")
	}
}

func (a *accessControl) admin(w http.ResponseWriter, r *http.Request, current, raw string) {
	const base = "/api/v1/admin/sessions"
	if r.Method == "GET" && r.URL.Path == "/api/v1/admin/mfa" {
		status, err := a.sessions.FactorStatus(r.Context())
		if err != nil {
			failure(w, 503, "unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}
	if a.aggregate == nil && r.Method == "POST" && (r.URL.Path == "/api/v1/admin/mfa/begin" || r.URL.Path == "/api/v1/admin/mfa/confirm") {
		a.enroll(w, r, current, raw)
		return
	}
	if r.Method == "GET" && (r.URL.Path == base || r.URL.Path == "/api/v1/admin") {
		devices, err := a.sessions.Devices(r.Context(), current)
		if err != nil {
			failure(w, 503, "unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(devices)
		return
	}
	if r.Method != "DELETE" || (r.URL.Path != base && !strings.HasPrefix(r.URL.Path, base+"/")) {
		http.NotFound(w, r)
		return
	}
	all := r.URL.Path == base
	target := strings.TrimPrefix(r.URL.Path, base+"/")
	if target == "current" {
		target = current
	}
	if !all && (len(target) != 36 || strings.Contains(target, "/")) {
		failure(w, 404, "not_found")
		return
	}
	err := a.sessions.Revoke(r.Context(), raw, target, all)
	if errors.Is(err, auth.ErrSession) {
		failure(w, 404, "not_found")
		return
	}
	if err != nil {
		failure(w, 503, "unavailable")
		return
	}
	if all || target == current {
		http.SetCookie(w, sessionCookie(""))
	}
	w.WriteHeader(204)
}

func (a *accessControl) enroll(w http.ResponseWriter, r *http.Request, current, raw string) {
	var input struct {
		Password string `json:"password"`
		Code     string `json:"code"`
		Ticket   string `json:"ticket"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		failure(w, 400, "invalid_request")
		return
	}
	var value any
	var err error
	if strings.HasSuffix(r.URL.Path, "/begin") {
		value, err = a.sessions.BeginEnrollment(r.Context(), current, []byte(input.Password))
	} else {
		value, err = a.sessions.ConfirmEnrollment(r.Context(), current, raw, input.Ticket, input.Code)
		if err == nil {
			http.SetCookie(w, sessionCookie(""))
		}
	}
	switch {
	case errors.Is(err, auth.ErrLimited):
		failure(w, 429, "try_later")
	case errors.Is(err, auth.ErrInvalid), errors.Is(err, auth.ErrSession):
		failure(w, 400, "invalid_enrollment")
	case err != nil:
		failure(w, 503, "unavailable")
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
}
