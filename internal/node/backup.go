package node

import (
	"archive/zip"
	"cmp"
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
	Skipped []string        `json:"skipped,omitempty"`  // files another program had locked
	LeftOut []string        `json:"left_out,omitempty"` // what the owner did not want in it
	Here    bool            `json:"here"`               // on this machine
	Stored  bool            `json:"stored"`             // in the storage elsewhere
	// For whoever finds it after the machine is gone.
	Server string `json:"server,omitempty"`
	Spec   *Spec  `json:"spec,omitempty"`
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
	for _, d := range found { // the .json of a backup comes before its .zip
		id, kind, _ := strings.Cut(d.Name(), ".")
		if !validBackup.MatchString(id) || kind != "zip" && kind != "json" {
			continue
		}
		var b Backup
		if j, err := os.ReadFile(filepath.Join(i.backupDir(), id+".json")); err == nil {
			json.Unmarshal(j, &b)
		}
		b.ID, b.Here = id, false
		if info, err := os.Stat(filepath.Join(i.backupDir(), id+".zip")); err == nil {
			b.Size, b.Here = info.Size(), true
			if b.At == 0 {
				b.At = info.ModTime().UnixMilli()
			}
		}
		if !b.Here && !b.Stored || len(out) > 0 && out[len(out)-1].ID == id {
			continue
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b Backup) int { return cmp.Or(strings.Compare(b.ID[:15], a.ID[:15]), cmp.Compare(b.At, a.At)) })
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

func (i *instance) removeBackup(ctx context.Context, id string, away *Storage) error {
	b, file, err := i.findBackup(id)
	if err != nil {
		return err
	}
	if b.Stored && away != nil {
		if err := away.remove(ctx, i.rec.ID, id); err != nil {
			return storageError(err)
		}
	}
	if err := os.Remove(file); err != nil && b.Here {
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
func (i *instance) startBackup(q BackupRequest, away *Storage) (<-chan error, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.backup != nil {
		return nil, errBackupRunning
	}
	if i.task != nil {
		return nil, errAddonsBusy
	}
	if i.state != Running && i.state != Offline && i.state != Crashed && i.state != Asleep || i.rec.Build == nil || i.deleted || i.m.closed.Load() {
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
		b, err := i.runBackup(ctx, q, p)
		if err == nil && away != nil {
			err = i.sendAway(ctx, b, away)
		}
		if q.Auto && q.Keep > 0 && ctx.Err() == nil && b.ID != "" {
			i.prune(ctx, q.Keep, away)
		}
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

func (i *instance) runBackup(ctx context.Context, q BackupRequest, p *proc.Process) (b Backup, err error) {
	i.mu.Lock()
	bedrock, proxy := i.rec.Build.Kind == software.Bedrock, i.rec.Build.Kind == software.Velocity
	spec := i.rec.Spec
	i.mu.Unlock()
	leftOut := skipper(spec.BackupSkip)
	if proxy {
		p = nil // it has no world to save
	}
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
			return b, err
		}
	}
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return b, err
	}
	defer root.Close()
	for name := range held {
		// A list that was read wrongly must not pass for a backup.
		if _, err := root.Stat(name); err != nil {
			return b, failure{"save_failed", err}
		}
	}
	total := folderSize(root, leftOut)
	if total > i.m.free() {
		return b, errDiskFull
	}
	dir := i.backupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return b, err
	}
	// Leftovers of a backup that Falcon did not live to finish.
	if old, _ := filepath.Glob(filepath.Join(dir, ".partial-*")); old != nil {
		for _, f := range old {
			os.Remove(f)
		}
	}
	i.mu.Lock()
	made := Backup{At: time.Now().UnixMilli(), Raw: total, Auto: q.Auto, Build: i.rec.Build, LeftOut: spec.BackupSkip, Server: spec.Name, Spec: &spec}
	i.mu.Unlock()
	made.ID = time.Now().UTC().Format("20060102-150405") + "-" + strings.ToLower(rand.Text()[:4])

	tmp := filepath.Join(dir, ".partial-"+made.ID)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return b, err
	}
	defer os.Remove(tmp)
	made.Skipped, err = archive.Create(f, root, ".", []string{"."}, archive.CreateOptions{
		Context: ctx,
		Skip: func(n string) bool {
			if held != nil && strings.HasPrefix(n, "worlds/") && strings.Contains(n, "/db/") {
				if _, ok := held[n]; !ok {
					return true // written after the world was held
				}
			}
			return isSessionLock(n) || isScratch(n) || leftOut(n)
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
	if info, serr := f.Stat(); serr == nil {
		made.Size = info.Size()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return b, err
	}
	if p != nil {
		select {
		case <-p.Done():
			// It wrote to the world, or crashed, while we were copying.
			return b, failure{"server_stopped", errors.New("the server stopped during the backup")}
		default:
		}
	}
	if err := i.describeBackup(made); err != nil {
		return b, err
	}
	if err := fetch.Rename(tmp, filepath.Join(dir, made.ID+".zip")); err != nil {
		os.Remove(filepath.Join(dir, made.ID+".json"))
		return b, err
	}
	return made, nil
}

// describeBackup writes down what is known about a backup, next to it.
func (i *instance) describeBackup(b Backup) error {
	j, err := json.Marshal(b)
	if err != nil {
		return err
	}
	file := filepath.Join(i.backupDir(), b.ID+".json")
	if err := os.WriteFile(file+".tmp", j, 0o600); err != nil {
		return err
	}
	return fetch.Rename(file+".tmp", file)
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
func (i *instance) prune(ctx context.Context, keep int, away *Storage) {
	list, err := i.listBackups()
	if err != nil {
		return
	}
	for _, b := range list {
		if !b.Auto {
			continue
		}
		if keep--; keep < 0 {
			if err := i.removeBackup(ctx, b.ID, away); err != nil {
				slog.Warn("cannot remove an old backup", "server", i.rec.ID, "backup", b.ID, "err", err)
			}
		}
	}
}

// ---- restore ----

func (i *instance) aside(kind string) string {
	return filepath.Join(i.m.files, "."+kind+"-"+i.rec.ID)
}

func (i *instance) restore(id string, away *Storage) error {
	b, file, err := i.findBackup(id)
	if err != nil {
		return err
	}
	// What can be told at once is refused before anything happens.
	if b.Raw > i.m.free() {
		return errDiskFull
	}
	if b.Here {
		z, err := zip.OpenReader(file)
		if err != nil {
			return &httpx.Error{Status: http.StatusConflict, Code: "bad_archive", Detail: err.Error()}
		}
		z.Close()
	} else if away == nil {
		return errNoStorage
	}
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
	if was == Asleep {
		was = Offline
	}
	ctx, end := i.begin()
	i.progress = &Progress{Step: "restore", Total: b.Raw}
	i.set(Restoring)
	i.feed.line("sys", "restore")
	go func() {
		defer end()
		err := func() error {
			if !b.Here {
				var err error
				if file, err = i.bringBack(ctx, b, away); err != nil {
					return err
				}
				defer os.Remove(file)
			}
			return i.runRestore(ctx, b, file)
		}()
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
	// Something may still be waiting from an earlier try.
	if err := i.takeBack(); err != nil {
		return err
	}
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
	defer func() {
		if !i.carries() {
			os.RemoveAll(fresh)
		}
	}()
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
	if len(b.LeftOut) > 0 {
		// The backup knows nothing of these, so what is there now stays. They
		// move before the swap: if one cannot, there is no restore.
		if err := i.setCarried(b.LeftOut); err != nil {
			return err
		}
		if err := carryOver(i.dir, fresh, skipper(b.LeftOut)); err != nil {
			return errors.Join(err, i.takeBack())
		}
	}
	if err := fetch.Rename(i.dir, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, i.takeBack())
	}
	if err := fetch.Rename(fresh, i.dir); err != nil {
		if back := fetch.Rename(old, i.dir); back != nil {
			return errors.Join(err, back) // the next start of Falcon tries again
		}
		return errors.Join(err, i.takeBack())
	}
	if err := i.setCarried(nil); err != nil {
		// Harmless: there is nothing left to take back from.
		slog.Warn("cannot note that a restore is done", "server", i.rec.ID, "err", err)
	}
	if err := os.RemoveAll(old); err != nil {
		slog.Warn("cannot remove the replaced files yet", "folder", old, "err", err)
	}
	return nil
}

// setCarried writes down what a restore takes out of the server's folder,
// before it does so.
func (i *instance) setCarried(list []string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	was := i.rec.Carried
	i.rec.Carried = list
	err := i.save()
	if err != nil && list != nil {
		i.rec.Carried = was
	}
	return err
}

func (i *instance) carries() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.rec.Carried) > 0
}

// takeBack returns what a restore that did not happen had taken along.
func (i *instance) takeBack() error {
	i.mu.Lock()
	list := i.rec.Carried
	i.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	if err := carryOver(i.aside("restore"), i.dir, skipper(list)); err != nil {
		return err
	}
	return i.setCarried(nil)
}

// finishRestore undoes a restore that Falcon did not live to finish.
func (m *Manager) finishRestore(i *instance) error {
	if _, err := os.Stat(i.dir); errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Stat(i.aside("old")); err != nil {
			return nil
		}
		slog.Warn("a restore was interrupted; putting the previous files back", "server", i.rec.ID)
		if err := os.Rename(i.aside("old"), i.dir); err != nil {
			return err
		}
	}
	if err := i.takeBack(); err != nil {
		slog.Error("cannot put back all files after a restore", "server", i.rec.ID, "folder", i.aside("restore"), "err", err)
	}
	return nil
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
	away, err := storageOf(r)
	if err != nil {
		return err
	}
	done, err := i.startBackup(q, away)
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
	b, file, err := i.findBackup(r.PathValue("backup"))
	if err != nil {
		return err
	}
	if !b.Here {
		away, err := storageOf(r)
		if err != nil {
			return err
		}
		return away.stream(w, r, i.rec.ID, b.ID)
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
	away, err := storageOf(r)
	if err != nil {
		return err
	}
	if err := i.removeBackup(r.Context(), r.PathValue("backup"), away); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func restoreBackup(w http.ResponseWriter, r *http.Request, i *instance) error {
	away, err := storageOf(r)
	if err != nil {
		return err
	}
	if err := i.restore(r.PathValue("backup"), away); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func usage(w http.ResponseWriter, _ *http.Request, i *instance) error {
	var u Usage
	if root, err := os.OpenRoot(i.dir); err == nil {
		u.Files = folderSize(root, nil)
		root.Close()
	}
	l, err := i.listBackups()
	if err != nil {
		return err
	}
	for _, b := range l {
		if b.Here {
			u.Backups += b.Size
		}
	}
	return httpx.OK(w, u)
}
