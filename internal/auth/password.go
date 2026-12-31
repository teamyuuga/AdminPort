package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// HashPassword encodes the Argon2id parameters and a fresh salt with each
// digest so future upgrades can recognize hashes that need replacing.
func HashPassword(password []byte) (string, error) {
	n := utf8.RuneCount(password)
	if !utf8.Valid(password) || n < 15 || n > 128 {
		return "", errors.New("password must contain 15 to 128 characters")
	}
	const memoryKiB, passes, threads = 32 * 1024, 3, 1
	var salt [16]byte
	rand.Read(salt[:])
	key := argon2.IDKey(password, salt[:], passes, memoryKiB, threads, 32)
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, passes, threads, encode(salt[:]), encode(key)), nil
}
