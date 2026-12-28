// Package service installs Falcon so that it starts with the machine and
// runs without anybody signed in.
package service

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	ErrRights      = errors.New("administrator rights are needed")
	ErrUnsupported = errors.New("this system has no service manager Falcon knows; run falcon yourself")
)

// Options for an install.
type Options struct {
	// Prepare runs after the old version has stopped and before the new one
	// starts, with the data folder.
	Prepare func(data string) error
	// Args are what the service runs falcon with, besides --data.
	Args []string
	Say  func(string) // progress, as a key for the messages
	URL  string       // for the start menu; "" for a machine without a panel
	// Version is shown in the list of installed programs.
	Version string
}

// after finds the word that follows a flag, such as "--lang".
func after(command, flag string) string {
	words := strings.Fields(command)
	if i := slices.Index(words, flag); i >= 0 && i+1 < len(words) {
		return strings.Trim(words[i+1], `"`)
	}
	return ""
}

// copyProgram puts the running program at to, in one step.
func copyProgram(to string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	if a, err := os.Stat(self); err != nil {
		return err
	} else if b, err := os.Stat(to); err == nil && os.SameFile(a, b) {
		return nil // installed from its own place
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	tmp := to + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if err = os.Rename(tmp, to); err != nil && aside(to) == nil {
			err = os.Rename(tmp, to)
		}
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
