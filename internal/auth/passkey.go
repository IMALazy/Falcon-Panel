package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
)

// Passkeys, the part of WebAuthn that Falcon needs. It does not ask for proof
// of which device made a key, so there is no certificate to look at, and the
// browser hands over the public key in a plain format.

var ErrPasskey = errors.New("the passkey answer is not right")

const (
	flagPresent  = 1 << 0
	flagVerified = 1 << 2 // by fingerprint, face or PIN
	flagKey      = 1 << 6 // a new key follows
)

// Passkey answers come in base64url.
type Encoded []byte

func (e *Encoded) UnmarshalText(b []byte) (err error) {
	*e, err = base64.RawURLEncoding.DecodeString(string(b))
	return err
}

// clientData is what the browser itself says it did, and for whom.
type clientData struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Origin    string `json:"origin"`
	Cross     bool   `json:"crossOrigin"`
}

// Challenge reads which question an answer belongs to.
func Challenge(client []byte) string {
	var c clientData
	json.Unmarshal(client, &c)
	return c.Challenge
}

// checkAnswer looks at what new and used passkeys have in common. It returns
// how often the key says it has been used.
func checkAnswer(kind, challenge, origin, host string, client, data []byte) (count uint32, err error) {
	var c clientData
	if json.Unmarshal(client, &c) != nil || c.Type != kind || c.Origin != origin || c.Cross ||
		challenge == "" || subtle.ConstantTimeCompare([]byte(c.Challenge), []byte(challenge)) != 1 {
		return 0, ErrPasskey
	}
	want := sha256.Sum256([]byte(host))
	if len(data) < 37 || subtle.ConstantTimeCompare(data[:32], want[:]) != 1 {
		return 0, ErrPasskey
	}
	// Only a verified person counts as two steps in one.
	if data[32]&flagPresent == 0 || data[32]&flagVerified == 0 {
		return 0, ErrPasskey
	}
	return binary.BigEndian.Uint32(data[33:37]), nil
}

// CheckNewPasskey accepts a key the browser has just made.
func CheckNewPasskey(challenge, origin, host string, client, data, credential, key []byte) (count uint32, err error) {
	count, err = checkAnswer("webauthn.create", challenge, origin, host, client, data)
	if err != nil {
		return 0, err
	}
	// The name of the key is in there too, after 16 bytes about its maker.
	if data[32]&flagKey == 0 || len(data) < 55 {
		return 0, ErrPasskey
	}
	n := int(binary.BigEndian.Uint16(data[53:55]))
	if n == 0 || n > 1023 || len(data) < 55+n || string(data[55:55+n]) != string(credential) {
		return 0, ErrPasskey
	}
	if _, err := publicKey(key); err != nil {
		return 0, err
	}
	return count, nil
}

// CheckPasskey checks the signature of someone who signs in.
func CheckPasskey(challenge, origin, host string, client, data, signature, key []byte, before uint32) (count uint32, err error) {
	count, err = checkAnswer("webauthn.get", challenge, origin, host, client, data)
	if err != nil {
		return 0, err
	}
	pub, err := publicKey(key)
	if err != nil {
		return 0, err
	}
	about := sha256.Sum256(client)
	signed := append(append([]byte{}, data...), about[:]...)
	sum := sha256.Sum256(signed)
	good := false
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		good = ecdsa.VerifyASN1(k, sum[:], signature)
	case ed25519.PublicKey:
		good = ed25519.Verify(k, signed, signature)
	case *rsa.PublicKey:
		good = rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], signature) == nil
	}
	// A count that does not grow means that the key exists twice. Synced
	// passkeys always say 0.
	if !good || (count != 0 || before != 0) && count <= before {
		return 0, ErrPasskey
	}
	return count, nil
}

func publicKey(der []byte) (any, error) {
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, ErrPasskey
	}
	switch k := k.(type) {
	case *ecdsa.PublicKey:
		if k.Curve == elliptic.P256() {
			return k, nil
		}
	case ed25519.PublicKey:
		return k, nil
	case *rsa.PublicKey:
		if k.N.BitLen() >= 2048 {
			return k, nil
		}
	}
	return nil, ErrPasskey
}
