package panel

import (
	"net/http"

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
