// Package fetch downloads files and refuses to keep any that do not match
// their published checksum.
package fetch

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// UserAgent identifies Falcon. PaperMC and Modrinth reject generic agents.
var UserAgent = "falcon-panel/dev"

var ErrChecksum = errors.New("checksum mismatch")

type Artifact struct {
	URL  string `json:"url"`
	Algo string `json:"algo"` // md5, sha1, sha256 or sha512
	Hash string `json:"hash"`
	Size int64  `json:"size,omitempty"`
	// APIKey is sent to CurseForge's hosts, and to nobody else.
	APIKey string `json:"api_key,omitempty"`
}

// keyHost says whether a host may see the CurseForge key.
var keyHost = func(host string) bool {
	return host == "api.curseforge.com" || host == "forgecdn.net" || strings.HasSuffix(host, ".forgecdn.net")
}

const keyHeader = "x-api-key"

// guardKey is a copy of c that drops the key when a redirect leaves
// CurseForge, and never follows one from https to http.
func guardKey(c *http.Client) *http.Client {
	g := *c
	g.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return errors.New("the download was redirected to an unencrypted address")
		}
		if !keyHost(req.URL.Hostname()) {
			req.Header.Del(keyHeader)
		}
		return nil
	}
	return &g
}

// Do sends a request with Falcon's name, and with key if the host may have it.
func Do(c *http.Client, req *http.Request, key string) (*http.Response, error) {
	req.Header.Set("User-Agent", UserAgent)
	if key != "" && keyHost(req.URL.Hostname()) {
		req.Header.Set(keyHeader, key)
	}
	return guardKey(c).Do(req)
}

type Progress func(done, total int64)

const (
	attempts     = 3
	stallTimeout = 30 * time.Second
)

// RetryDelay is the pause before the second attempt; it doubles after that.
var RetryDelay = time.Second

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("server answered HTTP %d", int(e)) }

func newHash(algo string) (hash.Hash, error) {
	switch algo {
	case "md5":
		return md5.New(), nil
	case "sha1":
		return sha1.New(), nil
	case "sha256":
		return sha256.New(), nil
	case "sha512":
		return sha512.New(), nil
	}
	return nil, fmt.Errorf("unknown checksum type %q", algo)
}

// File downloads a to dst. dst appears only once the checksum has matched.
func File(ctx context.Context, c *http.Client, a Artifact, dst string, p Progress) error {
	if a.Hash == "" {
		return fmt.Errorf("%s has no checksum", a.URL)
	}
	var err error
	for i := range attempts {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(RetryDelay << (i - 1)):
			}
		}
		if err = once(ctx, c, a, dst, p); err == nil || ctx.Err() != nil {
			break
		}
		var se statusError
		if errors.As(err, &se) && se >= 400 && se < 500 && se != 429 {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", filepath.Base(dst), err)
	}
	return nil
}

func once(ctx context.Context, c *http.Client, a Artifact, dst string, p Progress) (err error) {
	h, err := newHash(a.Algo)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stall := time.AfterFunc(stallTimeout, func() { cancel(errors.New("the download stalled")) })
	defer stall.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	res, err := Do(c, req, a.APIKey)
	if err != nil {
		return cause(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return statusError(res.StatusCode)
	}
	total := a.Size
	if total == 0 {
		total = res.ContentLength
	}

	f, err := os.CreateTemp(filepath.Dir(dst), ".download-*")
	if err != nil {
		return err
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	buf := make([]byte, 64<<10)
	var done int64
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			stall.Reset(stallTimeout)
			h.Write(buf[:n])
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if a.Size > 0 && done > a.Size {
				return fmt.Errorf("%w: file is larger than expected", ErrChecksum)
			}
			if p != nil {
				p(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return cause(ctx, rerr)
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, a.Hash) {
		return ErrChecksum
	}
	if err := f.Chmod(0o644); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return Rename(f.Name(), dst)
}

func cause(ctx context.Context, err error) error {
	if c := context.Cause(ctx); c != nil {
		return c
	}
	return err
}

// Rename retries for a moment: on Windows a virus scanner often holds a file
// that was just written.
func Rename(from, to string) (err error) {
	for i := range 6 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond << i)
	}
	return err
}

// JSON reads a small JSON document.
func JSON(ctx context.Context, c *http.Client, url string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %w", req.URL.Host, statusError(res.StatusCode))
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(into); err != nil {
		return fmt.Errorf("%s sent an unreadable answer: %w", req.URL.Host, err)
	}
	return nil
}

// Text reads a short plain text file, such as a published checksum.
func Text(ctx context.Context, c *http.Client, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %w", req.URL.Host, statusError(res.StatusCode))
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 4096))
	return strings.TrimSpace(string(b)), err
}

// NotFound reports whether err is an HTTP 404.
func NotFound(err error) bool {
	var se statusError
	return errors.As(err, &se) && se == 404
}
