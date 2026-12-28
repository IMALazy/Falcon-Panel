package updates

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatest(t *testing.T) {
	name := Name()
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
	get := func() (*Offer, error) { return Latest(t.Context(), http.DefaultClient, s.URL+"/r/latest/download") }

	to, sums = "/r/download/v1.10.0/checksums.txt", "aa  falcon-other\nbb *"+name+"\n"
	got, err := get()
	if err != nil || got.Version != "1.10.0" || got.Program.Hash != "bb" || got.Program.URL != s.URL+"/r/download/v1.10.0/"+name {
		t.Fatalf("%+v %v", got, err)
	}
	sums = "aa  falcon-other\n"
	if _, err := get(); !errors.Is(err, ErrNone) {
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

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.0.0", "1.1.0", true}, {"1.9.0", "1.10.0", true}, {"1.1.0", "1.1.0", false}, {"1.1", "1.1.0", false}, {"2.0.0", "1.9.9", false}, {"dev", "1.0.0", true}, {"1.0.0", "dev", false}} {
		if Older(c.a, c.b) != c.want {
			t.Errorf("%v", c)
		}
	}
}
