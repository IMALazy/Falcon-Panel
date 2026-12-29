package panel

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/store"
	"falcon-panel/internal/tunnel"
)

const joinTime = time.Hour

// Admit decides whether a machine that connects may be a node here.
func (p *Panel) Admit(conn net.Conn, h tunnel.Hello) (tunnel.Welcome, func(*tunnel.Client)) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	n := store.Node{ID: h.ID, OS: clip(h.OS), Arch: clip(h.Arch), Version: clip(h.Version)}
	var w tunnel.Welcome
	if h.Token != "" {
		// A guess for how players reach it; the admin can correct it.
		n.ID, n.Address = newID(), host
		secret := rand.Text()
		n, err := p.Store.Join(ctx, h.Token, secret, n)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				slog.Error("cannot add a node", "err", err)
			}
			return tunnel.Welcome{Error: "code"}, nil
		}
		p.record(ctx, "", store.Server{}, "node_join", n.Name)
		w = tunnel.Welcome{ID: n.ID, Secret: secret}
	} else {
		ok, err := p.Store.CheckNode(ctx, h.ID, h.Secret)
		if err != nil {
			slog.Error("cannot check a node", "err", err)
		}
		if !ok || h.ID == LocalNode {
			return tunnel.Welcome{Error: "refused"}, nil
		}
		if err := p.Store.NodeSeen(ctx, n); err != nil {
			slog.Error("cannot save a node's state", "err", err)
		}
		w = tunnel.Welcome{ID: h.ID}
	}
	return w, func(c *tunnel.Client) {
		slog.Info("node connected", "node", w.ID, "from", host)
		p.AttachNode(w.ID, c)
	}
}

func clip(s string) string { return clipTo(s, 100) }

func clipTo(s string, most int) string {
	if len(s) > most {
		return s[:most]
	}
	return s
}

// AttachNode starts using a connection to a node. A newer connection takes the
// place of an older one, which is dead even if that has not been noticed yet.
func (p *Panel) AttachNode(id string, c *tunnel.Client) {
	p.mu.Lock()
	old := p.nodes[id]
	p.nodes[id] = c
	p.mu.Unlock()
	if old != nil {
		old.Close()
	}
	go func() {
		<-c.Done()
		c.Close()
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.nodes[id] == c {
			delete(p.nodes, id)
			slog.Info("node disconnected", "node", id)
		}
	}()
	// It may have been removed between its hello and now.
	if _, err := p.Store.Node(context.Background(), id); errors.Is(err, store.ErrNotFound) {
		c.Close()
	}
}

type nodeView struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Address  string     `json:"address"`
	Local    bool       `json:"local"`
	Online   bool       `json:"online"`
	Version  string     `json:"version"`
	LastSeen int64      `json:"last_seen"`
	Servers  int        `json:"servers"`
	Info     *node.Info `json:"info"`
}

// quick is long enough for a node that works, and short enough that one that
// hangs does not hold up a page.
const quick = 4 * time.Second

func (p *Panel) listNodes(w http.ResponseWriter, r *http.Request, _ *request) error {
	list, err := p.Store.Nodes(r.Context())
	if err != nil {
		return err
	}
	servers, err := p.Store.Servers(r.Context())
	if err != nil {
		return err
	}
	out := make([]nodeView, len(list))
	ctx, cancel := context.WithTimeout(r.Context(), quick)
	defer cancel()
	var wg sync.WaitGroup
	for i, n := range list {
		v := nodeView{ID: n.ID, Name: n.Name, Address: n.Address, Local: n.ID == LocalNode, Version: n.Version}
		if v.Local {
			v.Version = p.Version
		}
		if !n.LastSeen.IsZero() {
			v.LastSeen = n.LastSeen.UnixMilli()
		}
		for _, s := range servers {
			if s.NodeID == n.ID {
				v.Servers++
			}
		}
		out[i] = v
		wg.Go(func() {
			var info node.Info
			if p.call(ctx, n.ID, "GET", "/info", nil, &info) == nil {
				out[i].Online, out[i].Info = true, &info
			}
		})
	}
	wg.Wait()
	return httpx.OK(w, out)
}

// joinNode makes a code that lets one machine join.
func (p *Panel) joinNode(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	name, err := checkName(in.Name)
	if err != nil {
		return err
	}
	token := rand.Text()
	if err := p.Store.CreateJoin(r.Context(), token, name, time.Now().Add(joinTime)); err != nil {
		return err
	}
	q.note = name
	c := tunnel.Code{Addresses: p.reachable(r.Host), Token: token, Pin: p.NodePin}
	return httpx.OK(w, map[string]string{"code": c.String(), "release": p.Release})
}

// reachable lists where another machine may find this panel: first the address
// the admin is using right now, then this machine's own.
func (p *Panel) reachable(host string) []string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	port := strconv.Itoa(p.Port)
	out := []string{}
	add := func(h string) {
		if a := net.JoinHostPort(h, port); !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	ip := net.ParseIP(host)
	if host != "" && host != "localhost" && !strings.HasSuffix(host, ".localhost") && (ip == nil || !ip.IsLoopback()) {
		add(host)
	}
	for _, a := range LANAddresses() {
		add(a)
	}
	if len(out) == 0 {
		add("127.0.0.1")
	}
	return out
}

// LANAddresses are this machine's IPv4 addresses in its networks.
func LANAddresses() (out []string) {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP.String())
			}
		}
	}
	return
}

var goodAddress = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,250}[A-Za-z0-9])?$`)

func (p *Panel) pathNode(r *http.Request) (store.Node, error) {
	n, err := p.Store.Node(r.Context(), r.PathValue("node"))
	if errors.Is(err, store.ErrNotFound) {
		return n, httpx.Err(http.StatusNotFound, "no_such_node")
	}
	return n, err
}

func (p *Panel) updateNode(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	n, err := p.pathNode(r)
	if err != nil {
		return err
	}
	if in.Name, err = checkName(in.Name); err != nil {
		return err
	}
	in.Address = strings.TrimSpace(in.Address)
	if in.Address != "" && !goodAddress.MatchString(in.Address) && net.ParseIP(in.Address) == nil {
		return httpx.Bad("bad_address")
	}
	q.note = in.Name
	if err := p.Store.UpdateNode(r.Context(), n.ID, in.Name, in.Address); err != nil {
		return err
	}
	if in.Address != n.Address {
		p.addressChanged(r.Context(), n.ID)
	}
	return httpx.NoContent(w)
}

// deleteNode shuts a machine out. Its servers keep running there.
func (p *Panel) deleteNode(w http.ResponseWriter, r *http.Request, q *request) error {
	n, err := p.pathNode(r)
	if err != nil {
		return err
	}
	if n.ID == LocalNode {
		return httpx.Err(http.StatusConflict, "local_node")
	}
	q.note = n.Name
	if err := p.Store.DeleteNode(r.Context(), n.ID); err != nil {
		return err
	}
	p.mu.Lock()
	c := p.nodes[n.ID]
	p.mu.Unlock()
	if c != nil {
		c.Close()
	}
	return httpx.NoContent(w)
}

// serverNode tells how much the server's own machine has.
func (p *Panel) serverNode(w http.ResponseWriter, r *http.Request, q *request) error {
	return p.machine(w, r, q.server.NodeID)
}

func (p *Panel) nodeInfo(w http.ResponseWriter, r *http.Request, _ *request) error {
	return p.machine(w, r, LocalNode)
}

func (p *Panel) machine(w http.ResponseWriter, r *http.Request, id string) error {
	var n node.Info
	if err := p.call(r.Context(), id, "GET", "/info", nil, &n); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{
		"mem_total": n.MemTotal, "mem_used": n.MemUsed, "disk_total": n.DiskTotal, "disk_free": n.DiskFree,
		"cpus": n.CPUs, "cpu_limit": n.CPULimit, "mem_limit": n.MemLimit,
	})
}
