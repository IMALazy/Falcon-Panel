package node

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

type State string

const (
	Installing    State = "installing"
	InstallFailed State = "install_failed"
	Offline       State = "offline"
	Starting      State = "starting"
	Running       State = "running"
	Stopping      State = "stopping"
	Crashed       State = "crashed"
	Restoring     State = "restoring"
)

// Spec is what the panel may change about a server.
type Spec struct {
	Name        string `json:"name"`
	MemoryMB    int    `json:"memory_mb"`
	Port        int    `json:"port"`
	AutoStart   bool   `json:"auto_start"`
	AutoRestart bool   `json:"auto_restart"`
}

// record is what the node remembers about a server between runs.
type record struct {
	ID       string          `json:"id"`
	Spec     Spec            `json:"spec"`
	Build    *software.Build `json:"build,omitempty"` // nil until installed
	Pack     *PackLabel      `json:"pack,omitempty"`
	Wanted   bool            `json:"wanted"` // was running; start again on boot
	PID      int             `json:"pid,omitempty"`
	PIDStart int64           `json:"pid_start,omitempty"`
}

type Progress struct {
	Step  string `json:"step"` // java, server, loader, pack, addons, save, backup or restore
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

type Status struct {
	ID        string     `json:"id"`
	State     State      `json:"state"`
	Kind      string     `json:"kind,omitempty"`
	Version   string     `json:"version,omitempty"`
	Java      int        `json:"java,omitempty"`
	Pack      *PackLabel `json:"pack,omitempty"`
	Installed bool       `json:"installed"`
	Reason    string     `json:"reason,omitempty"` // code: why it crashed or failed
	Detail    string     `json:"detail,omitempty"`
	Progress  *Progress  `json:"progress,omitempty"`
	// A backup runs next to the server's own state.
	Backup      *Progress `json:"backup,omitempty"`
	BackupError string    `json:"backup_error,omitempty"` // code of the last one, if it failed
	Task        *Progress `json:"task,omitempty"`         // mods or plugins being changed
	StartedAt   int64     `json:"started_at,omitempty"`
	Players     *Players  `json:"players,omitempty"`
	CPU         float64   `json:"cpu"`
	Memory      uint64    `json:"mem"`
	// Settings were changed and take effect at the next start.
	RestartNeeded bool `json:"restart_needed"`
	// Crash is the last one since the machine started, also when the server is
	// up again.
	Crash *Crash `json:"crash,omitempty"`
}

type Crash struct {
	At     int64  `json:"at"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
	// Again says that Falcon starts the server again by itself.
	Again bool `json:"again"`
}

type instance struct {
	m   *Manager
	dir string

	mu       sync.Mutex
	rec      record
	kind     string // also while it is being installed
	state    State
	reason   string
	detail   string
	progress *Progress
	started  time.Time
	players  *Players
	last     Sample
	crash    *Crash
	active   Spec // settings the running process was started with
	feed     feed
	proc     *proc.Process
	loaded   chan struct{}      // closed when that process is ready for commands
	cancel   context.CancelFunc // ends the current install or run
	done     chan struct{}      // closed when that install or run has ended
	stopping bool
	again    bool // start again after stopping
	deleted  bool

	backup       *Progress // set while a backup is being made
	backupError  string
	cancelBackup context.CancelFunc
	backupDone   chan struct{}
	waiting      []*waiter
	task         *Progress // set while mods or plugins are changed
	taskShown    time.Time
	newAddons    bool // some were added since the server started

	hashMu sync.Mutex
	hashes map[string]described

	help help

	reap sync.Once
}

// waiter is told when the server prints a matching line.
type waiter struct {
	hit  func(line string) bool // true when it has seen enough
	seen chan struct{}
}

func (i *instance) waitFor(hit func(string) bool) *waiter {
	w := &waiter{hit, make(chan struct{})}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.waiting = append(i.waiting, w)
	return w
}

func (i *instance) stopWaiting(w *waiter) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.waiting = slices.DeleteFunc(i.waiting, func(x *waiter) bool { return x == w })
}

func (i *instance) status() Status {
	s := Status{
		ID: i.rec.ID, State: i.state, Installed: i.rec.Build != nil,
		Pack: i.rec.Pack, Backup: i.backup, BackupError: i.backupError, Task: i.task,
		Progress: i.progress, Players: i.players, CPU: i.last.CPU, Memory: i.last.Memory,
		Crash:         i.crash,
		RestartNeeded: i.proc != nil && (i.newAddons || i.active.Port != i.rec.Spec.Port || i.active.MemoryMB != i.rec.Spec.MemoryMB),
	}
	if i.idle() {
		s.Reason, s.Detail = i.reason, i.detail
	}
	if b := i.rec.Build; b != nil {
		s.Kind, s.Version, s.Java = b.Kind, b.Version, b.JavaMajor
	}
	if !i.started.IsZero() {
		s.StartedAt = i.started.UnixMilli()
	}
	return s
}

func (i *instance) publish() {
	s := i.status()
	i.feed.send(Event{Status: &s})
}

// set changes the state; the caller holds the lock.
func (i *instance) set(s State) {
	i.state = s
	i.publish()
}

func (i *instance) save() error {
	b, err := json.MarshalIndent(i.rec, "", "  ")
	if err != nil {
		return err
	}
	path := i.m.recordPath(i.rec.ID)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return fetch.Rename(path+".tmp", path)
}

func (i *instance) mustSave() {
	if err := i.save(); err != nil {
		slog.Error("cannot save server state", "server", i.rec.ID, "err", err)
	}
}

func busy(s State) *httpx.Error {
	return &httpx.Error{Status: 409, Code: "wrong_state", Detail: string(s)}
}

var errBackupRunning = httpx.Err(409, "backup_running")

func (i *instance) idle() bool {
	return i.state == Offline || i.state == Crashed || i.state == InstallFailed
}

// begin marks the start of a background job; the caller holds the lock.
func (i *instance) begin() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	i.cancel, i.done = cancel, done
	i.reason, i.detail, i.stopping, i.again = "", "", false, false
	return ctx, func() { cancel(); close(done) }
}

// ---- install ----

func (i *instance) install(b software.Build, pack *PackInstall, start bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.idle() || i.deleted {
		return busy(i.state)
	}
	if i.backup != nil {
		return errBackupRunning
	}
	if i.task != nil {
		return errAddonsBusy
	}
	if b.Kind == software.Bedrock && !runsBedrock() {
		return errNoBedrock
	}
	ctx, end := i.begin()
	i.progress = &Progress{Step: "java"}
	i.set(Installing)
	i.feed.line("sys", "installing")
	go func() {
		defer end()
		err := i.runInstall(ctx, &b)
		if err == nil && pack != nil {
			err = i.runPack(ctx, pack)
		}
		i.mu.Lock()
		defer i.mu.Unlock()
		i.progress = nil
		if err != nil {
			slog.Warn("install failed", "server", i.rec.ID, "err", err)
			i.reason, i.detail = "install_failed", err.Error()
			i.feed.line("sys", "install_failed")
			if i.rec.Build != nil {
				i.set(Offline) // the previous version still works
			} else {
				i.set(InstallFailed)
			}
			return
		}
		i.rec.Build, i.kind = &b, b.Kind
		if pack != nil {
			i.rec.Pack = &pack.PackLabel
		}
		i.mustSave()
		i.feed.line("sys", "installed")
		i.set(Offline)
		if start {
			go i.start()
		}
	}()
	return nil
}

func (i *instance) runInstall(ctx context.Context, b *software.Build) error {
	step := func(name string) fetch.Progress {
		var last time.Time
		return func(done, total int64) {
			if time.Since(last) < 250*time.Millisecond && done != total {
				return
			}
			last = time.Now()
			i.mu.Lock()
			defer i.mu.Unlock()
			i.progress = &Progress{name, done, total}
			i.publish()
		}
	}
	if b.Kind == software.Bedrock {
		if err := os.MkdirAll(i.dir, 0o755); err != nil {
			return err
		}
		return i.installBedrock(ctx, b, step("server"))
	}
	java, err := i.m.Java.Ensure(ctx, b.JavaMajor, step("java"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}
	if b.Installer != nil {
		if err := i.runInstaller(ctx, java, b, step("server")); err != nil {
			return err
		}
	}
	// The program itself goes last: until then the old one keeps working.
	files := slices.Clone(b.Files)
	slices.SortStableFunc(files, func(x, y software.File) int {
		if x.Path == b.Jar {
			return 1
		}
		if y.Path == b.Jar {
			return -1
		}
		return 0
	})
	for _, f := range files {
		if !filepath.IsLocal(f.Path) || strings.ContainsAny(f.Path, `/\`) {
			return fmt.Errorf("unexpected file name %q", f.Path)
		}
		if err := fetch.File(ctx, i.m.HTTP, f.Artifact, filepath.Join(i.dir, f.Path), step("server")); err != nil {
			return err
		}
	}
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// The panel only sends an install once the user has accepted the EULA.
	if err := root.WriteFile("eula.txt", []byte("eula=true\n"), 0o644); err != nil {
		return err
	}
	if _, err := root.Stat(propsFile); err != nil {
		i.mu.Lock()
		name := i.rec.Spec.Name
		i.mu.Unlock()
		return setProps(root, map[string]string{"motd": name})
	}
	return nil
}

// ---- power ----

func (i *instance) start() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state != Offline && i.state != Crashed || i.rec.Build == nil || i.deleted || i.m.closed.Load() {
		return busy(i.state)
	}
	if i.backup != nil {
		return errBackupRunning
	}
	if i.task != nil {
		return errAddonsBusy
	}
	ctx, end := i.begin()
	i.rec.Wanted = true
	i.mustSave()
	i.set(Starting)
	go func() {
		defer end()
		i.supervise(ctx)
	}()
	return nil
}

// stop asks the server to save and exit. If it is still there after the
// timeout, it is killed.
func (i *instance) stop(again, keepWanted bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state != Starting && i.state != Running {
		if again && !i.stopping {
			go i.start()
			return nil
		}
		return busy(i.state)
	}
	if i.backup != nil {
		// Stopping writes the world while it is being copied.
		return errBackupRunning
	}
	i.stopping, i.again = true, again
	if !again && !keepWanted {
		i.rec.Wanted = false
		i.mustSave()
	}
	i.feed.line("sys", "stopping")
	i.set(Stopping)
	p, loaded := i.proc, i.loaded
	if p == nil {
		i.cancel()
		return nil
	}
	go func() {
		// Paper loses a stop that arrives while the world is still loading.
		select {
		case <-loaded:
			go p.Send("stop")
			select {
			case <-p.Done():
				return
			case <-time.After(i.m.StopTimeout):
			}
		case <-p.Done():
			return
		case <-time.After(i.m.StopTimeout):
		}
		i.mu.Lock()
		i.feed.line("sys", "stop_timeout")
		i.mu.Unlock()
		p.Kill()
	}()
	return nil
}

func (i *instance) kill() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state != Starting && i.state != Running && i.state != Stopping {
		return busy(i.state)
	}
	i.stopping, i.again, i.rec.Wanted = true, false, false
	i.mustSave()
	i.feed.line("sys", "killed")
	i.cancel()
	if i.proc != nil {
		i.proc.Kill()
	}
	return nil
}

func (i *instance) command(text string) error {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 1000 || strings.ContainsAny(text, "\r\n\x00") {
		return httpx.Bad("bad_command")
	}
	i.mu.Lock()
	p := i.proc
	if p == nil || i.state != Running {
		defer i.mu.Unlock()
		return busy(i.state)
	}
	i.feed.line("cmd", text)
	i.mu.Unlock()
	return p.Send(text)
}

const (
	maxCrashes  = 3
	crashWindow = 10 * time.Minute
)

// supervise runs the server until it is meant to be off.
func (i *instance) supervise(ctx context.Context) {
	var crashes []time.Time
	for {
		ranFully, err := i.runOnce(ctx)

		i.mu.Lock()
		i.proc, i.players, i.last, i.started = nil, nil, Sample{}, time.Time{}
		i.rec.PID, i.rec.PIDStart = 0, 0
		if i.stopping {
			if !i.again || i.m.closed.Load() {
				i.reason, i.detail = "", ""
				i.mustSave()
				i.feed.line("sys", "stopped")
				i.set(Offline)
				i.mu.Unlock()
				return
			}
			i.stopping, i.again = false, false
			i.reason, i.detail = "", ""
			// Stopping during the pause after a crash cancelled the old context.
			ctx, i.cancel = context.WithCancel(context.Background())
			defer i.cancel()
			i.set(Starting)
			i.mu.Unlock()
			continue
		}
		if err == nil {
			// Someone typed /stop in the game or the console.
			i.reason, i.detail, i.rec.Wanted = "", "", false
			i.mustSave()
			i.feed.line("sys", "stopped")
			i.set(Offline)
			i.mu.Unlock()
			return
		}
		if i.reason == "" {
			i.reason = "crashed"
		}
		i.detail = err.Error()
		i.feed.line("sys", "crashed")

		now := time.Now()
		crashes = slices.DeleteFunc(append(crashes, now), func(t time.Time) bool { return now.Sub(t) > crashWindow })
		// A server that never came up has a problem a retry will not fix.
		again := i.rec.Spec.AutoRestart && ranFully && len(crashes) <= maxCrashes
		i.crash = &Crash{now.UnixMilli(), i.reason, i.detail, again}
		if !again {
			if len(crashes) > maxCrashes {
				i.feed.line("sys", "gave_up")
			}
			i.rec.Wanted = false
			i.mustSave()
			i.set(Crashed)
			i.mu.Unlock()
			return
		}
		i.mustSave()
		i.feed.line("sys", "restarting")
		i.set(Starting)
		i.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(i.m.RestartDelay):
		}
	}
}

var ready = regexp.MustCompile(`\]: Done \([^)]*\)!|INFO\] Server started\.`)

// hints match known failures to a reason the panel can explain.
var hints = []struct{ text, code string }{
	{"FAILED TO BIND TO PORT", "port_in_use"},
	{"Address already in use", "port_in_use"},
	{"may be in use by another process", "port_in_use"},
	{"java.lang.OutOfMemoryError", "out_of_memory"},
	{"Could not reserve enough space", "out_of_memory"},
	{"insufficient memory for the Java Runtime", "out_of_memory"},
	{"UnsupportedClassVersionError", "wrong_java"},
	{"You need to agree to the EULA", "eula"},
	{"session.lock: already locked", "world_locked"},
}

type exitError int

func (e exitError) Error() string { return "exit code " + strconv.Itoa(int(e)) }

// runOnce runs the server program once. ranFully says whether it finished
// loading. err is nil when it ended normally.
func (i *instance) runOnce(ctx context.Context) (ranFully bool, err error) {
	i.reapOrphan()
	i.mu.Lock()
	spec, build := i.rec.Spec, *i.rec.Build
	i.reason, i.detail = "", ""
	i.feed.line("sys", "starting")
	i.mu.Unlock()

	fail := func(code string, err error) (bool, error) {
		i.mu.Lock()
		i.reason = code
		i.mu.Unlock()
		return false, err
	}
	bedrock := build.Kind == software.Bedrock
	var program string
	var args, env []string
	props := map[string]string{"server-port": strconv.Itoa(spec.Port)}
	if bedrock {
		program, env = filepath.Join(i.dir, bedrockProgram()), []string{"LD_LIBRARY_PATH=."}
		props = bedrockProps(spec.Port)
	} else if program, err = i.m.Java.Ensure(ctx, build.JavaMajor, nil); err != nil {
		return fail("java_failed", err)
	} else {
		args = javaArgs(i.dir, spec, build)
	}
	if !portFree(build.Kind, spec.Port) {
		return fail("port_in_use", fmt.Errorf("port %d is already in use", spec.Port))
	}
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return fail("files_missing", err)
	}
	err = setProps(root, props)
	settings, perr := readProps(root)
	if err == nil {
		err = perr
	}
	root.Close()
	if err != nil {
		return fail("files_missing", err)
	}

	i.mu.Lock()
	if i.stopping || ctx.Err() != nil {
		i.mu.Unlock()
		return false, context.Canceled
	}
	loaded := make(chan struct{})
	var once sync.Once
	markReady := func() { // the caller holds the lock
		once.Do(func() {
			close(loaded)
			if i.state == Starting {
				i.set(Running)
			}
		})
	}
	p, err := proc.Start(program, args, i.dir, env, func(line string) {
		i.mu.Lock()
		defer i.mu.Unlock()
		if i.hear(line) {
			return
		}
		i.feed.line("", line)
		for _, h := range hints {
			if i.reason == "" && strings.Contains(line, h.text) {
				i.reason = h.code
			}
		}
		if ready.MatchString(line) {
			markReady()
		}
		if bedrock {
			i.countPlayers(line)
		}
		i.waiting = slices.DeleteFunc(i.waiting, func(w *waiter) bool {
			hit := w.hit(line)
			if hit {
				close(w.seen)
			}
			return hit
		})
	})
	if err != nil {
		i.mu.Unlock()
		return fail("start_failed", err)
	}
	i.proc, i.loaded, i.started, i.active, i.newAddons = p, loaded, time.Now(), spec, false
	i.rec.PID = p.PID()
	if info, err := process.NewProcess(int32(p.PID())); err == nil {
		i.rec.PIDStart, _ = info.CreateTime()
	}
	i.mustSave()
	i.publish()
	i.mu.Unlock()

	ask := func() (Players, error) { return ping(spec.Port) }
	if bedrock {
		most, _ := strconv.Atoi(settings["max-players"])
		i.mu.Lock()
		i.players = &Players{Max: most}
		i.mu.Unlock()
		ask = nil
	}
	i.watch(p, ask, markReady)

	select {
	case <-loaded:
		ranFully = true
	default:
	}
	code := p.ExitCode()
	if code == 0 && ranFully {
		return true, nil
	}
	return ranFully, exitError(code)
}

// watch samples a running server until it exits.
func (i *instance) watch(p *proc.Process, ask func() (Players, error), markReady func()) {
	info, err := process.NewProcess(int32(p.PID()))
	stats := time.NewTicker(i.m.SampleEvery)
	defer stats.Stop()
	pings := time.NewTicker(i.m.PingEvery)
	defer pings.Stop()
	if err == nil {
		info.Percent(0)
	}
	for {
		select {
		case <-p.Done():
			return
		case <-stats.C:
			if err != nil {
				continue
			}
			s := Sample{Time: time.Now().UnixMilli()}
			if c, err := info.Percent(0); err == nil {
				s.CPU = min(100, c/float64(runtime.NumCPU()))
			}
			if m, err := info.MemoryInfo(); err == nil {
				s.Memory = m.RSS
			}
			i.mu.Lock()
			i.last = s
			i.feed.sample(s)
			i.mu.Unlock()
		case <-pings.C:
			if ask == nil {
				continue
			}
			pl, err := ask()
			if err != nil {
				continue
			}
			i.mu.Lock()
			markReady() // servers with a customised log never print "Done"
			if i.players == nil || *i.players != pl {
				i.players = &pl
				i.publish()
			}
			i.mu.Unlock()
		}
	}
}

// userArgs is where Forge lets people put Java arguments of their own.
const userArgs = "user_jvm_args.txt"

func javaArgs(dir string, s Spec, b software.Build) []string {
	args := []string{}
	if b.ArgsFile != "" {
		if _, err := os.Stat(filepath.Join(dir, userArgs)); err == nil {
			// First, so the memory set in the panel wins.
			args = append(args, "@"+userArgs)
		}
	}
	args = append(args,
		fmt.Sprintf("-Xms%dM", min(512, s.MemoryMB)),
		fmt.Sprintf("-Xmx%dM", s.MemoryMB),
		// Without these, names and chat outside ASCII are garbled on Windows.
		"-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-Dstdin.encoding=UTF-8",
		"-Dterminal.jline=false", "-Dterminal.ansi=false",
	)
	args = append(args, b.JVMArgs...)
	if b.ArgsFile != "" {
		return append(args, "@"+b.ArgsFile, "nogui")
	}
	return append(args, "-jar", b.Jar, "nogui")
}

// reapOrphan ends a server left over from a Falcon that was killed. Two copies
// in one folder would damage the world.
func (i *instance) reapOrphan() {
	i.reap.Do(func() {
		i.mu.Lock()
		pid, born := i.rec.PID, i.rec.PIDStart
		i.mu.Unlock()
		same := func() bool {
			p, err := process.NewProcess(int32(pid))
			if err != nil {
				return false
			}
			t, err := p.CreateTime()
			return err == nil && t == born
		}
		if pid == 0 || born == 0 || !same() {
			return
		}
		slog.Warn("ending a server left over from an earlier run", "server", i.rec.ID, "pid", pid)
		proc.Terminate(pid)
		for end := time.Now().Add(i.m.StopTimeout); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if !same() {
				return
			}
		}
		if p, err := os.FindProcess(pid); err == nil && same() {
			p.Kill()
			time.Sleep(time.Second)
		}
	})
}

// wait blocks until the current install or run has ended.
func (i *instance) wait(ctx context.Context) error {
	i.mu.Lock()
	done := i.done
	i.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return errors.New("timed out")
	}
}
