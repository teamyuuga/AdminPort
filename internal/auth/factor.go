package auth

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image/png"
	"net/url"
	"os"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/hotp"
	"github.com/teamyuuga/AdminPort/internal/database/generated"
)

var (
	ErrFactor   = errors.New("authenticator or recovery code required")
	ErrDisabled = errors.New("MFA is unavailable")
)

var secretFormat = base32.StdEncoding.WithPadding(base32.NoPadding)

// ConfigureMFA loads 32 raw key bytes from a private service credential.
func (s *Sessions) ConfigureMFA(path string) error {
	if path == "" {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 32 {
		return ErrDisabled
	}
	key, err := os.ReadFile(path)
	if err != nil || len(key) != 32 {
		return ErrDisabled
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return ErrDisabled
	}
	s.box, err = cipher.NewGCMWithRandomNonce(block)
	return err
}

func stepFor(secret string, code string, now time.Time, last int64) int64 {
	if len(code) != 6 {
		return -1
	}
	current := now.Unix() / 30
	for _, step := range []int64{current, current - 1, current + 1} {
		if step > last && hotp.Validate(code, uint64(step), secret) {
			return step
		}
	}
	return -1
}

type Enrollment struct {
	Secret string `json:"secret"`
	Ticket string `json:"ticket"`
	QRPNG  []byte `json:"qr_png"`
}

func enrollmentQR(email, secret string) ([]byte, error) {
	const issuer = "AdminPort"
	uri := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + email}
	uri.RawQuery = url.Values{"issuer": {issuer}, "secret": {secret}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}.Encode()
	key, err := otp.NewKeyFromURL(uri.String())
	if err != nil {
		return nil, err
	}
	image, err := key.Image(240, 240)
	if err != nil {
		return nil, err
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image); err != nil {
		return nil, err
	}
	return pngBytes.Bytes(), nil
}

type FactorStatus struct {
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
}

func (s *Sessions) FactorStatus(ctx context.Context) (FactorStatus, error) {
	account, err := queries.New(s.db).LoginAccount(ctx)
	return FactorStatus{Available: s.box != nil, Enabled: account.Mfa}, err
}

func (s *Sessions) BeginEnrollment(ctx context.Context, device string, password []byte) (Enrollment, error) {
	if s.box == nil {
		return Enrollment{}, ErrDisabled
	}
	if !s.enter(time.Now()) {
		return Enrollment{}, ErrLimited
	}
	defer func() { <-s.slots }()
	q := queries.New(s.db)
	account, err := q.LoginAccount(ctx)
	if err != nil {
		return Enrollment{}, err
	}
	ok := verify(password, account.PasswordHash) && !account.Mfa
	s.outcome(time.Now(), ok)
	if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "mfa.begin", Succeeded: ok}); err != nil {
		return Enrollment{}, err
	}
	if !ok {
		return Enrollment{}, ErrInvalid
	}
	var pending [28]byte
	binary.BigEndian.PutUint64(pending[:8], uint64(time.Now().Add(5*time.Minute).Unix()))
	rand.Read(pending[8:])
	secret := secretFormat.EncodeToString(pending[8:])
	qr, err := enrollmentQR(account.Email, secret)
	if err != nil {
		return Enrollment{}, err
	}
	ticket := s.box.Seal(nil, nil, pending[:], []byte("enroll:"+device))
	return Enrollment{Secret: secret, Ticket: base64.RawURLEncoding.EncodeToString(ticket), QRPNG: qr}, nil
}

func (s *Sessions) ConfirmEnrollment(ctx context.Context, device, token, ticket, code string) ([]string, error) {
	if s.box == nil {
		return nil, ErrDisabled
	}
	encoded, err := base64.RawURLEncoding.DecodeString(ticket)
	if err != nil {
		return nil, ErrInvalid
	}
	pending, err := s.box.Open(nil, nil, encoded, []byte("enroll:"+device))
	if err != nil || len(pending) != 28 || int64(binary.BigEndian.Uint64(pending[:8])) <= time.Now().Unix() {
		return nil, ErrInvalid
	}
	secret := pending[8:]
	q := queries.New(s.db)
	step := stepFor(secretFormat.EncodeToString(secret), code, time.Now(), -1)
	if step < 0 {
		if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "mfa.enroll", Succeeded: false}); err != nil {
			return nil, err
		}
		return nil, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q = q.WithTx(tx)
	account, err := q.LockAccount(ctx)
	if err != nil {
		return nil, err
	}
	current, err := touch(ctx, q, token)
	if err != nil {
		return nil, err
	}
	if current != device || account.Mfa {
		return nil, ErrSession
	}
	sealed := s.box.Seal(nil, nil, secret, []byte("adminport:totp:1"))
	if err := q.SetFactor(ctx, queries.SetFactorParams{TotpCiphertext: sealed, TotpLastStep: step}); err != nil {
		return nil, err
	}
	if err := q.ClearCodes(ctx); err != nil {
		return nil, err
	}
	codes := make([]string, 10)
	for i := range codes {
		var raw [16]byte
		rand.Read(raw[:])
		codes[i] = secretFormat.EncodeToString(raw[:])
		digest := sha256.Sum256([]byte(codes[i]))
		if err := q.SaveCode(ctx, digest[:]); err != nil {
			return nil, err
		}
	}
	if err := q.RevokeAll(ctx); err != nil {
		return nil, err
	}
	if err := q.RecordAuth(ctx, queries.RecordAuthParams{Action: "mfa.enroll", Succeeded: true}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return codes, nil
}

// Called with the singleton row locked. The challenge and new session commit
// together, so two simultaneous logins cannot consume the same code.
func (s *Sessions) factor(ctx context.Context, q *queries.Queries, code string) (bool, error) {
	if len(code) == 26 {
		digest := sha256.Sum256([]byte(code))
		n, err := q.ConsumeCode(ctx, digest[:])
		if err != nil || n != 1 {
			return false, err
		}
		if err := q.RevokeAll(ctx); err != nil {
			return false, err
		}
		return true, q.RecordAuth(ctx, queries.RecordAuthParams{Action: "mfa.recovery", Succeeded: true})
	}
	if s.box == nil {
		return false, ErrDisabled
	}
	f, err := q.Factor(ctx)
	if err != nil {
		return false, err
	}
	secret, err := s.box.Open(nil, nil, f.TotpCiphertext, []byte("adminport:totp:1"))
	if err != nil {
		return false, ErrDisabled
	}
	step := stepFor(secretFormat.EncodeToString(secret), code, time.Now(), f.TotpLastStep)
	if step < 0 {
		return false, nil
	}
	return true, q.SetFactor(ctx, queries.SetFactorParams{TotpCiphertext: f.TotpCiphertext, TotpLastStep: step})
}
