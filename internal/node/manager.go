// Package node runs Minecraft servers on one machine. The panel drives it
// over HTTP through the tunnel; it keeps servers running without the panel.
package node

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
)

type Java interface {
	Ensure(ctx context.Context, major int, p fetch.Progress) (string, error)
}

type Manager struct {
	Java         Java
	HTTP         *http.Client
	StopTimeout  time.Duration
	RestartDelay time.Duration
	SampleEvery  time.Duration
	PingEvery    time.Duration
	TickEvery    time.Duration // how often a server that somebody looks at is asked for its TPS
	SizeEvery    time.Duration // how often a limit on the disk is checked
	SleepUnit    time.Duration // a minute, except in tests

	files, records, backups, packs, uploads string

	closed atomic.Bool

	// mu may be held while taking an instance's lock, never the other way round.
	mu   sync.Mutex
	list map[string]*instance
}

func New(dir string, java Java, c *http.Client) (*Manager, error) {
	// Servers run in their own folder, where a relative path means nothing.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	m := &Manager{
		Java: java, HTTP: c,
		StopTimeout: 2 * time.Minute, RestartDelay: 5 * time.Second,
		SampleEvery: 3 * time.Second, PingEvery: 10 * time.Second, SizeEvery: time.Minute, TickEvery: 10 * time.Second, SleepUnit: time.Minute,
		files: filepath.Join(dir, "servers"), records: filepath.Join(dir, "node"), backups: filepath.Join(dir, "backups"), packs: filepath.Join(dir, "packs"), uploads: filepath.Join(dir, "uploads"),
		list: map[string]*instance{},
	}
	if err := os.MkdirAll(m.files, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(m.records, 0o700); err != nil {
		return nil, err
	}
	found, err := filepath.Glob(filepath.Join(m.records, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, path := range found {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		i := m.newInstance("")
		if err := json.Unmarshal(b, &i.rec); err != nil || !validID.MatchString(i.rec.ID) || filepath.Base(path) != i.rec.ID+".json" {
			slog.Error("skipping an unreadable server record", "file", path, "err", err)
			continue
		}
		i.dir = filepath.Join(m.files, i.rec.ID)
		if err := m.finishRestore(i); err != nil {
			return nil, err
		}
		if i.rec.Build != nil {
			i.kind = i.rec.Build.Kind
		}
		if i.rec.Incoming {
			i.state, i.reason = InstallFailed, "copy_failed"
		} else if i.rec.Build == nil {
			i.state, i.reason = InstallFailed, "interrupted"
		}
		i.findIcon()
		m.list[i.rec.ID] = i
	}
	return m, nil
}

var validID = regexp.MustCompile(`^[a-z0-9]{8}$`)

func (m *Manager) newInstance(id string) *instance {
	return &instance{m: m, state: Offline, dir: filepath.Join(m.files, id), rec: record{ID: id}}
}

func (m *Manager) recordPath(id string) string { return filepath.Join(m.records, id+".json") }

func (m *Manager) all() []*instance {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*instance, 0, len(m.list))
	for _, i := range m.list {
		out = append(out, i)
	}
	return out
}

func (m *Manager) get(id string) (*instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.list[id]; i != nil {
		return i, nil
	}
	return nil, httpx.Err(http.StatusNotFound, "not_found")
}

// Resume starts the servers that were running when Falcon last stopped.
func (m *Manager) Resume() {
	// Before anything can start a restore of its own.
	m.cleanTrash()
	for _, i := range m.all() {
		i.mu.Lock()
		on := i.rec.Wanted && i.rec.Spec.AutoStart && i.rec.Build != nil
		i.mu.Unlock()
		if on {
			i.start()
		} else {
			go i.reapOrphan()
		}
	}
}

// Shutdown stops every server cleanly but remembers which ones were on.
func (m *Manager) Shutdown(ctx context.Context) {
	m.closed.Store(true)
	var wg sync.WaitGroup
	for _, i := range m.all() {
		wg.Go(func() {
			i.endBackup()
			if i.stop(false, true) != nil {
				i.mu.Lock()
				if i.state == Installing || i.state == Restoring {
					i.cancel()
				}
				i.mu.Unlock()
			}
			if i.wait(ctx) != nil {
				i.mu.Lock()
				if i.proc != nil {
					i.proc.Kill()
				}
				i.mu.Unlock()
				i.wait(context.Background())
			}
			i.mu.Lock()
			i.feed.closeAll()
			i.mu.Unlock()
		})
	}
	wg.Wait()
}

const (
	minPort = 1024
	maxPort = 65535
)

func checkSpec(s Spec) error {
	switch {
	case s.Name == "" || len(s.Name) > 200:
		return httpx.Bad("bad_name")
	case s.MemoryMB < 512 || s.MemoryMB > 1<<20:
		return httpx.Bad("bad_memory")
	case s.Port < minPort || s.Port > maxPort:
		return httpx.Bad("bad_port")
	case s.CPULimit != 0 && (s.CPULimit < 10 || s.CPULimit > 100*1024):
		return httpx.Bad("bad_cpu_limit")
	case s.MemLimitMB != 0 && (s.MemLimitMB < 512 || s.MemLimitMB > 1<<20):
		return httpx.Bad("bad_mem_limit")
	case s.DiskMB != 0 && s.DiskMB < 512:
		return httpx.Bad("bad_disk_limit")
	case s.SleepMinutes < 0 || s.SleepMinutes > 24*60:
		return httpx.Bad("bad_request")
	}
	_, err := CleanSkips(s.BackupSkip)
	return err
}

// portTaken reports whether another server here is set to use the port. The
// caller holds the manager's lock.
func (m *Manager) portTaken(port int, except string) bool {
	for id, i := range m.list {
		i.mu.Lock()
		p := i.rec.Spec.Port
		i.mu.Unlock()
		if id != except && p == port {
			return true
		}
	}
	return false
}

func (m *Manager) SuggestPort(kind string, from int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for p := max(from, minPort); p <= maxPort && p < from+1000; p++ {
		if !m.portTaken(p, "") && portFree(kind, p) {
			return p, nil
		}
	}
	return 0, httpx.Err(http.StatusConflict, "no_free_port")
}

func (m *Manager) Create(id string, s Spec, b software.Build, pack *PackInstall, start bool) error {
	return m.create(id, s, b, pack, nil, start)
}

// Import is Create with the files of an archive that was uploaded before.
func (m *Manager) Import(id string, s Spec, b software.Build, from string, start bool) error {
	u, err := m.findUpload(from)
	if err != nil {
		return err
	}
	return m.create(id, s, b, nil, &u, start)
}

func (m *Manager) create(id string, s Spec, b software.Build, pack *PackInstall, from *upload, start bool) error {
	if !validID.MatchString(id) {
		return httpx.Bad("bad_id")
	}
	if err := checkSpec(s); err != nil {
		return err
	}
	m.mu.Lock()
	if m.closed.Load() || m.list[id] != nil {
		m.mu.Unlock()
		return httpx.Err(http.StatusConflict, "already_exists")
	}
	if m.portTaken(s.Port, "") || !portFree(b.Kind, s.Port) {
		m.mu.Unlock()
		return httpx.Err(http.StatusConflict, "port_in_use")
	}
	i := m.newInstance(id)
	i.rec.Spec, i.rec.Incoming, i.kind = s, from != nil, b.Kind
	if err := i.save(); err != nil {
		m.mu.Unlock()
		return err
	}
	m.list[id] = i
	m.mu.Unlock()
	return i.installFrom(b, pack, from, start)
}

func (m *Manager) Update(id string, s Spec) error {
	if err := checkSpec(s); err != nil {
		return err
	}
	i, err := m.get(id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	i.mu.Lock()
	kind := i.kind
	i.mu.Unlock()
	if m.portTaken(s.Port, id) {
		return httpx.Err(http.StatusConflict, "port_in_use")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if s.Port != i.rec.Spec.Port && s.Port != i.active.Port && !portFree(kind, s.Port) {
		return httpx.Err(http.StatusConflict, "port_in_use")
	}
	old := i.rec.Spec
	i.rec.Spec = s
	if err := i.save(); err != nil {
		i.rec.Spec = old
		return err
	}
	if i.state == Asleep && s.Port != old.Port {
		i.closeGate()
		if !i.openGate() {
			i.state = Offline
		}
	}
	i.publish()
	return nil
}

// Delete removes a stopped server and all its files.
func (m *Manager) Delete(id string) error {
	i, err := m.get(id)
	if err != nil {
		return err
	}
	i.mu.Lock()
	if i.backup != nil {
		defer i.mu.Unlock()
		return errBackupRunning
	}
	if i.task != nil {
		defer i.mu.Unlock()
		return errAddonsBusy
	}
	if i.state == Installing {
		i.cancel()
	} else if !i.idle() {
		defer i.mu.Unlock()
		return busy(i.state)
	}
	i.deleted = true
	i.closeGate()
	i.mu.Unlock()
	i.wait(context.Background())
	i.reapOrphan()

	// Move the folder aside first: if a file is still in use, nothing is lost.
	trash := filepath.Join(m.files, ".deleted-"+id)
	if err := fetch.Rename(i.dir, trash); err != nil && !os.IsNotExist(err) {
		i.mu.Lock()
		i.deleted = false
		i.mu.Unlock()
		return &httpx.Error{Status: http.StatusConflict, Code: "files_in_use", Detail: err.Error()}
	}
	if err := os.Remove(m.recordPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	m.mu.Lock()
	delete(m.list, id)
	m.mu.Unlock()
	i.mu.Lock()
	i.feed.closeAll()
	i.mu.Unlock()
	if err := errors.Join(os.RemoveAll(trash), os.RemoveAll(filepath.Join(m.backups, id))); err != nil {
		return fmt.Errorf("remove server files: %w", err)
	}
	return nil
}

// cleanTrash finishes deletions and restores that were interrupted. It runs
// after finishRestore, so an ".old-" folder is no longer needed by then.
func (m *Manager) cleanTrash() {
	os.RemoveAll(m.packs) // only needed between choosing and installing
	os.RemoveAll(m.uploads)
	e, _ := os.ReadDir(m.files)
	for _, d := range e {
		if id, ok := strings.CutPrefix(d.Name(), ".restore-"); ok {
			if i, err := m.get(id); err == nil && i.carries() {
				continue // it holds the only copy of something
			}
		}
		if strings.HasPrefix(d.Name(), ".deleted-") || strings.HasPrefix(d.Name(), ".restore-") || strings.HasPrefix(d.Name(), ".old-") || strings.HasPrefix(d.Name(), ".incoming-") {
			os.RemoveAll(filepath.Join(m.files, d.Name()))
		}
	}
}
