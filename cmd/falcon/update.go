package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/service"
)

// offer is the newest published version.
type offer struct {
	version string
	program fetch.Artifact
}

// GitHub sends ".../latest/download/FILE" on to ".../download/v1.2.3/FILE".
var tagged = regexp.MustCompile(`/download/v?([0-9][^/]*)/[^/]+$`)

// latest finds the newest version for this kind of computer.
func latest(ctx context.Context, c *http.Client, from string) (*offer, error) {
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
	name := "falcon-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for line := range strings.Lines(sums) {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			// The address of this very version: a newer one may appear meanwhile.
			return &offer{version, fetch.Artifact{URL: folder + "/" + name, Algo: "sha256", Hash: f[0]}}, nil
		}
	}
	return nil, errors.New(say("u_none", name))
}

// update replaces the installed Falcon with the newest version. The new
// program does the work, because only it knows what it needs.
func update(o options) error {
	now := installed()
	if now == "" {
		return errors.New(say("not_there"))
	}
	if release == "" {
		return errors.New(say("u_dev"))
	}
	fetch.UserAgent = "falcon-panel/" + version
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	console.step(say("u_checking"))
	next, err := latest(ctx, webClient(), release)
	console.stop(err == nil)
	if err != nil {
		return fmt.Errorf("%s: %w", say("u_failed"), err)
	}
	if !older(now, next.version) {
		fmt.Println(say("u_newest", now))
		return nil
	}
	if o.check {
		fmt.Println(say("u_ready", next.version, now))
		return nil
	}
	if !canElevate && !service.Elevated() {
		return errors.New(say("root", asRoot(os.Args[0]+" update")))
	}
	if !o.chosen && !confirm(o, say("u_ask", now, next.version)) {
		fmt.Println(say("cancelled"))
		return nil
	}
	if again, err := elevate(o, "update"); again || err != nil {
		return cmp.Or(err, errElsewhere)
	}

	// Next to the installed program, where only administrators can write: in a
	// temporary folder, another program could swap the file before it runs.
	file := filepath.Join(filepath.Dir(service.Program), "falcon-update"+filepath.Ext(service.Program))
	defer os.Remove(file)
	console.step(say("u_load", next.version))
	err = fetch.File(ctx, webClient(), next.program, file, func(done, total int64) {
		if total > 0 {
			console.note(fmt.Sprintf(" %d%%", done*100/total))
		}
	})
	if err == nil {
		err = os.Chmod(file, 0o755)
	}
	console.stop(err == nil)
	if err != nil {
		return err
	}
	// Later versions must keep understanding these words.
	c := exec.Command(file, "install", "--chosen", "--updating")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.WaitDelay = time.Second
	return c.Run()
}
