package analytics

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func trafficDigest(value string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(raw) != 32 || len(value) != 43 {
		return nil, false
	}
	digest := sha256.Sum256(raw)
	return digest[:], true
}

type registration struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Claimed bool   `json:"claimed"`
}

// Traffic is only reachable behind the administrator session check.
func (c *Collector) Traffic(w http.ResponseWriter, r *http.Request) {
	site := r.URL.Query().Get("site")
	if !uuid.MatchString(site) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		rows, err := c.db.QueryContext(ctx, `SELECT id::text,kind,claimed_at IS NOT NULL FROM traffic_registrations
		  WHERE site_id=$1 AND revoked_at IS NULL AND expires_at>now() ORDER BY created_at DESC LIMIT 50`, site)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer rows.Close()
		result := []registration{}
		for rows.Next() {
			var item registration
			if err := rows.Scan(&item.ID, &item.Kind, &item.Claimed); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			result = append(result, item)
		}
		if rows.Err() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	case http.MethodPost:
		var input struct {
			Kind string `json:"kind"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF ||
			(input.Kind != "owner" && input.Kind != "internal") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		raw := make([]byte, 32)
		rand.Read(raw)
		digest := sha256.Sum256(raw)
		tx, err := c.db.BeginTx(ctx, nil)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer tx.Rollback()
		var siteID, id string
		err = tx.QueryRowContext(ctx, "SELECT id::text FROM sites WHERE id=$1 FOR UPDATE", site).Scan(&siteID)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		err = tx.QueryRowContext(ctx, `WITH created AS (
		  INSERT INTO traffic_registrations(site_id,kind,token_digest,expires_at)
		  SELECT $1,$2,$3,now()+interval '1 day'
		  WHERE (SELECT count(*) FROM traffic_registrations WHERE site_id=$1 AND revoked_at IS NULL AND expires_at>now()) < 50
		  RETURNING id
		), audit AS (
		  INSERT INTO audit_logs(action,succeeded,target_id) SELECT 'traffic.invite',true,id FROM created
		) SELECT id::text FROM created`, siteID, input.Kind, digest[:]).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if err != nil || tx.Commit() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "invite": base64.RawURLEncoding.EncodeToString(raw)})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if !uuid.MatchString(id) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, err := c.db.ExecContext(ctx, `WITH revoked AS (
		  UPDATE traffic_registrations SET revoked_at=now() WHERE site_id=$1 AND id=$2 AND revoked_at IS NULL
		  RETURNING id
		) INSERT INTO audit_logs(action,succeeded,target_id) SELECT 'traffic.revoke',true,id FROM revoked`, site, id)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
