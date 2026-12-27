package panel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"falcon-panel/internal/https"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/tunnel"
)

// port puts the panel behind the listener nodes use.
func (e *env) port() (addr, pin string) {
	e.Helper()
	cert, err := tunnel.Identity(e.TempDir())
	if err != nil {
		e.Fatal(err)
	}
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		e.Fatal(err)
	}
	l := tunnel.Listen(raw, cert, e.p.Admit)
	e.Cleanup(func() { l.Close() })
	e.p.Port, e.p.NodePin = raw.Addr().(*net.TCPAddr).Port, tunnel.Fingerprint(cert)
	return raw.Addr().String(), e.p.NodePin
}

func (e *env) eventually(what string, ok func() bool) {
	e.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			e.Fatal("never happened: " + what)
		}
	}
}

func (e *env) online(id string) bool {
	_, err := e.p.transport(id)
	return err == nil
}

// remote is a node that answers with name, and with something hostile.
func remote(name string) http.Handler {
	n := http.NewServeMux()
	n.HandleFunc("GET /info", func(w http.ResponseWriter, _ *http.Request) {
		httpx.OK(w, node.Info{Hostname: name, MemTotal: 8 << 30})
	})
	n.HandleFunc("GET /servers", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "[]") })
	n.HandleFunc("GET /ports/suggest", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"port":25565}`) })
	n.HandleFunc("PUT /servers/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	n.HandleFunc("GET /servers/{id}/files", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Set-Cookie", cookieName+"=jahat")
		io.WriteString(w, "<script>alert(1)</script>")
	})
	return n
}

func TestNodeJoinsAndLeaves(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	addr, pin := e.port()
	ctx := context.Background()
	code, err := tunnel.ParseCode(e.want(200, "", "POST", "/api/nodes/join", `{"name":"VPS"}`)["code"].(string))
	if err != nil || code.Pin != pin {
		t.Fatalf("%+v %v", code, err)
	}
	conn, w, err := tunnel.Connect(ctx, addr, pin, tunnel.Hello{Token: code.Token, OS: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	go tunnel.Serve(conn, remote("satu"))
	e.eventually("the node is online", func() bool { return e.online(w.ID) })
	if _, _, err := tunnel.Connect(ctx, addr, pin, tunnel.Hello{Token: code.Token}); !errors.Is(err, tunnel.ErrCode) {
		t.Fatalf("a code worked twice: %v", err)
	}
	for _, h := range []tunnel.Hello{{ID: w.ID, Secret: "salah"}, {ID: w.ID}, {ID: LocalNode}, {ID: "xxxxxxxx", Secret: "a"}} {
		if _, _, err := tunnel.Connect(ctx, addr, pin, h); !errors.Is(err, tunnel.ErrRefused) {
			t.Fatalf("%+v: %v", h, err)
		}
	}

	// A server on the other machine.
	s := e.want(201, "", "POST", "/api/servers", strings.Replace(newServer, "{", `{"node":"`+w.ID+`",`, 1))
	if s["node_name"] != "VPS" || s["host"] != "127.0.0.1" {
		t.Fatalf("%v", s)
	}
	e.want(404, "no_such_node", "POST", "/api/servers", strings.Replace(newServer, "{", `{"node":"zzz",`, 1))
	res, err := e.c.Get(e.srv.URL + "/api/servers/" + s["id"].(string) + "/files")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if h := res.Header; h.Get("Set-Cookie") != "" || h.Get("Content-Type") != "application/json" || len(h["X-Content-Type-Options"]) != 1 {
		t.Fatalf("a node could act as the panel: %v", h)
	}

	// Reconnecting takes over from a connection that looks alive.
	conn2, _, err := tunnel.Connect(ctx, addr, pin, tunnel.Hello{ID: w.ID, Secret: w.Secret})
	if err != nil {
		t.Fatal(err)
	}
	go tunnel.Serve(conn2, remote("dua"))
	e.eventually("the new connection is used", func() bool {
		var n node.Info
		return e.p.call(ctx, w.ID, "GET", "/info", nil, &n) == nil && n.Hostname == "dua"
	})
	time.Sleep(50 * time.Millisecond) // the end of the old one must not remove the new one
	if !e.online(w.ID) {
		t.Fatal("offline after reconnecting")
	}

	e.want(409, "local_node", "DELETE", "/api/nodes/local", "")
	e.want(204, "", "DELETE", "/api/nodes/"+w.ID, "")
	e.eventually("the removed node is cut off", func() bool { return !e.online(w.ID) })
	if _, _, err := tunnel.Connect(ctx, addr, pin, tunnel.Hello{ID: w.ID, Secret: w.Secret}); !errors.Is(err, tunnel.ErrRefused) {
		t.Fatalf("a removed node got in: %v", err)
	}
	if l, _ := e.p.Store.Servers(ctx); len(l) != 0 {
		t.Fatal("servers of a removed node are still listed")
	}
}

func TestHangingNodeDoesNotBlockTheList(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.newServer()
	ctx := context.Background()
	e.p.Store.CreateJoin(ctx, "t", "lambat", time.Now().Add(time.Hour))
	addr, pin := e.port()
	conn, w, err := tunnel.Connect(ctx, addr, pin, tunnel.Hello{Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	slow := remote("lambat")
	stuck := make(chan struct{})
	defer close(stuck)
	go tunnel.Serve(conn, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/servers" {
			<-stuck
		}
		slow.ServeHTTP(rw, r)
	}))
	e.eventually("online", func() bool { return e.online(w.ID) })
	e.want(201, "", "POST", "/api/servers", strings.Replace(newServer, "{", `{"node":"`+w.ID+`",`, 1))
	start := time.Now()
	req := httptest.NewRequest("GET", "/api/servers", nil)
	if got, _ := e.do(e.c, "GET", req.URL.Path, ""); got != 200 || time.Since(start) > quick+2*time.Second {
		t.Fatalf("%d after %v", got, time.Since(start))
	}
}

func TestDomain(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.p.HTTPS = https.New(t.TempDir(), e.p.Handler())
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	e.p.HTTPS.HTTP = taken.Addr().String() // so that no certificate is asked for
	e.want(400, "bad_domain", "PUT", "/api/https", `{"domain":"1.2.3.4","agree":true}`)
	e.want(400, "terms_required", "PUT", "/api/https", `{"domain":"panel.example.com"}`)
	e.want(204, "", "PUT", "/api/https", `{"domain":"https://Panel.example.com/","agree":true}`)
	e.eventually("the taken port is reported", func() bool {
		return e.want(200, "", "GET", "/api/https", "")["error"] == "port_80"
	})
	if d, _ := e.p.Store.Setting(context.Background(), domainKey); d != "panel.example.com" {
		t.Fatal(d)
	}
	// Without a certificate nobody is sent to an address that does not work.
	r := httptest.NewRequest("GET", "http://panel.example.com:8080/", nil)
	w := httptest.NewRecorder()
	e.p.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("got %d", w.Code)
	}
}
