package node

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type web struct {
	*testing.T
	h   http.Handler
	dir string
	i   *instance
}

// site is a stopped server with a secret next to its folder.
func site(t *testing.T) *web {
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	must(t, os.WriteFile(filepath.Join(i.dir, "..", "secret"), []byte("secret"), 0o600))
	must(t, os.MkdirAll(filepath.Join(i.dir, "plugins", "Essentials"), 0o755))
	must(t, os.WriteFile(filepath.Join(i.dir, "plugins", "Essentials", "config.yml"), []byte("a: 1\n"), 0o644))
	return &web{t, m.Handler(), i.dir, i}
}

func (w *web) do(method, path, body string) (int, string) {
	w.Helper()
	r := httptest.NewRequest(method, "/servers/"+id+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded") // must not matter
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	b, _ := io.ReadAll(rec.Body)
	return rec.Code, string(b)
}

func (w *web) want(status int, contains, method, path, body string) string {
	w.Helper()
	got, out := w.do(method, path, body)
	if got != status || !strings.Contains(out, contains) {
		w.Fatalf("%s %s %s: got %d %s, want %d %s", method, path, body, got, out, status, contains)
	}
	return out
}

func op(o FileOp) string { b, _ := json.Marshal(o); return string(b) }

func q(p string) string { return "path=" + url.QueryEscape(p) }

func TestFilesCannotLeaveTheServer(t *testing.T) {
	t.Parallel()
	w := site(t)
	for _, p := range []string{"../secret", "..", "/../secret", `..\secret`, "plugins/../../secret", "a\x00b"} {
		// Cleaning keeps ".." inside, so these name something in the folder
		// that is not there; what matters is that the secret stays put.
		if code, out := w.do("GET", "/file?"+q(p), ""); code == 200 || strings.Contains(out, "secret") {
			t.Errorf("read %q: %d %s", p, code, out)
		}
	}
	for _, o := range []FileOp{
		{Op: "delete", Names: []string{"../secret"}}, {Op: "delete", Names: []string{".."}}, {Op: "delete", Names: []string{"."}},
		{Op: "delete", Names: []string{""}}, {Op: "delete"}, {Op: "rename", Path: "plugins", To: "../x"}, {Op: "rename", Path: "", To: "x"},
		{Op: "zip", Names: []string{"plugins"}, To: "../x.zip"}, {Op: "move", Names: []string{"plugins"}, To: "plugins/Essentials"},
	} {
		w.want(400, "bad_path", "POST", "/files", op(o))
	}
	if b, err := os.ReadFile(filepath.Join(w.dir, "..", "secret")); err != nil || string(b) != "secret" {
		t.Fatal("the file outside was touched")
	}
}

func TestLinksOutOfTheServerAreRefused(t *testing.T) {
	t.Parallel()
	w := site(t)
	if err := os.Symlink(filepath.Join(w.dir, ".."), filepath.Join(w.dir, "out")); err != nil {
		t.Skip("cannot make links here:", err)
	}
	if code, out := w.do("GET", "/file?"+q("out/secret"), ""); code == 200 {
		t.Fatalf("read through a link: %s", out)
	}
	if code, _ := w.do("PUT", "/file?overwrite=1&"+q("out/secret"), "x"); code == 200 {
		t.Fatal("wrote through a link")
	}
	if out := w.want(200, "", "GET", "/files", ""); strings.Contains(out, `"out"`) {
		t.Fatalf("link shown: %s", out)
	}
	w.want(204, "", "POST", "/files", op(FileOp{Op: "delete", Names: []string{"out"}}))
	if b, _ := os.ReadFile(filepath.Join(w.dir, "..", "secret")); string(b) != "secret" {
		t.Fatal("deleting a link followed it")
	}
}

func TestWindowsNames(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	w := site(t)
	for _, p := range []string{"NUL", "plugins/CON", "config.yml:hidden", "C:/x"} {
		w.want(400, "bad_path", "PUT", "/file?"+q(p), "x")
	}
}

func TestWriteFile(t *testing.T) {
	t.Parallel()
	w := site(t)
	const p = "plugins/Essentials/config.yml"
	w.want(409, "file_exists", "PUT", "/file?"+q(p), "b: 2")
	var f FileInfo
	json.Unmarshal([]byte(w.want(200, "", "PUT", "/file?overwrite=1&"+q(p), "b: 2")), &f)
	w.want(200, "", "PUT", fmt.Sprintf("/file?mtime=%d&%s", f.Modified, q(p)), "b: 3")
	w.want(409, "file_changed", "PUT", "/file?mtime=1&"+q(p), "b: 4")
	w.want(200, "b: 3", "GET", "/file?"+q(p), "")
	w.want(200, "", "PUT", "/file?"+q("baru/dalam/é 1.txt"), "hai")
	w.want(200, "hai", "GET", "/file?"+q("baru/dalam/é 1.txt"), "")
	w.want(409, "file_exists", "PUT", "/file?overwrite=1&"+q("plugins"), "x")
	w.want(404, "file_not_found", "GET", "/file?"+q("tidak-ada"), "")
}

type brokenBody struct{ sent bool }

func (b *brokenBody) Read(p []byte) (int, error) {
	if b.sent {
		return 0, io.ErrUnexpectedEOF
	}
	b.sent = true
	return copy(p, "half"), nil
}

func TestBrokenUploadKeepsTheOldFile(t *testing.T) {
	t.Parallel()
	w := site(t)
	r := httptest.NewRequest("PUT", "/servers/"+id+"/file?overwrite=1&"+q("server.jar"), &brokenBody{})
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	if rec.Code == 200 {
		t.Fatal("accepted")
	}
	w.want(200, "ok", "GET", "/file?"+q("server.jar"), "")
	if m, _ := filepath.Glob(filepath.Join(w.dir, tempPrefix+"*")); len(m) != 0 {
		t.Fatalf("left behind: %v", m)
	}
}

func TestFileOperations(t *testing.T) {
	t.Parallel()
	w := site(t)
	post := func(status int, contains string, o FileOp) {
		t.Helper()
		w.want(status, contains, "POST", "/files", op(o))
	}
	post(204, "", FileOp{Op: "mkdir", Path: "arsip"})
	post(409, "file_exists", FileOp{Op: "mkdir", Path: "arsip"})
	post(204, "", FileOp{Op: "zip", Names: []string{"plugins"}, To: "p.zip"})
	post(409, "file_exists", FileOp{Op: "zip", Names: []string{"plugins"}, To: "p.zip"})
	post(204, "", FileOp{Op: "move", Names: []string{"p.zip"}, To: "arsip"})
	post(204, "", FileOp{Op: "unzip", Path: "arsip", Names: []string{"p.zip"}})
	w.want(200, "a: 1", "GET", "/file?"+q("arsip/plugins/Essentials/config.yml"), "")
	// A second time it asks first, and changes nothing until told to.
	w.want(200, "", "PUT", "/file?overwrite=1&"+q("arsip/plugins/Essentials/config.yml"), "mine")
	post(409, "archive_overlaps", FileOp{Op: "unzip", Path: "arsip", Names: []string{"p.zip"}})
	w.want(200, "mine", "GET", "/file?"+q("arsip/plugins/Essentials/config.yml"), "")
	post(204, "", FileOp{Op: "unzip", Path: "arsip", Names: []string{"p.zip"}, Overwrite: true})
	w.want(200, "a: 1", "GET", "/file?"+q("arsip/plugins/Essentials/config.yml"), "")
	post(409, "file_exists", FileOp{Op: "rename", Path: "arsip", To: "plugins"})
	post(204, "", FileOp{Op: "rename", Path: "arsip", To: "Arsip2"})
	post(204, "", FileOp{Op: "delete", Names: []string{"Arsip2", "plugins"}})
	out := w.want(200, "server.jar", "GET", "/files", "")
	if strings.Contains(out, "plugins") || strings.Contains(out, "Arsip2") {
		t.Fatal(out)
	}
	post(400, "bad_archive", FileOp{Op: "unzip", Names: []string{"server.jar"}})
	if got := w.want(200, "PK", "GET", "/zip?"+q(""), ""); !strings.Contains(got, "eula.txt") {
		t.Fatal("folder zip lacks files")
	}
}

func TestProps(t *testing.T) {
	t.Parallel()
	w := site(t)
	must(t, os.WriteFile(filepath.Join(w.dir, propsFile), []byte("#Minecraft\nmax-players=20\nmotd=A \\u00E9 \\uD83D\\uDE00\\: b\nlevel-seed=\n"), 0o644))
	var got map[string]string
	json.Unmarshal([]byte(w.want(200, "", "GET", "/props", "")), &got)
	if len(got) != 3 || got["motd"] != "A é 😀: b" || got["max-players"] != "20" {
		t.Fatalf("%q", got)
	}
	w.want(204, "", "PATCH", "/props", `{"motd":"Baris\nop=true 😀","max-players":"5"}`)
	json.Unmarshal([]byte(w.want(200, "", "GET", "/props", "")), &got)
	if got["motd"] != "Baris op=true 😀" || got["max-players"] != "5" || got["op"] != "" {
		t.Fatalf("%q", got)
	}
	w.want(400, "bad_request", "PATCH", "/props", `{"server-port":"1"}`)
	w.want(400, "bad_request", "PATCH", "/props", `{"a\nb":"1"}`)
}
