//go:build !windows

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

type group struct {
	limit func() bool // forgets the limits once the server has ended
}

func (g *group) start(cmd *exec.Cmd, l Limits) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if l == (Limits{}) {
		return cmd.Start()
	}
	started, forget := limit(cmd, l)
	err := cmd.Start()
	started()
	if err != nil {
		forget()
		return err
	}
	g.limit = forget
	return nil
}

func (*group) kill(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

// close reports whether the server ran into its limit on the memory.
func (g *group) close() bool { return g.limit != nil && g.limit() }

// Terminate asks a leftover server to save and exit.
func Terminate(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}
