package main

import (
	"os"
	"strings"
)

const logHint = "sudo journalctl -u falcon -e"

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
func openBrowser(string)                    {}
