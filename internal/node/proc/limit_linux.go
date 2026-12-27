package proc

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Linux limits the CPU with control groups. Falcon may only make some when
// systemd has handed it a part of the tree, which its service asks for.

const groups = "/sys/fs/cgroup"

// CanLimit says whether a limit on the CPU is more than advice here.
func CanLimit() bool { return ownGroup() != "" }

var ownGroup = sync.OnceValue(func() string {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return ""
	}
	// Version 2 has a single line, "0::/system.slice/falcon.service".
	path, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "0::")
	if !ok || filepath.Base(path) != "falcon.service" {
		return "" // started by hand: this group belongs to others too
	}
	dir := filepath.Join(groups, path)
	if err := splitGroup(dir); err != nil {
		slog.Warn("CPU limits are only advice here", "err", err)
		return ""
	}
	return dir
})

// splitGroup moves everything in the service's group into one below it. Only
// then may the group share out its CPU.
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
	return os.WriteFile(filepath.Join(dir, "cgroup.subtree_control"), []byte("+cpu"), 0)
}

var groupCount atomic.Int64

func limitCPU(cmd *exec.Cmd, cpu int) (started, forget func()) {
	nothing := func() {}
	own := ownGroup()
	if own == "" {
		return nothing, nothing
	}
	dir := filepath.Join(own, fmt.Sprintf("server-%d", groupCount.Add(1)))
	err := os.Mkdir(dir, 0o755)
	if err == nil {
		// So many microseconds in each tenth of a second.
		err = os.WriteFile(filepath.Join(dir, "cpu.max"), fmt.Appendf(nil, "%d 100000", cpu*1000), 0)
	}
	var f *os.File
	if err == nil {
		f, err = os.Open(dir)
	}
	if err != nil {
		slog.Warn("cannot limit the CPU of a server", "err", err)
		os.Remove(dir)
		return nothing, nothing
	}
	cmd.SysProcAttr.UseCgroupFD, cmd.SysProcAttr.CgroupFD = true, int(f.Fd())
	return func() { f.Close() }, func() {
		// The group is busy until the last process in it is really gone.
		for n := range 20 {
			if os.Remove(dir) == nil {
				return
			}
			time.Sleep(10 * time.Millisecond << min(n, 5))
		}
	}
}
