package service

import "testing"

func TestEditPath(t *testing.T) {
	const d = `C:\Program Files\Falcon`
	for _, tc := range []struct {
		in, out string
		add     bool
	}{
		{`C:\a;%SystemRoot%\b`, `C:\a;%SystemRoot%\b;` + d, true},
		{`C:\a;` + d + `;C:\b`, `C:\a;` + d + `;C:\b`, true},
		{`C:\a;c:\program files\falcon\;C:\b`, `C:\a;C:\b`, false},
		{`C:\a;`, `C:\a;` + d, true},
		{`C:\a;;C:\b`, `C:\a;;C:\b`, false}, // other people's oddities stay
	} {
		if got := editPath(tc.in, d, tc.add); got != tc.out {
			t.Errorf("%q %v: %q", tc.in, tc.add, got)
		}
	}
}
