package panel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
)

// LocalNode is the node inside the panel's own process.
const LocalNode = "local"

var errNodeOffline = httpx.Err(http.StatusServiceUnavailable, "node_offline")

func (p *Panel) transport(nodeID string) (http.RoundTripper, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.nodes[nodeID]
	if c == nil {
		return nil, errNodeOffline
	}
	return c.Transport(), nil
}

// call sends one JSON request to a node. The node's own errors come back
// unchanged.
func (p *Panel) call(ctx context.Context, nodeID, method, path string, in, out any) error {
	tr, err := p.transport(nodeID)
	if err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	if _, set := ctx.Deadline(); !set {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://node"+path, body)
	if err != nil {
		return err
	}
	res, err := tr.RoundTrip(req)
	if err != nil {
		slog.Warn("node did not answer", "node", nodeID, "err", err)
		return errNodeOffline
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		e := &httpx.Error{Status: res.StatusCode}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(e) != nil || e.Code == "" {
			e = httpx.Err(http.StatusBadGateway, "internal")
		}
		return e
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(out)
}

// forward passes a request on to the server's node as it is.
func (p *Panel) forward(w http.ResponseWriter, r *http.Request, v store.Server, action, query string, change ...func(*http.Response) error) error {
	tr, err := p.transport(v.NodeID)
	if err != nil {
		return err
	}
	rp := &httputil.ReverseProxy{
		Transport: tr,
		Rewrite: func(q *httputil.ProxyRequest) {
			q.Out.URL.Scheme, q.Out.URL.Host, q.Out.Host = "http", "node", "node"
			q.Out.URL.Path, q.Out.URL.RawPath, q.Out.URL.RawQuery = "/servers/"+v.ID+"/"+action, "", query
			// Checked already, and none of the node's business.
			q.Out.Header.Del("Cookie")
			q.Out.Header.Del("Origin")
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				slog.Warn("node did not answer", "node", v.NodeID, "path", action, "err", err)
				httpx.JSON(w, errNodeOffline.Status, errNodeOffline)
			}
		},
	}
	rp.ModifyResponse = func(res *http.Response) error {
		// A node is another machine. Whatever it answers must not be able to
		// act as the panel: no cookies, and nothing a browser would run.
		res.Header.Del("Set-Cookie")
		res.Header.Set("X-Content-Type-Options", "nosniff")
		if len(change) > 0 {
			return change[0](res)
		}
		if res.StatusCode != http.StatusSwitchingProtocols {
			res.Header.Set("Content-Type", "application/json")
		}
		return nil
	}
	w.Header().Del("X-Content-Type-Options") // or it would be sent twice
	rp.ServeHTTP(w, r)
	return nil
}

func (p *Panel) power(w http.ResponseWriter, r *http.Request, q *request) error {
	var in node.PowerRequest
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	q.note = in.Action
	if err := p.call(r.Context(), q.server.NodeID, "POST", "/servers/"+q.server.ID+"/power", in, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) command(w http.ResponseWriter, r *http.Request, q *request) error {
	var in node.CommandRequest
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	q.note = in.Command
	if err := p.call(r.Context(), q.server.NodeID, "POST", "/servers/"+q.server.ID+"/command", in, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) watch(w http.ResponseWriter, r *http.Request, q *request) error {
	if !sameOrigin(r) {
		return httpx.Err(http.StatusForbidden, "cross_origin")
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer p.addSocket(&socket{q.user.ID, q.token, cancel})()
	query := "lines=0"
	if slices.Contains(q.perms, viewConsole) {
		query = "lines=1"
	}
	return p.forward(w, r.WithContext(ctx), q.server, "ws", query)
}

func (p *Panel) kinds(w http.ResponseWriter, _ *http.Request, _ *request) error {
	return httpx.OK(w, software.Kinds)
}

func sourceError(err error) error {
	if errors.Is(err, software.ErrUnknownVersion) {
		return httpx.Bad("unknown_version")
	}
	return &httpx.Error{Status: http.StatusBadGateway, Code: "source_unavailable", Detail: err.Error()}
}

func (p *Panel) versions(w http.ResponseWriter, r *http.Request, _ *request) error {
	kind := r.PathValue("kind")
	if !slices.Contains(software.Kinds, kind) {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	v, err := p.Catalog.Versions(r.Context(), kind)
	if err != nil {
		return sourceError(err)
	}
	return httpx.OK(w, v)
}

type serverView struct {
	ID          string       `json:"id"`
	Node        string       `json:"node"`
	NodeName    string       `json:"node_name"`
	Host        string       `json:"host"` // for players; empty means the panel's address
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Version     string       `json:"version"`
	MemoryMB    int          `json:"memory_mb"`
	Port        int          `json:"port"`
	AutoStart   bool         `json:"auto_start"`
	AutoRestart bool         `json:"auto_restart"`
	Perms       []string     `json:"perms"`
	Status      *node.Status `json:"status"` // null while the node is offline
}

func view(v store.Server, n store.Node, perms []string, s *node.Status) serverView {
	out := serverView{v.ID, v.NodeID, n.Name, n.Address, v.Name, v.Kind, v.Version, v.MemoryMB, v.Port, v.AutoStart, v.AutoRestart, perms, s}
	if s != nil && s.Installed {
		// The node knows what is really installed, also after a failed update.
		out.Kind, out.Version = s.Kind, s.Version
	}
	return out
}

func (p *Panel) listServers(w http.ResponseWriter, r *http.Request, q *request) error {
	list, err := p.Store.Servers(r.Context())
	if err != nil {
		return err
	}
	perms, err := p.permsEverywhere(r.Context(), q.user)
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(list, func(v store.Server) bool { return len(perms(v.ID)) == 0 })
	nodes, err := p.nodesByID(r.Context())
	if err != nil {
		return err
	}
	// Ask all machines at once: one that hangs must not hide the others.
	ctx, cancel := context.WithTimeout(r.Context(), quick)
	defer cancel()
	status := map[string]*node.Status{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	asked := map[string]bool{}
	for _, v := range list {
		if asked[v.NodeID] {
			continue
		}
		asked[v.NodeID] = true
		wg.Go(func() {
			var all []node.Status
			if p.call(ctx, v.NodeID, "GET", "/servers", nil, &all) != nil {
				return // shown as offline
			}
			mu.Lock()
			defer mu.Unlock()
			for i := range all {
				status[all[i].ID] = &all[i]
			}
		})
	}
	wg.Wait()
	out := make([]serverView, 0, len(list))
	for _, v := range list {
		out = append(out, view(v, nodes[v.NodeID], perms(v.ID), status[v.ID]))
	}
	return httpx.OK(w, out)
}

func (p *Panel) nodesByID(ctx context.Context) (map[string]store.Node, error) {
	list, err := p.Store.Nodes(ctx)
	out := map[string]store.Node{}
	for _, n := range list {
		out[n.ID] = n
	}
	return out, err
}

func (p *Panel) getServer(w http.ResponseWriter, r *http.Request, q *request) error {
	n, err := p.Store.Node(r.Context(), q.server.NodeID)
	if err != nil {
		return err
	}
	var s node.Status
	if err := p.call(r.Context(), q.server.NodeID, "GET", "/servers/"+q.server.ID, nil, &s); err != nil {
		return httpx.OK(w, view(q.server, n, q.perms, nil))
	}
	return httpx.OK(w, view(q.server, n, q.perms, &s))
}

func newID() string { return strings.ToLower(rand.Text()[:8]) }

func checkName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 50 || strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 }) {
		return "", httpx.Bad("bad_name")
	}
	return s, nil
}

// checkMemory refuses more memory than the machine has.
func (p *Panel) checkMemory(ctx context.Context, nodeID string, mb int) error {
	var n node.Info
	if err := p.call(ctx, nodeID, "GET", "/info", nil, &n); err != nil {
		return err
	}
	if n.MemTotal > 0 && uint64(mb)<<20 > n.MemTotal {
		return httpx.Bad("memory_too_high")
	}
	return nil
}

func spec(v store.Server) node.Spec {
	return node.Spec{Name: v.Name, MemoryMB: v.MemoryMB, Port: v.Port, AutoStart: v.AutoStart, AutoRestart: v.AutoRestart}
}

func (p *Panel) createServer(w http.ResponseWriter, r *http.Request, rq *request) error {
	var q struct {
		Name       string `json:"name"`
		Kind       string `json:"kind"`
		Version    string `json:"version"`
		MemoryMB   int    `json:"memory_mb"`
		Port       int    `json:"port"` // 0 picks a free one
		AcceptEULA bool   `json:"accept_eula"`
		// A modpack decides type and version itself.
		Pack *packChoice `json:"pack"`
		Node string      `json:"node"` // empty for the panel's own machine
	}
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	ctx := r.Context()
	name, err := checkName(q.Name)
	if err != nil {
		return err
	}
	if !q.AcceptEULA {
		return httpx.Bad("eula_required")
	}
	if q.Pack == nil && !slices.Contains(software.Kinds, q.Kind) {
		return httpx.Bad("unknown_version")
	}
	if q.Node == "" {
		q.Node = LocalNode
	}
	n, err := p.Store.Node(ctx, q.Node)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Err(http.StatusNotFound, "no_such_node")
	}
	if err != nil {
		return err
	}
	if q.Kind == software.Bedrock && q.Pack == nil {
		q.MemoryMB = 1024 // it takes what it needs; there is nothing to set
	}
	if err := p.checkMemory(ctx, n.ID, q.MemoryMB); err != nil {
		return err
	}
	v := store.Server{ID: newID(), NodeID: n.ID, Name: name, Kind: q.Kind, Version: q.Version, MemoryMB: q.MemoryMB, AutoStart: true, AutoRestart: true}
	var pack *node.PackInstall
	var b software.Build
	if q.Pack != nil {
		// Large modpacks take minutes to fetch.
		slow, cancel := context.WithTimeout(ctx, longJob)
		defer cancel()
		if pack, b, err = p.createFromPack(slow, w, &v, *q.Pack); err != nil || pack == nil {
			return err
		}
	} else if b, err = p.Catalog.Resolve(ctx, q.Kind, q.Version); err != nil {
		return sourceError(err)
	}
	if q.Port == 0 {
		var free struct{ Port int }
		from := "25565"
		if v.Kind == software.Bedrock {
			from = "19132"
		}
		if err := p.call(ctx, n.ID, "GET", "/ports/suggest?kind="+v.Kind+"&from="+from, nil, &free); err != nil {
			return err
		}
		q.Port = free.Port
	}
	v.Port = q.Port
	if err := p.Store.CreateServer(ctx, v); err != nil {
		return err
	}
	if err := p.call(ctx, v.NodeID, "PUT", "/servers/"+v.ID, node.CreateRequest{Spec: spec(v), Build: b, Pack: pack, Start: true}, nil); err != nil {
		if derr := p.Store.DeleteServer(context.WithoutCancel(ctx), v.ID); derr != nil {
			slog.Error("cannot undo a failed server creation", "server", v.ID, "err", derr)
		}
		return err
	}
	rq.server, rq.note = v, v.Kind+" "+v.Version
	return httpx.JSON(w, http.StatusCreated, view(v, n, allPerms, nil))
}

func (p *Panel) updateServer(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Name        *string `json:"name"`
		MemoryMB    *int    `json:"memory_mb"`
		Port        *int    `json:"port"`
		AutoStart   *bool   `json:"auto_start"`
		AutoRestart *bool   `json:"auto_restart"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	v := q.server
	var err error
	if in.Name != nil {
		if v.Name, err = checkName(*in.Name); err != nil {
			return err
		}
	}
	if in.MemoryMB != nil && *in.MemoryMB != v.MemoryMB {
		v.MemoryMB = *in.MemoryMB
		if err := p.checkMemory(r.Context(), v.NodeID, v.MemoryMB); err != nil {
			return err
		}
	}
	if in.Port != nil {
		v.Port = *in.Port
	}
	if in.AutoStart != nil {
		v.AutoStart = *in.AutoStart
	}
	if in.AutoRestart != nil {
		v.AutoRestart = *in.AutoRestart
	}
	if err := p.call(r.Context(), v.NodeID, "PATCH", "/servers/"+v.ID, spec(v), nil); err != nil {
		return err
	}
	if err := p.Store.UpdateServer(r.Context(), v); err != nil {
		return err
	}
	q.server = v
	return p.getServer(w, r, q)
}

// installServer changes the version, or tries a failed install again.
func (p *Panel) installServer(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Kind    string `json:"kind"`
		Version string `json:"version"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if !slices.Contains(software.Kinds, in.Kind) {
		return httpx.Bad("unknown_version")
	}
	if (in.Kind == software.Bedrock) != (q.server.Kind == software.Bedrock) {
		return httpx.Bad("kind_change") // their worlds have nothing in common
	}
	b, err := p.Catalog.Resolve(r.Context(), in.Kind, in.Version)
	if err != nil {
		return sourceError(err)
	}
	v := q.server
	if err := p.call(r.Context(), v.NodeID, "POST", "/servers/"+v.ID+"/install", node.InstallRequest{Build: b}, nil); err != nil {
		return err
	}
	v.Kind, v.Version = in.Kind, in.Version
	q.note = v.Kind + " " + v.Version
	if err := p.Store.UpdateServer(r.Context(), v); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) deleteServer(w http.ResponseWriter, r *http.Request, q *request) error {
	v := q.server
	// Finish the job even if the browser goes away halfway.
	ctx := context.WithoutCancel(r.Context())
	var e *httpx.Error
	if err := p.call(ctx, v.NodeID, "DELETE", "/servers/"+v.ID, nil, nil); err != nil && !(errors.As(err, &e) && e.Status == http.StatusNotFound) {
		return err
	}
	p.dropServerDatabases(ctx, v)
	if err := p.Store.DeleteServer(ctx, v.ID); err != nil {
		return err
	}
	return httpx.NoContent(w)
}
