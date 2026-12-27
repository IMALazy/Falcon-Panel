// Package auth hashes passwords and slows down password guessing.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// OWASP's argon2id baseline. Low memory matters here: the panel shares its
// machine with Minecraft.
const (
	memKiB  = 19 * 1024
	passes  = 2
	threads = 1
	keyLen  = 32
)

// Each hash needs 19 MiB, so a burst of logins must queue instead of piling up.
var slots = make(chan struct{}, 2)

func derive(pw string, salt []byte, t, m uint32, p uint8, n uint32) []byte {
	slots <- struct{}{}
	defer func() {
		<-slots
		// Hand the working memory back now. Sign-ins are rare, and Go would
		// otherwise hold on to it for minutes.
		go debug.FreeOSMemory()
	}()
	return argon2.IDKey([]byte(pw), salt, t, m, p, n)
}

func Hash(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memKiB, passes, threads,
		b.EncodeToString(salt), b.EncodeToString(derive(pw, salt, passes, memKiB, threads, keyLen)))
}

func Verify(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var v int
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || t == 0 || p == 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(want, derive(pw, salt, t, m, p, uint32(len(want)))) == 1
}

// Limiter blocks a key after max failures until window has passed since the
// last one.
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	seen   map[string]*attempts
}

type attempts struct {
	n    int
	last time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, now: time.Now, seen: map[string]*attempts{}}
}

// Take counts an attempt before the password is checked, so parallel guesses
// cannot slip past. Call Reset when the attempt succeeds. When blocked, it
// returns how long to wait.
func (l *Limiter) Take(key string) (wait time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.seen) > 10000 {
		for k, a := range l.seen {
			if now.Sub(a.last) >= l.window {
				delete(l.seen, k)
			}
		}
	}
	a := l.seen[key]
	if a == nil || now.Sub(a.last) >= l.window {
		a = &attempts{}
		l.seen[key] = a
	}
	if a.n >= l.max {
		return l.window - now.Sub(a.last), false
	}
	a.n++
	a.last = now
	return 0, true
}

func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key)
}
