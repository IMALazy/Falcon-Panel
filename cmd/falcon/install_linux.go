package main

import (
	"os"
	"path/filepath"

	"falcon-panel/internal/service"
)

func logHint() string {
	if service.Journal() {
		return "sudo journalctl -u falcon -e"
	}
	return filepath.Join(service.DataDir, "falcon.log")
}

const canElevate = false

func doubleClicked() bool                   { return false }
func wizard()                               {}
func elevate(options, string) (bool, error) { return false, nil }
func showsColours() bool                    { return os.Getenv("TERM") != "dumb" }
func openBrowser(string)                    {}
