//go:build !windows && !linux

package proc

import "os/exec"

// CanLimit says whether a limit on the CPU is more than advice here.
func CanLimit() bool { return false }

func limitCPU(*exec.Cmd, int) (started, forget func()) { return func() {}, func() {} }
