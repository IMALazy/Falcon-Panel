package node

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/s3"
)

// Storage is a place outside this machine where backups are copied to. The
// panel sends it along with each request that may need it, so a machine keeps
// no key of its own.
type Storage struct {
	s3.Bucket
	Only bool `json:"only"` // remove the copy here once the other one is safe
}

const StorageHeader = "X-Falcon-Storage"

func (s Storage) Header() string {
	b, _ := json.Marshal(s)
	return base64.StdEncoding.EncodeToString(b)
}

// storageOf returns nil when there is no storage.
func storageOf(r *http.Request) (*Storage, error) {
	h := r.Header.Get(StorageHeader)
	if h == "" {
		return nil, nil
	}
	var s Storage
	b, err := base64.StdEncoding.DecodeString(h)
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil {
		return nil, httpx.Bad("bad_request")
	}
	return &s, nil
}

var errNoStorage = httpx.Err(http.StatusConflict, "no_storage")

func storageError(err error) error {
	if s3.NotFound(err) {
		return httpx.Err(http.StatusNotFound, "backup_not_found")
	}
	return &httpx.Error{Status: http.StatusBadGateway, Code: "storage_failed", Detail: err.Error()}
}

// remove deletes a stored backup. What is said about it goes last, so one that
// is only half removed can still be found.
func (s *Storage) remove(ctx context.Context, server, id string) error {
	if err := s.Delete(ctx, server+"/"+id+".zip"); err != nil {
		return err
	}
	return s.Delete(ctx, server+"/"+id+".json")
}

func (s *Storage) stream(w http.ResponseWriter, r *http.Request, server, id string) error {
	if s == nil {
		return errNoStorage
	}
	f, size, err := s.Get(r.Context(), server+"/"+id+".zip")
	if err != nil {
		return storageError(err)
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/zip")
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if _, err := io.Copy(w, f); err != nil {
		panic(http.ErrAbortHandler) // half a file must not look like a whole one
	}
	return nil
}

// sendAway copies a finished backup to the storage. The server may be started
// and stopped meanwhile: its own files are no longer needed.
func (i *instance) sendAway(ctx context.Context, b Backup, away *Storage) error {
	i.mu.Lock()
	i.backup = &Progress{Step: "upload", Total: b.Size}
	i.publish()
	i.mu.Unlock()
	file := filepath.Join(i.backupDir(), b.ID+".zip")
	err := func() error {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		name := i.rec.ID + "/" + b.ID
		if err := away.Put(ctx, name+".zip", f, i.step("upload", b.Size, &i.backup)); err != nil {
			return err
		}
		b.Stored = true
		j, err := json.Marshal(b)
		if err != nil {
			return err
		}
		return away.PutBytes(ctx, name+".json", j)
	}()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return failure{"upload_failed", err} // the copy here stays
	}
	if err := i.describeBackup(b); err != nil {
		return err
	}
	if away.Only {
		return os.Remove(file)
	}
	return nil
}

// bringBack fetches a backup that is only in the storage.
func (i *instance) bringBack(ctx context.Context, b Backup, away *Storage) (string, error) {
	if b.Size+b.Raw > i.m.free() {
		return "", errDiskFull
	}
	r, _, err := away.Get(ctx, i.rec.ID+"/"+b.ID+".zip")
	if err != nil {
		return "", storageError(err)
	}
	defer r.Close()
	f, err := os.CreateTemp(i.backupDir(), ".partial-*")
	if err != nil {
		return "", err
	}
	tell := i.step("download", b.Size, &i.progress)
	_, err = io.Copy(f, tellReader{r, tell})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

type tellReader struct {
	io.Reader
	tell func(int64)
}

func (t tellReader) Read(b []byte) (int, error) {
	n, err := t.Reader.Read(b)
	t.tell(int64(n))
	return n, err
}

// ---- what stays out of backups ----

const mostSkips = 50

// CleanSkips checks a list of paths and patterns that backups leave out.
// "plugins/dynmap/web" is that folder. A name without a slash, such as "*.log",
// means everything called that.
func CleanSkips(list []string) ([]string, error) {
	out := []string{}
	for _, s := range list {
		s = strings.TrimSpace(strings.ReplaceAll(s, `\`, "/"))
		if s == "" {
			continue
		}
		root := strings.HasPrefix(s, "/")
		s = strings.TrimPrefix(path.Clean("/"+s), "/")
		if _, err := path.Match(s, ""); err != nil || s == "" || strings.Trim(s, "*/") == "" || len(s) > 300 || strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 }) {
			return nil, &httpx.Error{Status: http.StatusBadRequest, Code: "bad_skip", Detail: s}
		}
		if root && !strings.Contains(s, "/") {
			s = "/" + s
		}
		out = append(out, s)
	}
	if len(out) > mostSkips {
		return nil, httpx.Bad("bad_skip")
	}
	return out, nil
}

func skipper(list []string) func(name string) bool {
	return func(name string) bool {
		for _, s := range list {
			against := name
			if !strings.Contains(s, "/") {
				against = path.Base(name)
			}
			if ok, _ := path.Match(strings.TrimPrefix(s, "/"), against); ok && name != "." {
				return true
			}
		}
		return false
	}
}

// carryOver moves everything that keep names from one folder to another,
// unless it is there already. It stops at the first thing that cannot move.
func carryOver(from, to string, keep func(string) bool) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if p == from && errors.Is(err, fs.ErrNotExist) {
			return nil // nothing there, nothing to move
		}
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, p)
		if err != nil || !keep(filepath.ToSlash(name)) {
			return err
		}
		dst := filepath.Join(to, name)
		if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := fetch.Rename(p, dst); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
}
