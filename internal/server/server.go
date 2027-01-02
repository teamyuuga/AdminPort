package server

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/teamyuuga/AdminPort/internal/aggregate"
	"github.com/teamyuuga/AdminPort/internal/analytics"
	"github.com/teamyuuga/AdminPort/internal/auth"
	"github.com/teamyuuga/AdminPort/internal/database"
	"github.com/teamyuuga/AdminPort/internal/sites"
	"github.com/teamyuuga/AdminPort/web"
)

func Serve(ctx context.Context, address string) error {
	if address == "" {
		address = "127.0.0.1:8040"
	}
	addr, err := netip.ParseAddrPort(address)
	if err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 {
		return errors.New("ADMINPORT_LISTEN requires a loopback IP address and nonzero port")
	}
	var access *accessControl
	origin, dsn := os.Getenv("ADMINPORT_ORIGIN"), os.Getenv("ADMINPORT_DATABASE_URL")
	if origin != "" || dsn != "" {
		if !validOrigin(origin) {
			return errors.New("set ADMINPORT_ORIGIN to the exact HTTPS origin without a trailing slash")
		}
		db, err := database.Open(ctx, dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		retention, stopRetention := context.WithCancel(ctx)
		defer stopRetention()
		access = &accessControl{origin: origin, sessions: auth.NewSessions(db), sites: sites.Routes(db)}
		if site := os.Getenv("ADMINPORT_AGGREGATE_SITE"); site != "" {
			if !analytics.ValidSiteID(site) {
				return errors.New("ADMINPORT_AGGREGATE_SITE must be a site UUID")
			}
			factor, err := access.sessions.FactorStatus(ctx)
			if err != nil || factor.Enabled {
				return errors.New("aggregate mode requires an initialized administrator without MFA")
			}
			access.aggregate = aggregate.New(db, site, os.Getenv("ADMINPORT_AGGREGATE_ACTIONS"))
			go access.aggregate.Retain(retention)
		} else {
			access.collector = analytics.New(db)
			go access.collector.Retain(retention)
			access.counterSite = os.Getenv("ADMINPORT_PUBLIC_COUNTER_SITE")
			if access.counterSite != "" && !analytics.ValidSiteID(access.counterSite) {
				return errors.New("ADMINPORT_PUBLIC_COUNTER_SITE must be a site UUID")
			}
			if err := access.sessions.ConfigureMFA(os.Getenv("ADMINPORT_MFA_KEY_FILE")); err != nil {
				return errors.New("cannot load private MFA key file")
			}
		}
	}
	listener, err := net.Listen("tcp", addr.String())
	if err != nil {
		return errors.New("cannot open AdminPort listener")
	}
	slog.Info("AdminPort listening", "address", listener.Addr().String())
	return run(ctx, listener, routes(access))
}

func run(ctx context.Context, listener net.Listener, handler http.Handler) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       45 * time.Second,
		MaxHeaderBytes:    16 << 10,
		// Default net/http diagnostics can include raw client addresses.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(drain); err != nil {
			_ = srv.Close()
			return errors.New("server shutdown did not complete cleanly")
		}
		<-done
		return nil
	case <-done:
		return errors.New("HTTP listener stopped unexpectedly")
	}
}

func routes(access *accessControl) http.Handler {
	r := chi.NewRouter()
	r.Use(protect)
	login := "login.html"
	if access != nil {
		login = "signin.html"
	}
	for path, file := range map[string]string{
		"/": "index.html", "/login": login, "/theme.js": "theme.js", "/site.css": "site.css",
		"/account.js": "account.js", "/tracker/v1/tracker.js": "tracker.js",
	} {
		body, err := web.Public.ReadFile(file)
		if err != nil {
			panic("missing embedded public file")
		}
		media := "text/html"
		switch path {
		case "/theme.js", "/account.js", "/tracker/v1/tracker.js":
			media = "text/javascript"
		case "/site.css":
			media = "text/css"
		}
		serve := func(w http.ResponseWriter, req *http.Request) {
			if (path == "/" || path == "/login") && access.redirectSignedIn(w, req) {
				return
			}
			w.Header().Set("Content-Type", media+"; charset=utf-8")
			if req.Method != http.MethodHead {
				_, _ = w.Write(body)
			}
		}
		r.Get(path, serve)
		r.Head(path, serve)
	}
	health := func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if req.Method != http.MethodHead {
			_, _ = io.WriteString(w, `{"status":"ok"}`)
		}
	}
	r.Get("/health", health)
	r.Head("/health", health)
	if access != nil && access.collector != nil {
		r.Get("/api/v1/collect", access.collector.ServeHTTP)
		r.Options("/api/v1/collect", access.collector.ServeHTTP)
		r.Post("/api/v1/collect", access.collector.ServeHTTP)
		if access.counterSite != "" {
			r.Get("/api/v1/public/visitors", func(w http.ResponseWriter, r *http.Request) {
				access.collector.Counter(w, r, access.counterSite)
			})
			r.Get("/api/v1/public/sites/{site}/recognized-browsers", func(w http.ResponseWriter, r *http.Request) {
				if chi.URLParam(r, "site") != access.counterSite {
					http.NotFound(w, r)
					return
				}
				access.collector.RecognizedBrowsers(w, r, access.counterSite)
			})
		}
	}

	r.Post("/api/v1/auth/login", access.login)
	if access != nil && access.aggregate != nil {
		r.Options("/api/v2/count", access.aggregate.Collect)
		r.Post("/api/v2/count", access.aggregate.Collect)
	}
	r.Mount("/dashboard", access.private(true))
	r.Mount("/api/v1/admin", access.private(false))
	r.Mount("/api/v2/admin", access.private(false))
	return r
}

const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'"

func protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", contentPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("X-Frame-Options", "DENY")
		const maxBody = 64 << 10
		if r.ContentLength > maxBody {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}
