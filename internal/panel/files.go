package panel

import (
	"context"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
)

// Unpacking or zipping a big world takes a while.
const longJob = 2 * time.Hour

// pass hands a request to the node unchanged.
func (p *Panel) pass(action string) handler {
	return func(w http.ResponseWriter, r *http.Request, q *request) error {
		return p.forward(w, r, q.server, action, r.URL.RawQuery)
	}
}

// download marks an answer as a file to save. Server files come from users
// and mods: a web page among them must never run at the panel's address,
// where it could act as whoever opens it.
func download(name string) func(*http.Response) error {
	return func(res *http.Response) error {
		if res.StatusCode >= 300 && res.StatusCode != http.StatusNotModified {
			return nil // an error for the interface to explain
		}
		h := res.Header
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		return nil
	}
}

func (p *Panel) downloadFile(w http.ResponseWriter, r *http.Request, q *request) error {
	return p.sendFile(w, r, q, "file", path.Base(path.Clean("/"+r.URL.Query().Get("path"))))
}

func (p *Panel) downloadFolder(w http.ResponseWriter, r *http.Request, q *request) error {
	name := path.Base(path.Clean("/" + r.URL.Query().Get("path")))
	if name == "/" {
		name = q.server.Name
	}
	return p.sendFile(w, r, q, "zip", name+".zip")
}

func (p *Panel) sendFile(w http.ResponseWriter, r *http.Request, q *request, action, name string) error {
	// The panel's own headers would otherwise be sent next to the node's.
	for _, k := range []string{"Content-Security-Policy", "X-Content-Type-Options"} {
		w.Header().Del(k)
	}
	return p.forward(w, r, q.server, action, r.URL.RawQuery, download(name))
}

func (p *Panel) uploadFile(w http.ResponseWriter, r *http.Request, q *request) error {
	q.note = r.URL.Query().Get("path")
	return p.forward(w, r, q.server, "file", r.URL.RawQuery)
}

func (p *Panel) changeFiles(w http.ResponseWriter, r *http.Request, q *request) error {
	var in node.FileOp
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	q.note = strings.Join(strings.Fields(in.Op+" "+in.Path+" "+strings.Join(in.Names, ", ")+" "+in.To), " ")
	ctx, cancel := context.WithTimeout(r.Context(), longJob)
	defer cancel()
	if err := p.call(ctx, q.server.NodeID, "POST", "/servers/"+q.server.ID+"/files", in, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}
