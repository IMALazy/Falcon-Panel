package node

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

const installerLimit = 20 * time.Minute

// runInstaller lets a mod loader's own installer set up the server. It works
// in a folder of its own, and the result is merged in at the end, so a failed
// update leaves the working version as it was.
func (i *instance) runInstaller(ctx context.Context, java string, b *software.Build, p fetch.Progress) error {
	tmp, err := os.MkdirTemp(i.dir, tempPrefix+"install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	const jar = "installer.jar"
	if err := fetch.File(ctx, i.m.HTTP, b.Installer.Artifact, filepath.Join(tmp, jar), p); err != nil {
		return err
	}
	i.mu.Lock()
	i.progress = &Progress{Step: "loader"}
	i.publish()
	i.mu.Unlock()

	args := append([]string{"-Xmx1024M", "-Djava.awt.headless=true", "-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-jar", jar}, b.Installer.Args...)
	run, err := proc.Start(java, args, tmp, nil, proc.Limits{}, func(line string) {
		i.mu.Lock()
		defer i.mu.Unlock()
		i.feed.line("", line)
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, installerLimit)
	defer cancel()
	select {
	case <-run.Done():
	case <-ctx.Done():
		run.Kill()
		<-run.Done()
		return ctx.Err()
	}
	if c := run.ExitCode(); c != 0 {
		return fmt.Errorf("the installer ended with %w", exitError(c))
	}
	for _, f := range []string{jar, jar + ".log", "installer.log"} {
		os.Remove(filepath.Join(tmp, f))
	}
	if err := findLaunch(tmp, b); err != nil {
		return err
	}
	return merge(tmp, i.dir)
}

// findLaunch works out how to start what the installer made.
func findLaunch(dir string, b *software.Build) error {
	name := "unix_args.txt"
	if runtime.GOOS == "windows" {
		name = "win_args.txt"
	}
	if b.Installer.ArgsDir != "" {
		f := path.Join(b.Installer.ArgsDir, name)
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			b.ArgsFile, b.Jar = f, ""
			return nil
		}
	}
	found, err := filepath.Glob(filepath.Join(dir, b.Installer.JarGlob))
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return errors.New("the installer finished without making a server")
	}
	b.Jar, b.ArgsFile = filepath.Base(found[0]), ""
	return nil
}

// merge moves everything in from over to, replacing files that exist. The
// user's own Java arguments stay.
func merge(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if rel == userArgs {
			if _, err := os.Stat(dst); err == nil {
				return nil
			}
		}
		return fetch.Rename(p, dst)
	})
}
