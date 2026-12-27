package node

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadPlayerList(t *testing.T) {
	for _, x := range []struct {
		lines []string
		want  []string
	}{
		{[]string{"There are 0 of a max of 20 players online: "}, []string{}},
		{[]string{"There are 0/20 players online:", "Budi joined the game"}, []string{}},
		{[]string{"There are 2/20 players online:", "siti, Budi"}, []string{"Budi", "siti"}},
		{[]string{"There are 1 of a max 20 players online: Budi"}, []string{"Budi"}},
		{[]string{"There are 2/10 players online:", "Budi Santoso, siti"}, []string{"Budi Santoso", "siti"}}, // Bedrock
		{[]string{"Unknown command"}, nil},
	} {
		take, names := readList()
		for _, l := range x.lines {
			if got := take(l); got != (l != "Budi joined the game" && l != "Unknown command") {
				t.Errorf("%q: taken %v", l, got)
			}
		}
		got, known := names()
		if known != (x.want != nil) || known && !reflect.DeepEqual(got, x.want) {
			t.Errorf("%q: got %q %v", x.lines, got, known)
		}
	}
}

func TestPlayersAreAskedSilently(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	if _, err := i.online(context.Background()); code(err) != "wrong_state" {
		t.Fatal(err)
	}
	must(t, i.start())
	waitFor(t, i, Running)
	before := console(i)
	got, err := i.online(context.Background())
	must(t, err)
	if !reflect.DeepEqual(got, []string{"[Admin] Siti", "Budi"}) {
		t.Errorf("%q", got)
	}
	if after := console(i); after != before {
		t.Errorf("shown in the console: %s", after[len(before):])
	}
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
}

func TestCrashIsRemembered(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "crash")
	must(t, i.start())
	waitFor(t, i, Crashed)
	i.mu.Lock()
	c := i.status().Crash
	i.mu.Unlock()
	if c == nil || c.At == 0 || c.Reason != "crashed" || c.Again {
		t.Fatalf("%+v", c)
	}
}

func TestAddonLabel(t *testing.T) {
	t.Parallel()
	w, _ := modded(t)
	must(t, os.MkdirAll(filepath.Join(w.dir, "mods"), 0o755))
	f, err := os.Create(filepath.Join(w.dir, "mods", "x.jar.disabled"))
	must(t, err)
	z := zip.NewWriter(f)
	for n, s := range map[string]string{"fabric.mod.json": `{"name":"Buatan","version":"3","icon":"i.png"}`, "i.png": "\x89PNG\r\n\x1a\n"} {
		e, _ := z.Create(n)
		io.WriteString(e, s)
	}
	must(t, z.Close())
	must(t, f.Close())
	var l []Addon
	must(t, json.Unmarshal([]byte(w.want(200, "", "GET", "/addons?folder=mods", "")), &l))
	if len(l) != 1 || l[0].Title != "Buatan" || l[0].Version != "3" || !l[0].Icon {
		t.Fatalf("%+v", l)
	}
	if got := w.want(200, "", "GET", "/addons/icon?folder=mods&name=x.jar", ""); got != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("%q", got)
	}
	w.want(400, "bad_path", "GET", "/addons/icon?folder=mods&name=../server.jar", "")
	w.want(400, "bad_path", "GET", "/addons/icon?folder=mods&name=x.txt", "")
	w.want(404, "not_found", "GET", "/addons/icon?folder=mods&name=y.jar", "")
}
