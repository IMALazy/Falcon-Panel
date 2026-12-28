package node

import (
	"cmp"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"falcon-panel/internal/addons"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
)

// Addon is one mod or plugin file on the server.
type Addon struct {
	Name        string `json:"name"` // without ".disabled"
	Enabled     bool   `json:"enabled"`
	Size        int64  `json:"size"`
	SHA512      string `json:"sha512"`
	Fingerprint uint32 `json:"fingerprint"`
	// What the file says about itself.
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
	Icon    bool   `json:"icon,omitempty"`
}

type AddonFile struct {
	fetch.Artifact
	Name string `json:"name"`
	// Replaces is the file this one takes the place of, if any.
	Replaces string `json:"replaces,omitempty"`
}

type AddonInstall struct {
	Folder string      `json:"folder"`
	Files  []AddonFile `json:"files"`
}

type AddonChange struct {
	Folder string   `json:"folder"`
	Op     string   `json:"op"` // enable, disable or delete
	Names  []string `json:"names"`
}

const disabled = ".disabled"

var errAddonsBusy = httpx.Err(http.StatusConflict, "addons_running")

func addonFolder(s string) (string, error) {
	if s != "mods" && s != "plugins" {
		return "", httpx.Bad("bad_path")
	}
	return s, nil
}

type described struct {
	size int64
	at   time.Time
	addons.Installed
	label addons.Label
}

func (i *instance) listAddons(folder string) ([]Addon, error) {
	root, err := i.open(false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := []Addon{}
	f, err := root.Open(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, fileError(err)
	}
	found, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return nil, fileError(err)
	}
	// Reading a hundred jars takes seconds, so results are kept.
	i.hashMu.Lock()
	defer i.hashMu.Unlock()
	kept := map[string]described{}
	for _, d := range found {
		name, off := strings.CutSuffix(d.Name(), disabled)
		if !d.Type().IsRegular() || !strings.HasSuffix(strings.ToLower(name), ".jar") {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		key := folder + "/" + d.Name()
		k, ok := i.hashes[key]
		if !ok || k.size != info.Size() || !k.at.Equal(info.ModTime()) {
			k = described{size: info.Size(), at: info.ModTime()}
			if f, err := root.Open(key); err == nil {
				if k.Installed, err = addons.Describe(f); err == nil {
					k.label = addons.ReadLabel(f, info.Size())
				}
				f.Close()
				if err != nil {
					continue
				}
			}
		}
		kept[key] = k
		out = append(out, Addon{name, !off, k.size, k.SHA512, k.Fingerprint, k.label.Title, k.label.Version, k.label.Icon != ""})
	}
	for key, k := range i.hashes {
		if !strings.HasPrefix(key, folder+"/") {
			kept[key] = k
		}
	}
	i.hashes = kept
	// Linux returns a folder in no particular order.
	slices.SortFunc(out, func(a, b Addon) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
	return out, nil
}

// beginTask reserves the server's add-ons. With idle set, the server must be off.
func (i *instance) beginTask(idle bool) (end func(), err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	switch {
	case i.task != nil:
		return nil, errAddonsBusy
	case i.backup != nil:
		return nil, errBackupRunning
	case i.deleted, i.state == Installing, i.state == Restoring, idle && !i.idle():
		return nil, busy(i.state)
	}
	i.task = &Progress{Step: "addons"}
	i.publish()
	return func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		i.task = nil
		i.publish()
	}, nil
}

func fileName(s string) error {
	if s == "" || s != addons.SafeName(s) || !filepath.IsLocal(s) || strings.HasPrefix(s, ".") || !strings.HasSuffix(strings.ToLower(s), ".jar") {
		return httpx.Bad("bad_path")
	}
	return nil
}

func installAddons(w http.ResponseWriter, r *http.Request, i *instance) error {
	var q AddonInstall
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	folder, err := addonFolder(q.Folder)
	if err != nil {
		return err
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	total, replacing := int64(0), false
	for n, f := range q.Files {
		if err := fileName(f.Name); err != nil {
			return err
		}
		if f.Replaces != "" {
			if err := fileName(f.Replaces); err != nil {
				return err
			}
		}
		if !addons.Allowed(f.URL) {
			return httpx.Bad("bad_download")
		}
		if _, err := root.Lstat(path.Join(folder, f.Name)); err == nil && f.Replaces == "" {
			q.Files[n].Replaces = f.Name
		}
		replacing = replacing || q.Files[n].Replaces != ""
		total += f.Size
	}
	if err := i.fits(total); err != nil {
		return err
	}
	// A running server has its jars open; new ones may join any time.
	end, err := i.beginTask(replacing)
	if err != nil {
		return err
	}
	defer end()

	// Fetch everything first, so a failed download changes nothing.
	tmp, err := os.MkdirTemp(i.dir, tempPrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	done := int64(0)
	for _, f := range q.Files {
		before := done
		err := fetch.File(r.Context(), i.m.HTTP, f.Artifact, filepath.Join(tmp, f.Name), func(n, _ int64) {
			done = before + n
			i.showTask(done, total)
		})
		if err != nil {
			return &httpx.Error{Status: http.StatusBadGateway, Code: "download_failed", Detail: err.Error()}
		}
	}
	if err := root.MkdirAll(folder, 0o755); err != nil {
		return fileError(err)
	}
	for _, f := range q.Files {
		to := f.Name
		if f.Replaces != "" {
			// An update of a disabled mod stays disabled.
			old := path.Join(folder, f.Replaces)
			if _, err := root.Lstat(old + disabled); err == nil {
				old, to = old+disabled, to+disabled
			}
			if err := root.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fileError(err)
			}
		}
		if err := root.Rename(path.Join(filepath.Base(tmp), f.Name), path.Join(folder, to)); err != nil {
			return fileError(err)
		}
	}
	i.mu.Lock()
	if i.proc != nil {
		i.newAddons = true
	}
	i.feed.line("sys", "addons")
	i.mu.Unlock()
	return httpx.NoContent(w)
}

func (i *instance) showTask(done, total int64) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.task != nil && time.Since(i.taskShown) > 250*time.Millisecond {
		i.taskShown = time.Now()
		i.task = &Progress{"addons", done, total}
		i.publish()
	}
}

func changeAddons(w http.ResponseWriter, r *http.Request, i *instance) error {
	var q AddonChange
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	folder, err := addonFolder(q.Folder)
	if err != nil {
		return err
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, n := range q.Names {
		if err := fileName(n); err != nil {
			// Files put there by hand may have odd names; they only have to
			// be plain entries of the folder.
			if _, err := entries("", []string{n}); err != nil {
				return err
			}
		}
	}
	end, err := i.beginTask(true)
	if err != nil {
		return err
	}
	defer end()
	for _, n := range q.Names {
		on := path.Join(folder, n)
		switch q.Op {
		case "enable":
			err = root.Rename(on+disabled, on)
		case "disable":
			err = root.Rename(on, on+disabled)
		case "delete":
			if err = root.Remove(on); errors.Is(err, fs.ErrNotExist) {
				err = root.Remove(on + disabled)
			}
		default:
			err = httpx.Bad("bad_request")
		}
		if err != nil {
			return fileError(err)
		}
	}
	i.mu.Lock()
	i.feed.line("sys", "addons")
	i.mu.Unlock()
	return httpx.NoContent(w)
}

func listAddons(w http.ResponseWriter, r *http.Request, i *instance) error {
	folder, err := addonFolder(r.URL.Query().Get("folder"))
	if err != nil {
		return err
	}
	l, err := i.listAddons(folder)
	if err != nil {
		return err
	}
	return httpx.OK(w, l)
}

// addonIcon sends the picture inside a mod's own file.
func addonIcon(w http.ResponseWriter, r *http.Request, i *instance) error {
	q := r.URL.Query()
	folder, err := addonFolder(q.Get("folder"))
	if err != nil {
		return err
	}
	name := q.Get("name")
	if _, err := entries("", []string{name}); err != nil || !strings.HasSuffix(strings.ToLower(name), ".jar") {
		return httpx.Bad("bad_path")
	}
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(path.Join(folder, name))
	if errors.Is(err, fs.ErrNotExist) {
		f, err = root.Open(path.Join(folder, name+disabled))
	}
	if err != nil {
		return fileError(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fileError(err)
	}
	if !info.Mode().IsRegular() {
		return httpx.Bad("bad_path")
	}
	b, kind, err := addons.ReadIcon(f, info.Size(), addons.ReadLabel(f, info.Size()).Icon)
	if err != nil {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(b)
	return nil
}
