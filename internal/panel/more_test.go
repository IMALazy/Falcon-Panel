package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
	"falcon-panel/internal/tunnel"
)

// machine adds a machine that runs Falcon's own code.
func (e *env) machine(id string) (*node.Manager, string) {
	e.Helper()
	dir := e.TempDir()
	m, err := node.New(dir, noJava{}, http.DefaultClient)
	if err != nil {
		e.Fatal(err)
	}
	link, err := tunnel.Local(m.Handler())
	if err != nil {
		e.Fatal(err)
	}
	e.Cleanup(func() { link.Close() })
	e.p.Store.EnsureNode(context.Background(), id, id)
	e.p.AttachNode(id, link)
	return m, dir
}

// place puts a server on a real machine, by way of the import that copies use.
func (e *env) place(nodeID, dir, name string, port int, kind string) store.Server {
	e.Helper()
	ctx := context.Background()
	v := store.Server{ID: newID(), NodeID: nodeID, Name: name, Kind: kind, Version: "1.21.1", MemoryMB: 1024, Port: port, AutoStart: true, BackupSkip: "logs"}
	if err := e.p.Store.CreateServer(ctx, v); err != nil {
		e.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "servers", v.ID, "world"), 0o755); err != nil {
		e.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "servers", v.ID, "world", "level.dat"), []byte("dunia"), 0o644)
	b, _ := json.Marshal(map[string]any{"id": v.ID, "spec": spec(v), "build": software.Build{Kind: kind, Version: v.Version, Jar: "server.jar", JavaMajor: 21}})
	if err := os.WriteFile(filepath.Join(dir, "node", v.ID+".json"), b, 0o600); err != nil {
		e.Fatal(err)
	}
	return v
}

func (e *env) until(what string, f func() bool) {
	e.Helper()
	for end := time.Now().Add(20 * time.Second); !f(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			e.Fatal("timed out: " + what)
		}
	}
}

func (e *env) stateOf(id string) (string, map[string]any) {
	out := e.want(200, "", "GET", "/api/servers/"+id, "")
	s, _ := out["status"].(map[string]any)
	return fmt.Sprint(s["state"]), out
}

func TestCopyAndMove(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	_, dirA := e.machine("nodea")
	v := e.place("nodea", dirA, "Asal", 31565, "paper")
	// The records are read when a node starts, so start it again.
	m, err := node.New(dirA, noJava{}, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	link, _ := tunnel.Local(m.Handler())
	defer link.Close()
	e.p.AttachNode("nodea", link)
	_, dirB := e.machine("nodeb")

	// A copy on another machine.
	out := e.want(201, "", "POST", "/api/servers", fmt.Sprintf(`{"name":"Salinan","node":"nodeb","from":{"server":%q}}`, v.ID))
	id := out["id"].(string)
	e.until("the copy", func() bool { s, _ := e.stateOf(id); return s == "offline" })
	if b, _ := os.ReadFile(filepath.Join(dirB, "servers", id, "world", "level.dat")); string(b) != "dunia" {
		t.Fatal(string(b))
	}
	if _, out := e.stateOf(id); fmt.Sprint(out["backup_skip"]) != "[logs]" || out["memory_mb"] != 1024.0 {
		t.Fatal(out)
	}

	// One from a backup.
	e.want(204, "", "POST", "/api/servers/"+v.ID+"/backups", "")
	backups := func() (l []node.Backup) {
		e.p.call(context.Background(), "nodea", "GET", "/servers/"+v.ID+"/backups", nil, &l)
		return
	}
	e.until("the backup", func() bool { return len(backups()) == 1 })
	b := backups()[0]
	e.want(404, "backup_not_found", "POST", "/api/servers", fmt.Sprintf(`{"name":"x","node":"nodeb","from":{"server":%q,"backup":"../x"}}`, v.ID))
	e.until("the backup to end", func() bool {
		_, out := e.stateOf(v.ID)
		return out["status"].(map[string]any)["backup"] == nil
	})
	id = e.want(201, "", "POST", "/api/servers", fmt.Sprintf(`{"name":"Lama","node":"nodeb","from":{"server":%q,"backup":%q}}`, v.ID, b.ID))["id"].(string)
	e.until("the copy of a backup", func() bool { s, _ := e.stateOf(id); return s == "offline" })

	// And the server itself.
	path := "/api/servers/" + v.ID
	e.want(400, "same_node", "POST", path+"/move", `{"node":"nodea"}`)
	e.want(404, "no_such_node", "POST", path+"/move", `{"node":"x"}`)
	e.p.startMove(v.ID, "nodeb")
	e.want(409, "moving", "POST", path+"/power", `{"action":"start"}`)
	e.p.endMove(v.ID, "nodeb", "")
	e.want(202, "", "POST", path+"/move", `{"node":"nodeb"}`)
	e.until("the move", func() bool { return e.p.moveOf(v.ID) == nil })
	s, now := e.stateOf(v.ID)
	if s != "offline" || now["node"] != "nodeb" {
		t.Fatal(s, now)
	}
	if _, err := os.Stat(filepath.Join(dirA, "servers", v.ID)); !os.IsNotExist(err) {
		t.Fatal("the old files stay")
	}
	if l, _ := filepath.Glob(filepath.Join(dirB, "backups", v.ID, "*.zip")); len(l) != 1 {
		t.Fatal("the backups did not come along")
	}
	list, _ := e.p.Store.Activities(context.Background(), v.ID, 0, 5)
	if fmt.Sprint(list) == "" || list[0].Action != "server_move" || list[0].Username != "budi" {
		t.Fatal(list)
	}
}

func TestFailedMoveStays(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer() // on the fake machine, which has no files to send
	e.machine("nodeb")
	e.state, e.kind = "offline", "paper"
	e.want(409, "wrong_state", "POST", "/api/servers/"+id+"/move", `{"node":"nodeb"}`)
	v, _ := e.p.Store.Server(context.Background(), id)
	n, _ := e.p.Store.Node(context.Background(), "nodeb")
	e.p.startMove(id, "nodeb")
	e.p.finishMove(context.Background(), "budi", v, n, 25565, false)
	if m := e.p.moveOf(id); m == nil || m.Error == "" {
		t.Fatal(m)
	}
	if now, _ := e.p.Store.Server(context.Background(), id); now.NodeID != LocalNode {
		t.Fatal("lost")
	}
	e.want(204, "", "POST", "/api/servers/"+id+"/power", `{"action":"start"}`)
}

func TestStorage(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	files := map[string]string{}
	var mu sync.Mutex
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := strings.TrimPrefix(r.URL.Path, "/ember/")
		switch {
		case r.Method == "PUT":
			b, _ := io.ReadAll(r.Body)
			files[key] = string(b)
		case r.Method == "DELETE":
			delete(files, key)
			w.WriteHeader(204)
		case r.URL.Query().Get("list-type") == "2":
			fmt.Fprint(w, "<ListBucketResult>")
			for k := range files {
				fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>1</Size></Contents>", k)
			}
			fmt.Fprint(w, "</ListBucketResult>")
		case files[key] == "":
			w.WriteHeader(404)
		default:
			io.WriteString(w, files[key])
		}
	}))
	defer far.Close()

	e.want(400, "bad_endpoint", "PUT", "/api/storage", `{"endpoint":"ftp://x","bucket":"ember"}`)
	e.want(400, "bad_bucket", "PUT", "/api/storage", `{"endpoint":"x","bucket":"../a"}`)
	e.want(400, "storage_key_needed", "PUT", "/api/storage", fmt.Sprintf(`{"endpoint":%q,"bucket":"ember"}`, far.URL))
	e.want(502, "storage_failed", "PUT", "/api/storage", `{"endpoint":"http://127.0.0.1:1","bucket":"ember","key_id":"k","secret":"rahasia"}`)
	e.want(204, "", "PUT", "/api/storage", fmt.Sprintf(`{"endpoint":%q,"bucket":"ember","key_id":"k","secret":"rahasia"}`, far.URL))
	e.want(204, "", "PUT", "/api/storage", fmt.Sprintf(`{"endpoint":%q,"bucket":"ember","key_id":"k","only":true}`, far.URL))
	out := e.want(200, "", "GET", "/api/storage", "")
	if out["set"] != true || out["only"] != true || strings.Contains(fmt.Sprint(out), "rahasia") {
		t.Fatal(out)
	}
	// Another address must not be sent the old secret.
	e.want(400, "storage_key_needed", "PUT", "/api/storage", `{"endpoint":"http://127.0.0.1:1","bucket":"ember","key_id":"k"}`)

	// Only requests about backups carry the key, and never one from outside.
	var seen []string
	tr := lender{tripper(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.Header.Get(node.StorageHeader))
		return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
	}), e.p}
	for _, path := range []string{"/servers/a/backups", "/servers/a/files"} {
		r, _ := http.NewRequest("GET", "http://node"+path, nil)
		r.Header.Set(node.StorageHeader, "palsu")
		tr.RoundTrip(r)
	}
	if e.p.storage(context.Background()).Header() != seen[0] || seen[1] != "" {
		t.Fatal(seen)
	}

	b, _ := json.Marshal(node.Backup{At: 5, Server: "Hilang", Build: &software.Build{Kind: "paper", Version: "1.21.1"}})
	mine := e.newServer()
	mu.Lock()
	files["aaaa1111/20260101-000000-abcd.json"], files["aaaa1111/20260101-000000-abcd.zip"] = string(b), "zip"
	files[mine+"/20260101-000000-abcd.json"] = string(b)
	mu.Unlock()
	res, err := e.c.Get(e.srv.URL + "/api/storage/backups")
	if err != nil {
		t.Fatal(err)
	}
	var list []storedBackup
	json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	if len(list) != 1 || list[0].Name != "Hilang" || !list[0].Stored {
		t.Fatalf("%+v", list)
	}
	e.want(409, "server_exists", "DELETE", "/api/storage/backups/"+mine+"/20260101-000000-abcd", "")
	e.want(204, "", "DELETE", "/api/storage/backups/aaaa1111/20260101-000000-abcd", "")
	mu.Lock()
	if len(files) != 1 {
		t.Fatal(files)
	}
	mu.Unlock()
	e.want(204, "", "DELETE", "/api/storage", "")
	e.want(409, "no_storage", "GET", "/api/storage/backups", "")
}

func TestLimitsAreForAdmins(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	path := "/api/servers/" + id
	out := e.want(200, "", "PATCH", path, `{"cpu_limit":150,"disk_mb":2048,"sleep_minutes":10,"lang":"id","backup_skip":["*.log"," a/b/ "]}`)
	if out["cpu_limit"] != 150.0 || fmt.Sprint(out["backup_skip"]) != "[*.log a/b]" {
		t.Fatal(out)
	}
	if last := e.calls[len(e.calls)-1]; !strings.Contains(last, `"cpu_limit":150,"disk_mb":2048,"sleep_minutes":10,"lang":"id","backup_skip":["*.log","a/b"]`) {
		t.Fatal(last)
	}
	e.want(400, "bad_skip", "PATCH", path, `{"backup_skip":["*"]}`)
	c, uid := e.guest()
	e.want(204, "", "PUT", path+"/access/"+uid, `{"perms":["settings"]}`)
	if got, out := e.do(c, "PATCH", path, `{"disk_mb":0}`); got != 403 {
		t.Fatal(got, out)
	}
	if got, out := e.do(c, "PATCH", path, `{"disk_mb":2048,"sleep_minutes":0}`); got != 200 {
		t.Fatal(got, out)
	}
}

func TestProxyKnowsItsServers(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	ctx := context.Background()
	add := func(id, kind string, port int) {
		if err := e.p.Store.CreateServer(ctx, store.Server{ID: id, NodeID: LocalNode, Name: id, Kind: kind, Version: "1", MemoryMB: 1024, Port: port}); err != nil {
			t.Fatal(err)
		}
	}
	add("proxy001", "velocity", 25565)
	add("proxy002", "velocity", 25577)
	add("paper001", "paper", 25566)
	add("fabric01", "fabric", 25567)
	path := "/api/servers/proxy001/proxy"
	e.want(409, "not_a_proxy", "GET", "/api/servers/paper001/proxy", "")
	for body, code := range map[string]string{
		`{"servers":[{"id":"paper001","name":"Lobi 1"}]}`:                         "bad_proxied_name",
		`{"servers":[{"id":"paper001","name":"a"},{"id":"fabric01","name":"a"}]}`: "proxied_twice",
		`{"servers":[{"id":"proxy002","name":"a"}]}`:                              "proxy_kind",
		`{"servers":[{"id":"zzzzzzzz","name":"a"}]}`:                              "not_found",
	} {
		if _, out := e.do(e.c, "PUT", path, body); out["error"] != code {
			t.Errorf("%s: %v", body, out)
		}
	}
	e.calls = nil
	out := e.want(200, "", "PUT", path, `{"servers":[{"id":"paper001","name":"lobi"},{"id":"fabric01","name":"mod"}]}`)
	if len(out["servers"].([]any)) != 2 || len(out["others"].([]any)) != 0 {
		t.Fatal(out)
	}
	log := strings.Join(e.calls, "\n")
	if !strings.Contains(log, `/servers/proxy001/proxy {"servers":[{"name":"lobi","address":"127.0.0.1:25566"},{"name":"mod","address":"127.0.0.1:25567"}]}`) || !strings.Contains(log, `/servers/paper001/behind {"secret":"s3"}`) || strings.Contains(log, "fabric01/behind") {
		t.Fatal(log)
	}
	e.want(409, "proxied_already", "PUT", "/api/servers/proxy002/proxy", `{"servers":[{"id":"paper001","name":"x"}]}`)
	e.calls = nil
	e.want(200, "", "PATCH", "/api/servers/paper001", `{"port":25599}`)
	if log := strings.Join(e.calls, "\n"); !strings.Contains(log, "127.0.0.1:25599") {
		t.Fatal(log)
	}
	e.calls = nil
	e.want(204, "", "DELETE", "/api/servers/proxy001", "")
	if log := strings.Join(e.calls, "\n"); !strings.Contains(log, `/servers/paper001/behind {"secret":""}`) {
		t.Fatal(log)
	}
}

func TestAlertsAboutStateAndSchedules(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	var mu sync.Mutex
	var got []string
	hook := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var m alertMessage
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		got = append(got, m.Event)
		mu.Unlock()
	}))
	defer hook.Close()
	e.p.alerts, e.p.alertRetry = hook.Client(), time.Millisecond
	path := "/api/servers/" + id + "/alert"
	e.want(400, "bad_request", "PUT", path, fmt.Sprintf(`{"url":%q,"events":["x"]}`, hook.URL))
	e.want(400, "bad_webhook", "PUT", path, `{"events":["state"]}`)
	e.want(204, "", "PUT", path, fmt.Sprintf(`{"url":%q,"events":["crash"]}`, hook.URL))
	e.want(204, "", "PUT", path, `{"events":["crash","state","schedule"]}`) // the address stays
	look := func(state string) {
		e.mu.Lock()
		e.state = state
		e.mu.Unlock()
		e.p.lookForCrashes(context.Background())
	}
	for _, s := range []string{"running", "running", "stopping", "offline", "asleep", "starting", "running", "crashed"} {
		look(s)
	}
	mu.Lock()
	if s := strings.Join(got, " "); s != "test test down up" {
		t.Fatal(s)
	}
	mu.Unlock()
	v, _ := e.p.Store.Server(context.Background(), id)
	e.p.tellSchedule(context.Background(), v, store.Schedule{Name: "Malam", Action: "backup"}, "disk_full")
	e.p.mu.Lock()
	e.p.nodes[LocalNode].Close()
	delete(e.p.nodes, LocalNode)
	e.p.mu.Unlock()
	for range lostAfter + 1 {
		look("running")
	}
	if s := strings.Join(got, " "); s != "test test down up schedule lost" {
		t.Fatal(s)
	}
	if m := scheduleMessage("id", "A", store.Schedule{Name: "Malam", Action: "backup"}, "aneh"); m.Text != `Jadwal backup "Malam" di server A gagal. Kode kesalahan: aneh.` {
		t.Fatal(m.Text)
	}
}

func TestMemoryLimit(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.want(400, "mem_limit_low", "POST", "/api/servers", strings.Replace(newServer, `"port":0`, `"port":0,"mem_limit_mb":2100`, 1))
	id := e.newServer()
	path := "/api/servers/" + id
	e.want(400, "mem_limit_low", "PATCH", path, `{"mem_limit_mb":2048}`)
	if out := e.want(200, "", "PATCH", path, `{"mem_limit_mb":3072}`); out["mem_limit_mb"] != 3072.0 {
		t.Fatal(out)
	}
	if last := e.calls[len(e.calls)-1]; !strings.Contains(last, `"mem_limit_mb":3072`) {
		t.Fatal(last)
	}
	// Whoever may change the settings cannot get around it.
	c, uid := e.guest()
	e.want(204, "", "PUT", path+"/access/"+uid, `{"perms":["settings"]}`)
	for body, want := range map[string]int{`{"mem_limit_mb":0}`: 403, `{"memory_mb":4096}`: 400, `{"memory_mb":2560}`: 200} {
		if got, out := e.do(c, "PATCH", path, body); got != want {
			t.Errorf("%s: %d %v", body, got, out)
		}
	}
	e.want(200, "", "PATCH", path, `{"mem_limit_mb":0}`)
}

func TestLoaderChoice(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	fabric := func(loader string) string {
		return strings.Replace(newServer, `"vanilla"`, `"fabric","loader":"`+loader+`"`, 1)
	}
	e.want(400, "unknown_version", "POST", "/api/servers", fabric("9.9"))
	out := e.want(201, "", "POST", "/api/servers", fabric("0.21.0"))
	if last := e.calls[len(e.calls)-1]; !strings.Contains(last, `"number":"0.21.0"`) || out["loader"] != "0.21.0" {
		t.Fatal(last, out)
	}
	path := "/api/servers/" + out["id"].(string)
	e.want(204, "", "POST", path+"/install", `{"kind":"fabric","version":"26.4.1"}`)
	if last := e.calls[len(e.calls)-1]; !strings.Contains(last, `"number":"0.20.1"`) {
		t.Fatal(last)
	}
	for p, want := range map[string]int{"fabric/versions/26.4.1": 200, "fabric/versions/1.0": 400, "vanilla/versions/26.4.1": 404} {
		if got, out := e.do(e.c, "GET", "/api/software/"+p+"/loaders", ""); got != want {
			t.Errorf("%s: %d %v", p, got, out)
		}
	}
}

func TestImportServer(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	out := e.want(200, "", "POST", "/api/uploads?node=local", "paper")
	if out["id"] != "abcdefgh12345678" || out["kind"] != "paper" || out["size"] != 5.0 {
		t.Fatal(out)
	}
	with := strings.Replace(newServer, `"port":0`, `"port":0,"upload":"abcdefgh12345678"`, 1)
	e.want(400, "eula_required", "POST", "/api/servers", strings.Replace(with, `"accept_eula":true`, `"accept_eula":false`, 1))
	e.want(201, "", "POST", "/api/servers", with)
	if last := e.calls[len(e.calls)-1]; !strings.Contains(last, `"upload":"abcdefgh12345678"`) {
		t.Fatal(last)
	}
	e.want(503, "node_offline", "POST", "/api/uploads?node=jauh", "paper")
	e.want(204, "", "DELETE", "/api/uploads/abcdefgh12345678", "")
	c, _ := e.guest()
	for _, m := range []string{"POST /api/uploads", "DELETE /api/uploads/abcdefgh12345678"} {
		method, path, _ := strings.Cut(m, " ")
		if got, _ := e.do(c, method, path, "x"); got != 403 {
			t.Errorf("%s by a guest: %d", m, got)
		}
	}
}
