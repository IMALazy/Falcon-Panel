package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNodeAndBrowserShareAPort(t *testing.T) {
	cert, err := Identity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clients := make(chan *Client, 1)
	l := Listen(raw, cert, func(_ net.Conn, h Hello) (Welcome, func(*Client)) {
		if h.Token != "benar" {
			return Welcome{Error: "code"}, nil
		}
		return Welcome{ID: "n1", Secret: "s"}, func(c *Client) { clients <- c }
	})
	defer l.Close()
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "web") }))
	addr, ctx := raw.Addr().String(), context.Background()

	// A connection that says nothing must not hold up the others.
	silent, _ := net.Dial("tcp", addr)
	defer silent.Close()

	if _, _, err := Connect(ctx, addr, Fingerprint(cert), Hello{Token: "salah"}); !errors.Is(err, ErrCode) {
		t.Fatalf("wrong token: %v", err)
	}
	other, _ := Identity(t.TempDir())
	if _, _, err := Connect(ctx, addr, Fingerprint(other), Hello{Token: "benar"}); !errors.Is(err, ErrPanel) {
		t.Fatalf("another panel's certificate: %v", err)
	}
	conn, w, err := Connect(ctx, addr, Fingerprint(cert), Hello{Token: "benar"})
	if err != nil || w.ID != "n1" || w.Secret != "s" {
		t.Fatalf("%+v %v", w, err)
	}
	go Serve(conn, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "node "+r.URL.Path) }))

	get := func(c *http.Client, url string) string {
		t.Helper()
		res, err := c.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	c := <-clients
	if got := get(&http.Client{Transport: c.Transport()}, "http://node/info"); got != "node /info" {
		t.Fatal(got)
	}
	if got := get(http.DefaultClient, "http://"+addr); got != "web" {
		t.Fatal(got)
	}
	conn.Close()
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the panel did not notice that the node left")
	}
}

func TestIdentityStays(t *testing.T) {
	dir := t.TempDir()
	a, err1 := Identity(dir)
	b, err2 := Identity(dir)
	if err1 != nil || err2 != nil || Fingerprint(a) != Fingerprint(b) {
		t.Fatal("a restart would lock out every node")
	}
}

func TestCode(t *testing.T) {
	in := Code{[]string{"192.168.1.2:8080", "[fe80::1]:8080"}, "token", strings.Repeat("a", 64)}
	out, err := ParseCode("  " + in.String() + "\n")
	if err != nil || out.Token != in.Token || len(out.Addresses) != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	for _, s := range []string{"", "falcon1_", "falcon1_!!", "http://x", in.String()[:30]} {
		if _, err := ParseCode(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}
