package auth

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/teamyuuga/AdminPort/internal/database/generated"
	"golang.org/x/crypto/argon2"
)

var (
	ErrInvalid = errors.New("invalid credentials")
	ErrLimited = errors.New("login throttled")
	ErrSession = errors.New("session expired")
)

type Sessions struct {
	db    *sql.DB
	box   cipher.AEAD
	slots chan struct{}
	mu    sync.Mutex
	fails int
	until time.Time
}

func NewSessions(db *sql.DB) *Sessions {
	return &Sessions{db: db, slots: make(chan struct{}, 2)}
}

// Keep the limiter independent of untrusted address headers and email input.
// A rejected request never extends the cooldown.
func (s *Sessions) enter(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Before(s.until) {
		return false
	}
	select {
	case s.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Sessions) outcome(now time.Time, valid bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if valid {
		s.fails = 0
		s.until = time.Time{}
		return
	}
	if now.Sub(s.until) > 5*time.Minute {
		s.fails = 0
	}
	s.fails = min(8, s.fails+1)
	s.until = now.Add((250 * time.Millisecond) << (s.fails - 1))
}

// Only accept the cost profile emitted by HashPassword. Never allocate memory
// based on untrusted parameters from a malformed database record.
func verify(password []byte, encoded string) bool {
	parts := strings.Split(encoded, "$")
	valid := len(parts) == 6 && strings.Join(parts[:4], "$") == "$argon2id$v=19$m=32768,t=3,p=1"
	salt, digest := make([]byte, 16), make([]byte, 32)
	if valid {
		decode := base64.RawStdEncoding.Strict().DecodeString
		a, e1 := decode(parts[4])
		b, e2 := decode(parts[5])
		valid = e1 == nil && e2 == nil && len(a) == len(salt) && len(b) == len(digest)
		if valid {
			salt, digest = a, b
		}
	}
	candidate := argon2.IDKey(password, salt, 3, 32768, 1, 32)
	return subtle.ConstantTimeCompare(candidate, digest) == 1 && valid
}

func digestToken(token string) []byte {
	b, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(b) != 32 || len(token) != 43 {
		return nil
	}
	d := sha256.Sum256(b)
	return d[:]
}

func (s *Sessions) Login(ctx context.Context, email string, password []byte, old, code string) (string, error) {
	if !s.enter(time.Now()) {
		return "", ErrLimited
	}
	defer func() { <-s.slots }()
	q := queries.New(s.db)
	account, err := q.LoginAccount(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	// Pay the same password cost even for an unknown email or empty installation.
	if !verify(password, account.PasswordHash) || email != account.Email {
		s.outcome(time.Now(), false)
		if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "login", Succeeded: false}); err != nil {
			return "", err
		}
		return "", ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	q = q.WithTx(tx)
	current, err := q.LockAccount(ctx)
	if err != nil {
		return "", err
	}
	if current.Email != account.Email || current.PasswordHash != account.PasswordHash || current.Mfa != account.Mfa {
		return "", ErrInvalid
	}
	if current.Mfa {
		if code == "" {
			return "", ErrFactor
		}
		ok, err := s.factor(ctx, q, code)
		if err != nil {
			return "", err
		}
		if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "mfa.challenge", Succeeded: ok}); err != nil {
			return "", err
		}
		if !ok {
			s.outcome(time.Now(), false)
			if err := tx.Commit(); err != nil {
				return "", err
			}
			return "", ErrInvalid
		}
	}
	if prior := digestToken(old); prior != nil {
		if _, err := q.RevokeToken(ctx, prior); err != nil {
			return "", err
		}
	}
	evicted, err := q.TrimSessions(ctx)
	if err != nil {
		return "", err
	}
	if evicted > 0 {
		if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "session.evicted", Succeeded: true}); err != nil {
			return "", err
		}
	}
	var raw [32]byte
	rand.Read(raw[:])
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	if err := q.StartSession(ctx, digestToken(token)); err != nil {
		return "", err
	}
	if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "login", Succeeded: true}); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	s.outcome(time.Now(), true)
	return token, nil
}

func (s *Sessions) Check(ctx context.Context, token string) (string, error) {
	return touch(ctx, queries.New(s.db), token)
}

func touch(ctx context.Context, q *queries.Queries, token string) (string, error) {
	digest := digestToken(token)
	if digest == nil {
		return "", ErrSession
	}
	device, err := q.TouchSession(ctx, digest)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrSession
	}
	return device, err
}

type Device struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created_at"`
	Seen    time.Time `json:"last_seen_at"`
	Expires time.Time `json:"expires_at"`
	Current bool      `json:"current"`
}

func (s *Sessions) Devices(ctx context.Context, current string) ([]Device, error) {
	rows, err := queries.New(s.db).ActiveDevices(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, Device{row.Device, row.CreatedAt, row.LastSeenAt, row.ExpiresAt, row.Device == current})
	}
	return devices, nil
}

func (s *Sessions) Revoke(ctx context.Context, token, target string, all bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := queries.New(tx)
	if _, err := q.LockAccount(ctx); err != nil {
		return err
	}
	if _, err := touch(ctx, q, token); err != nil {
		return err
	}
	action := "session.revoked"
	if all {
		action = "session.revoked_all"
		if err := q.RevokeAll(ctx); err != nil {
			return err
		}
	} else {
		n, err := q.RevokeDevice(ctx, target)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrSession
		}
	}
	if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: action, Succeeded: true}); err != nil {
		return err
	}
	return tx.Commit()
}
