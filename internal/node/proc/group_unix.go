//go:build !windows

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

type group struct {
	limit func() // forgets the limit once the server has ended
}

func (g *group) start(cmd *exec.Cmd, cpu int) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if cpu <= 0 {
		return cmd.Start()
	}
	started, forget := limitCPU(cmd, cpu)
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
func (g *group) close() {
	if g.limit != nil {
		g.limit()
	}
}

// Terminate asks a leftover server to save and exit.
func Terminate(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}
