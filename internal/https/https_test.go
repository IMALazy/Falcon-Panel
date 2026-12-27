package https

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"panel.example.com": "panel.example.com", " https://Panel.Example.com:443/x ": "panel.example.com", "a.b.": "",
		"example": "", "1.2.3.4": "", "localhost": "", "a b.com": "", "-a.com": "", "": "", "panel.example.com.": "panel.example.com",
	} {
		got, ok := Clean(in)
		if ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
}

func TestReason(t *testing.T) {
	for s, want := range map[string]string{
		"HTTP 429 urn:ietf:params:acme:error:rateLimited - too many failed authorizations":   "rate_limit",
		"HTTP 400 urn:ietf:params:acme:error:dns - DNS problem: NXDOMAIN looking up A for x": "dns",
		"HTTP 400 urn:ietf:params:acme:error:connection - Timeout during connect":            "unreachable",
		"HTTP 403 urn:ietf:params:acme:error:unauthorized - Invalid response":                "unreachable",
		"?": "other",
	} {
		if got := reason(errors.New(s)); got != want {
			t.Errorf("%q: %s", s, got)
		}
	}
}

func wait(t *testing.T, m *Manager) Status {
	t.Helper()
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if s := m.Status(); s.State != Working {
			return s
		}
	}
	t.Fatal("still working")
	return Status{}
}

func TestTakenPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	m := New(t.TempDir(), http.NotFoundHandler())
	m.HTTP = l.Addr().String()
	m.Use("panel.example.com")
	if s := m.Status(); s.State != Failed || s.Error != "port_80" || m.Active() != "" {
		t.Fatalf("%+v", s)
	}
	m.Use("")
	if s := m.Status(); s.State != Off {
		t.Fatalf("%+v", s)
	}
}

// FALCON_TEST_ACME names the directory address of a local Pebble server whose
// checks reach ports 5002 (HTTP) and 5001 (TLS); FALCON_TEST_ACME_ROOT is the
// certificate Pebble itself uses.
func TestRealCertificate(t *testing.T) {
	ca := os.Getenv("FALCON_TEST_ACME")
	if ca == "" {
		t.Skip("FALCON_TEST_ACME is not set")
	}
	pem, err := os.ReadFile(os.Getenv("FALCON_TEST_ACME_ROOT"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	dir := t.TempDir()
	start := func(domain string) *Manager {
		m := New(dir, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "panel "+r.Proto) }))
		m.Authority, m.Roots, m.HTTP, m.HTTPS = ca, pool, "127.0.0.1:5002", "127.0.0.1:5001"
		t.Cleanup(m.Close)
		m.Use(domain)
		return m
	}
	const domain = "panel.falcon.test"
	m := start(domain)
	if s := wait(t, m); s.State != On {
		t.Fatalf("%+v", s)
	}
	c := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{ServerName: domain, InsecureSkipVerify: true}, // Pebble's root changes at every start
		DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
			_, port, _ := net.SplitHostPort(a)
			return new(net.Dialer).DialContext(ctx, n, net.JoinHostPort("127.0.0.1", map[string]string{"80": "5002", "443": "5001"}[port]))
		},
	}}
	res, err := c.Get("http://" + domain + "/x?y=1")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if string(b) != "panel HTTP/1.1" || res.Request.URL.String() != "https://"+domain+"/x?y=1" || res.TLS.PeerCertificates[0].DNSNames[0] != domain {
		t.Fatalf("%s %s", b, res.Request.URL)
	}
	// A restart uses the stored certificate; the authority may be away.
	m.Close()
	m = start(domain)
	if s := wait(t, m); s.State != On {
		t.Fatalf("after a restart: %+v", s)
	}
	m.Use("tidak-ada.falcon.invalid")
	if s := wait(t, m); s.State != Failed {
		t.Fatalf("a domain nobody owns: %+v", s)
	} else {
		t.Log(s.Error, s.Detail)
	}
}
