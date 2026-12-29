package node

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/httpx"
)

// Everything here goes through os.Root, which refuses any path or link that
// leads out of the server's own folder.

type FileInfo struct {
	Name     string `json:"name"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"mtime"`
}

// FileOp is one change in the file manager. Names are entries of Path.
type FileOp struct {
	Op    string   `json:"op"` // mkdir, rename, move, delete, zip or unzip
	Path  string   `json:"path"`
	Names []string `json:"names,omitempty"`
	To    string   `json:"to,omitempty"`
	// Lets unzip replace files. Without it, unzip lists them and does nothing.
	Overwrite bool `json:"overwrite,omitempty"`
}

// spare is what must stay free on the disk: a full disk corrupts worlds.
const spare = 512 << 20

var errDiskFull = httpx.Err(http.StatusInsufficientStorage, "disk_full")

func (m *Manager) free() int64 {
	d, err := disk.Usage(m.files)
	if err != nil {
		return 1 << 62 // unknown: let the write itself fail
	}
	return int64(d.Free) - spare
}

// rel checks a path from the browser. "" and "/" are the server's folder.
func rel(p string) (string, error) {
	p = strings.Trim(path.Clean("/"+strings.ReplaceAll(p, `\`, "/")), "/")
	if p == "" {
		return ".", nil
	}
	// IsLocal also refuses names Windows treats specially, such as NUL or a:b.
	if !filepath.IsLocal(filepath.FromSlash(p)) || strings.ContainsRune(p, 0) {
		return "", httpx.Bad("bad_path")
	}
	return p, nil
}

// entry is like rel but refuses the server's folder itself.
func entry(p string) (string, error) {
	p, err := rel(p)
	if err == nil && p == "." {
		err = httpx.Bad("bad_path")
	}
	return p, err
}

func entries(dir string, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, httpx.Bad("bad_path")
	}
	for _, n := range names {
		if strings.ContainsAny(n, `/\`) {
			return nil, httpx.Bad("bad_path")
		}
		if e, err := entry(n); err != nil || e != n {
			return nil, httpx.Bad("bad_path")
		}
	}
	return names, nil
}

func fileError(err error) error {
	var h *httpx.Error
	switch {
	case err == nil || errors.As(err, &h):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return httpx.Err(http.StatusNotFound, "file_not_found")
	case errors.Is(err, fs.ErrExist):
		return httpx.Err(http.StatusConflict, "file_exists")
	case errors.Is(err, archive.ErrTooBig) || isDiskFull(err):
		return errDiskFull
	case errors.Is(err, archive.ErrUnsafe) || errors.Is(err, archive.ErrUnknown):
		return &httpx.Error{Status: http.StatusBadRequest, Code: "bad_archive", Detail: err.Error()}
	case errors.Is(err, io.ErrUnexpectedEOF):
		return httpx.Bad("upload_interrupted")
	case errors.Is(err, fs.ErrPermission) || isLocked(err):
		return httpx.Err(http.StatusConflict, "files_in_use")
	case strings.Contains(err.Error(), "escapes from parent"):
		return httpx.Bad("bad_path")
	}
	return err
}

// open returns the server's folder. Changes are refused while Falcon itself is
// replacing the files.
func (i *instance) open(change bool) (*os.Root, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.deleted || i.state == Restoring || change && i.state == Installing {
		return nil, busy(i.state)
	}
	r, err := os.OpenRoot(i.dir)
	return r, fileError(err)
}

func listFiles(w http.ResponseWriter, r *http.Request, i *instance) error {
	dir, err := rel(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(dir)
	if err != nil {
		return fileError(err)
	}
	defer f.Close()
	if s, err := f.Stat(); err != nil || !s.IsDir() {
		return httpx.Err(http.StatusNotFound, "file_not_found")
	}
	found, err := f.ReadDir(-1)
	if err != nil {
		return fileError(err)
	}
	out := []FileInfo{}
	for _, d := range found {
		s, err := d.Info()
		if err != nil || strings.HasPrefix(d.Name(), tempPrefix) || strings.HasPrefix(d.Name(), ".download-") {
			continue
		}
		if s.Mode()&fs.ModeSymlink != 0 {
			// Show a link as what it points to, if that is inside the folder.
			if s, err = root.Stat(path.Join(dir, d.Name())); err != nil {
				continue
			}
		}
		out = append(out, FileInfo{d.Name(), s.IsDir(), s.Size(), s.ModTime().UnixMilli()})
	}
	return httpx.OK(w, out)
}

func readFile(w http.ResponseWriter, r *http.Request, i *instance) error {
	name, err := entry(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return fileError(err)
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil {
		return fileError(err)
	}
	if !s.Mode().IsRegular() {
		return httpx.Bad("bad_path")
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Modified", strconv.FormatInt(s.ModTime().UnixMilli(), 10))
	http.ServeContent(w, r, "", s.ModTime(), f)
	return nil
}

const tempPrefix = ".falcon-tmp-"

// writeFile replaces a file in one step, so a broken upload never leaves half
// of one. With mtime it saves only if the file has not changed since then;
// without overwrite=1 it never replaces an existing file.
func writeFile(w http.ResponseWriter, r *http.Request, i *instance) (err error) {
	defer func() {
		if err != nil {
			// A refusal only arrives if the sender could finish sending.
			io.Copy(io.Discard, r.Body)
		}
	}()
	name, err := entry(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	if err := i.fits(max(0, r.ContentLength)); err != nil {
		return err
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()

	mode := fs.FileMode(0o644)
	same := func() error {
		s, err := root.Stat(name)
		if errors.Is(err, fs.ErrNotExist) {
			if r.URL.Query().Get("mtime") != "" {
				return httpx.Err(http.StatusConflict, "file_changed")
			}
			return nil
		}
		if err != nil {
			return fileError(err)
		}
		if s.IsDir() {
			return httpx.Err(http.StatusConflict, "file_exists")
		}
		mode = s.Mode().Perm()
		if t := r.URL.Query().Get("mtime"); t != "" {
			if t != strconv.FormatInt(s.ModTime().UnixMilli(), 10) {
				return httpx.Err(http.StatusConflict, "file_changed")
			}
		} else if r.URL.Query().Get("overwrite") != "1" {
			return httpx.Err(http.StatusConflict, "file_exists")
		}
		return nil
	}
	if err := same(); err != nil {
		return err
	}
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return fileError(err)
	}
	tmp := path.Join(path.Dir(name), tempPrefix+rand.Text())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0o600)
	if err != nil {
		return fileError(err)
	}
	_, err = io.Copy(f, r.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = same() // an upload can take a while
	}
	if err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		root.Remove(tmp)
		return fileError(err)
	}
	s, err := root.Stat(name)
	if err != nil {
		return fileError(err)
	}
	return httpx.OK(w, FileInfo{path.Base(name), false, s.Size(), s.ModTime().UnixMilli()})
}

func changeFiles(w http.ResponseWriter, r *http.Request, i *instance) error {
	var q FileOp
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := q.run(r.Context(), i, root); err != nil {
		return fileError(err)
	}
	return httpx.NoContent(w)
}

func (q FileOp) run(ctx context.Context, i *instance, root *os.Root) error {
	dir, err := rel(q.Path)
	if err != nil {
		return err
	}
	// place moves one entry without ever covering another.
	place := func(from, to string) error {
		if to == from || strings.HasPrefix(to, from+"/") {
			return httpx.Bad("bad_path")
		}
		if _, err := root.Lstat(to); err == nil && !strings.EqualFold(from, to) {
			return fs.ErrExist
		}
		return root.Rename(from, to)
	}
	switch q.Op {
	case "mkdir":
		if dir == "." {
			return httpx.Bad("bad_path")
		}
		if _, err := root.Lstat(dir); err == nil {
			return fs.ErrExist
		}
		return root.MkdirAll(dir, 0o755)

	case "rename":
		if dir == "." {
			return httpx.Bad("bad_path")
		}
		to, err := entries("", []string{q.To})
		if err != nil {
			return err
		}
		return place(dir, path.Join(path.Dir(dir), to[0]))

	case "move":
		names, err := entries(dir, q.Names)
		if err != nil {
			return err
		}
		to, err := rel(q.To)
		if err != nil {
			return err
		}
		if s, err := root.Stat(to); err != nil {
			return err
		} else if !s.IsDir() {
			return httpx.Bad("bad_path")
		}
		for _, n := range names {
			if err := place(path.Join(dir, n), path.Join(to, n)); err != nil {
				return err
			}
		}
		return nil

	case "delete":
		names, err := entries(dir, q.Names)
		if err != nil {
			return err
		}
		for _, n := range names {
			if err := root.RemoveAll(path.Join(dir, n)); err != nil {
				return err
			}
		}
		return nil

	case "zip":
		names, err := entries(dir, q.Names)
		if err != nil {
			return err
		}
		to, err := entries("", []string{q.To})
		if err != nil {
			return err
		}
		return zipTo(i, root, dir, names, path.Join(dir, to[0]))

	case "unzip":
		names, err := entries(dir, q.Names)
		if err != nil {
			return err
		}
		f, err := root.Open(path.Join(dir, names[0]))
		if err != nil {
			return err
		}
		defer f.Close()
		into, err := root.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer into.Close()
		o := archive.ExtractOptions{Context: ctx, Limit: max(1, i.room())}
		// Even someone who agreed to replace files should not end up with half
		// an archive because a folder is in the way.
		taken, err := archive.Taken(f, into, o)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(taken, func(n string) bool { return strings.EqualFold(n, names[0]) }) {
			return fs.ErrExist // the archive would replace itself while being read
		}
		if len(taken) > 0 && !q.Overwrite {
			return &httpx.Error{Status: http.StatusConflict, Code: "archive_overlaps", Detail: overlaps(taken)}
		}
		o.Context = nil // once begun, closing the page must not leave half of it
		return archive.Extract(f, into, o)
	}
	return httpx.Bad("bad_request")
}

// overlaps puts the number of names on the first line and some of them below.
func overlaps(names []string) string {
	const most = 20
	return strconv.Itoa(len(names)) + "\n" + strings.Join(names[:min(len(names), most)], "\n")
}

func zipTo(i *instance, root *os.Root, dir string, names []string, to string) error {
	if _, err := root.Lstat(to); err == nil {
		return fs.ErrExist
	}
	tmp := path.Join(dir, tempPrefix+rand.Text())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	left := i.room()
	_, err = archive.Create(f, root, dir, names, archive.CreateOptions{
		Skip:     isScratch,
		Tolerate: func(n string, err error) bool { return isSessionLock(n) },
		Progress: func(n int64) { left -= n },
	})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && left < 0 {
		err = errDiskFull
	}
	if err == nil {
		err = root.Rename(tmp, to)
	}
	if err != nil {
		root.Remove(tmp)
	}
	return err
}

// The game holds this file locked while it runs, and makes a new one each time.
func isSessionLock(name string) bool { return path.Base(name) == "session.lock" }

func isScratch(name string) bool {
	b := path.Base(name)
	return strings.HasPrefix(b, tempPrefix) || strings.HasPrefix(b, ".download-")
}

// zipFolder sends a folder as a zip file while it is being made.
func zipFolder(w http.ResponseWriter, r *http.Request, i *instance) error {
	dir, err := rel(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	if s, err := root.Stat(dir); err != nil {
		return fileError(err)
	} else if !s.IsDir() {
		return httpx.Bad("bad_path")
	}
	w.Header().Set("Content-Type", "application/zip")
	_, err = archive.Create(w, root, dir, []string{"."}, archive.CreateOptions{
		Skip:     isScratch,
		Tolerate: func(n string, _ error) bool { return isSessionLock(n) },
	})
	if err != nil {
		// The answer has begun; cutting it off is the only way to say so.
		panic(http.ErrAbortHandler)
	}
	return nil
}

// ---- server.properties ----

var propLine = regexp.MustCompile(`^\s*([^#!\s=:][^\s=:]*)\s*[=:]?\s*(.*)$`)

func readProps(root *os.Root) (map[string]string, error) {
	b, err := root.ReadFile(propsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return parseProps(b), nil
}

func parseProps(b []byte) map[string]string {
	out := map[string]string{}
	for l := range strings.SplitSeq(string(b), "\n") {
		if m := propLine.FindStringSubmatch(strings.TrimRight(l, "\r")); m != nil {
			out[m[1]] = unescapeProp(m[2])
		}
	}
	return out
}

func unescapeProp(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		if s[i] == 'u' && i+4 < len(s) {
			var parsed string
			// Go through JSON for pairs of \u escapes, as used for emoji.
			end := i - 1
			for end+6 <= len(s) && s[end] == '\\' && s[end+1] == 'u' {
				end += 6
			}
			if json.Unmarshal([]byte(`"`+s[i-1:end]+`"`), &parsed) == nil {
				b.WriteString(parsed)
				i = end - 1
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func getProps(w http.ResponseWriter, _ *http.Request, i *instance) error {
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	p, err := readProps(root)
	if err != nil {
		return fileError(err)
	}
	return httpx.OK(w, p)
}

var propKey = regexp.MustCompile(`^[a-z][a-z0-9.-]{0,63}$`)

func patchProps(w http.ResponseWriter, r *http.Request, i *instance) error {
	var set map[string]string
	if err := httpx.Read(w, r, &set); err != nil {
		return err
	}
	for k, v := range set {
		// Falcon manages the port itself.
		if !propKey.MatchString(k) || k == "server-port" || len(v) > 2000 {
			return httpx.Bad("bad_request")
		}
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := setProps(root, set); err != nil {
		return fileError(err)
	}
	return httpx.NoContent(w)
}

// Usage is how much disk one server takes.
type Usage struct {
	Files   int64 `json:"files"`
	Backups int64 `json:"backups"`
}

// folderSize adds up all files, without what skip names.
func folderSize(root *os.Root, skip func(string) bool) (n int64) {
	fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if skip != nil && skip(name) {
			if err == nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err == nil && d.Type().IsRegular() {
			if s, err := d.Info(); err == nil {
				n += s.Size()
			}
		}
		return nil
	})
	return n
}
