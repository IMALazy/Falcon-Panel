package node

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
)

// A server from somewhere else arrives as an archive. It waits here while the
// person checks what was found in it, and becomes a server after that.

// Upload is an archive that waits.
type Upload struct {
	ID string `json:"id"`
	Detected
}

type upload struct {
	Upload
	Root string `json:"root"` // the server's folder inside the archive
}

const uploadsKept = 24 * time.Hour

var validUpload = regexp.MustCompile(`^[a-z0-9]{16}$`)

func (m *Manager) uploadPath(id string) string { return filepath.Join(m.uploads, id) }

func (m *Manager) dropUpload(id string) {
	os.Remove(m.uploadPath(id) + ".json")
	os.Remove(m.uploadPath(id))
}

func (m *Manager) takeUpload(w http.ResponseWriter, r *http.Request) error {
	if err := os.MkdirAll(m.uploads, 0o700); err != nil {
		return err
	}
	// Nobody came back for these.
	old, _ := os.ReadDir(m.uploads)
	for _, d := range old {
		if info, err := d.Info(); err == nil && time.Since(info.ModTime()) > uploadsKept {
			os.Remove(filepath.Join(m.uploads, d.Name()))
		}
	}
	if r.ContentLength > m.free() {
		return errDiskFull
	}
	u := upload{Upload: Upload{ID: strings.ToLower(rand.Text()[:16])}}
	f, err := os.OpenFile(m.uploadPath(u.ID), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	err = func() error {
		defer f.Close()
		n, err := io.Copy(f, r.Body)
		if err == nil && r.ContentLength >= 0 && n != r.ContentLength {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return fileError(err)
		}
		s := &survey{clues: map[string][]byte{}}
		if err := archive.Walk(f, archive.ExtractOptions{Context: r.Context(), Limit: max(1, m.free())}, s.visit); err != nil {
			return fileError(err)
		}
		root, ok := s.root()
		if !ok {
			return httpx.Bad("import_no_server")
		}
		u.Root, u.Detected = root, s.detect(root)
		b, err := json.Marshal(u)
		if err != nil {
			return err
		}
		return os.WriteFile(m.uploadPath(u.ID)+".json", b, 0o600)
	}()
	if err != nil {
		m.dropUpload(u.ID)
		return err
	}
	return httpx.OK(w, u.Upload)
}

func (m *Manager) findUpload(id string) (u upload, err error) {
	gone := httpx.Err(http.StatusNotFound, "import_gone")
	if !validUpload.MatchString(id) {
		return u, gone
	}
	b, err := os.ReadFile(m.uploadPath(id) + ".json")
	if errors.Is(err, os.ErrNotExist) {
		return u, gone
	}
	if err != nil {
		return u, err
	}
	return u, json.Unmarshal(b, &u)
}

// unpackUpload gives a new server the files of an archive. It works next to
// the server's folder, so that what is there is always complete.
func (i *instance) unpackUpload(ctx context.Context, u upload) error {
	f, err := os.Open(i.m.uploadPath(u.ID))
	if err != nil {
		return err
	}
	defer i.m.dropUpload(u.ID)
	defer f.Close()
	stage := i.aside("incoming")
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	if err := os.Mkdir(stage, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	root, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	err = archive.Extract(f, root, archive.ExtractOptions{Context: ctx, Prefix: u.Root, Limit: max(1, i.m.free()), Progress: i.step("unpack", u.Size, &i.progress)})
	root.Close()
	if err != nil {
		return err
	}
	return fetch.Rename(stage, i.dir)
}
