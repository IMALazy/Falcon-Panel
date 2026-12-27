package archive

import (
	"archive/tar"
	"archive/zip"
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

func TestExtractStripsTopFolder(t *testing.T) {
	for _, src := range []string{
		makeZip(t, "jdk-25/", "jdk-25/bin/java"),
		makeTar(t, tar.Header{Name: "jdk-25/", Typeflag: tar.TypeDir}, tar.Header{Name: "jdk-25/bin/java", Typeflag: tar.TypeReg}),
	} {
		dir, r := target(t)
		if err := Extract(src, r, true); err != nil {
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
		if err := Extract(src, r, false); !errors.Is(err, ErrUnsafe) {
			t.Errorf("%s: got %v", name, err)
		}
		if _, err := os.Lstat(filepath.Join(dir, "..", "evil")); err == nil {
			t.Errorf("%s: wrote outside the folder", name)
		}
	}
}
