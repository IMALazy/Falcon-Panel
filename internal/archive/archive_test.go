package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func makeZip(t *testing.T, names ...string) string {
	p := filepath.Join(t.TempDir(), "a.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	for _, n := range names {
		w, _ := z.Create(n)
		io.WriteString(w, n)
	}
	z.Close()
	f.Close()
	return p
}

func makeTar(t *testing.T, hs ...tar.Header) string {
	p := filepath.Join(t.TempDir(), "a.tar.gz")
	f, _ := os.Create(p)
	g := gzip.NewWriter(f)
	w := tar.NewWriter(g)
	for _, h := range hs {
		h.Mode = 0o755
		if h.Typeflag == tar.TypeReg {
			h.Size = 2
		}
		w.WriteHeader(&h)
		if h.Typeflag == tar.TypeReg {
			io.WriteString(w, "ok")
		}
	}
	w.Close()
	g.Close()
	f.Close()
	return p
}

func target(t *testing.T) (string, *os.Root) {
	dir := filepath.Join(t.TempDir(), "out")
	os.Mkdir(dir, 0o755)
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return dir, r
}

func extract(src string, r *os.Root, o ExtractOptions) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return Extract(f, r, o)
}

func TestExtractLimit(t *testing.T) {
	_, r := target(t)
	if err := extract(makeZip(t, "aaaa", "bbbb"), r, ExtractOptions{Limit: 7}); !errors.Is(err, ErrTooBig) {
		t.Fatalf("got %v", err)
	}
	if err := extract(makeZip(t, "aaaa", "bbbb"), r, ExtractOptions{Limit: 8}); err != nil {
		t.Fatal(err)
	}
}

func TestCreateThenExtract(t *testing.T) {
	src, r := target(t)
	os.MkdirAll(filepath.Join(src, "world", "region"), 0o755)
	os.MkdirAll(filepath.Join(src, "world", "empty"), 0o755)
	big := bytes.Repeat([]byte("abc"), 300_000)
	os.WriteFile(filepath.Join(src, "world", "region", "r.0.0.mca"), big, 0o644)
	os.WriteFile(filepath.Join(src, "world", "level.dat"), nil, 0o644)
	os.WriteFile(filepath.Join(src, "world", "session.lock"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(src, "world", ".hidden"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(src, ".top"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(src, "other"), []byte("x"), 0o644)
	p := filepath.Join(t.TempDir(), "o.zip")
	f, _ := os.Create(p)
	var seen int64
	skipped, err := Create(f, r, ".", []string{"world", ".top"}, CreateOptions{
		Skip:     func(n string) bool { return n == "world/session.lock" },
		Progress: func(n int64) { seen += n },
	})
	f.Close()
	if err != nil || len(skipped) != 0 || seen != int64(len(big))+2 {
		t.Fatalf("%v %v %d", skipped, err, seen)
	}
	out, r2 := target(t)
	if err := extract(p, r2, ExtractOptions{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "world", "region", "r.0.0.mca")); !bytes.Equal(b, big) {
		t.Fatal("content changed")
	}
	for name, want := range map[string]bool{"world/level.dat": true, "world/empty": true, "world/.hidden": true, ".top": true, "world/session.lock": false, "other": false} {
		if _, err := os.Stat(filepath.Join(out, name)); (err == nil) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestExtractStripsTopFolder(t *testing.T) {
	for _, src := range []string{
		makeZip(t, "jdk-25/", "jdk-25/bin/java"),
		makeTar(t, tar.Header{Name: "jdk-25/", Typeflag: tar.TypeDir}, tar.Header{Name: "jdk-25/bin/java", Typeflag: tar.TypeReg}),
	} {
		dir, r := target(t)
		if err := extract(src, r, ExtractOptions{Strip: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "bin", "java")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExtractRefusesEscapes(t *testing.T) {
	cases := map[string]string{
		"zip parent":    makeZip(t, "../evil"),
		"zip nested":    makeZip(t, "a/../../evil"),
		"zip backslash": makeZip(t, `..\evil`),
		"zip absolute":  makeZip(t, "/evil"),
		"zip drive":     makeZip(t, "C:/evil"),
		"tar parent":    makeTar(t, tar.Header{Name: "../evil", Typeflag: tar.TypeReg}),
		"tar link out":  makeTar(t, tar.Header{Name: "a/l", Typeflag: tar.TypeSymlink, Linkname: "../../evil"}),
		"tar link abs":  makeTar(t, tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}),
	}
	for name, src := range cases {
		dir, r := target(t)
		if err := extract(src, r, ExtractOptions{}); !errors.Is(err, ErrUnsafe) {
			t.Errorf("%s: got %v", name, err)
		}
		if _, err := os.Lstat(filepath.Join(dir, "..", "evil")); err == nil {
			t.Errorf("%s: wrote outside the folder", name)
		}
	}
}
