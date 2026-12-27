package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestLatest(t *testing.T) {
	name := "falcon-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	sums, to := "", ""
	mux := http.NewServeMux()
	mux.HandleFunc("/r/latest/download/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		if to == "" {
			fmt.Fprint(w, sums)
			return
		}
		http.Redirect(w, r, to, http.StatusFound)
	})
	mux.HandleFunc("/r/download/v1.10.0/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/storage/123/abc", http.StatusFound) // as GitHub does
	})
	mux.HandleFunc("/storage/123/abc", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, sums) })
	s := httptest.NewServer(mux)
	defer s.Close()
	get := func() (*offer, error) { return latest(t.Context(), http.DefaultClient, s.URL+"/r/latest/download") }

	to, sums = "/r/download/v1.10.0/checksums.txt", "aa  falcon-other\nbb *"+name+"\n"
	got, err := get()
	if err != nil || got.version != "1.10.0" || got.program.Hash != "bb" || got.program.URL != s.URL+"/r/download/v1.10.0/"+name {
		t.Fatalf("%+v %v", got, err)
	}
	sums = "aa  falcon-other\n"
	if _, err := get(); err == nil || !strings.Contains(err.Error(), name) {
		t.Errorf("no program for this computer: %v", err)
	}
	to = ""
	if _, err := get(); err == nil {
		t.Error("an answer without a version was accepted")
	}
	to = "ftp://127.0.0.1/r/download/v2.0.0/checksums.txt"
	if _, err := get(); err == nil {
		t.Error("another kind of address was followed")
	}
}
