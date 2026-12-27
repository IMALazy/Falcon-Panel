package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
)

// Sharing puts a log on mclo.gs, a public site, so that others can help with
// it. That only happens when someone asks, and they have seen what is sent.

const maxShared = 10 << 20 // more is cut off by mclo.gs

var (
	sharedID    = regexp.MustCompile(`^\w{1,32}$`)
	sharedToken = regexp.MustCompile(`^\w{1,128}$`)
)

type logSite struct {
	http *http.Client
	url  string
}

func mclogs() logSite {
	return logSite{&http.Client{Timeout: time.Minute}, "https://api.mclo.gs"}
}

type sharedLog struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Token   string `json:"token"` // lets whoever has it delete the log
	Expires int64  `json:"expires"`
}

func (l logSite) call(ctx context.Context, method, path, token string, in, out any) error {
	fail := func(why string) error {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "share_failed", Detail: why}
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.url+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", fetch.UserAgent)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := l.http.Do(req)
	if err != nil {
		return fail("")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return fail("")
	}
	var r struct {
		Success bool
		Error   string
	}
	if json.Unmarshal(b, &r) != nil || !r.Success {
		if r.Error == "" {
			r.Error = fmt.Sprintf("HTTP %d", res.StatusCode)
		}
		return fail(r.Error)
	}
	if out != nil && json.Unmarshal(b, out) != nil {
		return fail("")
	}
	return nil
}

// shareLog takes the text itself, exactly as it was shown to the person.
func (p *Panel) shareLog(w http.ResponseWriter, r *http.Request, q *request) error {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxShared))
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return httpx.Bad("bad_request")
	}
	var s sharedLog
	if err := p.logs.call(r.Context(), "POST", "/1/log", "", map[string]string{"content": string(b), "source": "Falcon Panel"}, &s); err != nil {
		return err
	}
	if !sharedID.MatchString(s.ID) {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "share_failed"}
	}
	s.URL = "https://mclo.gs/" + s.ID
	q.note = s.URL
	return httpx.OK(w, s)
}

func (p *Panel) unshareLog(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if !sharedID.MatchString(in.ID) || !sharedToken.MatchString(in.Token) {
		return httpx.Bad("bad_request")
	}
	if err := p.logs.call(r.Context(), "DELETE", "/1/log/"+in.ID, in.Token, nil, nil); err != nil {
		return err
	}
	q.note = "https://mclo.gs/" + in.ID
	return httpx.NoContent(w)
}
