package panel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
)

// Mod descriptions show pictures from anywhere. The panel fetches those, so
// that opening one does not tell strangers who is looking, and so that the
// page needs no permission to load things from every site there is.

const (
	maxPicture  = 8 << 20
	picturesNow = 12 // fetched at a time
)

func pictureClient() *http.Client {
	c := alertClient() // which cannot reach the panel's own network
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || r.URL.Scheme != "https" {
			return errors.New("redirected too often, or to an unencrypted address")
		}
		return nil
	}
	return c
}

func (p *Panel) picture(w http.ResponseWriter, r *http.Request, _ *request) error {
	u, err := webhook(r.URL.Query().Get("url")) // the same rules: https, no password
	if err != nil {
		return httpx.Bad("bad_request")
	}
	missing := httpx.Err(http.StatusNotFound, "not_found")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	select {
	case p.fetching <- struct{}{}:
		defer func() { <-p.fetching }()
	case <-ctx.Done():
		return missing
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return httpx.Bad("bad_request")
	}
	req.Header.Set("User-Agent", fetch.UserAgent)
	res, err := p.pictures.Do(req)
	if err != nil {
		return missing
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > maxPicture {
		return missing
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxPicture+1))
	if err != nil || len(b) > maxPicture {
		return missing
	}
	// Told by its bytes. SVG is left out, as it can carry scripts.
	kind := http.DetectContentType(b)
	switch kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return missing
	}
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, max-age=86400")
	_, err = w.Write(b)
	return err
}
