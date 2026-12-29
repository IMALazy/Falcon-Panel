//go:build !windows && !linux

package proc

import "os/exec"

// CanLimit says whether a limit on the CPU is more than advice here.
func CanLimit() bool { return false }

// CanLimitMemory says the same about the memory.
func CanLimitMemory() bool { return false }

func limit(*exec.Cmd, Limits) (started func(), forget func() bool) {
	return func() {}, func() bool { return false }
}
