package service

import "testing"

func TestAfter(t *testing.T) {
	for command, want := range map[string]string{
		`"C:\Program Files\Falcon\falcon.exe" serve --listen :8080 --lang id --data C:\ProgramData\Falcon`: "id",
		"[Service]\nExecStart=/usr/local/bin/falcon node --lang fr --data /var/lib/falcon\nRestart=no":     "fr",
		`command_args="serve --lang ja"`: "ja",
		"falcon serve --lang":            "",
		"falcon serve":                   "",
	} {
		if got := after(command, "--lang"); got != want {
			t.Errorf("%s: %q", command, got)
		}
	}
}
