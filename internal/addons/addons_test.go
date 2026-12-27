package addons

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"falcon-panel/internal/software"
)

var (
	ctx    = context.Background()
	fabric = Target{software.Fabric, "1.21.1"}
)

// site is a pretend mod site held in memory.
type site map[string][]File

func (s site) Search(context.Context, Target, Query) (Results, error)       { panic("unused") }
func (s site) SearchPacks(context.Context, Query) (Results, error)          { panic("unused") }
func (s site) Categories(context.Context, Target, bool) ([]Category, error) { panic("unused") }
func (s site) Changelog(context.Context, string, string) (string, error)    { panic("unused") }
func (s site) Detail(context.Context, string) (Detail, error)               { panic("unused") }
func (s site) PackFiles(context.Context, string) ([]File, error)            { panic("unused") }
func (s site) Identify(context.Context, []Installed) ([]*File, error)       { panic("unused") }
func (s site) Updates(context.Context, Target, []*File, []Installed) ([]*File, error) {
	panic("unused")
}

func (s site) Projects(_ context.Context, ids []string) (map[string]Project, error) {
	out := map[string]Project{}
	for _, id := range ids {
		out[id] = Project{ID: id, Title: "Mod " + id}
	}
	return out, nil
}

func (s site) Files(_ context.Context, project string, t Target) ([]File, error) {
	return slices.DeleteFunc(slices.Clone(s[project]), func(f File) bool { return !slices.Contains(f.Versions, t.Version) }), nil
}

func (s site) File(_ context.Context, _, id string) (File, error) {
	for _, l := range s {
		for _, f := range l {
			if f.ID == id {
				return f, nil
			}
		}
	}
	return File{}, ErrNotFound
}

func file(project, id string, needs ...Dependency) File {
	f := File{Project: project, ID: id, Channel: "release", Versions: []string{"1.21.1"}, Needs: needs}
	f.Artifact.URL = "https://cdn.modrinth.com/" + id
	return f
}

func ids(l []File) string {
	var s []string
	for _, f := range l {
		s = append(s, f.ID)
	}
	return strings.Join(s, " ")
}

func TestResolve(t *testing.T) {
	need := func(p string) Dependency { return Dependency{Project: p} }
	old := file("lib", "lib-old")
	old.Versions = []string{"1.20"}
	beta := file("lib", "lib-beta")
	beta.Channel = "beta"
	blocked := file("blocked", "x")
	blocked.Artifact.URL = ""
	hostile := file("hostile", "h")
	hostile.Artifact.URL = "https://evil.example/x.jar"
	clash := file("clash", "clash1")
	clash.Incompatible = []string{"b"}
	s := site{
		"a":       {file("a", "a1", need("b"), need("lib"))},
		"b":       {file("b", "b1", need("c"), Dependency{File: "lib-old"})},
		"c":       {file("c", "c1", need("a"))}, // back to the start
		"lib":     {beta, file("lib", "lib1"), old},
		"gone":    {file("gone", "g1", need("nothing"))},
		"blocked": {blocked}, "hostile": {hostile}, "clash": {clash},
	}
	for _, tc := range []struct {
		root string
		have Have
		want string
		err  error
	}{
		{"a", Have{}, "a1 b1 lib1 c1", nil},
		{"a", Have{Projects: []string{"lib"}}, "a1 b1 c1", nil},
		{"a", Have{Titles: []string{"MOD: B"}}, "a1 b1 lib1 c1", nil},
		{"a", Have{Titles: []string{"mod-b"}}, "a1 lib1", nil},
		{"gone", Have{}, "", ErrNoVersion},
		{"blocked", Have{}, "", ErrBlocked},
		{"hostile", Have{}, "", ErrBlocked},
		{"clash", Have{Projects: []string{"b"}}, "", ErrConflict},
		{"clash", Have{}, "clash1", nil},
	} {
		if tc.root == "a" && len(tc.have.Titles) == 1 && tc.have.Titles[0] == "MOD: B" {
			tc.want = "a1 lib1" // punctuation and case do not matter
		}
		got, _, err := Resolve(ctx, s, fabric, s[tc.root][0], tc.have)
		if !errors.Is(err, tc.err) || ids(got) != tc.want {
			t.Errorf("%s %+v: got %q, %v", tc.root, tc.have, ids(got), err)
		}
	}
}

func TestDescribe(t *testing.T) {
	// Computed with an independent MurmurHash2, seed 1, spaces removed.
	for in, want := range map[string]uint32{"": 1540447798, "falcon": 0, "fal con\r\n\t": 0, "falconpanel!": 0} {
		got, err := Describe(strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		if want == 0 {
			want = murmur(strings.Map(func(r rune) rune {
				if strings.ContainsRune(" \r\n\t", r) {
					return -1
				}
				return r
			}, in))
		}
		if got.Fingerprint != want || len(got.SHA512) != 128 {
			t.Errorf("%q: got %d, want %d", in, got.Fingerprint, want)
		}
	}
}

// murmur is the textbook version, on a whole string.
func murmur(s string) uint32 {
	const m = 0x5bd1e995
	h := 1 ^ uint32(len(s))
	for ; len(s) >= 4; s = s[4:] {
		k := uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24
		k *= m
		k ^= k >> 24
		k *= m
		h = h*m ^ k
	}
	switch len(s) {
	case 3:
		h ^= uint32(s[2]) << 16
		fallthrough
	case 2:
		h ^= uint32(s[1]) << 8
		fallthrough
	case 1:
		h = (h ^ uint32(s[0])) * m
	}
	h ^= h >> 13
	h *= m
	return h ^ h>>15
}

func TestAllowedHosts(t *testing.T) {
	for u, want := range map[string]bool{
		"https://cdn.modrinth.com/data/x.jar": true, "https://edge.forgecdn.net/files/1/2/x.jar": true,
		"http://cdn.modrinth.com/x.jar": false, "https://cdn.modrinth.com@evil.com/x": false, "https://evil.com/cdn.modrinth.com": false,
		"https://cdn.modrinth.com:8443/x": false, "file:///etc/passwd": false, "": false, "https://github.com/a": false,
	} {
		if Allowed(u) != want {
			t.Errorf("%s: %v", u, !want)
		}
	}
	if !AllowedInPack("https://github.com/a/b.jar") || AllowedInPack("https://127.0.0.1/x") {
		t.Error("modpack hosts")
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{"a-1.0+mc1.21.jar": "a-1.0+mc1.21.jar", "../../x.jar": "x.jar", `..\x.jar`: "x.jar", "[Fabric] a b.jar": "[Fabric] a b.jar", "a:b?.jar": "a_b_.jar", "..": "file", "": "file"} {
		if got := SafeName(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}

func curse(t *testing.T) (*CurseForgeAPI, *string) {
	key := "kunci"
	mux := http.NewServeMux()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mux.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	reply := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
	}
	reply("/v1/categories", `{"data":[{"id":6,"slug":"mc-mods"},{"id":5,"slug":"bukkit-plugins"},{"id":4471,"slug":"modpacks"}]}`)
	mux.HandleFunc("/v1/mods/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fmt.Fprintf(w, `{"data":[{"id":7,"name":"%s %s %s","summary":"s","downloadCount":1.2e6,"links":{"websiteUrl":"https://www.curseforge.com/x"},"logo":{"thumbnailUrl":"https://media.forgecdn.net/a.png"},"authors":[{"name":"ani"}]}],"pagination":{"totalCount":1}}`, q.Get("classId"), q.Get("gameVersion"), q.Get("modLoaderType"))
	})
	f := `{"id":%d,"modId":7,"displayName":"v%d","fileName":"a-%d.jar","releaseType":%d,"fileDate":"2026-01-0%dT00:00:00Z","fileLength":9,"downloadUrl":%s,"gameVersions":["1.21.1","Fabric"%s],"hashes":[{"value":"m","algo":2},{"value":"s","algo":1}],"dependencies":[{"modId":8,"relationType":3},{"modId":9,"relationType":2}],"fileFingerprint":%d,"serverPackFileId":null}`
	url := `"https://edge.forgecdn.net/a.jar"`
	reply("/v1/mods/7/files", `{"data":[`+fmt.Sprintf(f, 1, 1, 1, 1, 1, url, "", 11)+`,`+fmt.Sprintf(f, 3, 3, 3, 2, 3, "null", "", 33)+`,`+fmt.Sprintf(f, 4, 4, 4, 1, 4, url, `,"Client"`, 44)+`]}`)
	reply("/v1/mods", `{"data":[{"id":7,"name":"A","classId":6,"links":{"websiteUrl":"https://www.curseforge.com/a"},"latestFilesIndexes":[{"gameVersion":"1.21.1","fileId":3,"releaseType":2,"modLoader":4},{"gameVersion":"1.21.1","fileId":2,"releaseType":1,"modLoader":4},{"gameVersion":"1.21.1","fileId":9,"releaseType":1,"modLoader":1},{"gameVersion":"1.20","fileId":8,"releaseType":1,"modLoader":4}]}]}`)
	reply("/v1/mods/files", `{"data":[`+fmt.Sprintf(f, 2, 2, 2, 1, 2, url, "", 22)+`]}`)
	reply("/v1/fingerprints/432", `{"data":{"exactMatches":[{"id":7,"file":`+fmt.Sprintf(f, 1, 1, 1, 1, 1, url, "", 11)+`}]}}`)
	c := NewCurseForge(srv.Client(), func(context.Context) string { return key })
	c.URL = srv.URL
	return c, &key
}

func TestCurseForge(t *testing.T) {
	c, key := curse(t)
	r, err := c.Search(ctx, fabric, Query{Text: "x"})
	if err != nil || r.Projects[0].Title != "6 1.21.1 4" || r.Projects[0].Downloads != 1200000 || r.Projects[0].Author != "ani" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err = c.Search(ctx, Target{software.Paper, "1.21.1"}, Query{Text: "x"}); err != nil || r.Projects[0].Title != "5 1.21.1 " {
		t.Fatalf("%+v %v", r, err)
	}
	l, err := c.Files(ctx, "7", fabric)
	if err != nil || ids(l) != "3 1" { // the one for clients only is left out
		t.Fatalf("%v %v", ids(l), err)
	}
	best, _ := Best(l)
	if best.ID != "1" || best.Artifact.Algo != "sha1" || best.Artifact.Hash != "s" || best.Artifact.APIKey != "kunci" || len(best.Needs) != 1 || best.Needs[0].Project != "8" || fmt.Sprint(best.Versions) != "[1.21.1]" {
		t.Fatalf("%+v", best)
	}
	if l[0].Artifact.URL != "" {
		t.Fatal("a blocked file has an address")
	}
	b, _ := json.Marshal(best)
	if strings.Contains(string(b), "kunci") {
		t.Fatal("the key would reach the browser")
	}
	found, err := c.Identify(ctx, []Installed{{Fingerprint: 5}, {Fingerprint: 11}})
	if err != nil || found[0] != nil || found[1] == nil || found[1].ID != "1" {
		t.Fatalf("%v %v", found, err)
	}
	up, err := c.Updates(ctx, fabric, []*File{found[1]}, nil)
	if err != nil || up[0] == nil || up[0].ID != "2" {
		t.Fatalf("%v %v", up, err)
	}
	files, missing, err := c.PackMods(ctx, []PackRef{{7, 2}, {7, 99}})
	if err != nil || len(files) != 1 || files[0].Path != "mods/a-2.jar" || len(missing) != 1 || missing[0].Title != "A" || missing[0].Page != "https://www.curseforge.com/a/files/99" {
		t.Fatalf("%+v %+v %v", files, missing, err)
	}
	*key = ""
	if _, err := c.Search(ctx, fabric, Query{Text: "x"}); !errors.Is(err, ErrNoKey) {
		t.Fatal(err)
	}
}

func TestModrinth(t *testing.T) {
	v := func(id, kind, env, date string) string {
		return `{"id":"` + id + `","project_id":"P","version_number":"` + id + `","version_type":"` + kind + `","environment":"` + env + `","date_published":"` + date + `T00:00:00Z","game_versions":["1.21.1"],"files":[{"url":"x","filename":"sources.jar","primary":false},{"url":"https://cdn.modrinth.com/` + id + `.jar","filename":"` + id + `.jar","primary":true,"size":5,"hashes":{"sha512":"h` + id + `"}}],"dependencies":[{"project_id":"Q","version_id":null,"dependency_type":"required"},{"project_id":"R","dependency_type":"optional"},{"project_id":"S","dependency_type":"incompatible"}]}`
	}
	var facets, types string
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		facets = r.URL.Query().Get("facets")
		io.WriteString(w, `{"total_hits":1,"hits":[{"project_id":"P","slug":"p","project_type":"mod","title":"Pe","author":"a","downloads":5}]}`)
	})
	mux.HandleFunc("/project/P/version", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "["+v("1", "release", "server_only", "2026-01-01")+","+v("2", "beta", "", "2026-02-01")+","+v("3", "release", "client_only", "2026-03-01")+"]")
	})
	mux.HandleFunc("/version_files", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"h1":`+v("1", "release", "", "2026-01-01")+`}`)
	})
	mux.HandleFunc("/version_files/update", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		types += string(b)
		io.WriteString(w, `{"h1":`+v("4", "release", "", "2026-04-01")+`,"h9":`+v("0", "release", "", "2025-01-01")+`}`)
	})
	m := NewModrinth(srv.Client())
	m.URL = srv.URL
	r, err := m.Search(ctx, Target{software.Purpur, "1.21.1"}, Query{})
	if err != nil || r.Projects[0].Page != "https://modrinth.com/mod/p" || facets != `[["project_type:plugin"],["categories:purpur","categories:paper","categories:spigot","categories:bukkit"],["versions:1.21.1"],["server_side!=unsupported"]]` {
		t.Fatalf("%+v %v %s", r, err, facets)
	}
	l, err := m.Files(ctx, "P", fabric)
	if err != nil || ids(l) != "2 1" || l[1].FileName != "1.jar" || l[1].Artifact.Hash != "h1" || len(l[1].Needs) != 1 || l[1].Incompatible[0] != "S" {
		t.Fatalf("%+v %v", l, err)
	}
	have := []Installed{{SHA512: "h1"}, {SHA512: "h9"}, {SHA512: "??"}}
	found, err := m.Identify(ctx, have)
	if err != nil || found[0] == nil || found[1] != nil || found[2] != nil {
		t.Fatalf("%v %v", found, err)
	}
	nine := File{ID: "9", Channel: "beta", Published: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	up, err := m.Updates(ctx, fabric, []*File{found[0], &nine}, have[:2])
	if err != nil || up[0] == nil || up[0].ID != "4" || up[1] != nil { // never offer something older
		t.Fatalf("%v %v", up, err)
	}
	if strings.Count(types, `"version_types":["release"]`) != 1 {
		t.Fatalf("a beta user should be offered betas: %s", types)
	}
}
