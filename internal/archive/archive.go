// Package archive unpacks zip and tar.gz files without letting an entry
// escape the target folder.
package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

var ErrUnsafe = errors.New("archive contains an unsafe path")

// Extract unpacks src into root. With strip, the single top folder that
// release archives usually have is dropped.
func Extract(src string, root *os.Root, strip bool) error {
	if strings.HasSuffix(src, ".zip") {
		return unzip(src, root, strip)
	}
	return untar(src, root, strip)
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

func write(root *os.Root, name string, mode fs.FileMode, r io.Reader) error {
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func unzip(src string, root *os.Root, strip bool) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, e := range z.File {
		name, err := clean(e.Name, strip)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		if e.FileInfo().IsDir() {
			if err := root.MkdirAll(name, 0o755); err != nil {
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
		err = write(root, name, e.Mode(), r)
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(src string, root *os.Root, strip bool) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name, err := clean(h.Name, strip)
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
			err = write(root, name, h.FileInfo().Mode(), tr)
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
