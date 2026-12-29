package panel

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
)

// uploadServer passes an archive with a server from elsewhere to a machine,
// and answers with what that found in it. Creating the server comes after.
func (p *Panel) uploadServer(w http.ResponseWriter, r *http.Request, _ *request) error {
	tr, err := p.transport(cmp.Or(r.URL.Query().Get("node"), LocalNode))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), carryTime)
	defer cancel()
	res, err := toNode(ctx, tr, "POST", "/uploads", r.Body, "application/octet-stream", r.ContentLength)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var u node.Upload
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&u); err != nil {
		return err
	}
	return httpx.OK(w, u)
}

func (p *Panel) dropUpload(w http.ResponseWriter, r *http.Request, _ *request) error {
	if err := p.call(r.Context(), cmp.Or(r.URL.Query().Get("node"), LocalNode), "DELETE", "/uploads/"+r.PathValue("upload"), nil, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}
