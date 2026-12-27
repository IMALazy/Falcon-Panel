package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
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

// mods points the panel at a pretend Modrinth and puts four mods on every
// server. The new version of "a" needs "lib", that of "b" clashes with "d", and
// "c" may only be downloaded by hand.
func (e *env) mods(lib *string) {
	version := func(project, id, number, url, more string) string {
		return fmt.Sprintf(`{"id":%q,"project_id":%q,"version_number":%q,"version_type":"release","date_published":"2026-0%s-01T00:00:00Z","game_versions":["1.21.1"],"files":[{"url":%q,"filename":"%s.jar","primary":true}],"dependencies":[%s]}`,
			id, project, number, number, url, id, more)
	}
	site := "https://cdn.modrinth.com/"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version_files":
			// The installed "d" already lacks something, which is not news.
			fmt.Fprintf(w, `{"ha":%s,"hb":%s,"hc":%s,"hd":%s}`, version("a", "a1", "1", site, ""), version("b", "b1", "1", site, ""), version("c", "c1", "1", site, ""), version("d", "d1", "1", site, need("absent")))
		case "/version_files/update":
			fmt.Fprintf(w, `{"ha":%s,"hb":%s,"hc":%s,"hd":%s}`, version("a", "a2", "2", site+"a2", need("lib")),
				version("b", "b2", "2", site+"b2", `{"project_id":"d","dependency_type":"incompatible"}`),
				version("c", "c2", "2", "https://elsewhere.example/c2", ""), version("d", "d2", "2", site+"d2", need("absent")))
		case "/projects":
			var ids []string
			json.Unmarshal([]byte(r.FormValue("ids")), &ids)
			var out []map[string]string
			for _, id := range ids {
				title := map[string]string{"a": "Alpha", "b": "Beta", "c": "Gamma", "d": "Delta", "lib": "Library"}[id]
				out = append(out, map[string]string{"id": id, "slug": id, "title": title})
			}
			json.NewEncoder(w).Encode(out)
		case "/project/lib/version":
			fmt.Fprintf(w, "[%s]", version("lib", *lib, "3", site+*lib, ""))
		default:
			w.WriteHeader(404)
		}
	}))
	e.Cleanup(srv.Close)
	e.p.Modrinth.HTTP, e.p.Modrinth.URL = srv.Client(), srv.URL
	e.kind, e.state = "fabric", "offline"
	for _, n := range []string{"a", "b", "c", "d"} {
		e.addons = append(e.addons, node.Addon{Name: n + ".jar", Enabled: true, SHA512: "h" + n})
	}
}

func need(project string) string {
	return fmt.Sprintf(`{"project_id":%q,"dependency_type":"required"}`, project)
}

func TestUpdatePlan(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	lib := "lib3"
	e.mods(&lib)
	base := "/api/servers/" + id + "/addons"
	e.calls = nil
	plan := e.want(200, "", "GET", base+"/plan", "")
	rows := func(key string, fields ...string) string {
		var out []string
		for _, x := range plan[key].([]any) {
			var s []string
			for _, f := range fields {
				s = append(s, fmt.Sprint(x.(map[string]any)[f]))
			}
			out = append(out, strings.Join(s, " "))
		}
		return strings.Join(out, ", ")
	}
	if got := rows("updates", "name", "title", "from", "to"); got != "a.jar Alpha 1 2, d.jar Delta 1 2" {
		t.Error(got)
	}
	if got := rows("added", "title", "version"); got != "Library 3" {
		t.Error(got)
	}
	if got := rows("skipped", "title", "reason", "detail"); got != "Beta addon_conflict Delta, Gamma download_blocked <nil>" {
		t.Error(got)
	}
	if len(e.calls) != 0 {
		t.Fatalf("a plan changed something: %v", e.calls)
	}

	// Something else would be installed than what was shown.
	lib = "lib4"
	agreed := fmt.Sprintf(`{"backup":true,"plan":%q}`, plan["token"])
	e.want(409, "plan_changed", "POST", base+"/update", agreed)
	if len(e.calls) != 0 {
		t.Fatalf("a refused plan changed something: %v", e.calls)
	}
	lib = "lib3"
	out := e.want(200, "", "POST", base+"/update", agreed)
	if fmt.Sprint(out["updated"], out["added"], len(out["skipped"].([]any))) != "[a.jar d.jar] [Library] 2" {
		t.Fatal(out)
	}
	if len(e.calls) != 2 || !strings.HasPrefix(e.calls[0], "POST /servers/"+id+"/backups ") {
		t.Fatalf("no backup before the update: %v", e.calls)
	}
	var sent node.AddonInstall
	_, body, _ := strings.Cut(e.calls[1], "/addons ")
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range sent.Files {
		got[f.Name] = f.Replaces
	}
	if want := map[string]string{"a2.jar": "a.jar", "d2.jar": "d.jar", "lib3.jar": ""}; !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}

	// One that cannot be updated says why.
	e.want(409, "download_blocked", "POST", base+"/update", `{"names":["c.jar"]}`)
	if out := e.want(409, "addon_conflict", "POST", base+"/update", `{"names":["b.jar"]}`); out["detail"] != "Delta" {
		t.Fatal(out)
	}
}

func TestRestoreCanSaveFirst(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	base := "/servers/" + id + "/backups"
	e.calls = nil
	e.want(204, "", "POST", "/api"+base+"/x/restore", "")
	e.want(204, "", "POST", "/api"+base+"/x/restore?save=1", "")
	if len(e.calls) != 3 || !strings.HasPrefix(e.calls[0], "POST "+base+"/x/restore") || !strings.HasPrefix(e.calls[1], "POST "+base+" ") || !strings.Contains(e.calls[1], `"wait":true`) || !strings.HasPrefix(e.calls[2], "POST "+base+"/x/restore") {
		t.Fatalf("got %q", e.calls)
	}
}
