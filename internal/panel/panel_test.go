package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
	"falcon-panel/internal/tunnel"
)

type env struct {
	*testing.T
	p   *Panel
	srv *httptest.Server
	c   *http.Client

	mu     sync.Mutex
	calls  []string
	refuse *httpx.Error // the node answers PUT with this
}

func setup(t *testing.T) *env {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.EnsureNode(context.Background(), LocalNode, "pc")

	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/m" {
			fmt.Fprintf(w, `{"versions":[{"id":"26.4.1","type":"release","url":"http://%s/v","releaseTime":"2026-12-17T00:00:00Z"}]}`, r.Host)
			return
		}
		fmt.Fprint(w, `{"javaVersion":{"majorVersion":25},"downloads":{"server":{"sha1":"aa","size":1,"url":"http://x/s.jar"}}}`)
	}))
	t.Cleanup(src.Close)
	cat := software.New(src.Client())
	cat.MojangURL = src.URL + "/m"

	e := &env{T: t}
	n := http.NewServeMux()
	n.HandleFunc("GET /info", func(w http.ResponseWriter, _ *http.Request) { httpx.OK(w, node.Info{MemTotal: 8 << 30}) })
	n.HandleFunc("GET /ports/suggest", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"port":25566}`) })
	n.HandleFunc("GET /servers", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `[]`) })
	n.HandleFunc("GET /servers/{id}/ws", func(w http.ResponseWriter, r *http.Request) {
		if ws, err := websocket.Accept(w, r, nil); err == nil {
			ws.Write(r.Context(), websocket.MessageText, []byte("{}"))
			<-ws.CloseRead(r.Context()).Done()
		}
	})
	n.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		defer e.mu.Unlock()
		if r.Header.Get("Cookie") != "" {
			t.Error("the session cookie reached the node")
		}
		e.calls = append(e.calls, r.Method+" "+r.URL.Path+" "+string(b))
		if r.Method == "PUT" && e.refuse != nil {
			httpx.JSON(w, e.refuse.Status, e.refuse)
			return
		}
		w.WriteHeader(204)
	})
	link, err := tunnel.Local(n)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { link.Close() })

	e.p = New(Config{Store: db, Catalog: cat, UI: fstest.MapFS{"index.html": {Data: []byte("ui")}}, SetupCode: "ABCDE-FGHIJ"})
	e.p.AttachNode(LocalNode, link)
	e.srv = httptest.NewServer(e.p.Handler())
	t.Cleanup(e.srv.Close)
	e.c = e.browser()
	return e
}

func (e *env) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

func (e *env) do(c *http.Client, method, path, body string) (int, map[string]any) {
	e.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	res, err := c.Do(req)
	if err != nil {
		e.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) want(status int, code string, method, path, body string) map[string]any {
	e.Helper()
	got, out := e.do(e.c, method, path, body)
	if got != status || (code != "" && out["error"] != code) {
		e.Fatalf("%s %s: got %d %v, want %d %s", method, path, got, out, status, code)
	}
	return out
}

func (e *env) admin() {
	e.Helper()
	e.want(200, "", "POST", "/api/setup", `{"code":"abcde-fghij","username":"budi","password":"rahasia123"}`)
}

const newServer = `{"name":"Survival","kind":"vanilla","version":"26.4.1","memory_mb":2048,"port":0,"accept_eula":true}`

func TestEveryRouteNeedsSignIn(t *testing.T) {
	e := setup(t)
	open := map[string]bool{"GET /api/bootstrap": true, "POST /api/setup": true, "POST /api/login": true}
	for _, r := range e.p.routes() {
		if open[r.pattern] != (r.access == public) {
			t.Errorf("%s: unexpected access level", r.pattern)
		}
		if r.access == public {
			continue
		}
		m, path, _ := strings.Cut(r.pattern, " ")
		path = strings.NewReplacer("{id}", "abcd1234", "{kind}", "paper").Replace(path)
		if got, _ := e.do(e.c, m, path, "{}"); got != 401 {
			t.Errorf("%s: got %d without a session", r.pattern, got)
		}
	}
}

func TestOrdinaryUserCannotReachAnything(t *testing.T) {
	e := setup(t)
	e.admin()
	e.want(201, "", "POST", "/api/servers", newServer)
	list, _ := e.p.Store.Servers(context.Background())
	e.p.Store.CreateUser(context.Background(), "tamu", auth.Hash("rahasia123"), false)
	c := e.browser()
	if got, _ := e.do(c, "POST", "/api/login", `{"username":"tamu","password":"rahasia123"}`); got != 200 {
		t.Fatalf("login: %d", got)
	}
	e.calls = nil
	for _, r := range e.p.routes() {
		want := map[access]int{admin: 403, onServer: 404}[r.access]
		if want == 0 {
			continue
		}
		m, path, _ := strings.Cut(r.pattern, " ")
		path = strings.NewReplacer("{id}", list[0].ID, "{kind}", "paper").Replace(path)
		if got, _ := e.do(c, m, path, "{}"); got != want {
			t.Errorf("%s: got %d, want %d", r.pattern, got, want)
		}
	}
	if len(e.calls) != 0 {
		t.Errorf("requests reached the node: %v", e.calls)
	}
}

func TestSetup(t *testing.T) {
	e := setup(t)
	if out := e.want(200, "", "GET", "/api/bootstrap", ""); out["setup"] != true {
		t.Fatalf("bootstrap: %v", out)
	}
	e.want(403, "wrong_code", "POST", "/api/setup", `{"code":"","username":"budi","password":"rahasia123"}`)
	e.want(400, "bad_password", "POST", "/api/setup", `{"code":"ABCDEFGHIJ","username":"budi","password":"pendek"}`)
	e.want(400, "bad_username", "POST", "/api/setup", `{"code":"ABCDEFGHIJ","username":"a b","password":"rahasia123"}`)
	e.admin()
	out := e.want(200, "", "GET", "/api/bootstrap", "")
	if u, _ := out["user"].(map[string]any); out["setup"] != false || u["username"] != "budi" || u["admin"] != true {
		t.Fatalf("bootstrap: %v", out)
	}
	e.want(409, "already_set_up", "POST", "/api/setup", `{"code":"ABCDEFGHIJ","username":"lain","password":"rahasia123"}`)
}

func TestLoginLogoutAndGuessing(t *testing.T) {
	e := setup(t)
	e.admin()
	e.want(204, "", "POST", "/api/logout", "")
	e.want(401, "signed_out", "GET", "/api/servers", "")
	e.want(200, "", "POST", "/api/login", `{"username":"BUDI","password":"rahasia123"}`)
	c := e.browser()
	for i := range 6 {
		got, _ := e.do(c, "POST", "/api/login", `{"username":"budi","password":"salah"}`)
		if want := map[bool]int{true: 401, false: 429}[i < 5]; got != want {
			t.Fatalf("attempt %d: got %d, want %d", i+1, got, want)
		}
	}
	if got, _ := e.do(c, "POST", "/api/login", `{"username":"budi","password":"rahasia123"}`); got != 429 {
		t.Fatalf("correct password while blocked: %d", got)
	}
}

func TestChangePasswordSignsOutOtherBrowsers(t *testing.T) {
	e := setup(t)
	e.admin()
	other := e.browser()
	e.do(other, "POST", "/api/login", `{"username":"budi","password":"rahasia123"}`)
	e.want(403, "wrong_password", "POST", "/api/password", `{"old":"x","new":"rahasia456"}`)
	e.want(200, "", "POST", "/api/password", `{"old":"rahasia123","new":"rahasia456"}`)
	e.want(200, "", "GET", "/api/servers", "")
	if got, _ := e.do(other, "GET", "/api/servers", ""); got != 401 {
		t.Fatalf("other browser still signed in: %d", got)
	}
}

func TestCreateServer(t *testing.T) {
	e := setup(t)
	e.admin()
	e.want(400, "eula_required", "POST", "/api/servers", strings.Replace(newServer, "true", "false", 1))
	e.want(400, "unknown_version", "POST", "/api/servers", strings.Replace(newServer, "26.4.1", "9.9", 1))
	e.want(400, "memory_too_high", "POST", "/api/servers", strings.Replace(newServer, "2048", "9000", 1))
	e.want(400, "bad_name", "POST", "/api/servers", strings.Replace(newServer, "Survival", "  ", 1))
	if len(e.calls) != 0 {
		t.Fatalf("a refused server reached the node: %v", e.calls)
	}

	e.refuse = httpx.Err(409, "port_in_use")
	e.want(409, "port_in_use", "POST", "/api/servers", newServer)
	if l, _ := e.p.Store.Servers(context.Background()); len(l) != 0 {
		t.Fatal("a server the node refused is still listed")
	}
	e.refuse, e.calls = nil, nil
	out := e.want(201, "", "POST", "/api/servers", newServer)
	if out["port"] != 25566.0 || len(e.calls) != 1 || !strings.Contains(e.calls[0], `"java_major":25`) {
		t.Fatalf("got %v, node saw %v", out, e.calls)
	}

	id := "/api/servers/" + out["id"].(string)
	e.calls = nil
	e.want(204, "", "POST", id+"/command", `{"command":"say hi"}`)
	if want := "POST /servers/" + out["id"].(string) + `/command {"command":"say hi"}`; e.calls[0] != want {
		t.Fatalf("node saw %q, want %q", e.calls[0], want)
	}
	e.want(200, "", "PATCH", id, `{"name":"Kreatif","port":25570}`)
	if v, _ := e.p.Store.Server(context.Background(), out["id"].(string)); v.Name != "Kreatif" || v.Port != 25570 || !v.AutoStart || v.MemoryMB != 2048 {
		t.Fatalf("got %+v", v)
	}
	e.want(204, "", "DELETE", id, "")
	e.want(404, "not_found", "GET", id, "")
}

func (e *env) dial(id, origin string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	e.Cleanup(cancel)
	return websocket.Dial(ctx, e.srv.URL+"/api/servers/"+id+"/ws", &websocket.DialOptions{HTTPClient: e.c, HTTPHeader: http.Header{"Origin": {origin}}})
}

func TestConsoleSocket(t *testing.T) {
	e := setup(t)
	e.admin()
	id := e.want(201, "", "POST", "/api/servers", newServer)["id"].(string)
	if _, res, err := e.dial(id, "http://evil.example"); err == nil || res.StatusCode != 403 {
		t.Fatalf("another site could open the console: %v", err)
	}
	ws, _, err := e.dial(id, e.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := ws.Read(ctx); err != nil {
		t.Fatal(err)
	}
	e.want(204, "", "POST", "/api/logout", "")
	if _, _, err := ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("console stayed open after signing out")
	}
}

func TestCrossSiteRequestIsRefused(t *testing.T) {
	e := setup(t)
	e.admin()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/logout", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := e.c.Do(req)
	if err != nil || res.StatusCode != 403 {
		t.Fatalf("got %v, %v", res, err)
	}
	e.want(200, "", "GET", "/api/servers", "")
}
