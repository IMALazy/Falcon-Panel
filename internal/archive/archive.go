// Package archive unpacks zip, tar.gz and tar.xz files without letting an entry
// escape the target folder.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/ulikunitz/xz"
)

var (
	ErrUnsafe  = errors.New("archive contains an unsafe path")
	ErrTooBig  = errors.New("archive is too big to unpack here")
	ErrUnknown = errors.New("not a zip, tar.gz or tar.xz file")
)

type ExtractOptions struct {
	Context  context.Context // stops the work when done; may be nil
	Prefix   string          // take only this folder, and leave its name out
	Strip    bool            // drop the single top folder release archives usually have
	Limit    int64           // most bytes to write; 0 means no limit
	Progress func(bytes int64)
}

// extraction counts what has been written. The sizes an archive claims are not
// to be trusted: a small file can unpack to terabytes.
type extraction struct {
	ExtractOptions
	root *os.Root
	done int64
}

// Extract unpacks a zip, tar.gz or tar.xz file into root.
func Extract(f *os.File, root *os.Root, o ExtractOptions) error {
	x := &extraction{ExtractOptions: o, root: root}
	var magic [6]byte
	if _, err := f.ReadAt(magic[:], 0); err != nil && err != io.EOF {
		return err
	}
	switch {
	case magic[0] == 'P' && magic[1] == 'K':
		return x.unzip(f)
	case magic[0] == 0x1f && magic[1] == 0x8b:
		return x.untar(f, func(r io.Reader) (io.Reader, error) { return gzip.NewReader(r) })
	case string(magic[:]) == "\xfd7zXZ\x00":
		return x.untar(f, func(r io.Reader) (io.Reader, error) { return xz.NewReader(r) })
	}
	return ErrUnknown
}

func (x *extraction) Write(b []byte) (int, error) {
	if err := cancelled(x.Context); err != nil {
		return 0, err
	}
	x.done += int64(len(b))
	if x.Limit > 0 && x.done > x.Limit {
		return 0, ErrTooBig
	}
	if x.Progress != nil {
		x.Progress(int64(len(b)))
	}
	return len(b), nil
}

// clean turns an entry name into a safe relative path. An empty result means
// the entry is the target folder itself.
func clean(name string, strip bool) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("%w: %q", ErrUnsafe, name)
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: %q", ErrUnsafe, name)
		}
	}
	name = strings.TrimSuffix(path.Clean(name), "/")
	if strip {
		_, name, _ = strings.Cut(name, "/")
	}
	if name == "." {
		name = ""
	}
	return name, nil
}

func (x *extraction) write(name string, mode fs.FileMode, r io.Reader) error {
	root := x.root
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.TeeReader(r, x)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (x *extraction) unzip(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return ErrUnknown
	}
	for _, e := range z.File {
		name, err := clean(e.Name, x.Strip)
		if err != nil {
			return err
		}
		if x.Prefix != "" {
			var in bool
			if name, in = strings.CutPrefix(name, x.Prefix+"/"); !in {
				continue
			}
		}
		if name == "" {
			continue
		}
		if e.FileInfo().IsDir() {
			if err := x.root.MkdirAll(name, 0o755); err != nil {
				return err
			}
			continue
		}
		if !e.Mode().IsRegular() {
			continue
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		err = x.write(name, e.Mode(), r)
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// unpacked is the output of a decompressor. Whatever stops one halfway means
// that the file is damaged.
type unpacked struct{ io.Reader }

func (u unpacked) Read(b []byte) (int, error) {
	n, err := u.Reader.Read(b)
	if err != nil && err != io.EOF {
		err = fmt.Errorf("%w: %v", ErrUnknown, err)
	}
	return n, err
}

func (x *extraction) untar(f *os.File, open func(io.Reader) (io.Reader, error)) error {
	root := x.root
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	r, err := open(bufio.NewReader(f))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnknown, err)
	}
	for tr := tar.NewReader(unpacked{r}); ; {
		h, err := tr.Next()
		if err == io.EOF {
			// The checksum comes after the last file.
			_, err := io.CopyN(io.Discard, unpacked{r}, 1<<20)
			if err == io.EOF {
				err = nil
			}
			return err
		}
		if errors.Is(err, tar.ErrHeader) || errors.Is(err, io.ErrUnexpectedEOF) {
			return fmt.Errorf("%w: %v", ErrUnknown, err)
		}
		if err != nil {
			return err
		}
		name, err := clean(h.Name, x.Strip)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o755)
		case tar.TypeReg:
			err = x.write(name, h.FileInfo().Mode(), tr)
		case tar.TypeSymlink:
			// os.Root refuses to follow a link that leaves the folder, and
			// this refuses to create one.
			target := path.Join(path.Dir(name), h.Linkname)
			if path.IsAbs(h.Linkname) || target == ".." || strings.HasPrefix(target, "../") {
				return fmt.Errorf("%w: link %q", ErrUnsafe, h.Name)
			}
			if err = root.MkdirAll(path.Dir(name), 0o755); err == nil {
				err = root.Symlink(h.Linkname, name)
			}
		}
		if err != nil {
			return err
		}
	}
}
