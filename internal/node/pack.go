package node

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"falcon-panel/internal/addons"
	"falcon-panel/internal/archive"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
)

// PackLabel remembers which modpack a server was made from.
type PackLabel struct {
	Provider string `json:"provider"`
	Project  string `json:"project"`
	File     string `json:"file"`
	Name     string `json:"name"`
	Version  string `json:"version"`
}

// PackInstall is a modpack to put on a server, fetched before by inspectPack.
type PackInstall struct {
	PackLabel
	ID string `json:"id"`
	// Files are CurseForge downloads the panel has looked up. Modrinth packs
	// list their own.
	Files []addons.PackFile `json:"files,omitempty"`
	// ServerPack is the author's own server version of the pack, if any.
	ServerPack *fetch.Artifact `json:"server_pack,omitempty"`
}

type PackInfo struct {
	ID string `json:"id"`
	addons.Pack
}

var validPack = regexp.MustCompile(`^[a-f0-9]{32,128}$`)

func (m *Manager) packPath(id string) string { return filepath.Join(m.packs, id+".zip") }

// inspectPack downloads a modpack and says what it needs. The file waits here
// for the install that follows.
func (m *Manager) inspectPack(w http.ResponseWriter, r *http.Request) error {
	var a fetch.Artifact
	if err := httpx.Read(w, r, &a); err != nil {
		return err
	}
	id := strings.ToLower(a.Hash)
	if !addons.Allowed(a.URL) || !validPack.MatchString(id) {
		return httpx.Bad("bad_download")
	}
	if a.Size > m.free() {
		return errDiskFull
	}
	if err := os.MkdirAll(m.packs, 0o700); err != nil {
		return err
	}
	if err := fetch.File(r.Context(), m.HTTP, a, m.packPath(id), nil); err != nil {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "download_failed", Detail: err.Error()}
	}
	p, err := m.readPack(id)
	if err != nil {
		os.Remove(m.packPath(id))
		code := "bad_pack"
		if errors.Is(err, addons.ErrPackLoader) {
			code = "pack_loader"
		}
		return &httpx.Error{Status: http.StatusConflict, Code: code, Detail: err.Error()}
	}
	return httpx.OK(w, PackInfo{id, *p})
}

func (m *Manager) readPack(id string) (*addons.Pack, error) {
	f, err := os.Open(m.packPath(id))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return addons.ReadPack(f)
}

const packDownloads = 4 // at a time

// runPack puts a modpack's files on the server. Everything is downloaded and
// unpacked next to the server first; only then are the old mods replaced.
func (i *instance) runPack(ctx context.Context, q *PackInstall) error {
	if !validPack.MatchString(q.ID) {
		return addons.ErrBadPack
	}
	defer os.Remove(i.m.packPath(q.ID))
	p, err := i.m.readPack(q.ID)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(i.dir, tempPrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	root, err := os.OpenRoot(tmp)
	if err != nil {
		return err
	}
	defer root.Close()

	files, own := p.Files, false
	if q.ServerPack != nil {
		if own, err = i.serverPack(ctx, *q.ServerPack, root); err != nil {
			return err
		}
	}
	if !own {
		for _, f := range q.Files {
			to, err := addons.PackPath(f.Path)
			if err != nil {
				return err
			}
			if !addons.Allowed(f.URL) {
				return fmt.Errorf("%w: %s", addons.ErrBadPack, f.Path)
			}
			f.Path = to
			files = append(files, f)
		}
		if err := i.packFiles(ctx, files, root, tmp); err != nil {
			return err
		}
		z, err := os.Open(i.m.packPath(q.ID))
		if err != nil {
			return err
		}
		defer z.Close()
		for _, o := range p.Overrides {
			if err := archive.Extract(z, root, archive.ExtractOptions{Context: ctx, Prefix: o, Limit: max(1, i.room())}); err != nil {
				return err
			}
		}
	}

	server, err := os.OpenRoot(i.dir)
	if err != nil {
		return err
	}
	defer server.Close()
	// Mods from before may clash with the pack's.
	if err := server.RemoveAll("mods"); err != nil {
		return err
	}
	return merge(tmp, i.dir)
}

func (i *instance) packFiles(ctx context.Context, files []addons.PackFile, root *os.Root, dir string) error {
	total := int64(0)
	for _, f := range files {
		total += f.Size
		if err := root.MkdirAll(path.Dir(f.Path), 0o755); err != nil {
			return err
		}
	}
	if err := i.fits(total); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var done atomic.Int64
	show := i.step("pack", total, &i.progress)
	var mu sync.Mutex
	work := make(chan addons.PackFile)
	var wg sync.WaitGroup
	for range packDownloads {
		wg.Go(func() {
			for f := range work {
				last := int64(0)
				err := fetch.File(ctx, i.m.HTTP, f.Artifact, filepath.Join(dir, filepath.FromSlash(f.Path)), func(n, _ int64) {
					if n < last {
						last = 0 // a second attempt starts over
					}
					done.Add(n - last)
					mu.Lock()
					show(n - last)
					mu.Unlock()
					last = n
				})
				if err != nil {
					cancel(err)
				}
			}
		})
	}
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}
		work <- f
	}
	close(work)
	wg.Wait()
	return context.Cause(ctx)
}

// serverPack unpacks the author's server version. It reports false if that
// holds no mods: some only have a script that downloads them.
func (i *instance) serverPack(ctx context.Context, a fetch.Artifact, root *os.Root) (bool, error) {
	if !addons.Allowed(a.URL) {
		return false, nil
	}
	i.mu.Lock()
	i.progress = &Progress{Step: "pack"}
	i.publish()
	i.mu.Unlock()
	if err := os.MkdirAll(i.m.packs, 0o700); err != nil {
		return false, err
	}
	file := filepath.Join(i.m.packs, "server-"+i.rec.ID+".zip")
	defer os.Remove(file)
	var last int64
	show := i.step("pack", a.Size, &i.progress)
	if err := fetch.File(ctx, i.m.HTTP, a, file, func(n, _ int64) { show(n - last); last = n }); err != nil {
		return false, err
	}
	f, err := os.Open(file)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return false, nil
	}
	for _, e := range z.File {
		// Either at the top, or inside one folder named after the pack.
		before, name, ok := strings.Cut("/"+e.Name, "/mods/")
		if !ok || strings.Contains(name, "/") || !strings.HasSuffix(name, ".jar") || strings.Count(before, "/") > 1 {
			continue
		}
		prefix := strings.TrimPrefix(before, "/")
		return true, archive.Extract(f, root, archive.ExtractOptions{Context: ctx, Prefix: prefix, Limit: max(1, i.room())})
	}
	return false, nil
}
