package node

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"falcon-panel/internal/software"
)

// level is a level.dat with only the part that names the version.
func level(version string) string {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte("\x0a\x00\x00\x0a\x00\x04Data\x0a\x00\x07Version\x03\x00\x02Id\x00\x00\x10\x00\x08\x00\x04Name\x00" + string(rune(len(version))) + version + "\x00\x00\x00"))
	z.Close()
	return b.String()
}

type inZip struct{ name, text string }

func zipWith(files ...inZip) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range files {
		w, _ := z.Create(f.name)
		w.Write([]byte(f.text))
	}
	z.Close()
	return b.Bytes()
}

func tarWith(files ...inZip) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, f := range files {
		w.WriteHeader(&tar.Header{Name: f.name, Typeflag: tar.TypeReg, Size: int64(len(f.text)), Mode: 0o644})
		w.Write([]byte(f.text))
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func upTo(m *Manager, body []byte) (int, string) {
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/uploads", bytes.NewReader(body)))
	return rec.Code, rec.Body.String()
}

func TestDetect(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	props := inZip{"server.properties", "motd=\\u00A7aRumah Kita\nserver-port=25570\nlevel-name=dunia\n"}
	in := func(dir string, files ...inZip) []inZip {
		out := []inZip{}
		for _, f := range files {
			out = append(out, inZip{dir + "/" + f.name, f.text})
		}
		return out
	}
	for name, c := range map[string]struct {
		files []inZip
		want  Detected
	}{
		"paper, with a world that was updated": {
			[]inZip{props, {"paper.jar", "x"}, {"config/paper-global.yml", ""}, {"versions/1.20.4/paper-1.20.4.jar", ""}, {"versions/1.21.4/paper-1.21.4.jar", ""}, {"dunia/level.dat", level("1.21.4")}},
			Detected{Kind: "paper", Version: "1.21.4", Name: "Rumah Kita", Port: 25570},
		},
		"purpur, by its history": {[]inZip{{"server.properties", ""}, {"purpur.yml", ""}, {"spigot.yml", ""}, {"version_history.json", `{"currentVersion":"git-Purpur-2062 (MC: 1.20.1)"}`}}, Detected{Kind: "purpur", Version: "1.20.1"}},
		"spigot becomes paper":   {[]inZip{{"server.properties", ""}, {"spigot-1.19.4.jar", ""}, {"plugins/a.jar", ""}}, Detected{Kind: "paper", Version: "1.19.4"}},
		"forge in a folder": {
			in("My Server", inZip{"server.properties", "server-port=1"}, inZip{"libraries/net/minecraftforge/forge/1.20.1-47.2.0/unix_args.txt", ""}, inZip{"libraries/net/minecraftforge/forge/1.20.1-47.4.0/unix_args.txt", ""}, inZip{"libraries/net/minecraftforge/forge/1.19.2-43.9.9/unix_args.txt", ""}, inZip{"world/level.dat", level("1.20.1")}, inZip{"mods/a.jar", ""}),
			Detected{Kind: "forge", Version: "1.20.1", Loader: "47.4.0"},
		},
		"old forge":         {[]inZip{{"server.properties", ""}, {"forge-1.7.10-10.13.4.1614-1.7.10-universal.jar", ""}, {"mods/a.jar", ""}}, Detected{Kind: "forge", Version: "1.7.10", Loader: "10.13.4.1614"}},
		"neoforge":          {[]inZip{{"server.properties", ""}, {"libraries/net/neoforged/neoforge/21.1.200/win_args.txt", ""}}, Detected{Kind: "neoforge", Version: "1.21.1", Loader: "21.1.200"}},
		"fabric":            {[]inZip{{"server.properties", ""}, {"fabric-server-launch.jar", ""}, {"libraries/net/fabricmc/fabric-loader/0.16.9/fabric-loader-0.16.9.jar", ""}, {".fabric/server/1.21.4-server.jar", ""}, {"mods/a.jar", ""}}, Detected{Kind: "fabric", Version: "1.21.4", Loader: "0.16.9"}},
		"vanilla":           {[]inZip{{"server.properties", "motd=A Minecraft Server"}, {"server.jar", ""}, {"world/level.dat", level("26.4.1")}}, Detected{Kind: "vanilla", Version: "26.4.1"}},
		"unknown with mods": {[]inZip{{"eula.txt", ""}, {"mods/a.jar", ""}}, Detected{}},
		"bedrock":           {[]inZip{{"server.properties", "server-name=Pulau"}, {"bedrock_server.exe", ""}}, Detected{Kind: "bedrock", Name: "Pulau"}},
		"velocity":          {[]inZip{{"velocity.toml", ""}, {"plugins/a.jar", ""}}, Detected{Kind: "velocity"}},
		"a snapshot":        {[]inZip{{"server.properties", ""}, {"world/level.dat", level("25w14a")}}, Detected{Kind: "vanilla"}},
	} {
		for kind, pack := range map[string]func(...inZip) []byte{"zip": zipWith, "tar": tarWith} {
			status, body := upTo(m, pack(c.files...))
			var got Upload
			json.Unmarshal([]byte(body), &got)
			got.Size = 0
			if status != 200 || got.Detected != c.want {
				t.Errorf("%s, %s: %d %s", name, kind, status, body)
			}
		}
	}
	for what, c := range map[string]struct {
		body []byte
		code string
	}{
		"no server":  {zipWith(inZip{"foto/a.png", "x"}), "import_no_server"},
		"no archive": {[]byte("hello"), "bad_archive"},
	} {
		if status, body := upTo(m, c.body); status != 400 || !strings.Contains(body, c.code) {
			t.Errorf("%s: %d %s", what, status, body)
		}
	}
	// What was refused does not stay.
	if left, _ := filepath.Glob(filepath.Join(m.uploads, "*")); len(left) != 2*2*12 {
		t.Errorf("%d files are waiting", len(left))
	}
}

func TestImport(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	for n, pack := range []func(...inZip) []byte{zipWith, tarWith} {
		_, body := upTo(m, pack(inZip{"srv/server.properties", "motd=Lama\ndifficulty=hard\nserver-port=1\n"}, inZip{"srv/server.jar", "crash"}, inZip{"srv/world/level.dat", "dunia"}, inZip{"catatan.txt", "bukan bagian server"}))
		var u Upload
		if err := json.Unmarshal([]byte(body), &u); err != nil || u.ID == "" {
			t.Fatal(body)
		}
		id := []string{"impor001", "impor002"}[n]
		s := Spec{Name: "Baru", MemoryMB: 1024, Port: freePort(t, m)}
		must(t, m.Import(id, s, build(t, "ok"), u.ID, true))
		i, _ := m.get(id)
		waitFor(t, i, Running)
		read := func(name string) string { b, _ := os.ReadFile(filepath.Join(i.dir, name)); return string(b) }
		if read("world/level.dat") != "dunia" || read("server.jar") != "ok" || read("eula.txt") != "eula=true\n" || read("catatan.txt") != "" || i.rec.Incoming {
			t.Fatal("the files are not as they should be")
		}
		if p := read("server.properties"); !strings.Contains(p, "motd=Lama") || !strings.Contains(p, "difficulty=hard") || strings.Contains(p, "server-port=1\n") {
			t.Fatal(p)
		}
		if err := m.Import("impor009", s, build(t, "ok"), u.ID, true); code(err) != "import_gone" {
			t.Fatalf("used twice: %v", err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(m.uploads, "*")); len(left) != 0 {
		t.Fatal(left)
	}
	for _, id := range []string{"", "../../etc/passwd", "zzzzzzzzzzzzzzzz"} {
		if err := m.Import("impor009", Spec{}, software.Build{}, id, false); code(err) != "import_gone" {
			t.Errorf("%q: %v", id, err)
		}
	}
}

// An archive that breaks halfway leaves no half server that could be started.
func TestImportBreaks(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	_, body := upTo(m, zipWith(inZip{"server.properties", ""}, inZip{"world/level.dat", "dunia"}))
	var u Upload
	json.Unmarshal([]byte(body), &u)
	must(t, os.WriteFile(m.uploadPath(u.ID), zipWith(inZip{"server.properties", ""}, inZip{"../keluar.txt", "x"}), 0o600))
	must(t, m.Import(id, Spec{Name: "Baru", MemoryMB: 1024, Port: freePort(t, m)}, build(t, "ok"), u.ID, true))
	i, _ := m.get(id)
	if s := waitFor(t, i, InstallFailed); s.Reason != "import_failed" {
		t.Fatalf("%+v", s)
	}
	if err := i.install(build(t, "ok"), nil, false); code(err) != "wrong_state" {
		t.Fatalf("an empty server would take its place: %v", err)
	}
	if _, err := os.Stat(i.dir); !os.IsNotExist(err) {
		t.Fatal("half a server is there")
	}
	must(t, m.Delete(id))
}
