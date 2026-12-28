package panel

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"falcon-panel/internal/updates"
)

func TestFindUpdate(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.p.Language = "id"
	e.admin()
	if out := e.want(200, "", "GET", "/api/bootstrap", ""); out["language"] != "id" {
		t.Errorf("bootstrap: %v", out)
	}
	e.want(409, "no_release", "GET", "/api/update", "")

	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest/download/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/download/v1.10.0/checksums.txt", http.StatusFound)
	})
	mux.HandleFunc("/releases/download/v1.10.0/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "aa  %s\n", updates.Name())
	})
	site := httptest.NewServer(mux)
	defer site.Close()
	e.p.HTTP, e.p.Release = site.Client(), site.URL+"/releases/latest/download"
	for version, newer := range map[string]bool{"1.9.0": true, "1.10.0": false} {
		e.p.Version = version
		out := e.want(200, "", "GET", "/api/update", "")
		if out["latest"] != "1.10.0" || out["newer"] != newer || out["page"] != site.URL+"/releases/tag/v1.10.0" {
			t.Errorf("%s: %v", version, out)
		}
		if c, _ := out["command"].(string); c != "" && !strings.HasSuffix(c, "falcon update") {
			t.Errorf("command %q", c)
		}
	}
	e.p.Release = site.URL + "/gone"
	e.want(502, "update_check_failed", "GET", "/api/update", "")

	e.want(201, "", "POST", "/api/users", `{"username":"ani","password":"rahasia123"}`)
	c := e.browser()
	e.do(c, "POST", "/api/login", `{"username":"ani","password":"rahasia123"}`)
	if got, _ := e.do(c, "GET", "/api/update", ""); got != 403 {
		t.Errorf("not an admin: %d", got)
	}
}
