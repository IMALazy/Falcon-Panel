package node

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
)

// The test binary doubles as the server program: the node starts it as if it
// were java, and server.jar says how it should behave.
func TestMain(m *testing.M) {
	if strings.HasPrefix(filepath.Base(os.Args[0]), "bedrock_server") {
		fakeBedrock()
		return
	}
	if os.Getenv("FAKE_MC") == "1" {
		fakeServer()
		return
	}
	os.Setenv("FAKE_MC", "1") // for the children
	fetch.RetryDelay = time.Millisecond
	os.Exit(m.Run())
}

// Tests run in parallel, so each looks for a port in its own range.
var portBase atomic.Int32

func freePort(t *testing.T, m *Manager) int {
	t.Helper()
	p, err := m.SuggestPort("paper", 30000+20*int(portBase.Add(1)))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// fakeInstaller stands in for a mod loader's installer.
func fakeInstaller(mode string) {
	fmt.Println("installing " + mode)
	if mode == "fail" {
		os.Exit(1)
	}
	os.WriteFile("server.jar", []byte("ok"), 0o644)
	if mode == "args" {
		os.MkdirAll("libraries/loader/1", 0o755)
		os.WriteFile("libraries/loader/1/win_args.txt", nil, 0o644)
		os.WriteFile("libraries/loader/1/unix_args.txt", nil, 0o644)
		os.WriteFile("user_jvm_args.txt", []byte("# new"), 0o644)
	} else {
		os.WriteFile("forge-1-universal.jar", nil, 0o644)
	}
}

func fakeServer() {
	if b, err := os.ReadFile("installer.jar"); err == nil {
		fakeInstaller(string(b))
		return
	}
	fmt.Println("args", strings.Join(os.Args[1:], " "))
	jar, _ := os.ReadFile("server.jar")
	mode := string(jar)
	fmt.Println("[12:00:00] [main/INFO]: \x1b[32mStarting\x1b[0m " + mode)
	switch mode {
	case "bind":
		fmt.Println("[12:00:00] [Server thread/WARN]: **** FAILED TO BIND TO PORT!")
		os.Exit(0) // real servers exit normally here
	case "slow":
		time.Sleep(time.Hour)
	case "loading":
		// Paper drops a stop that arrives before its world has loaded.
		early := make(chan bool)
		go func() {
			b := make([]byte, 64)
			n, _ := os.Stdin.Read(b)
			early <- n > 0
		}()
		select {
		case <-early:
			fmt.Println("[12:00:01] [Server thread/ERROR]: Command exception: /stop")
			time.Sleep(time.Hour)
		case <-time.After(300 * time.Millisecond):
		}
		fmt.Println(`[12:00:01] [Server thread/INFO]: Done (0.3s)! For help, type "help"`)
		<-early
		fmt.Println("got stop")
		os.Exit(0)
	}
	fmt.Println(`[12:00:01] [Server thread/INFO]: Done (0.1s)! For help, type "help"`)
	if mode == "crash" {
		time.Sleep(20 * time.Millisecond)
		os.Exit(1)
	}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		if text, ok := fakeHelp[in.Text()]; ok {
			for _, l := range strings.Split(text, "\n") {
				fmt.Println("[12:00:03] [Server thread/INFO]: " + l)
			}
			continue
		}
		fmt.Println("got " + in.Text())
		switch {
		case in.Text() == "save-all flush" && mode != "nosave":
			fmt.Println("[12:00:02] [Server thread/INFO]: Saved the game")
		case in.Text() == "die":
			os.Exit(1)
		case in.Text() == "stop" && mode != "hang":
			os.Exit(0)
		}
	}
	time.Sleep(time.Hour) // like Minecraft, keep going when stdin closes
}

type fakeJava struct{}

func (fakeJava) Ensure(context.Context, int, fetch.Progress) (string, error) { return os.Executable() }

func manager(t *testing.T, dir string) *Manager {
	t.Helper()
	m, err := New(dir, fakeJava{}, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	m.StopTimeout, m.RestartDelay, m.PingEvery, m.SampleEvery = 5*time.Second, 10*time.Millisecond, 50*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		m.Shutdown(ctx)
	})
	return m
}

func build(t *testing.T, mode string) software.Build {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, mode) }))
	t.Cleanup(srv.Close)
	return software.Build{Kind: "paper", Version: "26.4.1", JavaMajor: 25, Jar: "server.jar", Files: []software.File{
		{Path: "server.jar", Artifact: fetch.Artifact{URL: srv.URL, Algo: "sha256", Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(mode)))}},
	}}
}

const id = "abcd1234"

func create(t *testing.T, m *Manager, mode string) *instance {
	t.Helper()
	if err := m.Create(id, Spec{Name: "Dunia é", MemoryMB: 1024, Port: freePort(t, m), AutoStart: true, AutoRestart: true}, build(t, mode), nil, false); err != nil {
		t.Fatal(err)
	}
	i, _ := m.get(id)
	waitFor(t, i, Offline)
	return i
}

func waitFor(t *testing.T, i *instance, want State) Status {
	t.Helper()
	var s Status
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		i.mu.Lock()
		s = i.status()
		i.mu.Unlock()
		if s.State == want {
			return s
		}
	}
	t.Fatalf("state %s (%s %s), want %s\n%s", s.State, s.Reason, s.Detail, want, console(i))
	return s
}

func console(i *instance) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	var b strings.Builder
	for _, l := range i.feed.lines {
		fmt.Fprintf(&b, "%s|%s\n", l.Kind, l.Text)
	}
	return b.String()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func code(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return fmt.Sprint(err)
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	eula, _ := os.ReadFile(filepath.Join(i.dir, "eula.txt"))
	props, _ := os.ReadFile(filepath.Join(i.dir, propsFile))
	if string(eula) != "eula=true\n" || !strings.Contains(string(props), `motd=Dunia \u00E9`) {
		t.Fatalf("eula %q, properties %q", eula, props)
	}

	must(t, i.start())
	waitFor(t, i, Running)
	must(t, i.command("say halo"))
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
	out := console(i)
	for _, want := range []string{"|[12:00:00] [main/INFO]: Starting ok\n", "cmd|say halo\n", "|got say halo\n", "|got stop\n", "sys|stopped\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("console lacks %q:\n%s", want, out)
		}
	}
	props, _ = os.ReadFile(filepath.Join(i.dir, propsFile))
	if !strings.Contains(string(props), "server-port="+strconv.Itoa(i.rec.Spec.Port)) {
		t.Errorf("port not written: %q", props)
	}
	if i.rec.Wanted {
		t.Error("a stopped server would start again on boot")
	}
}

func TestParallelStartRunsOneProcess(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	var ok int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if i.start() == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	waitFor(t, i, Running)
	if n := strings.Count(console(i), "Starting ok"); ok != 1 || n != 1 {
		t.Fatalf("%d starts accepted, %d processes", ok, n)
	}
}

func TestStopTypedInConsoleIsNotACrash(t *testing.T) {
	t.Parallel()
	i := create(t, manager(t, t.TempDir()), "ok")
	must(t, i.start())
	waitFor(t, i, Running)
	must(t, i.command("stop"))
	if s := waitFor(t, i, Offline); s.Reason != "" || i.rec.Wanted {
		t.Fatalf("got %+v", s)
	}
}

func TestCrashRestartsThreeTimesThenGivesUp(t *testing.T) {
	t.Parallel()
	i := create(t, manager(t, t.TempDir()), "crash")
	must(t, i.start())
	s := waitFor(t, i, Crashed)
	if n := strings.Count(console(i), "Starting crash"); n != 4 || s.Reason != "crashed" || s.Detail != "exit code 1" {
		t.Fatalf("ran %d times, %+v", n, s)
	}
}

func TestCrashThenRecovers(t *testing.T) {
	t.Parallel()
	i := create(t, manager(t, t.TempDir()), "ok")
	must(t, i.start())
	waitFor(t, i, Running)
	must(t, i.command("die"))
	for end := time.Now().Add(10 * time.Second); strings.Count(console(i), "Done (") < 2; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("did not come back:\n%s", console(i))
		}
	}
}

func TestStopAndRestartDuringCrashPause(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	m.RestartDelay = time.Hour
	crash := func() {
		waitFor(t, i, Running)
		must(t, i.command("die"))
		waitFor(t, i, Starting)
	}
	must(t, i.start())
	crash()
	must(t, i.stop(true, false))
	crash()
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
}

func TestFailureBeforeReadyIsExplainedAndNotRetried(t *testing.T) {
	t.Parallel()
	i := create(t, manager(t, t.TempDir()), "bind")
	must(t, i.start())
	s := waitFor(t, i, Crashed)
	if n := strings.Count(console(i), "Starting bind"); n != 1 || s.Reason != "port_in_use" {
		t.Fatalf("ran %d times, reason %q", n, s.Reason)
	}
}

func TestBusyPort(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	l, err := net.Listen("tcp", ":"+strconv.Itoa(i.rec.Spec.Port))
	must(t, err)
	defer l.Close()
	must(t, i.start())
	if s := waitFor(t, i, Crashed); s.Reason != "port_in_use" {
		t.Fatalf("reason %q", s.Reason)
	}
	spec := i.rec.Spec
	if got := code(m.Create("other123", spec, software.Build{}, nil, false)); got != "port_in_use" {
		t.Fatalf("second server on the same port: %s", got)
	}
}

func TestStopTimeoutKills(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "hang")
	m.StopTimeout = 50 * time.Millisecond
	must(t, i.start())
	waitFor(t, i, Running)
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
	if !strings.Contains(console(i), "sys|stop_timeout") {
		t.Fatal(console(i))
	}
}

func TestStopWaitsUntilTheWorldHasLoaded(t *testing.T) {
	t.Parallel()
	i := create(t, manager(t, t.TempDir()), "loading")
	must(t, i.start())
	for end := time.Now().Add(10 * time.Second); i.pid() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never started")
		}
	}
	if got := code(i.command("say hi")); got != "wrong_state" {
		t.Fatalf("command while loading: %s", got)
	}
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
	if out := console(i); strings.Contains(out, "Command exception") || strings.Contains(out, "stop_timeout") {
		t.Fatal(out)
	}
}

func TestKillWhileStarting(t *testing.T) {
	t.Parallel()
	i := create(t, manager(t, t.TempDir()), "slow")
	must(t, i.start())
	for end := time.Now().Add(10 * time.Second); i.pid() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never started:\n" + console(i))
		}
	}
	must(t, i.kill())
	waitFor(t, i, Offline)
}

func (i *instance) pid() int { i.mu.Lock(); defer i.mu.Unlock(); return i.rec.PID }

func TestFailedDownloadCanBeRetried(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	b := build(t, "ok")
	b.Files[0].Hash = "00"
	must(t, m.Create(id, Spec{Name: "a", MemoryMB: 1024, Port: freePort(t, m)}, b, nil, true))
	i, _ := m.get(id)
	if s := waitFor(t, i, InstallFailed); s.Reason != "install_failed" || s.Installed {
		t.Fatalf("%+v", s)
	}
	if _, err := os.Stat(filepath.Join(i.dir, "server.jar")); err == nil {
		t.Fatal("bad download kept")
	}
	if got := code(i.start()); got != "wrong_state" {
		t.Fatalf("start: %s", got)
	}
	must(t, i.install(build(t, "ok"), nil, false))
	waitFor(t, i, Offline)

	// A failed update must leave the working version in place.
	must(t, i.install(b, nil, false))
	if s := waitFor(t, i, Offline); s.Reason != "install_failed" || !s.Installed {
		t.Fatalf("%+v", s)
	}
	must(t, i.start())
	waitFor(t, i, Running)
}

func TestRunningServersResumeAfterRestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	m := manager(t, dir)
	i := create(t, m, "ok")
	must(t, i.start())
	waitFor(t, i, Running)
	m.Shutdown(context.Background())
	if !strings.Contains(console(i), "got stop") {
		t.Fatal("shutdown did not stop the server cleanly")
	}
	m = manager(t, dir)
	m.Resume()
	i, err := m.get(id)
	must(t, err)
	waitFor(t, i, Running)
}

func TestOrphanIsEndedBeforeStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	m := manager(t, dir)
	i := create(t, m, "ok")
	self, _ := os.Executable()
	c := exec.Command(self)
	c.Dir = i.dir
	must(t, c.Start())
	go c.Wait()
	info, err := process.NewProcess(int32(c.Process.Pid))
	must(t, err)
	i.rec.PID = c.Process.Pid
	i.rec.PIDStart, _ = info.CreateTime()
	must(t, i.start())
	waitFor(t, i, Running)
	if up, _ := process.PidExists(int32(c.Process.Pid)); up {
		t.Fatal("two servers in one folder")
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	must(t, i.start())
	waitFor(t, i, Running)
	if got := code(m.Delete(id)); got != "wrong_state" {
		t.Fatalf("deleting a running server: %s", got)
	}
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
	must(t, m.Delete(id))
	if _, err := os.Stat(i.dir); !os.IsNotExist(err) {
		t.Fatal("files left")
	}
	if e, _ := os.ReadDir(m.records); len(e) != 0 {
		t.Fatal("record left")
	}
}

func TestSetPropsKeepsOtherLines(t *testing.T) {
	t.Parallel()
	r, err := os.OpenRoot(t.TempDir())
	must(t, err)
	defer r.Close()
	must(t, r.WriteFile(propsFile, []byte("#server-port=1\r\nserver-port = 1\r\nlevel-name=a=b\r\n"), 0o644))
	must(t, setProps(r, map[string]string{"server-port": "2"}))
	if b, _ := r.ReadFile(propsFile); string(b) != "#server-port=1\nserver-port=2\nlevel-name=a=b\n" {
		t.Fatalf("got %q", b)
	}
}

func TestPing(t *testing.T) {
	t.Parallel()
	answer := func(js string) (Players, error) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		defer l.Close()
		go func() {
			c, err := l.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			c.Read(make([]byte, 256))
			c.Write(append([]byte{byte(len(js) + 2), 0, byte(len(js))}, js...))
		}()
		return ping(l.Addr().(*net.TCPAddr).Port)
	}
	if p, err := answer(`{"players":{"online":3,"max":20}}`); err != nil || p != (Players{3, 20}) {
		t.Fatalf("got %+v, %v", p, err)
	}
	if _, err := answer(`{"text":"Server is still starting!"}`); err == nil {
		t.Fatal("a server that is still starting counts as ready")
	}
}
