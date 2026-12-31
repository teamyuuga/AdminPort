package auth

import (
	"testing"
	"time"
)

func TestHashBudgetAndCooldown(t *testing.T) {
	s := NewSessions(nil)
	now := time.Unix(1000, 0)
	if !s.enter(now) || !s.enter(now) || s.enter(now) {
		t.Fatal("must admit at most two password checks")
	}
	<-s.slots
	<-s.slots
	s.outcome(now, false)
	if s.enter(now.Add(249 * time.Millisecond)) {
		t.Fatal("failed login did not trigger cooldown")
	}
	now = now.Add(250 * time.Millisecond)
	if !s.enter(now) {
		t.Fatal("throttled attempts extended the cooldown")
	}
	<-s.slots
	s.outcome(now, false)
	if s.enter(now.Add(499 * time.Millisecond)) {
		t.Fatal("cooldown did not increase")
	}
	s.outcome(now, true)
	if !s.enter(now) {
		t.Fatal("successful login did not reset failures")
	}
}

func TestVerifyPassword(t *testing.T) {
	password := []byte("a synthetic passphrase")
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if !verify(password, hash) || verify([]byte("wrong"), hash) ||
		verify(password, "$argon2id$v=19$m=999999999,t=3,p=1$a$b") || verify(password, "") {
		t.Fatal("password verification failed")
	}
}
