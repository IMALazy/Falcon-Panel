package panel

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"falcon-panel/internal/node"
)

// curse points the panel at a pretend CurseForge that accepts one key.
func (e *env) curse() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version_files": // Modrinth
			io.WriteString(w, "{}")
		case r.Header.Get("x-api-key") != "benar" && r.URL.Path != "/v1/games/432":
			w.WriteHeader(403)
		case r.URL.Path == "/v1/games/432":
			// The key is only sent to CurseForge's own hosts, so it cannot
			// be seen here; the address stands in for it.
			w.WriteHeader(200)
			io.WriteString(w, "{}")
		}
	}))
	e.Cleanup(srv.Close)
	e.p.Modrinth.HTTP, e.p.Modrinth.URL = srv.Client(), srv.URL
	e.p.CurseForge.HTTP, e.p.CurseForge.URL = srv.Client(), srv.URL
}

func TestCurseForgeKey(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.curse()
	if out := e.want(200, "", "GET", "/api/curseforge", ""); out["set"] != false {
		t.Fatal(out)
	}
	e.want(400, "bad_key", "PUT", "/api/curseforge", `{"key":"ada spasi"}`)

	// What was learned without a key is incomplete.
	list := []node.Addon{{Name: "a.jar", SHA512: "aa"}}
	e.p.identify(context.Background(), list)
	if len(e.p.identified) != 1 {
		t.Fatal("not remembered")
	}
	e.want(204, "", "PUT", "/api/curseforge", `{"key":"$2a$10$rahasia"}`)
	if len(e.p.identified) != 0 {
		t.Fatal("files identified without CurseForge are still remembered")
	}
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/curseforge", nil)
	res, err := e.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); strings.Contains(string(b), "rahasia") || !strings.Contains(string(b), "true") {
		t.Fatalf("got %s", b)
	}
	list2, _ := e.p.Store.Activities(context.Background(), "", 0, 5)
	for _, a := range list2 {
		if strings.Contains(a.Detail, "rahasia") {
			t.Fatal("the key is in the activity log")
		}
	}
	c, _ := e.guest()
	if got, _ := e.do(c, "PUT", "/api/curseforge", `{"key":""}`); got != 403 {
		t.Fatalf("an ordinary user could change the key: %d", got)
	}
}
