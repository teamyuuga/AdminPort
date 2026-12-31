package auth

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/pquerna/otp/hotp"
)

func TestStepWindow(t *testing.T) {
	secret := secretFormat.EncodeToString([]byte("synthetic-test-value"))
	now := time.Unix(30000, 0)
	for _, step := range []int64{998, 999, 1000, 1001, 1002} {
		code, err := hotp.GenerateCode(secret, uint64(step))
		if err != nil {
			t.Fatal(err)
		}
		want := step
		if step < 999 || step > 1001 {
			want = -1
		}
		if stepFor(secret, code, now, -1) != want || stepFor(secret, code, now, step) != -1 {
			t.Fatal("unexpected TOTP window or replay")
		}
	}
}

func TestPrivateKeyFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX service key permissions")
	}
	s := NewSessions(nil)
	path := filepath.Join(t.TempDir(), "test.key")
	if err := os.WriteFile(path, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfigureMFA(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if s.ConfigureMFA(path) == nil {
		t.Fatal("accepted publicly readable key file")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 31); err != nil {
		t.Fatal(err)
	}
	if s.ConfigureMFA(path) == nil {
		t.Fatal("accepted truncated key")
	}
}
