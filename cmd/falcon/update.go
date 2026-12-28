package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/service"
	"falcon-panel/internal/updates"
)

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
	next, err := updates.Latest(ctx, webClient(), release)
	console.stop(err == nil)
	if errors.Is(err, updates.ErrNone) {
		err = errors.New(say("u_none", updates.Name()))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", say("u_failed"), err)
	}
	if !updates.Older(now, next.Version) {
		fmt.Println(say("u_newest", now))
		return nil
	}
	if o.check {
		fmt.Println(say("u_ready", next.Version, now))
		return nil
	}
	if !canElevate && !service.Elevated() {
		return errors.New(say("root", service.AsRoot(os.Args[0]+" update")))
	}
	if !o.chosen && !confirm(o, say("u_ask", now, next.Version)) {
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
	console.step(say("u_load", next.Version))
	err = fetch.File(ctx, webClient(), next.Program, file, func(done, total int64) {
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
