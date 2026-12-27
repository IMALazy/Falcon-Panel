package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"falcon-panel/internal/service"
)

func logHint() string {
	if service.Journal() {
		return "sudo journalctl -u falcon -e"
	}
	return filepath.Join(service.DataDir, "falcon.log")
}

// asRoot is how to run a command with full rights here.
func asRoot(command string) string {
	for _, p := range []string{"sudo", "doas"} {
		if _, err := exec.LookPath(p); err == nil {
			return p + " " + command
		}
	}
	return command
}

const canElevate = false

func indonesian() bool {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return strings.HasPrefix(v, "id")
		}
	}
	return false
}

func doubleClicked() bool                   { return false }
func wizard()                               {}
func elevate(options, string) (bool, error) { return false, nil }
func showsColours() bool                    { return os.Getenv("TERM") != "dumb" }
func openBrowser(string)                    {}
