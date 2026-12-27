package tunnel

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	alpn = "falcon-node/1"
	// Protocol changes when a panel and a node of different ages would
	// misunderstand each other.
	Protocol = 1

	handshakeTime = 15 * time.Second
	codePrefix    = "falcon1_"
)

var (
	ErrRefused = errors.New("the panel does not know this machine (any more)")
	ErrCode    = errors.New("the join code is wrong, used already, or older than an hour")
	ErrVersion = errors.New("the panel and this machine run different Falcon versions; update both")
	ErrPanel   = errors.New("this is not the panel the join code came from")
	errBadCode = errors.New("that is not a join code; copy it again from the panel")
)

// Code is what an admin copies to a new machine.
type Code struct {
	Addresses []string `json:"a"`
	Token     string   `json:"t"`
	Pin       string   `json:"p"`
}

func (c Code) String() string {
	b, _ := json.Marshal(c)
	return codePrefix + base64.RawURLEncoding.EncodeToString(b)
}

func ParseCode(s string) (c Code, err error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), codePrefix)
	if !ok {
		return c, errBadCode
	}
	b, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || json.Unmarshal(b, &c) != nil || len(c.Addresses) == 0 || c.Token == "" || len(c.Pin) != 64 {
		return c, errBadCode
	}
	return c, nil
}

// Hello is the first message of a node: either with a join token, or with the
// id and secret it was given for one.
type Hello struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Token    string `json:"token,omitempty"`
	ID       string `json:"id,omitempty"`
	Secret   string `json:"secret,omitempty"`
}

// Welcome is the panel's answer.
type Welcome struct {
	Error  string `json:"error,omitempty"` // refused, code or version
	ID     string `json:"id,omitempty"`
	Secret string `json:"secret,omitempty"` // only for a new node
}

func writeMessage(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...))
	return err
}

func readMessage(r io.Reader, v any) error {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(n[:])
	if size > 64<<10 {
		return errors.New("message is too long")
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(r, b); err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Connect opens a node's connection to the panel and introduces it. The
// result is ready for Serve.
func Connect(ctx context.Context, address, pin string, h Hello) (net.Conn, Welcome, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTime)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{alpn},
		// The certificate signs itself. The pin says which one is right.
		InsecureSkipVerify: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			sum := sha256.Sum256(s.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(pin)) != 1 {
				return ErrPanel
			}
			return nil
		},
	}}
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, Welcome{}, err
	}
	fail := func(err error) (net.Conn, Welcome, error) {
		conn.Close()
		return nil, Welcome{}, err
	}
	if conn.(*tls.Conn).ConnectionState().NegotiatedProtocol != alpn {
		return fail(ErrPanel)
	}
	conn.SetDeadline(time.Now().Add(handshakeTime))
	h.Protocol = Protocol
	if err := writeMessage(conn, h); err != nil {
		return fail(err)
	}
	var w Welcome
	if err := readMessage(conn, &w); err != nil {
		return fail(fmt.Errorf("the panel did not answer: %w", err))
	}
	switch w.Error {
	case "":
	case "code":
		return fail(ErrCode)
	case "version":
		return fail(ErrVersion)
	default:
		return fail(ErrRefused)
	}
	conn.SetDeadline(time.Time{})
	return conn, w, nil
}
