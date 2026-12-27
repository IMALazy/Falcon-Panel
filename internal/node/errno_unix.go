//go:build !windows

package node

import (
	"errors"
	"syscall"
)

func isDiskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }
func isLocked(err error) bool   { return errors.Is(err, syscall.ETXTBSY) }
