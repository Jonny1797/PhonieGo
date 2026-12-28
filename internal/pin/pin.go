// Package pin hashes the PIN that protects the web UI's changing functions,
// makes the token a browser keeps after unlocking, and slows down guessing.
package pin

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	scheme     = "pbkdf2-sha256"
	iterations = 100_000
	keyLen     = 32
)

// ErrInvalid says what a PIN must look like.
var ErrInvalid = errors.New("a PIN has 4 to 8 digits")

// Valid checks the form of a new PIN.
func Valid(pin string) error {
	if len(pin) < 4 || len(pin) > 8 {
		return ErrInvalid
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			return ErrInvalid
		}
	}
	return nil
}

// Hash returns the PIN as it is stored: salted and slow to compute, as
// "pbkdf2-sha256$iterations$salt$hash".
func Hash(pin string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pin, salt, iterations, keyLen)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("%s$%d$%s$%s", scheme, iterations, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

func parse(hash string) (iter int, salt, key []byte, err error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != scheme {
		return 0, nil, nil, errors.New("not a PIN hash")
	}
	if iter, err = strconv.Atoi(parts[1]); err != nil || iter < 1 {
		return 0, nil, nil, errors.New("not a PIN hash")
	}
	enc := base64.RawStdEncoding
	if salt, err = enc.DecodeString(parts[2]); err != nil {
		return 0, nil, nil, errors.New("not a PIN hash")
	}
	if key, err = enc.DecodeString(parts[3]); err != nil || len(key) == 0 {
		return 0, nil, nil, errors.New("not a PIN hash")
	}
	return iter, salt, key, nil
}

// ValidHash says whether hash was made by Hash.
func ValidHash(hash string) error {
	_, _, _, err := parse(hash)
	return err
}

// Check says whether pin belongs to hash.
func Check(hash, pin string) bool {
	iter, salt, key, err := parse(hash)
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pin, salt, iter, len(key))
	return err == nil && subtle.ConstantTimeCompare(got, key) == 1
}

// Token is what an unlocked browser keeps. It follows from the stored hash,
// so it survives a restart and stops working when the PIN changes, but it
// doesn't reveal the PIN or the hash.
func Token(hash string) string {
	m := hmac.New(sha256.New, []byte(hash))
	m.Write([]byte("phoniego unlocked browser"))
	return hex.EncodeToString(m.Sum(nil))
}

// TokenValid compares a browser's token with the one for hash.
func TokenValid(hash, token string) bool {
	return hash != "" && subtle.ConstantTimeCompare([]byte(Token(hash)), []byte(token)) == 1
}

// Limiter slows down guessing: after freeAttempts wrong PINs in a row, each
// further wrong one doubles the time during which no attempt is accepted.
type Limiter struct {
	mu    sync.Mutex
	fails int
	until time.Time
}

const (
	freeAttempts = 3
	firstDelay   = 5 * time.Second
	maxDelay     = 5 * time.Minute
)

// Wait is how long from now no attempt is accepted, 0 if one is.
func (l *Limiter) Wait(now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Before(l.until) {
		return l.until.Sub(now)
	}
	return 0
}

// Failed records a wrong attempt.
func (l *Limiter) Failed(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails++
	if l.fails >= freeAttempts {
		d := firstDelay
		for i := freeAttempts; i < l.fails && d < maxDelay; i++ {
			d *= 2
		}
		l.until = now.Add(min(d, maxDelay))
	}
}

// Succeeded forgets earlier wrong attempts.
func (l *Limiter) Succeeded() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails, l.until = 0, time.Time{}
}
