package archive

import (
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

type CreateOptions struct {
	Context context.Context // stops the work when done; may be nil
	// Skip leaves an entry out, a folder with everything in it.
	Skip func(name string) bool
	// Tolerate decides what to do with a file that cannot be read: true lists
	// it in the result, false fails the archive.
	Tolerate func(name string, err error) bool
	Progress func(bytes int64)
	// Length cuts a file off after so many bytes; negative takes all of it.
	Length func(name string) int64
}

// Already compressed; squeezing them again only costs time.
var stored = []string{".mca", ".jar", ".zip", ".gz", ".tgz", ".png", ".jpg", ".jpeg", ".ogg", ".mp3", ".webp", ".7z", ".rar"}

// Create writes the named entries of dir to w as a zip file. Links are left
// out: they could point anywhere. It returns the files it had to skip.
func Create(w io.Writer, root *os.Root, dir string, names []string, o CreateOptions) (skipped []string, err error) {
	z := zip.NewWriter(w)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	buf := make([]byte, 256<<10)
	for _, n := range names {
		err := fs.WalkDir(root.FS(), path.Join(dir, n), func(p string, d fs.DirEntry, err error) error {
			rel := p
			if dir != "." {
				rel = strings.TrimPrefix(strings.TrimPrefix(p, dir), "/")
			}
			if o.Skip != nil && o.Skip(rel) {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if err == nil {
				err = add(z, root, p, rel, d, buf, o)
			}
			var w writeError
			if err == nil || errors.As(err, &w) {
				return err
			}
			if errors.Is(err, fs.ErrNotExist) {
				return nil // deleted while we were busy, as servers do with logs
			}
			if o.Tolerate != nil && o.Tolerate(rel, err) {
				skipped = append(skipped, rel)
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			return err
		})
		if err != nil {
			return skipped, err
		}
	}
	return skipped, z.Close()
}

func cancelled(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// writeError is a failure of the archive itself, never of one source file.
type writeError struct{ error }

func (e writeError) Unwrap() error { return e.error }

func add(z *zip.Writer, root *os.Root, p, rel string, d fs.DirEntry, buf []byte, o CreateOptions) error {
	if !d.IsDir() && !d.Type().IsRegular() {
		return nil
	}
	info, err := d.Info()
	if err != nil {
		return err
	}
	h := &zip.FileHeader{Name: rel, Modified: info.ModTime(), Method: zip.Deflate}
	h.SetMode(info.Mode())
	if d.IsDir() {
		if rel == "" || rel == "." {
			return nil
		}
		h.Name += "/"
		h.Method = zip.Store
		if _, err := z.CreateHeader(h); err != nil {
			return writeError{err}
		}
		return nil
	}
	if slices.Contains(stored, strings.ToLower(path.Ext(rel))) {
		h.Method = zip.Store
	}
	f, err := root.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	// Read before the entry is started, so a locked file leaves no trace.
	var from io.Reader = f
	if o.Length != nil {
		if most := o.Length(rel); most >= 0 {
			from = io.LimitReader(f, most)
		}
	}
	n, err := io.ReadFull(from, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	w, werr := z.CreateHeader(h)
	if werr != nil {
		return writeError{werr}
	}
	for n > 0 {
		if err := cancelled(o.Context); err != nil {
			return writeError{err}
		}
		if _, err := w.Write(buf[:n]); err != nil {
			return writeError{err}
		}
		if o.Progress != nil {
			o.Progress(int64(n))
		}
		if n, err = from.Read(buf); err != nil && err != io.EOF {
			// Half a file is worse than none, but the entry has begun.
			return writeError{err}
		}
	}
	return nil
}
