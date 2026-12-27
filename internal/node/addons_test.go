package node

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"falcon-panel/internal/addons"
	"falcon-panel/internal/fetch"
)

// cdn answers for the real download hosts, so the host rules stay in force.
type cdn map[string][]byte

func (c cdn) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() == "127.0.0.1" {
		return http.DefaultTransport.RoundTrip(r) // the server program itself
	}
	b, ok := c[r.URL.String()]
	code := 200
	if !ok {
		code = 404
	}
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b)), Request: r}, nil
}

func (c cdn) add(name, body string) fetch.Artifact {
	u := "https://cdn.modrinth.com/" + name
	c[u] = []byte(body)
	return fetch.Artifact{URL: u, Algo: "sha512", Hash: fmt.Sprintf("%x", sha512.Sum512([]byte(body))), Size: int64(len(body))}
}

func modded(t *testing.T) (*web, cdn) {
	w := site(t)
	c := cdn{}
	w.i.m.HTTP = &http.Client{Transport: c}
	return w, c
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestAddons(t *testing.T) {
	t.Parallel()
	w, c := modded(t)
	a, b := AddonFile{Artifact: c.add("a.jar", "mod a"), Name: "a-1.jar"}, AddonFile{Artifact: c.add("b.jar", "mod b"), Name: "b.jar"}
	put := func(status int, code string, f ...AddonFile) {
		t.Helper()
		w.want(status, code, "POST", "/addons", asJSON(AddonInstall{"mods", f}))
	}
	list := func() string {
		t.Helper()
		var l []Addon
		must(t, json.Unmarshal([]byte(w.want(200, "", "GET", "/addons?folder=mods", "")), &l))
		var s []string
		for _, x := range l {
			s = append(s, fmt.Sprint(x.Name, " ", x.Enabled, " ", len(x.SHA512)))
		}
		return strings.Join(s, ", ")
	}
	put(204, "", a, b)
	if got := list(); got != "a-1.jar true 128, b.jar true 128" {
		t.Fatal(got)
	}
	change := func(status int, code, op string, names ...string) {
		t.Helper()
		w.want(status, code, "POST", "/addons/change", asJSON(AddonChange{"mods", op, names}))
	}
	change(204, "", "disable", "a-1.jar")
	// An update keeps it disabled, under its new name.
	put(204, "", AddonFile{Artifact: c.add("a2.jar", "mod a2"), Name: "a-2.jar", Replaces: "a-1.jar"})
	if got := list(); got != "a-2.jar false 128, b.jar true 128" {
		t.Fatal(got)
	}
	change(204, "", "delete", "a-2.jar")

	// One bad download and nothing is installed.
	bad := AddonFile{Artifact: c.add("x.jar", "x"), Name: "x.jar"}
	bad.Hash = strings.Repeat("0", 128)
	put(502, "download_failed", AddonFile{Artifact: a.Artifact, Name: "a-3.jar"}, bad)
	evil := a
	evil.URL = "https://evil.example/a.jar"
	put(400, "bad_download", evil)
	for _, n := range []string{"../x.jar", "x.txt", ".x.jar", "a/b.jar"} {
		put(400, "bad_path", AddonFile{Artifact: a.Artifact, Name: n})
	}
	if got := list(); got != "b.jar true 128" {
		t.Fatal(got)
	}
	if left, _ := filepath.Glob(filepath.Join(w.dir, tempPrefix+"*")); len(left) != 0 {
		t.Fatal(left)
	}

	must(t, w.i.start())
	waitFor(t, w.i, Running)
	put(204, "", a) // a new one may join a running server
	if s := waitFor(t, w.i, Running); !s.RestartNeeded {
		t.Fatal("no hint to restart")
	}
	put(409, "wrong_state", b)
	change(409, "wrong_state", "delete", "b.jar")
}

func zipped(files ...string) string {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, _ := z.Create(files[i])
		io.WriteString(w, files[i+1])
	}
	z.Close()
	return b.String()
}

func index(files string) string {
	return `{"formatVersion":1,"game":"minecraft","versionId":"2","name":"Paket","dependencies":{"minecraft":"1.21.1","fabric-loader":"0.16"},"files":[` + files + `]}`
}

func entryFor(path string, a fetch.Artifact, server string) string {
	return fmt.Sprintf(`{"path":%q,"hashes":{"sha512":%q},"env":{"client":"required","server":%q},"downloads":[%q],"fileSize":%d}`, path, a.Hash, server, a.URL, a.Size)
}

func TestModrinthPack(t *testing.T) {
	t.Parallel()
	w, c := modded(t)
	w.write("mods/lama.jar", "x")
	w.write("world/level.dat", "dunia")
	pack := c.add("p.mrpack", zipped(
		"modrinth.index.json", index(entryFor("mods/a.jar", c.add("a", "aaa"), "required")+","+entryFor("mods/client.jar", c.add("b", "b"), "unsupported")),
		"overrides/config/a.txt", "satu", "overrides/config/b.txt", "b", "server-overrides/config/a.txt", "dua", "client-overrides/c.txt", "c"))
	info := w.pack(200, "", pack)
	if info.Kind != "fabric" || info.Loader != "0.16" || info.Minecraft != "1.21.1" || info.Name != "Paket" {
		t.Fatalf("%+v", info)
	}
	must(t, w.i.install(build(t, "ok"), &PackInstall{ID: info.ID, PackLabel: PackLabel{Name: "Paket", Version: "2"}}, false))
	s := waitFor(t, w.i, Offline)
	if s.Reason != "" || s.Pack == nil || s.Pack.Version != "2" {
		t.Fatalf("%+v", s)
	}
	for f, want := range map[string]string{"mods/a.jar": "aaa", "config/a.txt": "dua", "config/b.txt": "b", "world/level.dat": "dunia", "mods/client.jar": "", "mods/lama.jar": "", "c.txt": "", "overrides/config/a.txt": ""} {
		if got := w.read(f); got != want {
			t.Errorf("%s: %q, want %q", f, got, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(w.i.m.packs, "*")); len(left) != 0 {
		t.Fatal(left)
	}
}

// pack asks the node to look at a modpack.
func (w *web) pack(status int, code string, a fetch.Artifact) (p PackInfo) {
	w.Helper()
	r, _ := http.NewRequest("POST", "/packs", strings.NewReader(asJSON(a)))
	rec := &recorder{header: http.Header{}}
	w.h.ServeHTTP(rec, r)
	if rec.code != status || !strings.Contains(rec.body.String(), code) {
		w.Fatalf("got %d %s, want %d %s", rec.code, &rec.body, status, code)
	}
	json.Unmarshal(rec.body.Bytes(), &p)
	return
}

type recorder struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(c int)           { r.code = c }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

func TestHostilePacksAreRefused(t *testing.T) {
	t.Parallel()
	w, c := modded(t)
	good := c.add("a", "a")
	foreign := good
	foreign.URL = "https://evil.example/a.jar"
	for name, f := range map[string]string{
		"parent": entryFor("../a.jar", good, "required"), "nested": entryFor("mods/../../a.jar", good, "required"), "backslash": entryFor(`..\a.jar`, good, "required"),
		"absolute": entryFor("/a.jar", good, "required"), "drive": entryFor("C:/a.jar", good, "required"), "host": entryFor("mods/a.jar", foreign, "required"),
	} {
		w.pack(409, "bad_pack", c.add(name, zipped("modrinth.index.json", index(f))))
	}
	w.pack(409, "bad_pack", c.add("empty", zipped("x", "y")))
	w.pack(409, "bad_pack", c.add("nozip", "halo"))
	w.pack(409, "pack_loader", c.add("quilt", zipped("modrinth.index.json", strings.Replace(index(""), "fabric-loader", "quilt-loader", 1))))
	w.pack(400, "bad_download", foreign)

	// Paths inside the zip are checked while unpacking, before the swap.
	w.write("mods/lama.jar", "x")
	info := w.pack(200, "", c.add("slip", zipped("modrinth.index.json", index(""), "overrides/../../evil", "x")))
	must(t, w.i.install(build(t, "ok"), &PackInstall{ID: info.ID}, false))
	if s := waitFor(t, w.i, Offline); s.Reason != "install_failed" || w.read("mods/lama.jar") != "x" {
		t.Fatalf("%+v", s)
	}
}

func TestCurseForgePack(t *testing.T) {
	t.Parallel()
	w, c := modded(t)
	manifest := `{"minecraft":{"version":"1.20.1","modLoaders":[{"id":"forge-47.4.0","primary":true}]},"name":"CF","version":"3","files":[{"projectID":1,"fileID":2,"required":true}],"overrides":"overrides"}`
	a := c.add("cf.zip", zipped("manifest.json", manifest, "overrides/config/x", "x"))
	info := w.pack(200, "", a)
	if info.Kind != "forge" || info.Loader != "47.4.0" || len(info.Wanted) != 1 || info.Wanted[0] != (addons.PackRef{Project: 1, File: 2}) {
		t.Fatalf("%+v", info)
	}
	files := []addons.PackFile{{Path: "mods/m.jar", Artifact: c.add("m", "m")}}
	must(t, w.i.install(build(t, "ok"), &PackInstall{ID: info.ID, Files: files}, false))
	if s := waitFor(t, w.i, Offline); s.Reason != "" || w.read("mods/m.jar") != "m" || w.read("config/x") != "x" {
		t.Fatalf("%+v", s)
	}

	// A server version with mods wins; one with only a script does not.
	for name, tc := range map[string]struct{ zip, want string }{
		"folder": {zipped("Paket/mods/server.jar", "s", "Paket/config/y", "y"), "mods/server.jar"},
		"flat":   {zipped("mods/server.jar", "s"), "mods/server.jar"},
		"script": {zipped("start.sh", "s"), "mods/m.jar"},
	} {
		w.pack(200, "", a)
		sp := c.add(name, tc.zip)
		must(t, w.i.install(build(t, "ok"), &PackInstall{ID: info.ID, Files: files, ServerPack: &sp}, false))
		waitFor(t, w.i, Offline)
		l, _ := filepath.Glob(filepath.Join(w.dir, "mods", "*"))
		if len(l) != 1 || filepath.ToSlash(strings.TrimPrefix(l[0], w.dir+string(os.PathSeparator))) != tc.want {
			t.Errorf("%s: %v", name, l)
		}
	}
}
