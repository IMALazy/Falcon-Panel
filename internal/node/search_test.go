package node

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	t.Parallel()
	w := site(t)
	put := func(name, text string) {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(w.dir, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(w.dir, name), []byte(text), 0o644))
	}
	put("world/region/r.0.0.mca", "Needle")
	put("config/a.toml", "first\nsecond = \"NEEDLE\"\r\n"+strings.Repeat("needle\n", 9))
	put("config/long.json", strings.Repeat("é", 500)+"needle"+strings.Repeat("x", 500))
	put("config/binary.bin", "needle\x00")
	put("config/big.txt", strings.Repeat("needle\n", maxSearched/7+1))
	put(tempPrefix+"x", "needle")
	find := func(query string) (f Found) {
		t.Helper()
		must(t, json.Unmarshal([]byte(w.want(200, "", "GET", "/search?"+query, "")), &f))
		return f
	}
	paths := func(f Found) string {
		var out []string
		for _, h := range f.Hits {
			out = append(out, h.Path)
		}
		return strings.Join(out, " ")
	}

	if f := find("q=ESSENT"); len(f.Hits) != 1 || f.Hits[0].Path != "plugins/Essentials" || !f.Hits[0].Dir || f.More {
		t.Errorf("%+v", f)
	}
	if f := find("path=config&q=essent"); len(f.Hits) != 0 {
		t.Errorf("looked outside the folder: %+v", f)
	}
	f := find("in=text&q=needle")
	if paths(f) != "config/a.toml config/long.json" {
		t.Fatalf("%+v", f)
	}
	if l := f.Hits[0].Lines; len(l) != maxHitLines || l[0] != (HitLine{2, `second = "NEEDLE"`}) {
		t.Errorf("%+v", l)
	}
	if s := f.Hits[1].Lines[0].Text; !strings.Contains(s, "needle") || len(s) > longestHit+4 || !strings.HasPrefix(s, "…é") {
		t.Error(s)
	}

	for _, p := range []string{"path=../&q=secret", "q=secret", "in=text&q=secret"} {
		if f := find(p); len(f.Hits) != 0 {
			t.Errorf("%s left the server: %+v", p, f)
		}
	}
	w.want(400, "bad_request", "GET", "/search?q=%20", "")
	w.want(404, "file_not_found", "GET", "/search?path=none&q=a", "")

	for n := range maxHits + 1 {
		put(fmt.Sprintf("many/item%d.txt", n), "")
	}
	if f := find("q=item"); len(f.Hits) != maxHits || !f.More {
		t.Errorf("%d %v", len(f.Hits), f.More)
	}
}
