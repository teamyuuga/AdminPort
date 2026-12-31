package auth

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestPasswordLimits(t *testing.T) {
	for _, password := range [][]byte{nil, []byte(strings.Repeat("é", 14)),
		[]byte(strings.Repeat("a", 129)), bytes.Repeat([]byte{0xff}, 20)} {
		if hash, err := HashPassword(password); err == nil || hash != "" {
			t.Fatal("accepted invalid password")
		}
	}
	for _, n := range []int{15, 128} {
		if _, err := HashPassword([]byte(strings.Repeat("é", n))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSaltAndDigest(t *testing.T) {
	password := []byte("  synthetic password  ")
	var previous []byte
	for range 2 {
		hash, err := HashPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		fields := strings.Split(hash, "$")
		if len(fields) != 6 || fields[0] != "" || fields[1] != "argon2id" ||
			fields[2] != "v=19" || fields[3] != "m=32768,t=3,p=1" {
			t.Fatal("unexpected password format")
		}
		salt, err := base64.RawStdEncoding.DecodeString(fields[4])
		if err != nil || len(salt) != 16 || bytes.Equal(salt, previous) {
			t.Fatal("invalid or reused salt")
		}
		previous = salt
		digest, err := base64.RawStdEncoding.DecodeString(fields[5])
		if err != nil || !bytes.Equal(digest, argon2.IDKey(password, salt, 3, 32768, 1, 32)) {
			t.Fatal("stored digest does not match original password")
		}
	}
}
