// Package updates finds out whether a newer Falcon has been published.
package updates

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"falcon-panel/internal/fetch"
)

// Offer is the newest published version.
type Offer struct {
	Version string
	Program fetch.Artifact
}

// ErrNone means that the newest release has no program for this computer.
var ErrNone = errors.New("the newest release has no " + Name())

// Name is what the program for this kind of computer is called in a release.
func Name() string {
	name := "falcon-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// GitHub sends ".../latest/download/FILE" on to ".../download/v1.2.3/FILE".
var tagged = regexp.MustCompile(`/download/v?([0-9][^/]*)/[^/]+$`)

// Latest finds the newest version for this kind of computer. from is where
// the newest installers are published.
func Latest(ctx context.Context, c *http.Client, from string) (*Offer, error) {
	var version, folder string
	follow := *c
	follow.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 9 || r.URL.Scheme != via[0].URL.Scheme {
			return errors.New("refused to follow the address")
		}
		if m := tagged.FindStringSubmatch(r.URL.Path); m != nil && version == "" {
			version, folder = m[1], strings.TrimSuffix(r.URL.String(), "/checksums.txt")
		}
		return nil
	}
	sums, err := fetch.Text(ctx, &follow, from+"/checksums.txt")
	if err != nil {
		return nil, err
	}
	if version == "" {
		return nil, errors.New("the answer names no version")
	}
	for line := range strings.Lines(sums) {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == Name() {
			// The address of this very version: a newer one may appear meanwhile.
			return &Offer{version, fetch.Artifact{URL: folder + "/" + Name(), Algo: "sha256", Hash: f[0]}}, nil
		}
	}
	return nil, ErrNone
}

// Older compares versions such as 1.2.10. What is not a number counts as 0.
func Older(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			return n < m
		}
	}
	return false
}
