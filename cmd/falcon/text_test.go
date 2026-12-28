package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexts(t *testing.T) {
	for key, all := range texts {
		for i, s := range all {
			if s == "" || strings.Count(s, "%s") != strings.Count(all[0], "%s") {
				t.Errorf("%s in %s: %q", key, languages[i].code, s)
			}
		}
	}
}

// The panel and the installer offer the same languages.
func TestLanguages(t *testing.T) {
	files, err := filepath.Glob("../../web/src/i18n/*.json")
	if err != nil || len(files) != len(languages) {
		t.Fatal(files, err)
	}
	for _, l := range languages {
		if _, err := os.Stat("../../web/src/i18n/" + l.code + ".json"); err != nil {
			t.Error(err)
		}
	}
}

func TestSay(t *testing.T) {
	defer func() { speaking = "en" }()
	if got := say("m_have", "1.0.0"); got != "Falcon 1.0.0 is installed on this computer." {
		t.Error(got)
	}
	speaking = "id"
	if got := say("m_quit"); got != "Keluar" {
		t.Error(got)
	}
}
