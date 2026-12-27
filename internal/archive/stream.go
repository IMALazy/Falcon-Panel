package archive

import (
	"archive/tar"
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
)

// Part is a folder that goes into a stream, under a name of its own.
type Part struct {
	Root *os.Root
	As   string
	Skip func(name string) bool
}

// Stream writes folders as one tar stream, which the other side can unpack
// while it arrives. Links are left out, as in Create. extra files go last, so
// their presence shows that everything came through.
func Stream(ctx context.Context, w io.Writer, parts []Part, extra map[string][]byte, progress func(int64)) error {
	out := tar.NewWriter(w)
	buf := make([]byte, 256<<10)
	for _, p := range parts {
		err := fs.WalkDir(p.Root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
			if p.Skip != nil && p.Skip(name) {
				if err == nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if err != nil {
				return err
			}
			if err := cancelled(ctx); err != nil {
				return err
			}
			as := path.Join(p.As, name)
			if d.IsDir() {
				return out.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: as + "/", Mode: 0o755})
			}
			if !d.Type().IsRegular() {
				return nil
			}
			f, err := p.Root.Open(name)
			if err != nil {
				return err
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				return err
			}
			if err := out.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: as, Mode: int64(info.Mode().Perm()), Size: info.Size(), ModTime: info.ModTime()}); err != nil {
				return err
			}
			n, err := io.CopyBuffer(struct{ io.Writer }{out}, struct{ io.Reader }{tellReader{f, progress}}, buf)
			if err == nil && n != info.Size() {
				err = fmt.Errorf("%s changed while it was read", name)
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	for name, b := range extra {
		if err := out.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o600, Size: int64(len(b))}); err != nil {
			return err
		}
		if _, err := out.Write(b); err != nil {
			return err
		}
	}
	return out.Close()
}

type tellReader struct {
	io.Reader
	tell func(int64)
}

func (t tellReader) Read(b []byte) (int, error) {
	n, err := t.Reader.Read(b)
	if t.tell != nil {
		t.tell(int64(n))
	}
	return n, err
}

// ExtractStream unpacks what Stream wrote.
func ExtractStream(r io.Reader, root *os.Root, o ExtractOptions) error {
	return (&extraction{ExtractOptions: o, root: root}).untar(bufio.NewReaderSize(r, 64<<10))
}
