// Package archive unpacks zip, tar, tar.gz and tar.xz files without letting an entry
// escape the target folder.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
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
	ErrUnknown = errors.New("not a zip, tar, tar.gz or tar.xz file")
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
	look func(name string) error // takes the place of writing
	// visit does too, and may read what it is shown.
	visit func(name string, size int64, open func() (io.ReadCloser, error)) error
}

// Walk shows every file in a zip, tar, tar.gz or tar.xz file.
func Walk(f *os.File, o ExtractOptions, visit func(name string, size int64, open func() (io.ReadCloser, error)) error) error {
	return (&extraction{ExtractOptions: o, visit: visit}).run(f)
}

// within cuts the wanted folder off a name.
func (x *extraction) within(name string) (string, bool) {
	if x.Prefix == "" {
		return name, true
	}
	return strings.CutPrefix(name, x.Prefix+"/")
}

// Extract unpacks a zip, tar, tar.gz or tar.xz file into root. Files that are already
// there are replaced; Taken tells which.
func Extract(f *os.File, root *os.Root, o ExtractOptions) error {
	return (&extraction{ExtractOptions: o, root: root}).run(f)
}

// Taken lists the files that Extract would replace, without writing anything.
// It fails with fs.ErrExist where a file and a folder want the same name.
func Taken(f *os.File, root *os.Root, o ExtractOptions) ([]string, error) {
	var names []string
	folders := map[string]bool{".": true} // whether each is there already
	var folder func(name string) (bool, error)
	folder = func(name string) (bool, error) {
		if there, known := folders[name]; known {
			return there, nil
		}
		there, err := folder(path.Dir(name))
		if err != nil {
			return false, err
		}
		if there {
			s, err := root.Stat(name)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				there = false
			case err != nil:
				return false, err
			case !s.IsDir():
				return false, fs.ErrExist
			}
		}
		folders[name] = there
		return there, nil
	}
	x := &extraction{ExtractOptions: o, root: root, look: func(name string) error {
		if there, err := folder(path.Dir(name)); err != nil || !there {
			return err
		}
		s, err := root.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case s.IsDir():
			return fs.ErrExist
		}
		names = append(names, name)
		return nil
	}}
	return names, x.run(f)
}

func (x *extraction) run(f *os.File) error {
	// A tar file says so only after its first header.
	var head [262]byte
	n, err := f.ReadAt(head[:], 0)
	if err != nil && err != io.EOF {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	switch b := head[:n]; {
	case bytes.HasPrefix(b, []byte("PK")):
		return x.unzip(f)
	case bytes.HasPrefix(b, []byte{0x1f, 0x8b}):
		return x.unpack(f, func(r io.Reader) (io.Reader, error) { return gzip.NewReader(r) })
	case bytes.HasPrefix(b, []byte("\xfd7zXZ\x00")):
		return x.unpack(f, func(r io.Reader) (io.Reader, error) { return xz.NewReader(r) })
	case bytes.HasSuffix(b, []byte("ustar")) && n == len(head):
		return x.untar(bufio.NewReader(f))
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
		name, in := x.within(name)
		if !in || name == "" {
			continue
		}
		if x.visit != nil {
			if err := cancelled(x.Context); err != nil {
				return err
			}
			if e.Mode().IsRegular() {
				if err := x.visit(name, int64(e.UncompressedSize64), e.Open); err != nil {
					return err
				}
			}
			continue
		}
		if x.look != nil {
			if e.Mode().IsRegular() {
				if err := x.look(name); err != nil {
					return err
				}
			}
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

func (x *extraction) unpack(f *os.File, open func(io.Reader) (io.Reader, error)) error {
	r, err := open(bufio.NewReader(f))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnknown, err)
	}
	return x.untar(unpacked{r})
}

func (x *extraction) untar(r io.Reader) error {
	root := x.root
	for tr := tar.NewReader(r); ; {
		if err := cancelled(x.Context); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			// The checksum comes after the last file.
			_, err := io.CopyN(io.Discard, r, 1<<20)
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
		name, in := x.within(name)
		if !in || name == "" {
			continue
		}
		if x.visit != nil {
			// Skipping an entry still unpacks it, so the limit counts here too.
			if x.done += h.Size; x.Limit > 0 && x.done > x.Limit {
				return ErrTooBig
			}
			if h.Typeflag == tar.TypeReg {
				if err := x.visit(name, h.Size, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }); err != nil {
					return err
				}
			}
			continue
		}
		if x.look != nil {
			// Skipping an entry still unpacks it, so the limit counts here too.
			if x.done += h.Size; x.Limit > 0 && x.done > x.Limit {
				return ErrTooBig
			}
			if h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeSymlink {
				if err := x.look(name); err != nil {
					return err
				}
			}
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
				root.Remove(name) // a link, unlike a file, cannot be written over
				err = root.Symlink(h.Linkname, name)
			}
		}
		if err != nil {
			return err
		}
	}
}
