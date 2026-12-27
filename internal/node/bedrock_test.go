package node

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/md5"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/software"
)

func fakeBedrock() {
	const world = "worlds/Dunia, saya/db/"
	os.MkdirAll(world, 0o755)
	os.WriteFile(world+"1.ldb", []byte("lama"), 0o644)
	os.WriteFile("worlds/Dunia, saya/level.dat", []byte("level"), 0o644)
	fmt.Println("[2026-12-27 12:00:00:000 INFO] Server started.")
	asked := 0
	for in := bufio.NewScanner(os.Stdin); in.Scan(); {
		fmt.Println("got " + in.Text())
		switch in.Text() {
		case "save hold":
			fmt.Println("Saving...")
		case "save query":
			if asked++; asked == 1 {
				fmt.Println("A previous save has not been completed.")
				continue
			}
			fmt.Println("Data saved. Files are now ready to be copied.")
			fmt.Println("Dunia, saya/db/1.ldb:4, Dunia, saya/level.dat:5")
			// The world goes on growing while it is copied.
			f, _ := os.OpenFile(world+"1.ldb", os.O_APPEND|os.O_WRONLY, 0)
			f.WriteString("BARU")
			f.Close()
			os.WriteFile(world+"2.ldb", []byte("BARU"), 0o644)
		case "stop":
			os.Exit(0)
		}
	}
}

func bedrockBuild(t *testing.T, w cdn, extra string) software.Build {
	self, err := os.Executable()
	must(t, err)
	program, err := os.ReadFile(self)
	must(t, err)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range map[string][]byte{bedrockProgram(): program, propsFile: []byte("server-name=Dedicated Server\nserver-port=19132\n"), "allowlist.json": []byte("[]"), "definitions/a.json": []byte(extra)} {
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		must(t, err)
		f.Write(body)
	}
	z.Close()
	u := "https://www.minecraft.net/" + extra + ".zip"
	w[u] = b.Bytes()
	return software.Build{Kind: software.Bedrock, Version: extra, Native: map[string]fetch.Artifact{runtime.GOOS: {URL: u, Algo: "md5", Hash: fmt.Sprintf("%x", md5.Sum(b.Bytes()))}}}
}

func TestBedrockServer(t *testing.T) {
	t.Parallel()
	if !runsBedrock() {
		t.Skip("Bedrock does not run here")
	}
	m := manager(t, t.TempDir())
	c := cdn{}
	m.HTTP = &http.Client{Transport: c}
	port, err := m.SuggestPort(software.Bedrock, 41000)
	must(t, err)
	must(t, m.Create(id, Spec{Name: "Rumah; é", MemoryMB: 1024, Port: port}, bedrockBuild(t, c, "v1"), nil, false))
	i, _ := m.get(id)
	waitFor(t, i, Offline)
	w := &web{t, m.Handler(), i.dir, i}
	if p := w.read(propsFile); !strings.Contains(p, `server-name=Rumah  \u00E9`) {
		t.Fatal(p)
	}
	// Two ports each, so the neighbour is taken too.
	if next, _ := m.SuggestPort(software.Bedrock, port); next < port+2 {
		t.Fatalf("offered %d next to %d", next, port)
	}
	must(t, i.start())
	waitFor(t, i, Running)
	if p := w.read(propsFile); !strings.Contains(p, fmt.Sprintf("server-portv6=%d\n", port+1)) || !strings.Contains(p, "enable-lan-visibility=false") {
		t.Fatal(p)
	}
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	b := w.backups()[0].ID
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
	if out := console(i); strings.Index(out, "got save resume") < strings.Index(out, "got save query") {
		t.Fatal(out)
	}

	// An update keeps the user's files; restoring gives the held state.
	w.write("allowlist.json", `["budi"]`)
	must(t, i.install(bedrockBuild(t, c, "v2"), nil, false))
	if s := waitFor(t, i, Offline); s.Version != "v2" || w.read("allowlist.json") != `["budi"]` || w.read("definitions/a.json") != "v2" || !strings.Contains(w.read(propsFile), "Rumah") {
		t.Fatalf("%+v", s)
	}
	w.want(204, "", "POST", "/backups/"+b+"/restore", "")
	waitFor(t, i, Offline)
	if got := w.read("worlds/Dunia, saya/db/1.ldb"); got != "lama" || w.read("worlds/Dunia, saya/db/2.ldb") != "" || w.read("worlds/Dunia, saya/level.dat") != "level" {
		t.Fatalf("the backup is not the world as it was held: %q", got)
	}
}

func TestPingBedrock(t *testing.T) {
	t.Parallel()
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	must(t, err)
	defer c.Close()
	go func() {
		b := make([]byte, 100)
		n, from, err := c.ReadFrom(b)
		if err != nil || n != 33 || string(b[9:25]) != raknetMagic {
			return
		}
		text := "MCPE;Rumah;800;1.26.71;2;10;123;Bedrock level;Survival;1;"
		c.WriteTo([]byte("\x1c"+strings.Repeat("\x00", 16)+raknetMagic+"\x00"+string(rune(len(text)))+text), from)
	}()
	if p, err := pingBedrock(c.LocalAddr().(*net.UDPAddr).Port); err != nil || p != (Players{2, 10}) {
		t.Fatalf("%+v %v", p, err)
	}
}
