package main

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestPick(t *testing.T) {
	for keys, want := range map[string]int{
		"\r":                   0,
		"\x1b[B\r":             1,
		"\x1b[B\x1b[B\x1b[B\r": 0, // past the end is the start
		"\x1b[A\r":             2,
		"\x1bOB\x1bOB\x1bOA\r": 1,
		"3\r":                  2,
		"9x\n":                 0, // other keys do nothing
		"\x03":                 -1,
		"jq":                   -1,
		"\x1b":                 -1,
		"":                     -1, // the terminal went away
	} {
		if got := pick(bufio.NewReader(strings.NewReader(keys)), io.Discard, []string{"a", "b", "c"}); got != want {
			t.Errorf("%q: got %d, want %d", keys, got, want)
		}
	}
}

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.0.0", "1.1.0", true}, {"1.9.0", "1.10.0", true}, {"1.1.0", "1.1.0", false}, {"1.1", "1.1.0", false}, {"2.0.0", "1.9.9", false}, {"dev", "1.0.0", true}, {"1.0.0", "dev", false}} {
		if older(c.a, c.b) != c.want {
			t.Errorf("%v", c)
		}
	}
}
