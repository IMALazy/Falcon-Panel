package proc

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Linux limits what a server uses with control groups. Falcon may only make
// some when systemd has handed it a part of the tree, which its service asks
// for.

const groups = "/sys/fs/cgroup"

// CanLimit says whether a limit on the CPU is more than advice here.
func CanLimit() bool { return own().cpu }

// CanLimitMemory says the same about the memory.
func CanLimitMemory() bool { return own().memory }

// ownGroup is the one of Falcon's service, and what it may share out.
type ownGroup struct {
	dir         string
	cpu, memory bool
}

var own = sync.OnceValue(func() (g ownGroup) {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return g
	}
	// Version 2 has a single line, "0::/system.slice/falcon.service".
	path, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "0::")
	if !ok || filepath.Base(path) != "falcon.service" {
		return g // started by hand: this group belongs to others too
	}
	g.dir = filepath.Join(groups, path)
	if err := splitGroup(g.dir); err != nil {
		slog.Warn("limits are only advice here", "err", err)
		return g
	}
	share := func(what string) bool {
		err := os.WriteFile(filepath.Join(g.dir, "cgroup.subtree_control"), []byte("+"+what), 0)
		if err != nil {
			slog.Warn("a limit is only advice here", "of", what, "err", err)
		}
		return err == nil
	}
	g.cpu, g.memory = share("cpu"), share("memory")
	return g
})

// splitGroup moves everything in the service's group into one below it. Only
// then may the group share out what it has.
func splitGroup(dir string) error {
	main := filepath.Join(dir, "main")
	if err := os.Mkdir(main, 0o755); err != nil && !os.IsExist(err) {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, "cgroup.procs"))
	if err != nil {
		return err
	}
	for _, pid := range strings.Fields(string(b)) {
		if err := os.WriteFile(filepath.Join(main, "cgroup.procs"), []byte(pid), 0); err != nil && pid == fmt.Sprint(os.Getpid()) {
			return err
		}
	}
	return nil
}

var groupCount atomic.Int64

// limit puts the server into a group of its own. forget removes that again,
// and reports whether the server was ended for using too much memory.
func limit(cmd *exec.Cmd, l Limits) (started func(), forget func() bool) {
	nothing := func() bool { return false }
	g := own()
	if !(g.cpu && l.CPU > 0) && !(g.memory && l.MemoryMB > 0) {
		return func() {}, nothing
	}
	dir := filepath.Join(g.dir, fmt.Sprintf("server-%d", groupCount.Add(1)))
	set := func(file, value string) error { return os.WriteFile(filepath.Join(dir, file), []byte(value), 0) }
	err := os.Mkdir(dir, 0o755)
	if err == nil && g.cpu && l.CPU > 0 {
		// So many microseconds in each tenth of a second.
		err = set("cpu.max", fmt.Sprintf("%d 100000", l.CPU*1000))
	}
	if err == nil && g.memory && l.MemoryMB > 0 {
		err = set("memory.max", fmt.Sprint(int64(l.MemoryMB)<<20))
		// Without these it would crawl along on the disk instead, or go on
		// without the part that was ended. Not every kernel has them.
		set("memory.swap.max", "0")
		set("memory.oom.group", "1")
	}
	var f *os.File
	if err == nil {
		f, err = os.Open(dir)
	}
	if err != nil {
		slog.Warn("cannot limit a server", "err", err)
		os.Remove(dir)
		return func() {}, nothing
	}
	cmd.SysProcAttr.UseCgroupFD, cmd.SysProcAttr.CgroupFD = true, int(f.Fd())
	return func() { f.Close() }, func() bool {
		b, _ := os.ReadFile(filepath.Join(dir, "memory.events"))
		over := oomKill.Match(b)
		// The group is busy until the last process in it is really gone.
		for n := range 20 {
			if os.Remove(dir) == nil {
				break
			}
			time.Sleep(10 * time.Millisecond << min(n, 5))
		}
		return over
	}
}

var oomKill = regexp.MustCompile(`(?m)^oom_kill [1-9]`)
