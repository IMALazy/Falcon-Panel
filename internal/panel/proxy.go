package panel

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
)

// A proxy knows other servers by their addresses, which Falcon keeps right.

type proxiedView struct {
	ID       string `json:"id"`
	Name     string `json:"name"` // for the proxy; empty when it is not behind one
	Server   string `json:"server"`
	Kind     string `json:"kind"`
	Prepared bool   `json:"prepared"` // Falcon can set it up for the proxy itself
}

type proxyView struct {
	Servers []proxiedView `json:"servers"` // behind this proxy, in order
	Others  []proxiedView `json:"others"`  // that could be
}

func prepared(kind string) bool { return kind == software.Paper || kind == software.Purpur }

func (p *Panel) getProxy(w http.ResponseWriter, r *http.Request, q *request) error {
	ctx := r.Context()
	if q.server.Kind != software.Velocity {
		return httpx.Err(http.StatusConflict, "not_a_proxy")
	}
	all, err := p.Store.Servers(ctx)
	if err != nil {
		return err
	}
	list, err := p.Store.AllProxied(ctx)
	if err != nil {
		return err
	}
	perms, err := p.permsEverywhere(ctx, q.user)
	if err != nil {
		return err
	}
	byID := map[string]store.Server{}
	for _, v := range all {
		byID[v.ID] = v
	}
	out := proxyView{[]proxiedView{}, []proxiedView{}}
	taken := map[string]bool{q.server.ID: true}
	for _, b := range list {
		taken[b.ServerID] = true
		if v := byID[b.ServerID]; b.ProxyID == q.server.ID {
			out.Servers = append(out.Servers, proxiedView{v.ID, b.Name, v.Name, v.Kind, prepared(v.Kind)})
		}
	}
	for _, v := range all {
		if !taken[v.ID] && v.Kind != software.Velocity && v.Kind != software.Bedrock && slices.Contains(perms(v.ID), editSettings) {
			out.Others = append(out.Others, proxiedView{v.ID, "", v.Name, v.Kind, prepared(v.Kind)})
		}
	}
	return httpx.OK(w, out)
}

var proxiedName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func (p *Panel) setProxy(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Servers []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"servers"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if q.server.Kind != software.Velocity {
		return httpx.Err(http.StatusConflict, "not_a_proxy")
	}
	perms, err := p.permsEverywhere(ctx, q.user)
	if err != nil {
		return err
	}
	before, err := p.Store.Behind(ctx, q.server.ID)
	if err != nil {
		return err
	}
	was := map[string]bool{}
	for _, b := range before {
		was[b.ServerID] = true
	}
	after := []store.Proxied{}
	names, now := map[string]bool{}, map[string]bool{}
	var join, leave []store.Server
	for _, s := range in.Servers {
		if !proxiedName.MatchString(s.Name) || s.Name == "try" {
			return httpx.Bad("bad_proxied_name")
		}
		if names[s.Name] || now[s.ID] {
			return httpx.Bad("proxied_twice")
		}
		names[s.Name], now[s.ID] = true, true
		after = append(after, store.Proxied{ProxyID: q.server.ID, ServerID: s.ID, Name: s.Name})
		if was[s.ID] {
			continue
		}
		v, err := p.Store.Server(ctx, s.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		// One that this user may not change does not exist for them.
		if err != nil || !slices.Contains(perms(s.ID), editSettings) {
			return httpx.Err(http.StatusNotFound, "not_found")
		}
		if v.Kind == software.Velocity || v.Kind == software.Bedrock {
			return httpx.Bad("proxy_kind")
		}
		if other, err := p.Store.ProxyOf(ctx, s.ID); err != nil || other != "" {
			return errors.Join(err, httpx.Err(http.StatusConflict, "proxied_already"))
		}
		join = append(join, v)
	}
	for _, b := range before {
		if now[b.ServerID] {
			continue
		}
		if !slices.Contains(perms(b.ServerID), editSettings) {
			return httpx.Err(http.StatusForbidden, "forbidden")
		}
		v, err := p.Store.Server(ctx, b.ServerID)
		if err != nil {
			return err
		}
		leave = append(leave, v)
	}
	secret, err := p.tellProxy(ctx, q.server, after)
	if err != nil {
		return err
	}
	var done []store.Server
	for _, v := range join {
		if err = p.setBehind(ctx, v, secret); err != nil {
			break
		}
		done = append(done, v)
	}
	if err == nil {
		for _, v := range leave {
			if err = p.setBehind(ctx, v, ""); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = p.Store.SetBehind(ctx, q.server.ID, after)
	}
	if err != nil {
		// Back to how it was, or some servers would let nobody in.
		undo := context.WithoutCancel(ctx)
		for _, v := range done {
			err = errors.Join(err, p.setBehind(undo, v, ""))
		}
		for _, v := range leave {
			p.setBehind(undo, v, secret)
		}
		p.tellProxy(undo, q.server, before)
		return err
	}
	return p.getProxy(w, r, q)
}

// setBehind makes a server take its players from the proxy with this secret,
// or directly again without one. Falcon can only do that for Paper.
func (p *Panel) setBehind(ctx context.Context, v store.Server, secret string) error {
	if !prepared(v.Kind) {
		return nil
	}
	return p.call(ctx, v.NodeID, "PUT", "/servers/"+v.ID+"/behind", node.BehindRequest{Secret: secret}, nil)
}

// tellProxy writes the list into the proxy's settings and returns its secret.
func (p *Panel) tellProxy(ctx context.Context, proxy store.Server, list []store.Proxied) (string, error) {
	in := node.ProxyRequest{Servers: []node.Backend{}}
	for _, b := range list {
		v, err := p.Store.Server(ctx, b.ServerID)
		if err != nil {
			return "", err
		}
		host := "127.0.0.1"
		if v.NodeID != proxy.NodeID {
			n, err := p.Store.Node(ctx, v.NodeID)
			if err != nil {
				return "", err
			}
			if host = n.Address; host == "" && v.NodeID == LocalNode {
				if own := LANAddresses(); len(own) > 0 {
					host = own[0]
				}
			}
			if host == "" {
				return "", httpx.Err(http.StatusConflict, "no_address")
			}
		}
		in.Servers = append(in.Servers, node.Backend{Name: b.Name, Address: joinHost(host, v.Port)})
	}
	var out struct{ Secret string }
	err := p.call(ctx, proxy.NodeID, "PUT", "/servers/"+proxy.ID+"/proxy", in, &out)
	return out.Secret, err
}

func joinHost(host string, port int) string {
	if slices.Contains([]byte(host), ':') {
		host = "[" + host + "]"
	}
	return host + ":" + strconv.Itoa(port)
}

// proxyFollows tells the proxies about a server that has a new address. It is
// not worth failing anything over: saving the list again does the same.
func (p *Panel) proxyFollows(ctx context.Context, v store.Server) {
	id := v.ID
	if v.Kind != software.Velocity {
		id, _ = p.Store.ProxyOf(ctx, v.ID)
	}
	p.syncProxy(ctx, id)
}

func (p *Panel) syncProxy(ctx context.Context, id string) {
	if id == "" {
		return
	}
	proxy, err := p.Store.Server(ctx, id)
	if err != nil {
		return
	}
	list, err := p.Store.Behind(ctx, id)
	if err == nil {
		_, err = p.tellProxy(ctx, proxy, list)
	}
	if err != nil {
		slog.Warn("cannot tell a proxy about its servers", "proxy", id, "err", err)
	}
}

// releaseAll lets the servers of a proxy that is going away take players again.
func (p *Panel) releaseAll(ctx context.Context, proxyID string) error {
	list, err := p.Store.Behind(ctx, proxyID)
	if err != nil {
		return err
	}
	for _, b := range list {
		v, err := p.Store.Server(ctx, b.ServerID)
		if err == nil {
			err = p.setBehind(ctx, v, "")
		}
		if err != nil {
			slog.Warn("a server still waits for its proxy", "server", b.ServerID, "err", err)
		}
	}
	return nil
}

// addressChanged tells the proxies that a machine is found elsewhere now.
func (p *Panel) addressChanged(ctx context.Context, nodeID string) {
	list, err := p.Store.AllProxied(ctx)
	if err != nil {
		slog.Error("cannot read the servers behind proxies", "err", err)
	}
	done := map[string]bool{}
	for _, b := range list {
		if v, err := p.Store.Server(ctx, b.ServerID); err == nil && v.NodeID == nodeID && !done[b.ProxyID] {
			done[b.ProxyID] = true
			p.syncProxy(ctx, b.ProxyID)
		}
	}
}
