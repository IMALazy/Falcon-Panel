package node

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/s3"
	"falcon-panel/internal/software"
)

// bucket is a storage that keeps files in memory.
type bucket struct {
	mu    sync.Mutex
	files map[string][]byte
	full  bool
}

func (b *bucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	in, _ := io.ReadAll(r.Body)
	b.mu.Lock()
	defer b.mu.Unlock()
	switch r.Method {
	case "PUT":
		if b.full {
			w.WriteHeader(403)
			return
		}
		b.files[r.URL.Path] = in
	case "DELETE":
		delete(b.files, r.URL.Path)
	default:
		if b.files[r.URL.Path] == nil {
			w.WriteHeader(404)
		}
		w.Write(b.files[r.URL.Path])
	}
}

func (b *bucket) names() (out []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k := range b.files {
		out = append(out, k)
	}
	slices.Sort(out)
	return
}

func TestBackupsElsewhere(t *testing.T) {
	t.Parallel()
	far := &bucket{files: map[string][]byte{}}
	srv := httptest.NewServer(far)
	defer srv.Close()
	w := site(t)
	store := Storage{Bucket: s3.Bucket{Endpoint: srv.URL, Region: "auto", Name: "b", KeyID: "k", Secret: "s"}, Only: true}
	ask := func(status int, method, path, body string) string {
		t.Helper()
		r := httptest.NewRequest(method, "/servers/"+id+path, strings.NewReader(body))
		r.Header.Set(StorageHeader, store.Header())
		rec := httptest.NewRecorder()
		w.h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	w.write("world/level.dat", "dunia")
	ask(204, "POST", "/backups", `{"wait":true}`)
	l := w.backups()
	if len(l) != 1 || l[0].Here || !l[0].Stored || l[0].Size == 0 || l[0].Server == "" || len(far.names()) != 2 {
		t.Fatalf("%+v %v", l, far.names())
	}
	if zip := ask(200, "GET", "/backups/"+l[0].ID, ""); int64(len(zip)) != l[0].Size {
		t.Fatal(len(zip))
	}
	w.want(409, "no_storage", "POST", "/backups/"+l[0].ID+"/restore", "")
	w.write("world/level.dat", "rusak")
	ask(204, "POST", "/backups/"+l[0].ID+"/restore", "")
	waitFor(t, w.i, Offline)
	if w.read("world/level.dat") != "dunia" {
		t.Fatal(console(w.i))
	}

	// A storage that refuses must not cost the backup that was made.
	far.full = true
	ask(409, "POST", "/backups", `{"wait":true}`)
	if l := w.backups(); len(l) != 2 || !l[0].Here || l[0].Stored {
		t.Fatalf("%+v", l)
	}
	if s := waitFor(t, w.i, Offline); s.BackupError != "upload_failed" {
		t.Fatal(s.BackupError)
	}
	far.full = false
	store.Only = false
	ask(204, "POST", "/backups", `{"wait":true,"auto":true,"keep":1}`)
	ask(204, "POST", "/backups", `{"wait":true,"auto":true,"keep":1}`)
	if n := len(far.names()); n != 4 {
		t.Fatalf("old copies stay: %v", far.names())
	}
	ask(204, "DELETE", "/backups/"+l[0].ID, "")
	if n := len(far.names()); n != 2 {
		t.Fatal(far.names())
	}
}

func TestWhatBackupsLeaveOut(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.i.rec.Spec.BackupSkip = []string{"plugins/dynmap/web", "*.log", "/cache"}
	for _, f := range []string{"plugins/dynmap/web/a.png", "plugins/dynmap/config.txt", "logs/x.log", "cache/a", "world/cache/b"} {
		w.write(f, "lama")
	}
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	b := w.backups()[0]
	for _, f := range []string{"plugins/dynmap/web/a.png", "plugins/dynmap/config.txt", "world/cache/b"} {
		w.write(f, "baru")
	}
	w.want(204, "", "POST", "/backups/"+b.ID+"/restore", "")
	waitFor(t, w.i, Offline)
	for f, want := range map[string]string{
		"plugins/dynmap/web/a.png": "baru", "logs/x.log": "lama", "cache/a": "lama", // never in the backup, so they stay
		"plugins/dynmap/config.txt": "lama", "world/cache/b": "lama",
	} {
		if got := w.read(f); got != want {
			t.Errorf("%s: %q", f, got)
		}
	}
	for _, bad := range []string{"/", "*", "..", "[a", "a\nb"} {
		if l, err := CleanSkips([]string{bad}); err == nil {
			t.Errorf("%q: %v", bad, l)
		}
	}
	if l, err := CleanSkips([]string{` plugins\x/ `, "", "/cache", "../a/b"}); err != nil || strings.Join(l, " ") != "plugins/x /cache a/b" {
		t.Error(l, err)
	}
}

// What a backup leaves out exists only once. A restore that cannot keep it must
// not happen at all.
func TestRestoreNeverLosesWhatBackupsLeaveOut(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.i.rec.Spec.BackupSkip = []string{"/cache", "map/tiles"}
	w.write("map", "a file, back then")
	w.write("world/level.dat", "lama")
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	b := w.backups()[0]
	must(t, os.Remove(filepath.Join(w.i.dir, "map")))
	now := map[string]string{"cache/a": "1", "map/tiles/b.png": "2", "world/level.dat": "baru"}
	for f, text := range now {
		w.write(f, text)
	}
	// The folder has no place in the backup, where its parent is a file.
	w.want(204, "", "POST", "/backups/"+b.ID+"/restore", "")
	if s := waitFor(t, w.i, Offline); s.Reason != "restore_failed" {
		t.Errorf("%+v", s)
	}
	for f, want := range now {
		if got, _ := os.ReadFile(filepath.Join(w.i.dir, f)); string(got) != want {
			t.Errorf("%s: %q", f, got)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(w.i.m.files, ".*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestInterruptedRestoreKeepsWhatBackupsLeaveOut(t *testing.T) {
	t.Parallel()
	for _, swapping := range []bool{false, true} {
		dir := t.TempDir()
		m := manager(t, dir)
		i := create(t, m, "ok")
		must(t, os.WriteFile(filepath.Join(i.dir, "level.dat"), []byte("sekarang"), 0o644))
		fresh := i.aside("restore")
		must(t, os.MkdirAll(filepath.Join(fresh, "plugins", "web"), 0o755))
		must(t, os.WriteFile(filepath.Join(fresh, "plugins", "web", "a.png"), []byte("peta"), 0o644))
		must(t, os.WriteFile(filepath.Join(fresh, "level.dat"), []byte("backup"), 0o644))
		i.mu.Lock()
		i.rec.Carried = []string{"plugins/web"}
		must(t, i.save())
		i.mu.Unlock()
		if swapping {
			must(t, os.Rename(i.dir, i.aside("old")))
		}
		m = manager(t, dir)
		m.Resume()
		i, err := m.get(id)
		must(t, err)
		for f, want := range map[string]string{"level.dat": "sekarang", "plugins/web/a.png": "peta"} {
			if got, _ := os.ReadFile(filepath.Join(i.dir, f)); string(got) != want {
				t.Errorf("swapping %v, %s: %q", swapping, f, got)
			}
		}
		if left, _ := filepath.Glob(filepath.Join(m.files, ".*")); len(left) != 0 || i.rec.Carried != nil {
			t.Errorf("swapping %v, left behind: %v %v", swapping, left, i.rec.Carried)
		}
	}
}

// knock acts like the game: it asks for the status, or joins with a name.
func knock(t *testing.T, port int, name string) string {
	t.Helper()
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	next := byte(1)
	if name != "" {
		next = 2
	}
	hello := append(binary.AppendUvarint(nil, 770), 1, 'x', 0, 80, next)
	writePacket(c, 0, hello)
	if name == "" {
		writePacket(c, 0, nil)
	} else {
		writePacket(c, 0, append([]byte{byte(len(name))}, name...))
	}
	r := bufio.NewReader(c)
	binary.ReadUvarint(r)
	r.ReadByte()
	n, _ := binary.ReadUvarint(r)
	b := make([]byte, n)
	io.ReadFull(r, b)
	return string(b)
}

func TestSleepsUntilSomeoneJoins(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	m.SleepUnit = 100 * time.Millisecond
	i := create(t, m, "ok")
	i.mu.Lock()
	i.rec.Spec.SleepMinutes, i.rec.Spec.Lang = 1, "id"
	port := i.rec.Spec.Port
	i.mu.Unlock()
	must(t, os.WriteFile(filepath.Join(i.dir, "server.properties"), []byte("white-list=true\nmax-players=7\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(i.dir, "whitelist.json"), []byte(`[{"name":"Budi"}]`), 0o644))
	must(t, i.start())
	waitFor(t, i, Running)
	i.mayDoze(time.Now())
	waitFor(t, i, Running)
	i.mayDoze(time.Now().Add(-time.Second))
	waitFor(t, i, Asleep)
	if !i.rec.Wanted {
		t.Fatal("it would not come back after a restart of Falcon")
	}
	if s := knock(t, port, ""); !strings.Contains(s, "tidur") || !strings.Contains(s, `"protocol":770`) || !strings.Contains(s, `"max":7`) {
		t.Fatal(s)
	}
	knock(t, port, "Maling")
	waitFor(t, i, Asleep)
	if s := knock(t, port, "budi"); !strings.Contains(s, "bangun") {
		t.Fatal(s)
	}
	waitFor(t, i, Running)

	i.mayDoze(time.Now().Add(-time.Second))
	waitFor(t, i, Asleep)
	must(t, i.stop(false, false))
	if waitFor(t, i, Offline); !canListen(port) || i.rec.Wanted {
		t.Fatal("still there after it was turned off")
	}
}

func TestDiskLimit(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	w := &web{t, m.Handler(), i.dir, i}
	limit := func(mb int) { i.mu.Lock(); i.rec.Spec.DiskMB = mb; i.sized = time.Time{}; i.mu.Unlock() }
	limit(1)
	must(t, i.start())
	waitFor(t, i, Running)
	i.checkSize()
	waitFor(t, i, Running)
	w.write("world/r.mca", strings.Repeat("x", 2<<20))
	i.checkSize()
	if s := waitFor(t, i, Offline); s.Reason != "disk_limit" {
		t.Fatalf("%+v", s)
	}
	w.want(507, "disk_limit", "PUT", "/file?path=a.txt", "x")
	must(t, i.start())
	if s := waitFor(t, i, Crashed); s.Reason != "disk_limit" {
		t.Fatalf("%+v", s)
	}
	limit(0)
	w.want(200, "", "PUT", "/file?path=a.txt", "x")
}

func TestCPULimit(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	i.rec.Spec.CPULimit = 150
	must(t, i.start())
	waitFor(t, i, Running)
	if !strings.Contains(console(i), "-XX:ActiveProcessorCount=2") {
		t.Fatal(console(i))
	}
}

func TestServerTravels(t *testing.T) {
	t.Parallel()
	from, to := manager(t, t.TempDir()), manager(t, t.TempDir())
	i := create(t, from, "ok")
	w := &web{t, from.Handler(), i.dir, i}
	w.write("world/level.dat", "dunia")
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	h := to.Handler()
	send := func(status int, method, path, kind string, body io.Reader) {
		t.Helper()
		r := httptest.NewRequest(method, "/servers/"+id+path, body)
		r.Header.Set("Content-Type", kind)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
	}
	expect, _ := json.Marshal(CreateRequest{Import: true, Spec: Spec{Name: "Baru", MemoryMB: 1024, Port: freePort(t, to)}, Build: software.Build{Kind: "paper"}})
	whole := w.want(200, "", "GET", "/export?backups=1", "")

	// Half a stream is no server, and does not stand in the way of another try.
	send(204, "PUT", "", "", bytes.NewReader(expect))
	send(409, "PUT", "/import", "application/x-tar", strings.NewReader(whole[:len(whole)-4000]))
	send(204, "PUT", "", "", bytes.NewReader(expect))
	send(204, "PUT", "/import", "application/x-tar", strings.NewReader(whole))
	got, _ := to.get(id)
	if code(got.start()) != "wrong_state" {
		t.Fatal("it started before the panel knew where it is")
	}
	send(204, "POST", "/arrive", "", nil)
	send(409, "PUT", "", "", bytes.NewReader(expect)) // a real server is never replaced
	g := &web{t, h, got.dir, got}
	if b, _ := os.ReadFile(filepath.Join(got.dir, "world/level.dat")); string(b) != "dunia" || len(g.backups()) != 1 {
		t.Fatal(string(b), g.backups())
	}
	must(t, got.start())
	waitFor(t, got, Running)

	// And from a backup.
	b := w.backups()[0]
	zip := w.want(200, "", "GET", "/backups/"+b.ID, "")
	other, _ := json.Marshal(CreateRequest{Import: true, Spec: Spec{Name: "Baru", MemoryMB: 1024, Port: freePort(t, to)}, Build: *b.Build})
	r := httptest.NewRequest("PUT", "/servers/zzzz9999", bytes.NewReader(other))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 204 {
		t.Fatal(rec.Body)
	}
	r = httptest.NewRequest("PUT", "/servers/zzzz9999/import", strings.NewReader(zip))
	r.Header.Set("Content-Type", "application/zip")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if x, _ := to.get("zzzz9999"); rec.Code != 204 || x.rec.Build.Jar != "server.jar" {
		t.Fatal(rec.Code, rec.Body)
	}
}

func TestIcon(t *testing.T) {
	t.Parallel()
	w := site(t)
	pic := func(size int) string {
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size)))
		return b.String()
	}
	w.want(404, "not_found", "GET", "/icon", "")
	w.want(400, "bad_icon", "PUT", "/icon", pic(32))
	w.want(400, "bad_icon", "PUT", "/icon", "<svg>")
	w.want(204, "", "PUT", "/icon", pic(64))
	if w.want(200, "", "GET", "/icon", "") != pic(64) || waitFor(t, w.i, Offline).Icon == 0 {
		t.Fatal("no icon")
	}
	w.want(204, "", "DELETE", "/icon", "")
	if waitFor(t, w.i, Offline).Icon != 0 {
		t.Fatal("still there")
	}
}

func TestProxySettings(t *testing.T) {
	list := []Backend{{"lobi", "127.0.0.1:25566"}, {"survival", "10.0.0.2:25565"}}
	want := "[servers]\nlobi = \"127.0.0.1:25566\"\nsurvival = \"10.0.0.2:25565\"\ntry = [\"lobi\", \"survival\"]\n"
	s := setServers(proxyStart, list)
	if !strings.Contains(s, want+"\n[forced-hosts]\n") || setServers(s, list) != s || strings.Contains(setServers(s, nil), "lobi") {
		t.Fatal(s)
	}
	// The way Velocity writes it itself, with a list over several lines.
	s = setServers("bind = \"x\"\n[servers]\n# Configure\nold = \"1:2\"\ntry = [\n  \"old\"\n]\n\n[advanced]\nx = 1\n", list)
	if s != "bind = \"x\"\n"+want+"\n[advanced]\nx = 1\n" {
		t.Fatal(s)
	}
	if s := setServers("a = 1", list); s != "a = 1\n\n"+want {
		t.Fatal(s)
	}
}

func TestYAMLKeepsTheRest(t *testing.T) {
	set := [][2]string{{"enabled", "true"}, {"secret", "'x'"}}
	path := []string{"proxies", "velocity"}
	for in, want := range map[string]string{
		"": "proxies:\n  velocity:\n    enabled: true\n    secret: 'x'\n",
		"a: 1\nproxies:\n  bungee-cord:\n    online-mode: true\n  velocity:\n    enabled: false\n    online-mode: true\n    secret: ''\nz:\n  enabled: 5\n": "a: 1\nproxies:\n  bungee-cord:\n    online-mode: true\n  velocity:\n    enabled: true\n    online-mode: true\n    secret: 'x'\nz:\n  enabled: 5\n",
		"proxies:\n    x: 1\n\nz: 2\n": "proxies:\n    x: 1\n    velocity:\n      enabled: true\n      secret: 'x'\n\nz: 2\n",
		"proxies: {}\nz: 2\n":          "proxies:\n  velocity:\n    enabled: true\n    secret: 'x'\nz: 2\n",
	} {
		if got := setYAML(in, path, set); got != want {
			t.Errorf("%q\ngot  %q\nwant %q", in, got, want)
		}
	}
}

func TestBehindAProxy(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.want(400, "bad_request", "PUT", "/proxy", `{"servers":[]}`)
	w.want(204, "", "PUT", "/behind", `{"secret":"rahasia"}`)
	if !strings.Contains(w.read(paperFile), "secret: 'rahasia'") || !strings.Contains(w.read(propsFile), "online-mode=false") {
		t.Fatal(w.read(paperFile), w.read(propsFile))
	}
	w.want(204, "", "PUT", "/behind", `{"secret":""}`)
	if !strings.Contains(w.read(paperFile), "enabled: false") || !strings.Contains(w.read(propsFile), "online-mode=true") {
		t.Fatal("anyone could join as anyone")
	}

	w.i.kind = software.Velocity
	w.i.rec.Build.Kind = software.Velocity
	w.want(409, "proxy_kind", "PUT", "/behind", `{"secret":"x"}`)
	var got struct{ Secret string }
	json.Unmarshal([]byte(w.want(200, "", "PUT", "/proxy", `{"servers":[{"name":"lobi","address":"127.0.0.1:1"}]}`)), &got)
	if got.Secret == "" || w.read(secretFile) != got.Secret {
		t.Fatal(got)
	}
	must(t, w.i.start())
	waitFor(t, w.i, Running)
	if s := w.read(proxyFile); !strings.Contains(s, fmt.Sprintf(`bind = "0.0.0.0:%d"`, w.i.rec.Spec.Port)) || !strings.Contains(s, "lobi =") {
		t.Fatal(s)
	}
	if strings.Contains(console(w.i), "nogui") {
		t.Fatal(console(w.i))
	}
	if _, err := w.i.online(context.Background()); err.(*httpx.Error).Code != "no_player_list" {
		t.Fatal(err)
	}
	must(t, w.i.kill())
}

// Where the system cannot hold a server to its limit, Falcon stops it.
func TestMemoryLimit(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	i.rec.Spec.MemLimitMB = 2048
	must(t, i.start())
	waitFor(t, i, Running)
	i.checkMemory(1 << 30)
	waitFor(t, i, Running)
	i.checkMemory(3 << 30)
	if proc.CanLimitMemory() {
		waitFor(t, i, Running)
		return
	}
	if s := waitFor(t, i, Offline); s.Reason != "memory_limit" {
		t.Fatalf("%+v", s)
	}
}
