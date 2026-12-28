package node

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"time"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
)

// Copying a server and moving it to another machine are the same work: one
// node sends everything as a stream, the panel passes it on, and another node
// (or the same one) unpacks it while it arrives.

// manifest comes last in the stream. Without it, something is missing.
type manifest struct {
	Build *software.Build `json:"build"`
	Pack  *PackLabel      `json:"pack,omitempty"`
}

const manifestFile = "server.json"

// exportServer sends a server that is off. With backups=1, for a move, its
// backups come along.
func exportServer(w http.ResponseWriter, r *http.Request, i *instance) error {
	move := r.URL.Query().Get("backups") == "1"
	end, err := i.beginTask(true)
	if err != nil {
		return err
	}
	defer end()
	i.mu.Lock()
	m := manifest{i.rec.Build, i.rec.Pack}
	if i.state == Asleep { // nobody may wake it now
		i.closeGate()
		i.set(Offline)
		defer func() {
			i.mu.Lock()
			defer i.mu.Unlock()
			if i.state == Offline && !i.deleted && i.openGate() {
				i.set(Asleep)
			}
		}()
	}
	i.mu.Unlock()
	if m.Build == nil {
		return busy(InstallFailed)
	}
	i.reapOrphan()
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return fileError(err)
	}
	defer root.Close()
	scratch := func(n string) bool { return isScratch(n) || isSessionLock(n) }
	parts := []archive.Part{{Root: root, As: "files", Skip: scratch}}
	total, step := folderSize(root, scratch), "copy"
	if move {
		step = "move"
		if b, err := os.OpenRoot(i.backupDir()); err == nil {
			defer b.Close()
			parts = append(parts, archive.Part{Root: b, As: "backups"})
			total += folderSize(b, nil)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	last, err := json.Marshal(m)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/x-tar")
	if err := archive.Stream(r.Context(), w, parts, map[string][]byte{manifestFile: last}, i.step(step, total, &i.task)); err != nil {
		panic(http.ErrAbortHandler) // cutting it off is the only way to say so
	}
	return nil
}

// parcel is a stream that has arrived for a server.
type parcel struct {
	io.Reader
	zip   bool // a backup, not the stream of another node
	total int64
	done  chan error
}

const parcelWait = 5 * time.Minute

// expect makes room for a server whose files come in the next request.
func (m *Manager) expect(id string, s Spec, b software.Build) error {
	if !validID.MatchString(id) {
		return httpx.Bad("bad_id")
	}
	if err := checkSpec(s); err != nil {
		return err
	}
	if b.Kind == software.Bedrock && !runsBedrock() {
		return errNoBedrock
	}
	if i, err := m.get(id); err == nil {
		// Only what a move left behind when it failed may be replaced.
		i.mu.Lock()
		left := i.rec.Incoming
		i.mu.Unlock()
		if left {
			if err := m.Delete(id); err != nil {
				return err
			}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed.Load() || m.list[id] != nil {
		return httpx.Err(http.StatusConflict, "already_exists")
	}
	if m.portTaken(s.Port, "") || !portFree(b.Kind, s.Port) {
		return httpx.Err(http.StatusConflict, "port_in_use")
	}
	i := m.newInstance(id)
	i.rec.Spec, i.rec.Incoming, i.kind = s, true, b.Kind
	if err := i.save(); err != nil {
		return err
	}
	m.list[id] = i
	i.mu.Lock()
	defer i.mu.Unlock()
	ctx, end := i.begin()
	parcels := make(chan *parcel)
	i.parcels = parcels
	i.progress = &Progress{Step: "copy"}
	i.set(Installing)
	i.feed.line("sys", "copying")
	go func() {
		defer end()
		var p *parcel
		var err error
		select {
		case p = <-parcels:
			err = i.unpackParcel(ctx, p, &b)
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(parcelWait):
			err = errors.New("no files arrived")
		}
		i.mu.Lock()
		i.progress, i.parcels = nil, nil
		if err != nil {
			i.reason, i.detail = "copy_failed", err.Error()
			i.feed.line("sys", "copy_failed")
			i.set(InstallFailed)
		} else {
			i.rec.Build, i.kind = &b, b.Kind
			i.mustSave()
			i.findIcon()
			i.feed.line("sys", "copied")
			i.set(Offline)
		}
		i.mu.Unlock()
		if p != nil {
			p.done <- err
		}
	}()
	return nil
}

func importServer(w http.ResponseWriter, r *http.Request, i *instance) error {
	i.mu.Lock()
	to, state := i.parcels, i.state
	i.mu.Unlock()
	if to == nil {
		return busy(state)
	}
	p := &parcel{r.Body, r.Header.Get("Content-Type") == "application/zip", r.ContentLength, make(chan error, 1)}
	select {
	case to <- p:
	case <-r.Context().Done():
		return r.Context().Err()
	}
	if err := <-p.done; err != nil {
		return &httpx.Error{Status: http.StatusConflict, Code: codeOf(err, "copy_failed"), Detail: err.Error()}
	}
	return httpx.NoContent(w)
}

// unpackParcel works next to the server's folder and puts everything in place
// at the end.
func (i *instance) unpackParcel(ctx context.Context, p *parcel, b *software.Build) error {
	stage := i.aside("incoming")
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	if err := os.Mkdir(stage, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	files := filepath.Join(stage, "files")
	if err := os.Mkdir(files, 0o755); err != nil {
		return err
	}
	if p.zip {
		if err := i.unpackZip(ctx, p, stage, files); err != nil {
			return err
		}
	} else {
		root, err := os.OpenRoot(stage)
		if err != nil {
			return err
		}
		err = archive.ExtractStream(p, root, archive.ExtractOptions{Context: ctx, Limit: max(1, i.m.free()), Progress: i.step("copy", 0, &i.progress)})
		root.Close()
		if err != nil {
			return err
		}
		last, err := os.ReadFile(filepath.Join(stage, manifestFile))
		if err != nil {
			return errors.New("the files did not arrive completely")
		}
		var m manifest
		if err := json.Unmarshal(last, &m); err != nil || m.Build == nil {
			return errors.New("the files came without a description")
		}
		*b = *m.Build
		i.mu.Lock()
		i.rec.Pack = m.Pack
		i.mu.Unlock()
	}
	if err := i.settle(ctx, files, b); err != nil {
		return err
	}
	if err := fetch.Rename(files, i.dir); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(stage, "backups")); err == nil {
		if err := os.MkdirAll(i.m.backups, 0o700); err != nil {
			return err
		}
		return fetch.Rename(filepath.Join(stage, "backups"), i.backupDir())
	}
	return nil
}

func (i *instance) unpackZip(ctx context.Context, p *parcel, stage, files string) error {
	f, err := os.Create(filepath.Join(stage, "backup.zip"))
	if err != nil {
		return err
	}
	defer f.Close()
	if p.total > i.m.free() {
		return errDiskFull
	}
	if _, err := io.Copy(f, tellReader{p, i.step("copy", p.total, &i.progress)}); err != nil {
		return err
	}
	root, err := os.OpenRoot(files)
	if err != nil {
		return err
	}
	defer root.Close()
	return archive.Extract(f, root, archive.ExtractOptions{Context: ctx, Limit: max(1, i.m.free())})
}

// settle makes files that may come from another system fit this one.
func (i *instance) settle(ctx context.Context, files string, b *software.Build) error {
	if b.Kind == software.Bedrock {
		if _, err := os.Stat(filepath.Join(files, bedrockProgram())); err == nil {
			return nil
		}
		// The program for the other system is of no use here.
		tmp := &instance{m: i.m, dir: files, rec: i.rec}
		return tmp.installBedrock(ctx, b, nil)
	}
	if b.ArgsFile != "" {
		name := "unix_args.txt"
		if runtime.GOOS == "windows" {
			name = "win_args.txt"
		}
		b.ArgsFile = path.Join(path.Dir(b.ArgsFile), name)
		if _, err := os.Stat(filepath.Join(files, filepath.FromSlash(b.ArgsFile))); err != nil {
			return err
		}
	}
	_, err := i.m.Java.Ensure(ctx, b.JavaMajor, nil)
	return err
}

// arrive says that the panel knows the server is here now.
func arrive(w http.ResponseWriter, _ *http.Request, i *instance) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.rec.Build == nil {
		return busy(i.state)
	}
	i.rec.Incoming = false
	if err := i.save(); err != nil {
		i.rec.Incoming = true
		return err
	}
	return httpx.NoContent(w)
}
