package addons

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"falcon-panel/internal/software"
)

// pretend answers both sites' addresses and remembers the last search.
func pretend(t *testing.T) (*ModrinthAPI, *CurseForgeAPI, *url.Values, *int) {
	last, asked := &url.Values{}, new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			*last = r.URL.Query()
			io.WriteString(w, `{"hits":[{"title":"A","date_modified":"2026-05-01T00:00:00Z"}],"total_hits":1}`)
		case "/v1/mods/search":
			*last = r.URL.Query()
			io.WriteString(w, `{"data":[{"id":1,"name":"A","dateModified":"2026-05-01T00:00:00Z"}],"pagination":{"totalCount":1}}`)
		case "/tag/category":
			*asked++
			io.WriteString(w, `[{"name":"storage","project_type":"mod","header":"categories"},{"name":"adventure","project_type":"mod","header":"categories"},{"name":"16x","project_type":"mod","header":"resolutions"},{"name":"quests","project_type":"modpack","header":"categories"}]`)
		case "/v1/categories":
			if r.URL.Query().Get("classId") == "" {
				io.WriteString(w, `{"data":[{"id":6,"slug":"mc-mods"},{"id":5,"slug":"bukkit-plugins"},{"id":4471,"slug":"modpacks"}]}`)
				return
			}
			*asked++
			io.WriteString(w, `{"data":[{"id":6,"name":"Mods"},{"id":420,"name":"Storage","parentCategoryId":6},{"id":422,"name":"Adventure","parentCategoryId":6},{"id":9,"name":"Deep","parentCategoryId":420}]}`)
		case "/version/v1":
			io.WriteString(w, `{"changelog":"## New\n- a & b\r\n- for <player>"}`)
		case "/v1/mods/7/files/8/changelog":
			io.WriteString(w, `{"data":"<h2>New</h2><ul><li>a &amp; b</li><li>c</li></ul><script>alert(1)</script>"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	m, c := NewModrinth(srv.Client()), NewCurseForge(srv.Client(), func(context.Context) string { return "k" })
	m.URL, c.URL = srv.URL, srv.URL
	return m, c, last, asked
}

func TestSearchOptions(t *testing.T) {
	m, c, last, _ := pretend(t)
	for _, x := range []struct{ sort, text, modrinth, curse string }{
		{"", "", "downloads", "2"}, {"", "x", "", "2"}, {"nonsense", "x", "", "2"},
		{"updated", "x", "updated", "3"}, {"newest", "", "newest", "11"}, {"downloads", "x", "downloads", "6"},
	} {
		r, err := m.Search(ctx, fabric, Query{Text: x.text, Sort: x.sort, Category: "storage"})
		if err != nil || r.Projects[0].Updated.Month() != 5 {
			t.Fatalf("%+v %v", r, err)
		}
		if got := last.Get("index"); got != x.modrinth || !strings.HasSuffix(last.Get("facets"), `,["categories:storage"]]`) {
			t.Errorf("%+v: Modrinth got %s %s", x, got, last.Get("facets"))
		}
		if r, err = c.Search(ctx, fabric, Query{Text: x.text, Sort: x.sort, Category: "420"}); err != nil || r.Projects[0].Updated.Month() != 5 {
			t.Fatalf("%+v %v", r, err)
		}
		if got := last.Get("sortField"); got != x.curse || last.Get("categoryId") != "420" {
			t.Errorf("%+v: CurseForge got %v", x, last)
		}
	}
	if _, err := c.SearchPacks(ctx, Query{Category: "1&x=2"}); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}

func TestCategories(t *testing.T) {
	m, c, _, asked := pretend(t)
	for range 2 { // the second answer is remembered
		if l, err := m.Categories(ctx, fabric, false); err != nil || fmt.Sprint(l) != "[{adventure adventure} {storage storage}]" {
			t.Fatal(l, err)
		}
		if l, err := m.Categories(ctx, Target{}, true); err != nil || fmt.Sprint(l) != "[{quests quests}]" {
			t.Fatal(l, err)
		}
		if l, err := c.Categories(ctx, fabric, false); err != nil || fmt.Sprint(l) != "[{422 Adventure} {420 Storage}]" {
			t.Fatal(l, err)
		}
	}
	if *asked != 3 {
		t.Errorf("asked %d times", *asked)
	}
	if n := (Target{Kind: software.Paper}).class(); n != "bukkit-plugins" {
		t.Error(n)
	}
}

func TestChangelog(t *testing.T) {
	m, c, _, _ := pretend(t)
	if s, err := m.Changelog(ctx, "P", "v1"); err != nil || s != "## New\n- a & b\n- for <player>" {
		t.Errorf("%q %v", s, err)
	}
	if s, err := c.Changelog(ctx, "7", "8"); err != nil || s != "# New\n\n- a & b\n\n- c" {
		t.Errorf("%q %v", s, err)
	}
	if _, err := c.Changelog(ctx, "7", "../8"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}

func jar(files map[string]string) (*bytes.Reader, int64) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range files {
		w, _ := z.Create(n)
		io.WriteString(w, s)
	}
	z.Close()
	return bytes.NewReader(b.Bytes()), int64(b.Len())
}

func TestReadLabel(t *testing.T) {
	for _, x := range []struct {
		files map[string]string
		want  Label
	}{
		{map[string]string{"fabric.mod.json": `{"name":"Satu","version":"1.2","icon":"assets/a.png"}`}, Label{"Satu", "1.2", "assets/a.png"}},
		{map[string]string{"fabric.mod.json": `{"name":"Satu","version":"1","icon":{"64":"b.png","128":"a.png"}}`}, Label{"Satu", "1", "a.png"}},
		{map[string]string{"quilt.mod.json": `{"quilt_loader":{"version":"3","metadata":{"name":"Dua","icon":"/i.png"}}}`}, Label{"Dua", "3", "i.png"}},
		{map[string]string{"META-INF/mods.toml": "modLoader=\"javafml\"\nlogoFile='l.png'\n[[mods]] # x\nmodId=\"x\"\nversion=\"${file.jarVersion}\"\ndisplayName = \"Tiga\" # name\n[[mods]]\ndisplayName=\"Other\"", "META-INF/MANIFEST.MF": "Manifest-Version: 1.0\r\nImplementation-Version: 4.5\r\n"}, Label{"Tiga", "4.5", "l.png"}},
		{map[string]string{"META-INF/neoforge.mods.toml": "[[mods]]\nversion=\"1\"\ndisplayName=\"Baru\"", "META-INF/mods.toml": "[[mods]]\ndisplayName=\"Lama\""}, Label{"Baru", "1", ""}},
		{map[string]string{"plugin.yml": "main: a.B\nname: Empat # it\nversion: '2.0'\ncommands:\n  x:\n    name: no"}, Label{"Empat", "2.0", ""}},
		{map[string]string{"plugin.yml": "name: ${name}\nversion: 1"}, Label{}},
		{map[string]string{"fabric.mod.json": "{broken", "plugin.yml": "name: Lima\nversion: 1"}, Label{"Lima", "1", ""}},
		{map[string]string{"fabric.mod.json": `{"name":"` + strings.Repeat("x", maxLabel) + `"}`}, Label{}},
		{map[string]string{"a.class": ""}, Label{}},
	} {
		if got := ReadLabel(jar(x.files)); got != x.want {
			t.Errorf("%v: got %+v, want %+v", x.files, got, x.want)
		}
	}
	if got := ReadLabel(strings.NewReader("no zip"), 6); got != (Label{}) {
		t.Error(got)
	}
}

func TestReadIcon(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n...."
	r, n := jar(map[string]string{"a.png": png, "b.png": "<svg onload=alert(1)>", "c.png": png + strings.Repeat("x", maxIcon)})
	if b, kind, err := ReadIcon(r, n, "a.png"); err != nil || kind != "image/png" || string(b) != png {
		t.Fatal(kind, err)
	}
	for _, name := range []string{"b.png", "c.png", "d.png", ""} {
		if _, _, err := ReadIcon(r, n, name); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
