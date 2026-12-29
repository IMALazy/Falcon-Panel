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
	return lender{c.Transport(), p}, nil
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
		return nodeError(res)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(out)
}

func nodeError(res *http.Response) error {
	e := &httpx.Error{Status: res.StatusCode}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(e) != nil || e.Code == "" {
		return httpx.Err(http.StatusBadGateway, "internal")
	}
	return e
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
			q.Out.Header.Del("Authorization")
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

// loaders lists the versions of a mod loader for one Minecraft version.
func (p *Panel) loaders(w http.ResponseWriter, r *http.Request, _ *request) error {
	kind := r.PathValue("kind")
	if !software.HasLoader(kind) {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	// Only versions from the list ever reach an address.
	known, err := p.Catalog.Versions(r.Context(), kind)
	if err != nil {
		return sourceError(err)
	}
	version := r.PathValue("version")
	if !slices.ContainsFunc(known, func(v software.Version) bool { return v.ID == version }) {
		return httpx.Bad("unknown_version")
	}
	list, err := p.Catalog.Loaders(r.Context(), kind, version)
	if err != nil {
		return sourceError(err)
	}
	return httpx.OK(w, list)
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
	CPULimit    int          `json:"cpu_limit"` // percent of one core
	DiskMB      int          `json:"disk_mb"`
	MemLimitMB  int          `json:"mem_limit_mb"`
	Loader      string       `json:"loader"` // version of the mod loader that was asked for, or ""
	Sleep       int          `json:"sleep_minutes"`
	BackupSkip  []string     `json:"backup_skip"`
	Move        *move        `json:"move"`   // on its way to another machine
	Status      *node.Status `json:"status"` // null while the node is offline
}

func (p *Panel) view(v store.Server, n store.Node, perms []string, s *node.Status) serverView {
	out := serverView{
		ID: v.ID, Node: v.NodeID, NodeName: n.Name, Host: n.Address, Name: v.Name, Kind: v.Kind, Version: v.Version,
		MemoryMB: v.MemoryMB, Port: v.Port, AutoStart: v.AutoStart, AutoRestart: v.AutoRestart, Perms: perms,
		CPULimit: v.CPULimit, DiskMB: v.DiskMB, MemLimitMB: v.MemLimitMB, Loader: v.Loader, Sleep: v.SleepMinutes, BackupSkip: skips(v), Move: p.moveOf(v.ID), Status: s,
	}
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
		out = append(out, p.view(v, nodes[v.NodeID], perms(v.ID), status[v.ID]))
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
		return httpx.OK(w, p.view(q.server, n, q.perms, nil))
	}
	return httpx.OK(w, p.view(q.server, n, q.perms, &s))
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

// Java needs memory besides the part that is set for the game.
const besidesJava = 512

// checkMemLimit refuses a limit under which the server could not even start.
func checkMemLimit(v store.Server) error {
	if v.MemLimitMB > 0 && v.Kind != software.Bedrock && v.MemLimitMB < v.MemoryMB+besidesJava {
		return httpx.Bad("mem_limit_low")
	}
	return nil
}

func spec(v store.Server) node.Spec {
	return node.Spec{
		Name: v.Name, MemoryMB: v.MemoryMB, Port: v.Port, AutoStart: v.AutoStart, AutoRestart: v.AutoRestart,
		CPULimit: v.CPULimit, DiskMB: v.DiskMB, SleepMinutes: v.SleepMinutes, Lang: v.Lang, BackupSkip: skips(v), MemLimitMB: v.MemLimitMB,
	}
}

func skips(v store.Server) []string {
	return slices.DeleteFunc(strings.Split(v.BackupSkip, "\n"), func(s string) bool { return s == "" })
}

func (p *Panel) createServer(w http.ResponseWriter, r *http.Request, rq *request) error {
	var q struct {
		Name       string `json:"name"`
		Kind       string `json:"kind"`
		Version    string `json:"version"`
		MemoryMB   int    `json:"memory_mb"`
		MemLimitMB int    `json:"mem_limit_mb"`
		Port       int    `json:"port"`   // 0 picks a free one
		Loader     string `json:"loader"` // version of the mod loader; empty for the recommended one
		AcceptEULA bool   `json:"accept_eula"`
		// A modpack decides type and version itself.
		Pack *packChoice `json:"pack"`
		Node string      `json:"node"` // empty for the panel's own machine
		From *origin     `json:"from"` // makes a copy instead
		// Upload is an archive that waits on the machine, with files to start from.
		Upload string `json:"upload"`
	}
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	ctx := r.Context()
	name, err := checkName(q.Name)
	if err != nil {
		return err
	}
	proxy := q.Kind == software.Velocity && q.Pack == nil
	if !q.AcceptEULA && !proxy && q.From == nil {
		return httpx.Bad("eula_required")
	}
	if q.From == nil && q.Pack == nil && !slices.Contains(software.Kinds, q.Kind) {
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
	if q.From != nil {
		return p.createFrom(w, r, rq, store.Server{ID: newID(), NodeID: n.ID, Name: name, MemoryMB: q.MemoryMB, Port: q.Port}, n, *q.From)
	}
	if q.Kind == software.Bedrock && q.Pack == nil {
		q.MemoryMB = 1024 // it takes what it needs; there is nothing to set
	}
	if err := p.checkMemory(ctx, n.ID, q.MemoryMB); err != nil {
		return err
	}
	if !software.HasLoader(q.Kind) {
		q.Loader = ""
	}
	v := store.Server{ID: newID(), NodeID: n.ID, Name: name, Kind: q.Kind, Version: q.Version, Loader: q.Loader, MemoryMB: q.MemoryMB, MemLimitMB: q.MemLimitMB, AutoStart: true, AutoRestart: true}
	if err := checkMemLimit(v); err != nil {
		return err
	}
	var pack *node.PackInstall
	var b software.Build
	if q.Pack != nil {
		// Large modpacks take minutes to fetch.
		slow, cancel := context.WithTimeout(ctx, longJob)
		defer cancel()
		if pack, b, err = p.createFromPack(slow, w, &v, *q.Pack); err != nil || pack == nil {
			return err
		}
	} else if b, err = p.Catalog.ResolveLoader(ctx, q.Kind, q.Version, q.Loader); err != nil {
		return sourceError(err)
	}
	if q.Port == 0 {
		from := 25565
		if v.Kind == software.Bedrock {
			from = 19132
		}
		if q.Port, err = p.freePort(ctx, n.ID, v.Kind, from); err != nil {
			return err
		}
	}
	v.Port = q.Port
	if err := p.Store.CreateServer(ctx, v); err != nil {
		return err
	}
	if err := p.call(ctx, v.NodeID, "PUT", "/servers/"+v.ID, node.CreateRequest{Spec: spec(v), Build: b, Pack: pack, Upload: q.Upload, Start: true}, nil); err != nil {
		if derr := p.Store.DeleteServer(context.WithoutCancel(ctx), v.ID); derr != nil {
			slog.Error("cannot undo a failed server creation", "server", v.ID, "err", derr)
		}
		return err
	}
	rq.server, rq.note = v, v.Kind+" "+v.Version
	return httpx.JSON(w, http.StatusCreated, p.view(v, n, allPerms, nil))
}

func (p *Panel) updateServer(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Name        *string `json:"name"`
		MemoryMB    *int    `json:"memory_mb"`
		Port        *int    `json:"port"`
		AutoStart   *bool   `json:"auto_start"`
		AutoRestart *bool   `json:"auto_restart"`

		CPULimit   *int      `json:"cpu_limit"`
		DiskMB     *int      `json:"disk_mb"`
		MemLimitMB *int      `json:"mem_limit_mb"`
		Sleep      *int      `json:"sleep_minutes"`
		Lang       string    `json:"lang"` // of what players read while it sleeps
		BackupSkip *[]string `json:"backup_skip"`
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
	// The limits protect the other servers, so only an admin sets them.
	for _, l := range []struct {
		to   *int
		from *int
	}{{&v.CPULimit, in.CPULimit}, {&v.DiskMB, in.DiskMB}, {&v.MemLimitMB, in.MemLimitMB}} {
		if l.from != nil && *l.from != *l.to {
			if !q.user.Admin {
				return httpx.Err(http.StatusForbidden, "forbidden")
			}
			*l.to = *l.from
		}
	}
	if err := checkMemLimit(v); err != nil {
		return err
	}
	if in.Sleep != nil {
		if v.SleepMinutes = *in.Sleep; v.SleepMinutes > 0 {
			if v.Lang = in.Lang; alertText[v.Lang].test == "" {
				v.Lang = "en"
			}
		}
	}
	if in.BackupSkip != nil {
		clean, err := node.CleanSkips(*in.BackupSkip)
		if err != nil {
			return err
		}
		v.BackupSkip = strings.Join(clean, "\n")
	}
	if err := p.call(r.Context(), v.NodeID, "PATCH", "/servers/"+v.ID, spec(v), nil); err != nil {
		return err
	}
	if err := p.Store.UpdateServer(r.Context(), v); err != nil {
		return err
	}
	if v.Port != q.server.Port {
		p.proxyFollows(r.Context(), v)
	}
	q.server = v
	return p.getServer(w, r, q)
}

// installServer changes the version, or tries a failed install again.
func (p *Panel) installServer(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Kind    string `json:"kind"`
		Version string `json:"version"`
		Loader  string `json:"loader"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if !slices.Contains(software.Kinds, in.Kind) {
		return httpx.Bad("unknown_version")
	}
	for _, k := range []string{software.Bedrock, software.Velocity} {
		if (in.Kind == k) != (q.server.Kind == k) {
			return httpx.Bad("kind_change") // their worlds have nothing in common
		}
	}
	if !software.HasLoader(in.Kind) {
		in.Loader = ""
	}
	b, err := p.Catalog.ResolveLoader(r.Context(), in.Kind, in.Version, in.Loader)
	if err != nil {
		return sourceError(err)
	}
	v := q.server
	if err := p.call(r.Context(), v.NodeID, "POST", "/servers/"+v.ID+"/install", node.InstallRequest{Build: b}, nil); err != nil {
		return err
	}
	v.Kind, v.Version, v.Loader = in.Kind, in.Version, in.Loader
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
	if err := p.releaseAll(ctx, v.ID); err != nil {
		return err
	}
	proxy, _ := p.Store.ProxyOf(ctx, v.ID)
	if err := p.Store.DeleteServer(ctx, v.ID); err != nil {
		return err
	}
	p.syncProxy(ctx, proxy)
	p.endMove(v.ID, "", "")
	return httpx.NoContent(w)
}
