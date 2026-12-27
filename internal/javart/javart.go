// Package javart installs the Java version a server needs, so nobody has to
// set up Java by hand.
package javart

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sync"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/fetch"
)

var ErrUnavailable = errors.New("no Java download for this machine")

type Manager struct {
	Dir  string
	HTTP *http.Client
	URL  string

	mu    sync.Mutex
	locks map[int]*sync.Mutex
}

func New(dir string, c *http.Client) *Manager {
	return &Manager{Dir: dir, HTTP: c, URL: "https://api.adoptium.net", locks: map[int]*sync.Mutex{}}
}

func platform() (goos, arch string) {
	goos, arch = runtime.GOOS, runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	} else if arch == "arm64" {
		arch = "aarch64"
	}
	if goos == "linux" {
		if m, _ := filepath.Glob("/lib/ld-musl-*"); len(m) > 0 {
			if g, _ := filepath.Glob("/lib*/ld-linux-*"); len(g) == 0 {
				goos = "alpine-linux"
			}
		}
	}
	return
}

func (m *Manager) binary(major int) string {
	name := "java"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(m.Dir, fmt.Sprint(major), "bin", name)
}

// Ensure returns the java program for a major version, downloading it first
// if needed.
func (m *Manager) Ensure(ctx context.Context, major int, p fetch.Progress) (string, error) {
	m.mu.Lock()
	l := m.locks[major]
	if l == nil {
		l = new(sync.Mutex)
		m.locks[major] = l
	}
	m.mu.Unlock()
	l.Lock()
	defer l.Unlock()

	// The program is started from another folder, so the path must be absolute.
	bin, err := filepath.Abs(m.binary(major))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	if err := m.install(ctx, major, p); err != nil {
		return "", fmt.Errorf("install Java %d: %w", major, err)
	}
	if _, err := os.Stat(bin); err != nil {
		return "", fmt.Errorf("install Java %d: %w", major, err)
	}
	return bin, nil
}

func (m *Manager) install(ctx context.Context, major int, p fetch.Progress) error {
	goos, arch := platform()
	var found []struct {
		Binary struct {
			Package struct {
				Name, Link, Checksum string
				Size                 int64
			}
		}
	}
	url := fmt.Sprintf("%s/v3/assets/latest/%d/hotspot?os=%s&architecture=%s&image_type=jre", m.URL, major, goos, arch)
	if err := fetch.JSON(ctx, m.HTTP, url, &found); err != nil && !fetch.NotFound(err) {
		return err
	}
	if len(found) == 0 {
		return fmt.Errorf("%w (%s %s)", ErrUnavailable, goos, arch)
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(m.Dir, ".install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	pkg := found[0].Binary.Package
	file := filepath.Join(tmp, path.Base(pkg.Name))
	if err := fetch.File(ctx, m.HTTP, fetch.Artifact{URL: pkg.Link, Algo: "sha256", Hash: pkg.Checksum, Size: pkg.Size}, file, p); err != nil {
		return err
	}
	out := filepath.Join(tmp, "java")
	if err := os.Mkdir(out, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	f, err := os.Open(file)
	if err == nil {
		err = archive.Extract(f, root, archive.ExtractOptions{Strip: true})
		f.Close()
	}
	root.Close()
	if err != nil {
		return err
	}
	return fetch.Rename(out, filepath.Join(m.Dir, fmt.Sprint(major)))
}
