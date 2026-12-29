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
	"slices"
	"strconv"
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
	state  string       // of every server
	kind   string       // of every server
	addons []node.Addon // on every server
	crash  *node.Crash  // of every server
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
		switch r.URL.Path {
		case "/game":
			io.WriteString(w, `[{"version":"26.4.1","stable":true}]`)
			return
		case "/loader/26.4.1":
			io.WriteString(w, `[{"loader":{"version":"0.21.0"}},{"loader":{"version":"0.20.1","stable":true}}]`)
			return
		case "/installer":
			io.WriteString(w, `[{"version":"2.0.1","stable":true}]`)
			return
		}
		if r.URL.Path == "/m" {
			fmt.Fprintf(w, `{"versions":[{"id":"26.4.1","type":"release","url":"http://%s/v","releaseTime":"2026-12-17T00:00:00Z"}]}`, r.Host)
			return
		}
		fmt.Fprint(w, `{"javaVersion":{"majorVersion":25},"downloads":{"server":{"sha1":"aa","size":1,"url":"http://x/s.jar"}}}`)
	}))
	t.Cleanup(src.Close)
	cat := software.New(src.Client())
	cat.MojangURL, cat.FabricMeta, cat.FabricMaven = src.URL+"/m", src.URL, src.URL

	e := &env{T: t}
	n := http.NewServeMux()
	n.HandleFunc("GET /info", func(w http.ResponseWriter, _ *http.Request) { httpx.OK(w, node.Info{MemTotal: 8 << 30}) })
	n.HandleFunc("GET /ports/suggest", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"port":25566}`) })
	n.HandleFunc("GET /servers", func(w http.ResponseWriter, _ *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		out := []node.Status{}
		list, _ := db.Servers(context.Background())
		for _, v := range list {
			out = append(out, node.Status{ID: v.ID, State: node.State(e.state), Crash: e.crash})
		}
		httpx.OK(w, out)
	})
	n.HandleFunc("GET /servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		httpx.OK(w, node.Status{ID: r.PathValue("id"), State: node.State(e.state), Kind: e.kind, Version: "1.21.1"})
	})
	n.HandleFunc("GET /servers/{id}/addons", func(w http.ResponseWriter, _ *http.Request) { httpx.OK(w, e.addons) })
	n.HandleFunc("GET /servers/{id}/addons/icon", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", r.FormValue("name"))
		io.WriteString(w, r.FormValue("folder"))
	})
	n.HandleFunc("PUT /servers/{id}/proxy", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.calls = append(e.calls, r.URL.Path+" "+string(b))
		io.WriteString(w, `{"secret":"s3"}`)
	})
	n.HandleFunc("POST /uploads", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		httpx.OK(w, node.Upload{ID: "abcdefgh12345678", Detected: node.Detected{Kind: string(b), Size: r.ContentLength}})
	})
	n.HandleFunc("GET /servers/{id}/ws", func(w http.ResponseWriter, r *http.Request) {
		if ws, err := websocket.Accept(w, r, nil); err == nil {
			ws.Write(r.Context(), websocket.MessageText, []byte(strconv.Quote(r.URL.RawQuery)))
			<-ws.CloseRead(r.Context()).Done()
		}
	})
	n.HandleFunc("GET /servers/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<script>"+r.FormValue("path"))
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
	t.Parallel()
	e := setup(t)
	open := map[string]bool{"GET /api/bootstrap": true, "POST /api/setup": true, "POST /api/login": true, "POST /api/login/passkey": true, "PUT /api/login/passkey": true}
	for _, r := range e.p.routes() {
		if open[r.pattern] != (r.access == public) {
			t.Errorf("%s: unexpected access level", r.pattern)
		}
		if r.access == public {
			continue
		}
		m, path := paths(r, "abcd1234", "1")
		if got, _ := e.do(e.c, m, path, "{}"); got != 401 {
			t.Errorf("%s: got %d without a session", r.pattern, got)
		}
	}
}

// paths fills in a route's pattern for a server and a user.
func paths(r route, server, user string) (method, path string) {
	method, path, _ = strings.Cut(r.pattern, " ")
	return method, strings.NewReplacer("{id}", server, "{kind}", "paper", "{user}", user, "{schedule}", "1", "{backup}", "x", "{database}", "1", "{host}", "1", "{node}", "x", "{session}", "x", "{passkey}", "1", "{key}", "1", "{server}", "x").Replace(path)
}

// guest signs in as a new ordinary user.
func (e *env) guest() (*http.Client, string) {
	e.Helper()
	u, err := e.p.Store.CreateUser(context.Background(), "tamu", auth.Hash("rahasia123"), false)
	if err != nil {
		e.Fatal(err)
	}
	c := e.browser()
	if got, _ := e.do(c, "POST", "/api/login", `{"username":"tamu","password":"rahasia123"}`); got != 200 {
		e.Fatalf("login: %d", got)
	}
	return c, fmt.Sprint(u.ID)
}

func (e *env) newServer() string {
	e.Helper()
	return e.want(201, "", "POST", "/api/servers", newServer)["id"].(string)
}

func TestOrdinaryUserCannotReachAnything(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	c, uid := e.guest()
	e.calls = nil
	for _, r := range e.p.routes() {
		want := map[access]int{admin: 403, owner: 403, onServer: 404}[r.access]
		if want == 0 {
			continue
		}
		m, path := paths(r, id, uid)
		if got, _ := e.do(c, m, path, "{}"); got != want {
			t.Errorf("%s: got %d, want %d", r.pattern, got, want)
		}
	}
	if len(e.calls) != 0 {
		t.Errorf("requests reached the node: %v", e.calls)
	}
}

// Every server route must open with exactly its own permission.
func TestEachPermissionOpensOnlyItsRoutes(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	c, uid := e.guest()
	n, _ := strconv.ParseInt(uid, 10, 64)
	for _, r := range e.p.routes() {
		if r.access != onServer || r.perm == seeServer {
			continue
		}
		m, path := paths(r, id, uid)
		others := slices.DeleteFunc(slices.Clone(grantable), func(k string) bool { return k == r.perm })
		e.p.Store.SetAccess(context.Background(), id, n, others)
		if got, _ := e.do(c, m, path, "{}"); got != 403 {
			t.Errorf("%s: got %d with every permission except %s", r.pattern, got, r.perm)
		}
		if r.perm == adminOnly {
			continue
		}
		e.p.Store.SetAccess(context.Background(), id, n, []string{r.perm})
		if got, out := e.do(c, m, path, "{}"); got == 401 || got == 403 || out["error"] == "not_found" {
			t.Errorf("%s: got %d %v with %s", r.pattern, got, out, r.perm)
		}
	}
}

func TestAccessRules(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	c, uid := e.guest()
	path := "/api/servers/" + id + "/access/" + uid
	e.want(400, "bad_request", "PUT", path, `{"perms":["power","admin"]}`)
	e.want(204, "", "PUT", path, `{"perms":["files_write","console_send"]}`)
	_, out := e.do(c, "GET", "/api/servers/"+id, "")
	if got := fmt.Sprint(out["perms"]); got != "[console_send files_write files_read console_view]" {
		t.Fatalf("perms %s", got)
	}
	e.want(204, "", "PUT", path, `{"perms":[]}`)
	if got, _ := e.do(c, "GET", "/api/servers/"+id, ""); got != 404 {
		t.Fatalf("still visible: %d", got)
	}
}

func TestRevokingAccessClosesConsole(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	c, uid := e.guest()
	path := "/api/servers/" + id + "/access/" + uid
	e.want(204, "", "PUT", path, `{"perms":["power"]}`)
	e.c, c = c, e.c
	ws, _, err := e.dial(id, e.srv.URL)
	e.c = c
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, b, err := ws.Read(ctx); err != nil || string(b) != `"lines=0"` {
		t.Fatalf("a user without console access got %s, %v", b, err)
	}
	e.want(204, "", "PUT", path, `{"perms":[]}`)
	if _, _, err := ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("console stayed open")
	}
}

func TestServerFilesNeverRunInThePanel(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	res, err := e.c.Get(e.srv.URL + "/api/servers/" + id + "/file?path=a%2Fj%C3%A9.html")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	h := res.Header
	if b, _ := io.ReadAll(res.Body); string(b) != "<script>a/jé.html" || h.Get("Content-Type") != "application/octet-stream" ||
		h.Get("Content-Disposition") != "attachment; filename*=utf-8''j%C3%A9.html" ||
		fmt.Sprint(h["Content-Security-Policy"]) != "[sandbox; default-src 'none']" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%s %v", b, h)
	}
}

func TestUploadArrivesWhole(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	path := "/api/servers/" + e.newServer() + "/file?path=a"
	e.calls = nil
	req, _ := http.NewRequest("PUT", e.srv.URL+path, strings.NewReader("a=1&b=2"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	e.refuse = nil
	res, err := e.c.Do(req)
	if err != nil || res.StatusCode != 204 || !strings.HasSuffix(e.calls[0], "/file a=1&b=2") {
		t.Fatalf("%v %v %q", res, err, e.calls)
	}
}

func TestUsers(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.want(409, "last_admin", "PATCH", "/api/users/1", `{"admin":false}`)
	e.want(409, "delete_self", "DELETE", "/api/users/1", "")
	e.want(409, "username_taken", "POST", "/api/users", `{"username":"Budi","password":"rahasia123"}`)
	e.want(201, "", "POST", "/api/users", `{"username":"ani","password":"rahasia123"}`)
	c := e.browser()
	e.do(c, "POST", "/api/login", `{"username":"ani","password":"rahasia123"}`)
	e.want(204, "", "PATCH", "/api/users/2", `{"password":"rahasia456"}`)
	if got, _ := e.do(c, "GET", "/api/servers", ""); got != 401 {
		t.Fatalf("still signed in after a password reset: %d", got)
	}
	e.want(204, "", "DELETE", "/api/users/2", "")
	e.want(404, "no_such_user", "DELETE", "/api/users/2", "")
}

func TestActivityRecordsOnlySuccess(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	e.want(204, "", "POST", "/api/servers/"+id+"/command", `{"command":"say hi"}`)
	e.want(400, "bad_name", "PATCH", "/api/servers/"+id, `{"name":" "}`)
	e.do(e.browser(), "POST", "/api/login", `{"username":"rahasia-salah-ketik","password":"x"}`)
	list, err := e.p.Store.Activities(context.Background(), "", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range list {
		got = append(got, a.Username+" "+a.Action+" "+a.ServerName+" "+a.Detail)
	}
	want := []string{" login_failed  127.0.0.1", "budi command Survival say hi", "budi server_create Survival vanilla 26.4.1", "budi setup  127.0.0.1"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestSetup(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
