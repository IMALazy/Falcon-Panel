package panel

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"falcon-panel/internal/https"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/store"
)

const domainKey = "domain"

// StartHTTPS picks up the domain that was set before.
func (p *Panel) StartHTTPS(ctx context.Context) {
	d, err := p.Store.Setting(ctx, domainKey)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("cannot read the domain", "err", err)
	}
	if d != "" {
		p.HTTPS.Use(d)
	}
}

func (p *Panel) domainStatus(w http.ResponseWriter, _ *http.Request, _ *request) error {
	return httpx.OK(w, p.HTTPS.Status())
}

func (p *Panel) setDomain(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Domain string `json:"domain"` // empty turns HTTPS off
		Agree  bool   `json:"agree"`  // to the certificate authority's terms
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	domain := ""
	if strings.TrimSpace(in.Domain) != "" {
		var ok bool
		if domain, ok = https.Clean(in.Domain); !ok {
			return httpx.Bad("bad_domain")
		}
		if !in.Agree {
			return httpx.Bad("terms_required")
		}
	}
	if err := p.Store.SetSetting(r.Context(), domainKey, domain); err != nil {
		return err
	}
	q.note = domain
	// The answer may travel over the connection that is about to close.
	httpx.NoContent(w)
	http.NewResponseController(w).Flush()
	go p.HTTPS.Use(domain)
	return nil
}

// toHTTPS sends browsers that use the domain without encryption to the
// encrypted address. The machine's own address keeps working as a way in.
func (p *Panel) toHTTPS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil && p.HTTPS != nil {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if d := p.HTTPS.Active(); d != "" && strings.EqualFold(host, d) {
				http.Redirect(w, r, "https://"+d+r.URL.RequestURI(), http.StatusTemporaryRedirect)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
