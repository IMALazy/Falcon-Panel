package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulikunitz/xz"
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
	return pack(t, "a.tar.gz", func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) }, hs...)
}

func makeXZ(t *testing.T, hs ...tar.Header) string {
	return pack(t, "a.tar.xz", func(w io.Writer) io.WriteCloser {
		x, err := xz.NewWriter(w)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}, hs...)
}

func pack(t *testing.T, name string, squeeze func(io.Writer) io.WriteCloser, hs ...tar.Header) string {
	p := filepath.Join(t.TempDir(), name)
	f, _ := os.Create(p)
	g := squeeze(f)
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
		makeXZ(t, tar.Header{Name: "jdk-25/", Typeflag: tar.TypeDir}, tar.Header{Name: "jdk-25/bin/java", Typeflag: tar.TypeReg}),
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
		"xz parent":     makeXZ(t, tar.Header{Name: "../evil", Typeflag: tar.TypeReg}),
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

func TestTaken(t *testing.T) {
	for _, src := range []string{
		makeZip(t, "a/", "a/old", "a/new"),
		makeTar(t, tar.Header{Name: "a/", Typeflag: tar.TypeDir}, tar.Header{Name: "a/old", Typeflag: tar.TypeReg}, tar.Header{Name: "a/new", Typeflag: tar.TypeReg}),
		makeXZ(t, tar.Header{Name: "a/old", Typeflag: tar.TypeReg}, tar.Header{Name: "a/new", Typeflag: tar.TypeReg}),
	} {
		dir, r := target(t)
		os.Mkdir(filepath.Join(dir, "a"), 0o755)
		os.WriteFile(filepath.Join(dir, "a", "old"), []byte("mine"), 0o644)
		taken := func(o ExtractOptions) ([]string, error) {
			f, err := os.Open(src)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			return Taken(f, r, o)
		}
		if got, err := taken(ExtractOptions{}); err != nil || len(got) != 1 || got[0] != "a/old" {
			t.Fatalf("%v %v", got, err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "a", "old")); string(b) != "mine" {
			t.Fatal("looking changed a file")
		}
		if _, err := os.Stat(filepath.Join(dir, "a", "new")); err == nil {
			t.Fatal("looking wrote a file")
		}
		os.Mkdir(filepath.Join(dir, "a", "new"), 0o755)
		if _, err := taken(ExtractOptions{}); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("a folder in the way: %v", err)
		}
	}
}

func TestExtractPlainTar(t *testing.T) {
	gz, err := os.Open(makeTar(t, tar.Header{Name: "bin/x", Typeflag: tar.TypeReg}))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	z, err := gzip.NewReader(gz)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(z)
	src := filepath.Join(t.TempDir(), "a.tar")
	os.WriteFile(src, b, 0o644)
	dir, r := target(t)
	if err := extract(src, r, ExtractOptions{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "bin", "x")); string(b) != "ok" {
		t.Fatalf("got %q", b)
	}
	os.WriteFile(src, []byte("just some words"), 0o644)
	if err := extract(src, r, ExtractOptions{}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("got %v", err)
	}
}

func TestTakenFileInsteadOfFolder(t *testing.T) {
	dir, r := target(t)
	os.WriteFile(filepath.Join(dir, "a"), nil, 0o644)
	f, err := os.Open(makeZip(t, "a/b"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := Taken(f, r, ExtractOptions{}); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v", err)
	}
}

func TestDamagedArchives(t *testing.T) {
	h := tar.Header{Name: "a", Typeflag: tar.TypeReg}
	for _, src := range []string{makeTar(t, h), makeXZ(t, h)} {
		whole, _ := os.ReadFile(src)
		for _, n := range []int{8, len(whole) / 2, len(whole) - 30} {
			os.WriteFile(src, whole[:n], 0o644)
			_, r := target(t)
			if err := extract(src, r, ExtractOptions{}); !errors.Is(err, ErrUnknown) {
				t.Errorf("%s cut at %d of %d: %v", filepath.Base(src), n, len(whole), err)
			}
		}
	}
	_, r := target(t)
	if err := extract(makeXZ(t, h), r, ExtractOptions{Limit: 1}); !errors.Is(err, ErrTooBig) {
		t.Errorf("limit: %v", err)
	}
}
