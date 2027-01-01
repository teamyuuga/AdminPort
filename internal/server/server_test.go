package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRequestDeadline(t *testing.T) {
	for _, limit := range []time.Duration{time.Second, time.Minute} {
		ctx, cancel := context.WithTimeout(t.Context(), limit)
		parent, _ := ctx.Deadline()
		req := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
		protect(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			deadline, ok := r.Context().Deadline()
			if !ok || deadline.After(parent) || time.Until(deadline) > 8*time.Second || r.Context().Err() != nil {
				t.Error("expected live request bounded by parent and service deadlines")
			}
		})).ServeHTTP(httptest.NewRecorder(), req)
		cancel()
	}
}

func TestPublicSurface(t *testing.T) {
	handler := routes(nil)
	for path, marker := range map[string]string{
		"/": "Sample data", "/login": "No credentials are being collected",
		"/theme.js": "adminport.theme", "/site.css": "prefers-color-scheme",
		"/health": `{"status":"ok"}`,
	} {
		for _, method := range []string{"GET", "HEAD"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" ||
				!strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
				w.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Fatalf("unexpected public response for %s %s", method, path)
			}
			if method == "HEAD" && w.Body.Len() != 0 {
				t.Fatal("HEAD returned body")
			}
			if method == "GET" && !strings.Contains(w.Body.String(), marker) {
				t.Fatalf("missing embedded content for %s", path)
			}
			if method == "GET" && path == "/health" && w.Body.String() != marker {
				t.Fatal("health returned extra detail")
			}
		}
	}
}

func TestPrivateRoutesDenyDirectRequests(t *testing.T) {
	handler := routes(nil)
	for _, method := range []string{"GET", "POST", "DELETE", "OPTIONS", "HEAD"} {
		for _, path := range []string{"/dashboard", "/dashboard/", "/dashboard/sites/1", "/api/v1/admin", "/api/v1/admin/", "/api/v1/admin/sites/1"} {
			r := httptest.NewRequest(method, path+"?next=https://example.invalid", nil)
			r.Header.Set("Cookie", "__Host-adminport=forged")
			r.Header.Set("X-Forwarded-User", "admin")
			r.Header.Set("Authorization", "Bearer invalid")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if strings.HasPrefix(path, "/dashboard") {
				if w.Code != 303 || w.Header().Get("Location") != "/login" {
					t.Fatalf("unsafe redirect for %s %s", method, path)
				}
			} else if w.Code != 401 || w.Header().Get("Content-Type") != "application/json" ||
				w.Body.String() != `{"error":"unauthorized"}` {
				t.Fatalf("unexpected error response for %s %s", method, path)
			}
		}
	}
	for _, path := range []string{"/.env", "/index.html", "/embed.go", "/api/v1/admin%2fsites", "/dashboard/../login", "/%64ashboard"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code < 300 {
			t.Fatalf("unexpected file or route exposed at %s", path)
		}
	}
}

func TestLimits(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8080", "[::]:8080", "localhost:8080", "127.0.0.1:0"} {
		if Serve(t.Context(), addr) == nil {
			t.Fatalf("accepted unsafe address %q", addr)
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", 65537)))
	routes(nil).ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatal("did not reject oversized request")
	}
}

func TestGracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cancel()
			_, _ = io.WriteString(w, "complete")
		}))
	}()
	client := http.Client{Timeout: 5 * time.Second}
	res, err := client.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || string(body) != "complete" {
		t.Fatal("in-flight response lost")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown timed out")
	}
}
