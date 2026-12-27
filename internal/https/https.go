// Package https gives the panel a trusted certificate for its own domain.
package https

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/caddyserver/certmagic"
	"go.uber.org/zap"
)

type State string

const (
	Off     State = "off"
	Working State = "working"
	On      State = "on"
	Failed  State = "failed"
)

type Status struct {
	Domain string `json:"domain"`
	State  State  `json:"state"`
	Error  string `json:"error,omitempty"` // code
	Detail string `json:"detail,omitempty"`
}

type Manager struct {
	Dir     string // for certificates
	Handler http.Handler
	// The rest is only set by tests.
	Authority string
	Roots     *x509.CertPool
	HTTP      string
	HTTPS     string

	mu     sync.Mutex
	status Status
	stop   func()
}

func New(dir string, h http.Handler) *Manager {
	return &Manager{Dir: filepath.Join(dir, "certificates"), Handler: h, Authority: certmagic.LetsEncryptProductionCA, HTTP: ":80", HTTPS: ":443", status: Status{State: Off}}
}

var goodDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// Clean checks a domain and removes what people paste around it.
func Clean(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s, _, _ = strings.Cut(s, "/")
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimSuffix(s, ".")
	return s, len(s) <= 253 && goodDomain.MatchString(s)
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Active returns the domain if it works, or "".
func (m *Manager) Active() string {
	if s := m.Status(); s.State == On {
		return s.Domain
	}
	return ""
}

func (m *Manager) set(s Status) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.status.Domain == s.Domain || s.State == Off || s.State == Working {
		m.status = s
	}
}

// Close stops serving over HTTPS.
func (m *Manager) Close() {
	m.mu.Lock()
	stop := m.stop
	m.stop = nil
	m.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// Use switches to a domain, or turns HTTPS off for "". It returns at once;
// Status tells how it went. The panel's normal port is not affected.
func (m *Manager) Use(domain string) {
	m.Close()
	if domain == "" {
		m.set(Status{State: Off})
		return
	}
	m.set(Status{Domain: domain, State: Working})
	fail := func(code string, err error) {
		slog.Warn("HTTPS is not working", "domain", domain, "reason", code, "err", err)
		m.set(Status{Domain: domain, State: Failed, Error: code, Detail: err.Error()})
	}
	plain, err := net.Listen("tcp", m.HTTP)
	if err != nil {
		fail("port_80", err)
		return
	}
	secure, err := net.Listen("tcp", m.HTTPS)
	if err != nil {
		plain.Close()
		fail("port_443", err)
		return
	}

	quiet := zap.NewNop()
	base := certmagic.Config{Storage: &certmagic.FileStorage{Path: m.Dir}, Logger: quiet}
	var cfg *certmagic.Config
	cache := certmagic.NewCache(certmagic.CacheOptions{GetConfigForCert: func(certmagic.Certificate) (*certmagic.Config, error) { return cfg, nil }, Logger: quiet})
	cfg = certmagic.New(cache, base)
	_, httpPort, _ := net.SplitHostPort(plain.Addr().String())
	_, httpsPort, _ := net.SplitHostPort(secure.Addr().String())
	issuer := certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
		CA: m.Authority, TestCA: m.Authority, TrustedRoots: m.Roots, Agreed: true, Logger: quiet,
		AltHTTPPort: atoi(httpPort), AltTLSALPNPort: atoi(httpsPort),
	})
	cfg.Issuers = []certmagic.Issuer{silent{issuer}}

	redirect := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.Active() == "" {
			// Without a certificate yet, sending people on would lead nowhere.
			m.Handler.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, "https://"+domain+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	})
	tls := cfg.TLSConfig()
	tls.NextProtos = append([]string{"h2", "http/1.1"}, tls.NextProtos...)
	a := &http.Server{Handler: issuer.HTTPChallengeHandler(redirect), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	b := &http.Server{Handler: m.Handler, TLSConfig: tls, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, ErrorLog: slog.NewLogLogger(slog.DiscardHandler, 0)}
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.stop = func() {
		cancel()
		a.Close()
		b.Close()
		cache.Stop()
	}
	m.mu.Unlock()
	go a.Serve(plain)
	go b.ServeTLS(secure, "", "")
	go func() {
		// Let's Encrypt allows only a few failures an hour, so this is tried
		// once; the admin tries again after fixing what is wrong.
		once, done := context.WithTimeout(ctx, 3*time.Minute)
		defer done()
		if err := cfg.ManageSync(once, []string{domain}); err != nil {
			if ctx.Err() == nil {
				fail(reason(err), err)
			}
			return
		}
		slog.Info("HTTPS is on", "domain", domain)
		m.set(Status{Domain: domain, State: On})
	}()
}

// silent keeps certmagic from asking for an email address on the terminal,
// which it does whenever it is told to try only once.
type silent struct{ *certmagic.ACMEIssuer }

func (s silent) PreCheck(ctx context.Context, names []string, _ bool) error {
	return s.ACMEIssuer.PreCheck(ctx, names, false)
}

func atoi(s string) (n int) {
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return
}

// reason sorts an error from the certificate authority into something the
// interface can explain.
func reason(err error) string {
	s := strings.ToLower(err.Error())
	var dns *net.DNSError
	switch {
	case strings.Contains(s, "ratelimited") || strings.Contains(s, "too many"):
		return "rate_limit"
	case strings.Contains(s, "nxdomain") || strings.Contains(s, "no valid a records") || strings.Contains(s, "urn:ietf:params:acme:error:dns"):
		return "dns"
	case strings.Contains(s, "urn:ietf:params:acme:error:connection") || strings.Contains(s, "unauthorized") || strings.Contains(s, "timeout during connect"):
		return "unreachable"
	case errors.As(err, &dns) || errors.Is(err, context.DeadlineExceeded):
		return "authority"
	}
	return "other"
}
