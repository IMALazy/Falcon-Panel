package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func init() { RetryDelay = time.Millisecond }

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func get(t *testing.T, h http.HandlerFunc, a Artifact) (string, error) {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	a.URL, a.Algo = srv.URL, "sha256"
	dst := filepath.Join(t.TempDir(), "server.jar")
	err := File(context.Background(), srv.Client(), a, dst, nil)
	entries, _ := os.ReadDir(filepath.Dir(dst))
	if err != nil && len(entries) != 0 {
		t.Fatalf("failed download left %v behind", entries)
	}
	b, _ := os.ReadFile(dst)
	return string(b), err
}

func TestDownload(t *testing.T) {
	got, err := get(t, func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != UserAgent {
			t.Errorf("user agent %q", r.UserAgent())
		}
		w.Write([]byte("jar"))
	}, Artifact{Hash: sum("jar"), Size: 3})
	if err != nil || got != "jar" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestWrongChecksumLeavesNothing(t *testing.T) {
	_, err := get(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("evil")) }, Artifact{Hash: sum("jar")})
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("got %v", err)
	}
}

func TestMissingChecksumRefused(t *testing.T) {
	if _, err := get(t, func(w http.ResponseWriter, _ *http.Request) {}, Artifact{}); err == nil {
		t.Fatal("accepted")
	}
}

func TestRetriesBrokenConnection(t *testing.T) {
	var n atomic.Int32
	got, err := get(t, func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Content-Length", "100")
			w.Write([]byte("ja"))
			return
		}
		w.Write([]byte("jar"))
	}, Artifact{Hash: sum("jar")})
	if err != nil || got != "jar" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestNoRetryOn404(t *testing.T) {
	var n atomic.Int32
	_, err := get(t, func(w http.ResponseWriter, _ *http.Request) { n.Add(1); w.WriteHeader(404) }, Artifact{Hash: sum("jar")})
	if !NotFound(err) || n.Load() != 1 {
		t.Fatalf("%v after %d requests", err, n.Load())
	}
}

func TestKeyStaysWithCurseForge(t *testing.T) {
	seen := map[string]string{}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	other := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) // another host name
	mux.HandleFunc("/cdn", func(w http.ResponseWriter, r *http.Request) {
		seen["cdn"] = r.Header.Get("x-api-key")
		http.Redirect(w, r, other+"/file", http.StatusFound)
	})
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		seen["file"] = r.Header.Get("x-api-key")
		w.Write([]byte("jar"))
	})
	old := keyHost
	defer func() { keyHost = old }()
	keyHost = func(h string) bool { return h == "127.0.0.1" }
	a := Artifact{URL: srv.URL + "/cdn", Algo: "sha256", Hash: sum("jar"), APIKey: "rahasia"}
	if err := File(context.Background(), srv.Client(), a, filepath.Join(t.TempDir(), "x"), nil); err != nil {
		t.Fatal(err)
	}
	if seen["cdn"] != "rahasia" || seen["file"] != "" {
		t.Fatalf("%q", seen)
	}
	a.URL = other + "/file"
	File(context.Background(), srv.Client(), a, filepath.Join(t.TempDir(), "x"), nil)
	if seen["file"] != "" {
		t.Fatal("the key went to a foreign host")
	}
	for h, want := range map[string]bool{"api.curseforge.com": true, "edge.forgecdn.net": true, "evilforgecdn.net": false, "forgecdn.net.evil.com": false} {
		if old(h) != want {
			t.Errorf("%s: %v", h, !want)
		}
	}
}
