package node

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

// Backup describes one zip file in the backups folder.
type Backup struct {
	ID      string          `json:"id"`
	At      int64           `json:"at"`
	Size    int64           `json:"size"`
	Raw     int64           `json:"raw"` // unpacked size
	Auto    bool            `json:"auto"`
	Build   *software.Build `json:"build,omitempty"`
	Skipped []string        `json:"skipped,omitempty"` // files another program had locked
}

type BackupRequest struct {
	Auto bool `json:"auto"`
	Keep int  `json:"keep"` // for automatic ones: how many of them to keep
	Wait bool `json:"wait"` // answer only when it is done
}

var (
	validBackup = regexp.MustCompile(`^\d{8}-\d{6}-[a-z0-9]{4}$`)
	// Minecraft 26.4 puts "System chat: " in front.
	worldSaved = regexp.MustCompile(`\]: (System chat: )?(Saved the (game|world)|Save complete)`)
)

func (i *instance) backupDir() string { return filepath.Join(i.m.backups, i.rec.ID) }

func (i *instance) listBackups() ([]Backup, error) {
	found, err := os.ReadDir(i.backupDir())
	if errors.Is(err, fs.ErrNotExist) {
		return []Backup{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Backup{}
	for _, d := range found {
		id, ok := strings.CutSuffix(d.Name(), ".zip")
		info, err := d.Info()
		if !ok || !validBackup.MatchString(id) || err != nil {
			continue
		}
		b := Backup{At: info.ModTime().UnixMilli()}
		if j, err := os.ReadFile(filepath.Join(i.backupDir(), id+".json")); err == nil {
			json.Unmarshal(j, &b)
		}
		b.ID, b.Size = id, info.Size()
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b Backup) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

func (i *instance) findBackup(id string) (Backup, string, error) {
	missing := httpx.Err(http.StatusNotFound, "backup_not_found")
	if !validBackup.MatchString(id) {
		return Backup{}, "", missing
	}
	list, err := i.listBackups()
	if err != nil {
		return Backup{}, "", err
	}
	for _, b := range list {
		if b.ID == id {
			return b, filepath.Join(i.backupDir(), id+".zip"), nil
		}
	}
	return Backup{}, "", missing
}

func (i *instance) removeBackup(id string) error {
	_, file, err := i.findBackup(id)
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil {
		return fileError(err)
	}
	os.Remove(strings.TrimSuffix(file, ".zip") + ".json")
	return nil
}

// failure carries a code for the interface.
type failure struct {
	code string
	err  error
}

func (f failure) Error() string { return f.code + ": " + f.err.Error() }
func (f failure) Unwrap() error { return f.err }

func codeOf(err error, fallback string) string {
	var f failure
	var h *httpx.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.As(err, &f):
		return f.code
	case errors.As(fileError(err), &h):
		return h.Code
	}
	return fallback
}

// startBackup begins a backup and returns a channel with its result.
func (i *instance) startBackup(q BackupRequest) (<-chan error, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.backup != nil {
		return nil, errBackupRunning
	}
	if i.task != nil {
		return nil, errAddonsBusy
	}
	if i.state != Running && i.state != Offline && i.state != Crashed || i.rec.Build == nil || i.deleted || i.m.closed.Load() {
		return nil, busy(i.state)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done, result := make(chan struct{}), make(chan error, 1)
	i.backup, i.backupError = &Progress{Step: "save"}, ""
	i.cancelBackup, i.backupDone = cancel, done
	p := i.proc
	i.feed.line("sys", "backup")
	i.publish()
	go func() {
		defer close(done)
		defer cancel()
		err := i.runBackup(ctx, q, p)
		i.mu.Lock()
		i.backup = nil
		if err != nil {
			slog.Warn("backup failed", "server", i.rec.ID, "err", err)
			i.backupError = codeOf(err, "backup_failed")
			i.feed.line("sys", "backup_failed")
		} else {
			i.feed.line("sys", "backup_done")
		}
		i.publish()
		i.mu.Unlock()
		result <- err
	}()
	return result, nil
}

// endBackup cancels a running backup and waits until it has cleaned up.
func (i *instance) endBackup() {
	i.mu.Lock()
	running, cancel, done := i.backup != nil, i.cancelBackup, i.backupDone
	i.mu.Unlock()
	if running {
		cancel()
		<-done
	}
}

func (i *instance) step(name string, total int64, into **Progress) func(int64) {
	var done int64
	var last time.Time
	return func(n int64) {
		done += n
		if time.Since(last) < 250*time.Millisecond {
			return
		}
		last = time.Now()
		i.mu.Lock()
		defer i.mu.Unlock()
		*into = &Progress{name, min(done, total), total}
		i.publish()
	}
}

func (i *instance) runBackup(ctx context.Context, q BackupRequest, p *proc.Process) (err error) {
	i.mu.Lock()
	bedrock := i.rec.Build.Kind == software.Bedrock
	i.mu.Unlock()
	var held map[string]int64
	if p != nil {
		// Have the server write everything and then leave the files alone.
		resume := "save-on"
		if bedrock {
			resume = "save resume"
		}
		defer func() {
			select {
			case <-p.Done():
			default:
				p.Send(resume)
			}
		}()
		if bedrock {
			held, err = i.hold(ctx, p)
		} else {
			err = i.flush(ctx, p)
		}
		if err != nil {
			return err
		}
	}
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for name := range held {
		// A list that was read wrongly must not pass for a backup.
		if _, err := root.Stat(name); err != nil {
			return failure{"save_failed", err}
		}
	}
	total := folderSize(root)
	if total > i.m.free() {
		return errDiskFull
	}
	dir := i.backupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Leftovers of a backup that Falcon did not live to finish.
	if old, _ := filepath.Glob(filepath.Join(dir, ".partial-*")); old != nil {
		for _, f := range old {
			os.Remove(f)
		}
	}
	i.mu.Lock()
	b := Backup{At: time.Now().UnixMilli(), Raw: total, Auto: q.Auto, Build: i.rec.Build}
	i.mu.Unlock()
	b.ID = time.Now().UTC().Format("20060102-150405") + "-" + strings.ToLower(rand.Text()[:4])

	tmp := filepath.Join(dir, ".partial-"+b.ID)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	b.Skipped, err = archive.Create(f, root, ".", []string{"."}, archive.CreateOptions{
		Context: ctx,
		Skip: func(n string) bool {
			if held != nil && strings.HasPrefix(n, "worlds/") && strings.Contains(n, "/db/") {
				if _, ok := held[n]; !ok {
					return true // written after the world was held
				}
			}
			return isSessionLock(n) || isScratch(n)
		},
		Length: func(n string) int64 {
			if v, ok := held[n]; ok {
				return v
			}
			return -1
		},
		Tolerate: func(_ string, err error) bool { return isLocked(err) || errors.Is(err, fs.ErrPermission) },
		Progress: i.step("backup", total, &i.backup),
	})
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if p != nil {
		select {
		case <-p.Done():
			// It wrote to the world, or crashed, while we were copying.
			return failure{"server_stopped", errors.New("the server stopped during the backup")}
		default:
		}
	}
	j, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, b.ID+".json"), j, 0o600); err != nil {
		return err
	}
	if err := fetch.Rename(tmp, filepath.Join(dir, b.ID+".zip")); err != nil {
		os.Remove(filepath.Join(dir, b.ID+".json"))
		return err
	}
	if q.Auto && q.Keep > 0 {
		i.prune(q.Keep)
	}
	return nil
}

// flush has a running server save its world and stop saving by itself.
func (i *instance) flush(ctx context.Context, p *proc.Process) error {
	w := i.waitFor(worldSaved.MatchString)
	defer i.stopWaiting(w)
	for _, c := range []string{"save-off", "save-all flush"} {
		if err := p.Send(c); err != nil {
			// Only a server that has ended refuses input.
			return failure{"server_stopped", err}
		}
	}
	select {
	case <-w.seen:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-p.Done():
		return failure{"server_stopped", errors.New("the server stopped during the backup")}
	case <-time.After(i.m.StopTimeout):
		return failure{"save_failed", errors.New("the server did not confirm that it saved the world")}
	}
}

// prune removes the oldest automatic backups. Ones a person made stay.
func (i *instance) prune(keep int) {
	list, err := i.listBackups()
	if err != nil {
		return
	}
	for _, b := range list {
		if !b.Auto {
			continue
		}
		if keep--; keep < 0 {
			if err := i.removeBackup(b.ID); err != nil {
				slog.Warn("cannot remove an old backup", "server", i.rec.ID, "backup", b.ID, "err", err)
			}
		}
	}
}

// ---- restore ----

func (i *instance) aside(kind string) string {
	return filepath.Join(i.m.files, "."+kind+"-"+i.rec.ID)
}

func (i *instance) restore(id string) error {
	b, file, err := i.findBackup(id)
	if err != nil {
		return err
	}
	// What can be told at once is refused before anything happens.
	if b.Raw > i.m.free() {
		return errDiskFull
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return &httpx.Error{Status: http.StatusConflict, Code: "bad_archive", Detail: err.Error()}
	}
	z.Close()
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.idle() || i.deleted || i.m.closed.Load() {
		return busy(i.state)
	}
	if i.backup != nil {
		return errBackupRunning
	}
	if i.task != nil {
		return errAddonsBusy
	}
	was := i.state
	ctx, end := i.begin()
	i.progress = &Progress{Step: "restore", Total: b.Raw}
	i.set(Restoring)
	i.feed.line("sys", "restore")
	go func() {
		defer end()
		err := i.runRestore(ctx, b, file)
		i.mu.Lock()
		defer i.mu.Unlock()
		i.progress = nil
		if err != nil {
			slog.Warn("restore failed", "server", i.rec.ID, "err", err)
			i.reason, i.detail = "restore_failed", err.Error()
			i.feed.line("sys", "restore_failed")
			i.set(was)
			return
		}
		if b.Build != nil {
			i.rec.Build = b.Build
		}
		i.mustSave()
		i.feed.line("sys", "restored")
		i.set(Offline)
	}()
	return nil
}

// runRestore unpacks next to the server's folder and swaps the two at the
// end. Until then the current world is untouched.
func (i *instance) runRestore(ctx context.Context, b Backup, file string) error {
	i.reapOrphan()
	fresh, old := i.aside("restore"), i.aside("old")
	if err := errors.Join(os.RemoveAll(fresh), os.RemoveAll(old)); err != nil {
		return err
	}
	if b.Raw > i.m.free() {
		return errDiskFull
	}
	if err := os.Mkdir(fresh, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	err := func() error {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		root, err := os.OpenRoot(fresh)
		if err != nil {
			return err
		}
		defer root.Close()
		return archive.Extract(f, root, archive.ExtractOptions{Context: ctx, Limit: max(1, i.m.free()), Progress: i.step("restore", b.Raw, &i.progress)})
	}()
	if err != nil {
		return err
	}
	if err := fetch.Rename(i.dir, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := fetch.Rename(fresh, i.dir); err != nil {
		return errors.Join(err, fetch.Rename(old, i.dir))
	}
	if err := os.RemoveAll(old); err != nil {
		slog.Warn("cannot remove the replaced files yet", "folder", old, "err", err)
	}
	return nil
}

// finishRestore puts the old folder back if Falcon ended between the two
// halves of the swap.
func (m *Manager) finishRestore(i *instance) error {
	if _, err := os.Stat(i.dir); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, err := os.Stat(i.aside("old")); err != nil {
		return nil
	}
	slog.Warn("a restore was interrupted; putting the previous files back", "server", i.rec.ID)
	return os.Rename(i.aside("old"), i.dir)
}

// ---- HTTP ----

func listBackups(w http.ResponseWriter, _ *http.Request, i *instance) error {
	l, err := i.listBackups()
	if err != nil {
		return err
	}
	return httpx.OK(w, l)
}

func createBackup(w http.ResponseWriter, r *http.Request, i *instance) error {
	var q BackupRequest
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	done, err := i.startBackup(q)
	if err != nil {
		return err
	}
	if q.Wait {
		select {
		case err := <-done:
			if err != nil {
				return &httpx.Error{Status: http.StatusConflict, Code: codeOf(err, "backup_failed"), Detail: err.Error()}
			}
		case <-r.Context().Done():
		}
	}
	return httpx.NoContent(w)
}

func cancelBackup(w http.ResponseWriter, _ *http.Request, i *instance) error {
	i.endBackup()
	return httpx.NoContent(w)
}

func downloadBackup(w http.ResponseWriter, r *http.Request, i *instance) error {
	_, file, err := i.findBackup(r.PathValue("backup"))
	if err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return fileError(err)
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	http.ServeContent(w, r, "", s.ModTime(), f)
	return nil
}

func deleteBackup(w http.ResponseWriter, r *http.Request, i *instance) error {
	if err := i.removeBackup(r.PathValue("backup")); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func restoreBackup(w http.ResponseWriter, r *http.Request, i *instance) error {
	if err := i.restore(r.PathValue("backup")); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func usage(w http.ResponseWriter, _ *http.Request, i *instance) error {
	var u Usage
	if root, err := os.OpenRoot(i.dir); err == nil {
		u.Files = folderSize(root)
		root.Close()
	}
	l, err := i.listBackups()
	if err != nil {
		return err
	}
	for _, b := range l {
		u.Backups += b.Size
	}
	return httpx.OK(w, u)
}
