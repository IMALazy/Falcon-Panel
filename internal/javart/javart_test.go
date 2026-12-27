package javart

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func fake(t *testing.T, body []byte, sum string) (*Manager, *atomic.Int32) {
	var hits atomic.Int32
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/v3/assets/latest/25/hotspot", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `[{"binary":{"package":{"name":"jre.zip","link":"%s/jre.zip","checksum":"%s","size":%d}}}]`, srv.URL, sum, len(body))
	})
	mux.HandleFunc("/v3/assets/latest/8/hotspot", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "[]") })
	mux.HandleFunc("/jre.zip", func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.Write(body) })
	m := New(t.TempDir(), srv.Client())
	m.URL = srv.URL
	return m, &hits
}

func jre() []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range []string{"jdk/bin/java", "jdk/bin/java.exe"} {
		w, _ := z.Create(n)
		io.WriteString(w, "x")
	}
	z.Close()
	return b.Bytes()
}

func TestEnsureDownloadsOnce(t *testing.T) {
	b := jre()
	m, hits := fake(t, b, fmt.Sprintf("%x", sha256.Sum256(b)))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			p, err := m.Ensure(context.Background(), 25, nil)
			if err != nil {
				t.Error(err)
			} else if _, err := os.Stat(p); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("downloaded %d times", hits.Load())
	}
	if e, _ := os.ReadDir(m.Dir); len(e) != 1 {
		t.Fatalf("temporary files left: %v", e)
	}
}

func TestEnsureReturnsAbsolutePath(t *testing.T) {
	t.Chdir(t.TempDir())
	b := jre()
	m, _ := fake(t, b, fmt.Sprintf("%x", sha256.Sum256(b)))
	m.Dir = "java"
	if p, err := m.Ensure(context.Background(), 25, nil); err != nil || !filepath.IsAbs(p) {
		t.Fatalf("got %q, %v", p, err)
	}
}

func TestEnsureUnavailable(t *testing.T) {
	m, _ := fake(t, nil, "")
	if _, err := m.Ensure(context.Background(), 8, nil); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
}
