package panel

import (
	"context"
	"net/http"
	"net/url"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
)

func (p *Panel) createBackup(w http.ResponseWriter, r *http.Request, q *request) error {
	if err := p.call(r.Context(), q.server.NodeID, "POST", "/servers/"+q.server.ID+"/backups", node.BackupRequest{}, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) downloadBackup(w http.ResponseWriter, r *http.Request, q *request) error {
	id := r.PathValue("backup")
	q.note = id
	return p.sendFile(w, r, q, "backups/"+id, q.server.Name+" "+id+".zip")
}

func (p *Panel) onBackup(action string) handler {
	return func(w http.ResponseWriter, r *http.Request, q *request) error {
		q.note = r.PathValue("backup")
		return p.forward(w, r, q.server, "backups/"+q.note+action, "")
	}
}

// restoreBackup can first save the server as it is now, with save=1.
func (p *Panel) restoreBackup(w http.ResponseWriter, r *http.Request, q *request) error {
	if r.URL.Query().Get("save") == "1" {
		// A closed browser must not leave this half done.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), longJob)
		defer cancel()
		base := "/servers/" + q.server.ID + "/backups"
		q.note = r.PathValue("backup")
		if err := p.call(ctx, q.server.NodeID, "POST", base, node.BackupRequest{Wait: true}, nil); err != nil {
			return err
		}
		if err := p.call(ctx, q.server.NodeID, "POST", base+"/"+url.PathEscape(q.note)+"/restore", nil, nil); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}
	return p.onBackup("/restore")(w, r, q)
}
