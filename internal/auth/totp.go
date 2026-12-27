package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Codes of authenticator apps, as in RFC 6238: SHA-1, six digits, 30 seconds.
// Many apps ignore any other choice, so there is none.

const stepSeconds = 30

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret makes the secret an authenticator app and Falcon share.
func NewSecret() string {
	b := make([]byte, 20)
	rand.Read(b)
	return secretEncoding.EncodeToString(b)
}

// SecretURL is what the QR code for an authenticator app says.
func SecretURL(secret, account, issuer string) string {
	q := url.Values{"secret": {secret}, "issuer": {issuer}}
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + q.Encode()
}

func code(key []byte, step int64) string {
	h := hmac.New(sha1.New, key)
	binary.Write(h, binary.BigEndian, step)
	sum := h.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// CheckCode finds the time step a code belongs to. The one before and the one
// after count too, for clocks that are a little off.
func CheckCode(secret, given string, now time.Time) (step int64, ok bool) {
	key, err := secretEncoding.DecodeString(secret)
	given = strings.ReplaceAll(strings.TrimSpace(given), " ", "")
	if err != nil || len(key) < 16 || len(given) != 6 {
		return 0, false
	}
	at := now.Unix() / stepSeconds
	for s := at - 1; s <= at+1; s++ {
		if subtle.ConstantTimeCompare([]byte(code(key, s)), []byte(given)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

const recoveryCodes = 8

// RecoveryCodes are for when the phone is lost. Each works once.
func RecoveryCodes() []string {
	out := make([]string, recoveryCodes)
	for i := range out {
		t := strings.ToLower(rand.Text())
		out[i] = t[:5] + "-" + t[5:10]
	}
	return out
}

// CleanRecovery undoes how people type a code: capitals, spaces, no dash.
func CleanRecovery(s string) string {
	s = strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(s))
	if len(s) != 10 {
		return ""
	}
	return s[:5] + "-" + s[5:]
}
