package panel

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/tunnel"
)

type noJava struct{}

func (noJava) Ensure(context.Context, int, fetch.Progress) (string, error) { return "java", nil }

// realNode replaces the stub with a node that has files, and returns the
// folder of the server id.
func (e *env) realNode(id string) string {
	e.Helper()
	dir := e.TempDir()
	m, err := node.New(dir, noJava{}, http.DefaultClient)
	if err != nil {
		e.Fatal(err)
	}
	jar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "jar") }))
	e.Cleanup(jar.Close)
	port, _ := m.SuggestPort("paper", 45000)
	b := software.Build{Kind: "paper", Version: "1", Jar: "server.jar", Files: []software.File{{Path: "server.jar", Artifact: fetch.Artifact{URL: jar.URL, Algo: "sha256", Hash: fmt.Sprintf("%x", sha256.Sum256([]byte("jar")))}}}}
	if err := m.Create(id, node.Spec{Name: "a", MemoryMB: 1024, Port: port}, b, nil, false); err != nil {
		e.Fatal(err)
	}
	link, err := tunnel.Local(m.Handler())
	if err != nil {
		e.Fatal(err)
	}
	e.Cleanup(func() { link.Close() })
	e.p.AttachNode(LocalNode, link)
	folder := filepath.Join(dir, "servers", id)
	e.eventually("installed", func() bool { _, err := os.Stat(filepath.Join(folder, "server.properties")); return err == nil })
	return folder
}

func TestSFTP(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	_, uid := e.guest()
	access := "/api/servers/" + id + "/access/" + uid
	folder := e.realNode(id)
	key, err := HostKey(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go e.p.ServeSFTP(l, key)
	login := func(user, pw string) (*sftp.Client, *ssh.Client, error) {
		c, err := ssh.Dial("tcp", l.Addr().String(), &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password(pw)}, HostKeyCallback: ssh.FixedHostKey(key.PublicKey()), Timeout: 10 * time.Second})
		if err != nil {
			return nil, nil, err
		}
		t.Cleanup(func() { c.Close() })
		s, err := sftp.NewClient(c)
		return s, c, err
	}

	for _, u := range []string{"budi", "budi.xxxxxxxx", "tamu." + id, "." + id, "siapa." + id} {
		if _, _, err := login(u, "rahasia123"); err == nil {
			t.Errorf("%q got in", u)
		}
	}
	s, c, err := login("budi."+id, "rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.NewSession(); err != nil {
		t.Fatal(err)
	}
	if sh, _ := c.NewSession(); sh.Run("ls") == nil {
		t.Fatal("a shell command ran")
	}
	big := strings.Repeat("falcon", 200_000)
	f, err := s.Create("/plugins.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(f, strings.NewReader(big)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "plugins.txt")); string(b) != big {
		t.Fatalf("%d bytes arrived of %d", len(b), len(big))
	}
	for _, step := range []error{s.Mkdir("/a"), s.Rename("/plugins.txt", "/a/b.txt"), s.Chmod("/a/b.txt", 0o600), s.Truncate("/a/b.txt", 6)} {
		if step != nil {
			t.Fatal(step)
		}
	}
	list, err := s.ReadDir("/a")
	if err != nil || len(list) != 1 || list[0].Name() != "b.txt" || list[0].Size() != 6 {
		t.Fatalf("%v %v", list, err)
	}
	os.WriteFile(filepath.Join(folder, "..", "secret"), []byte("secret"), 0o600)
	if f, err := s.Open("/../secret"); err == nil {
		b, _ := io.ReadAll(f)
		t.Fatalf("left the folder: %s", b)
	}
	if s.Symlink("/../secret", "/link") == nil {
		t.Fatal("made a link")
	}
	if s.RemoveDirectory("/") == nil {
		t.Fatal("removed the server's folder")
	}
	if err := s.Remove("/a/b.txt"); err != nil {
		t.Fatal(err)
	}

	// Reading only, and then not at all.
	e.want(204, "", "PUT", access, `{"perms":["files_read"]}`)
	g, gc, err := login("tamu."+id, "rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.ReadDir("/"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Create("/x"); err == nil {
		t.Fatal("wrote without permission")
	}
	if g.Remove("/server.jar") == nil || g.Rename("/server.jar", "/x") == nil || g.Mkdir("/x") == nil {
		t.Fatal("changed files without permission")
	}
	e.want(204, "", "PUT", access, `{"perms":[]}`)
	ended := make(chan struct{})
	go func() { gc.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the session stayed open after access was taken away")
	}
}
