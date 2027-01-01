package sites

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/teamyuuga/AdminPort/internal/database/generated"
)

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// Routes is mounted only behind the authenticated administrative boundary.
func Routes(db *sql.DB) http.Handler {
	r := chi.NewRouter()
	r.Get("/sites", handler(db, ""))
	r.Get("/sites/{id}", handler(db, ""))
	r.Post("/sites", handler(db, "site.create"))
	r.Put("/sites/{id}", handler(db, "site.update"))
	r.Delete("/sites/{id}", handler(db, "site.delete"))
	return r
}
func handler(db *sql.DB, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fail := func(status int, msg string) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		id := chi.URLParam(r, "id")
		if id != "" && !uuid.MatchString(id) {
			fail(404, "site_not_found")
			return
		}
		if action == "" {
			rows, err := read(r.Context(), queries.New(db), id)
			if err != nil {
				fail(503, "unavailable")
				return
			}
			if id == "" {
				_ = json.NewEncoder(w).Encode(rows)
				return
			}
			if len(rows) == 0 {
				fail(404, "site_not_found")
				return
			}
			_ = json.NewEncoder(w).Encode(rows[0])
			return
		}
		s := Site{}
		if action != "site.delete" {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
			dec.DisallowUnknownFields()
			if dec.Decode(&s) != nil || dec.Decode(new(any)) != io.EOF || s.ID != "" {
				fail(400, "invalid_request")
				return
			}
			if msg := s.validate(action == "site.create"); msg != "" {
				fail(400, msg)
				return
			}
		}
		s.ID = id
		result, err := write(r.Context(), db, action, s)
		if errors.Is(err, errMissing) {
			fail(404, "site_not_found")
			return
		}
		if err != nil {
			fail(503, "unavailable")
			return
		}
		if action == "site.delete" {
			w.WriteHeader(204)
			return
		}
		if action == "site.create" {
			w.WriteHeader(201)
		}
		_ = json.NewEncoder(w).Encode(result)
	}
}
