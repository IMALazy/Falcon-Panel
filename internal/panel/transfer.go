package panel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
)

// The panel carries servers from one machine to another. Machines never talk
// to each other: they may not even be able to.

const carryTime = 24 * time.Hour

// origin says what a new server is made from.
type origin struct {
	Server string `json:"server"`
	Backup string `json:"backup"` // empty for the server as it is now
}

func toNode(ctx context.Context, tr http.RoundTripper, method, path string, body io.Reader, kind string, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://node"+path, body)
	if err != nil {
		return nil, err
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	if size >= 0 {
		req.ContentLength = size
	}
	res, err := tr.RoundTrip(req)
	if err != nil {
		return nil, errNodeOffline
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		return nil, nodeError(res)
	}
	return res, nil
}

// carry passes what open gives on to a server that waits for its files, and
// tells the machine that it is wanted.
func (p *Panel) carry(ctx context.Context, open func(context.Context) (io.ReadCloser, int64, string, error), nodeID, id string) error {
	to, err := p.transport(nodeID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, carryTime)
	defer cancel()
	from, size, kind, err := open(ctx)
	if err != nil {
		// So that it does not wait for something that will not come.
		if res, err := toNode(ctx, to, "PUT", "/servers/"+id+"/import", http.NoBody, "application/x-tar", 0); err == nil {
			res.Body.Close()
		}
		return err
	}
	defer from.Close()
	res, err := toNode(ctx, to, "PUT", "/servers/"+id+"/import", from, kind, size)
	if err != nil {
		return err
	}
	res.Body.Close()
	return p.call(ctx, nodeID, "POST", "/servers/"+id+"/arrive", nil, nil)
}

// export opens the stream of a whole server.
func (p *Panel) export(v store.Server, backups bool) func(context.Context) (io.ReadCloser, int64, string, error) {
	return func(ctx context.Context) (io.ReadCloser, int64, string, error) {
		tr, err := p.transport(v.NodeID)
		if err != nil {
			return nil, 0, "", err
		}
		path := "/servers/" + v.ID + "/export"
		if backups {
			path += "?backups=1"
		}
		res, err := toNode(ctx, tr, "GET", path, nil, "", -1)
		if err != nil {
			return nil, 0, "", err
		}
		return res.Body, -1, "application/x-tar", nil
	}
}

// findOrigin looks up what a new server is made from, and how to open it.
func (p *Panel) findOrigin(ctx context.Context, o origin) (src store.Server, b software.Build, open func(context.Context) (io.ReadCloser, int64, string, error), err error) {
	none := httpx.Err(http.StatusNotFound, "backup_not_found")
	src, err = p.Store.Server(ctx, o.Server)
	gone := errors.Is(err, store.ErrNotFound)
	if err != nil && !gone {
		return
	}
	err = nil
	if o.Backup == "" {
		if gone {
			err = httpx.Err(http.StatusNotFound, "not_found")
			return
		}
		var s node.Status
		if err = p.call(ctx, src.NodeID, "GET", "/servers/"+src.ID, nil, &s); err != nil {
			return
		}
		if !s.Installed || s.State != node.Offline && s.State != node.Crashed && s.State != node.Asleep {
			err = &httpx.Error{Status: http.StatusConflict, Code: "wrong_state", Detail: string(s.State)}
			return
		}
		b = software.Build{Kind: s.Kind, Version: s.Version}
		return src, b, p.export(src, false), nil
	}
	if !validStored(o.Server, o.Backup) {
		err = none
		return
	}
	var found *node.Backup
	if gone {
		var s *node.Storage
		if s, err = p.needStorage(ctx); err != nil {
			return
		}
		var one node.Backup
		if one, err = describeStored(ctx, s, o.Server, o.Backup); err != nil {
			return
		}
		found = &one
		src = store.Server{Name: one.Server, MemoryMB: 2048, AutoStart: true, AutoRestart: true}
		if one.Spec != nil {
			src.MemoryMB = one.Spec.MemoryMB
			src.Port = one.Spec.Port
		}
		open = func(ctx context.Context) (io.ReadCloser, int64, string, error) {
			f, size, err := s.Get(ctx, o.Server+"/"+o.Backup+".zip")
			if err != nil {
				return nil, 0, "", storageFailed(err)
			}
			return f, size, "application/zip", nil
		}
	} else {
		var list []node.Backup
		if err = p.call(ctx, src.NodeID, "GET", "/servers/"+src.ID+"/backups", nil, &list); err != nil {
			return
		}
		for n := range list {
			if list[n].ID == o.Backup {
				found = &list[n]
			}
		}
		open = func(ctx context.Context) (io.ReadCloser, int64, string, error) {
			tr, err := p.transport(src.NodeID)
			if err != nil {
				return nil, 0, "", err
			}
			res, err := toNode(ctx, tr, "GET", "/servers/"+src.ID+"/backups/"+url.PathEscape(o.Backup), nil, "", -1)
			if err != nil {
				return nil, 0, "", err
			}
			return res.Body, res.ContentLength, "application/zip", nil
		}
	}
	if found == nil || found.Build == nil {
		err = none
		return
	}
	return src, *found.Build, open, nil
}

// createFrom makes a new server out of another one or a backup. It answers as
// soon as the machine has agreed; the files follow on their own.
func (p *Panel) createFrom(w http.ResponseWriter, r *http.Request, rq *request, v store.Server, n store.Node, o origin) error {
	ctx := r.Context()
	src, b, open, err := p.findOrigin(ctx, o)
	if err != nil {
		return err
	}
	v.Kind, v.Version = b.Kind, b.Version
	v.AutoStart, v.AutoRestart = src.AutoStart, src.AutoRestart
	v.Loader, v.MemLimitMB = src.Loader, src.MemLimitMB
	v.CPULimit, v.DiskMB, v.SleepMinutes, v.Lang, v.BackupSkip = src.CPULimit, src.DiskMB, src.SleepMinutes, src.Lang, src.BackupSkip
	if v.MemoryMB == 0 {
		v.MemoryMB = src.MemoryMB
	}
	if v.MemLimitMB > 0 && v.Kind != software.Bedrock {
		v.MemLimitMB = max(v.MemLimitMB, v.MemoryMB+besidesJava)
	}
	if err := p.checkMemory(ctx, n.ID, v.MemoryMB); err != nil {
		return err
	}
	if v.Port == 0 {
		if v.Port, err = p.freePort(ctx, n.ID, v.Kind, max(src.Port, 1024)); err != nil {
			return err
		}
	}
	if err := p.Store.CreateServer(ctx, v); err != nil {
		return err
	}
	if err := p.call(ctx, n.ID, "PUT", "/servers/"+v.ID, node.CreateRequest{Spec: spec(v), Build: b, Import: true}, nil); err != nil {
		if derr := p.Store.DeleteServer(context.WithoutCancel(ctx), v.ID); derr != nil {
			slog.Error("cannot undo a failed server creation", "server", v.ID, "err", derr)
		}
		return err
	}
	go func() {
		ctx := context.WithoutCancel(ctx)
		err := p.carry(ctx, open, n.ID, v.ID)
		if err == nil && (v.Kind == software.Paper || v.Kind == software.Purpur) {
			// A copy of a server behind a proxy would let nobody in.
			if proxy, _ := p.Store.ProxyOf(ctx, src.ID); proxy != "" {
				err = p.call(ctx, n.ID, "PUT", "/servers/"+v.ID+"/behind", node.BehindRequest{}, nil)
			}
		}
		if err != nil {
			slog.Warn("cannot copy a server", "from", o.Server, "to", v.ID, "err", err)
			p.record(ctx, "", v, "copy_failed", src.Name)
		}
	}()
	rq.server, rq.note = v, fmt.Sprintf("%s %s, %s", v.Kind, v.Version, src.Name)
	return httpx.JSON(w, http.StatusCreated, p.view(v, n, allPerms, nil))
}

func (p *Panel) freePort(ctx context.Context, nodeID, kind string, from int) (int, error) {
	var free struct{ Port int }
	err := p.call(ctx, nodeID, "GET", fmt.Sprintf("/ports/suggest?kind=%s&from=%d", kind, from), nil, &free)
	return free.Port, err
}

// ---- moving ----

// move is a server on its way to another machine, or why it did not get there.
type move struct {
	To    string `json:"to"`
	Error string `json:"error,omitempty"`
}

func (p *Panel) moveOf(id string) *move {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.moves[id]
}

var errMoving = httpx.Err(http.StatusConflict, "moving")

// startMove notes that the server is on its way. Until it has arrived nothing
// about it may change.
func (p *Panel) startMove(id, to string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m := p.moves[id]; m != nil && m.Error == "" {
		return false
	}
	p.moves[id] = &move{To: to}
	return true
}

func (p *Panel) endMove(id, to, code string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if code == "" {
		delete(p.moves, id)
	} else {
		p.moves[id] = &move{To: to, Error: code}
	}
}

func (p *Panel) moveServer(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Node string `json:"node"`
		Port int    `json:"port"` // 0 keeps it, or picks a free one
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	ctx, v := r.Context(), q.server
	n, err := p.Store.Node(ctx, in.Node)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Err(http.StatusNotFound, "no_such_node")
	}
	if err != nil {
		return err
	}
	if n.ID == v.NodeID {
		return httpx.Bad("same_node")
	}
	if !p.startMove(v.ID, n.Name) {
		return errMoving
	}
	prepare := func() (asleep bool, err error) {
		var s node.Status
		if err := p.call(ctx, v.NodeID, "GET", "/servers/"+v.ID, nil, &s); err != nil {
			return false, err
		}
		if !s.Installed || s.State != node.Offline && s.State != node.Crashed && s.State != node.Asleep {
			return false, &httpx.Error{Status: http.StatusConflict, Code: "wrong_state", Detail: string(s.State)}
		}
		if s.Backup != nil {
			return false, httpx.Err(http.StatusConflict, "backup_running")
		}
		if err := p.checkMemory(ctx, n.ID, v.MemoryMB); err != nil {
			return false, err
		}
		// Its own leftover from an earlier try may still hold the port.
		p.dropLeftover(ctx, n.ID, v.ID)
		if in.Port == 0 {
			if in.Port, err = p.freePort(ctx, n.ID, s.Kind, v.Port); err != nil {
				return false, err
			}
		}
		to := spec(v)
		to.Port = in.Port
		return s.State == node.Asleep, p.call(ctx, n.ID, "PUT", "/servers/"+v.ID, node.CreateRequest{Spec: to, Build: software.Build{Kind: s.Kind, Version: s.Version}, Import: true}, nil)
	}
	asleep, err := prepare()
	if err != nil {
		p.endMove(v.ID, n.Name, "")
		return err
	}
	go p.finishMove(context.WithoutCancel(ctx), q.who(), v, n, in.Port, asleep)
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// dropLeftover removes what an earlier move left on a machine. A server that
// has really arrived there would be the panel's own, and never be in the way.
func (p *Panel) dropLeftover(ctx context.Context, nodeID, id string) {
	var s node.Status
	if p.call(ctx, nodeID, "GET", "/servers/"+id, nil, &s) == nil && s.State == node.InstallFailed {
		p.call(ctx, nodeID, "DELETE", "/servers/"+id, nil, nil)
	}
}

func (p *Panel) finishMove(ctx context.Context, who string, v store.Server, n store.Node, port int, asleep bool) {
	err := p.carry(ctx, p.export(v, true), n.ID, v.ID)
	if err == nil {
		err = p.Store.MoveServer(ctx, v.ID, n.ID, port)
	}
	if err != nil {
		slog.Warn("cannot move a server", "server", v.ID, "to", n.ID, "err", err)
		if derr := p.call(ctx, n.ID, "DELETE", "/servers/"+v.ID, nil, nil); derr != nil {
			slog.Warn("cannot clean up after a failed move", "server", v.ID, "node", n.ID, "err", derr)
		}
		code := "internal"
		var h *httpx.Error
		if errors.As(err, &h) {
			code = h.Code
		}
		p.endMove(v.ID, n.Name, code)
		p.record(ctx, who, v, "move_failed", n.Name)
		return
	}
	if err := p.call(ctx, v.NodeID, "DELETE", "/servers/"+v.ID, nil, nil); err != nil {
		// It works in its new place. The old files need someone to look.
		slog.Error("cannot remove a server that was moved away", "server", v.ID, "node", v.NodeID, "err", err)
		p.record(ctx, "", v, "move_left", v.NodeID)
	}
	p.endMove(v.ID, n.Name, "")
	p.record(ctx, who, v, "server_move", n.Name)
	if moved, err := p.Store.Server(ctx, v.ID); err == nil {
		p.proxyFollows(ctx, moved)
	}
	if asleep { // players expect to be able to wake it
		p.call(ctx, n.ID, "POST", "/servers/"+v.ID+"/power", node.PowerRequest{Action: "start"}, nil)
	}
}
