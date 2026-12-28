package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"testing"
	"time"
)

// The examples of RFC 6238, cut to six digits.
func TestCodes(t *testing.T) {
	secret := secretEncoding.EncodeToString([]byte("12345678901234567890"))
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		step, ok := CheckCode(secret, want[:3]+" "+want[3:], time.Unix(at, 0))
		if !ok || step != at/30 {
			t.Errorf("%d: %v %d", at, ok, step)
		}
	}
	if _, ok := CheckCode(secret, "287082", time.Unix(59+61, 0)); ok {
		t.Error("an old code still works")
	}
	if _, ok := CheckCode("", "287082", time.Unix(59, 0)); ok {
		t.Error("an empty secret was accepted")
	}
	c := RecoveryCodes()
	if len(c) != recoveryCodes || CleanRecovery(" "+c[0][:5]+" "+c[0][6:]) != c[0] {
		t.Error(c)
	}
}

func TestPasskeys(t *testing.T) {
	const origin, host = "https://panel.example.com", "panel.example.com"
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	key, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	id := []byte("kunci")
	client := func(kind, challenge, origin string) []byte {
		return fmt.Appendf(nil, `{"type":%q,"challenge":%q,"origin":%q}`, kind, challenge, origin)
	}
	data := func(host string, flags byte, count uint32) []byte {
		h := sha256.Sum256([]byte(host))
		return binary.BigEndian.AppendUint32(append(h[:], flags), count)
	}
	made := data(host, flagPresent|flagVerified|flagKey, 0)
	made = append(append(append(made, make([]byte, 16)...), 0, byte(len(id))), id...)
	if _, err := CheckNewPasskey("abc", origin, host, client("webauthn.create", "abc", origin), made, id, key); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckNewPasskey("abc", origin, host, client("webauthn.create", "abc", origin), made, []byte("bukan"), key); err == nil {
		t.Fatal("another name was accepted")
	}

	sign := func(c, d []byte) []byte {
		h := sha256.Sum256(c)
		sum := sha256.Sum256(append(append([]byte{}, d...), h[:]...))
		s, _ := ecdsa.SignASN1(rand.Reader, priv, sum[:])
		return s
	}
	both := byte(flagPresent | flagVerified)
	for name, x := range map[string]struct {
		client, data []byte
		before       uint32
		good         bool
	}{
		"right":           {client("webauthn.get", "abc", origin), data(host, both, 0), 0, true},
		"counted":         {client("webauthn.get", "abc", origin), data(host, both, 8), 7, true},
		"a copied key":    {client("webauthn.get", "abc", origin), data(host, both, 7), 7, false},
		"another site":    {client("webauthn.get", "abc", "https://evil.example"), data(host, both, 0), 0, false},
		"other host":      {client("webauthn.get", "abc", origin), data("evil.example", both, 0), 0, false},
		"other question":  {client("webauthn.get", "xyz", origin), data(host, both, 0), 0, false},
		"made, not used":  {client("webauthn.create", "abc", origin), data(host, both, 0), 0, false},
		"nobody verified": {client("webauthn.get", "abc", origin), data(host, flagPresent, 0), 0, false},
	} {
		_, err := CheckPasskey("abc", origin, host, x.client, x.data, sign(x.client, x.data), key, x.before)
		if (err == nil) != x.good {
			t.Errorf("%s: %v", name, err)
		}
	}
	c, d := client("webauthn.get", "abc", origin), data(host, both, 0)
	s := sign(c, d)
	if _, err := CheckPasskey("abc", origin, host, client("webauthn.get", "abc", origin+" "), d, s, key, 0); err == nil {
		t.Error("changed data was accepted")
	}
	s[len(s)-1] ^= 1
	if _, err := CheckPasskey("abc", origin, host, c, d, s, key, 0); err == nil {
		t.Error("a broken signature was accepted")
	}
}
