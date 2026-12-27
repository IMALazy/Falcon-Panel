package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"falcon-panel/internal/node"
)

func TestAlerts(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	path := "/api/servers/" + id + "/alert"

	var mu sync.Mutex
	var got []alertMessage
	fail := 0
	hook := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m alertMessage
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		defer mu.Unlock()
		if fail > 0 {
			fail--
			w.WriteHeader(500)
			return
		}
		got = append(got, m)
	}))
	defer hook.Close()

	// The real client refuses the panel's own network.
	e.want(400, "bad_webhook", "PUT", path, fmt.Sprintf(`{"url":%q}`, hook.URL))
	for _, u := range []string{"http://example.com/x", "file:///etc/passwd", "https://a:b@example.com/", "x"} {
		e.want(400, "bad_webhook", "PUT", path, fmt.Sprintf(`{"url":%q}`, u))
	}
	e.p.alerts, e.p.alertRetry = hook.Client(), time.Millisecond

	e.crash = &node.Crash{At: 5, Reason: "crashed"}
	e.p.lookForCrashes(context.Background())
	if len(got) != 0 {
		t.Fatal("alerts are off, yet something was sent")
	}
	fail = 1
	if out := e.want(502, "webhook_failed", "PUT", path, fmt.Sprintf(`{"url":%q}`, hook.URL+"/secret")); out["detail"] != "HTTP 500" {
		t.Fatal(out)
	}
	if out := e.want(200, "", "GET", path, ""); out["host"] != "" {
		t.Fatal("an address that does not work was kept")
	}
	e.want(204, "", "PUT", path, fmt.Sprintf(`{"url":%q,"lang":"id"}`, hook.URL+"/secret"))
	if len(got) != 1 || got[0].Event != "test" {
		t.Fatalf("%+v", got)
	}
	if out := e.want(200, "", "GET", path, ""); out["host"] != "127.0.0.1" || len(out) != 2 || strings.Contains(fmt.Sprint(out), "secret") {
		t.Fatal(out)
	}

	look := func() { e.p.lookForCrashes(context.Background()) }
	look() // the crash from before is old news
	look()
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	e.crash = &node.Crash{At: 9, Reason: "out_of_memory", Again: true}
	fail = 2
	look()
	look()
	if len(got) != 2 || got[1].Event != "crash" || !strings.Contains(got[1].Text, "RAM tidak cukup. Falcon sedang menyalakannya lagi.") {
		t.Fatalf("%+v", got)
	}
	e.crash = nil // the machine was restarted
	look()
	e.crash = &node.Crash{At: 12, Reason: "crashed"}
	fail = 100
	look()
	e.want(204, "", "PUT", path, `{"url":""}`)
	fail = 0
	e.crash = &node.Crash{At: 15, Reason: "crashed"}
	look()
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}

	list, _ := e.p.Store.Activities(context.Background(), "", 0, 20)
	log := fmt.Sprint(list)
	if strings.Contains(log, "secret") || !strings.Contains(log, "alert_failed") {
		t.Fatal(log)
	}
}

func TestPublicOnly(t *testing.T) {
	for a, ok := range map[string]bool{
		"1.1.1.1:443": true, "[2606:4700::1111]:443": true,
		"127.0.0.1:443": false, "10.0.0.1:443": false, "192.168.1.1:443": false, "169.254.169.254:443": false, "100.64.0.1:443": false,
		"0.0.0.0:443": false, "[::1]:443": false, "[::ffff:127.0.0.1]:443": false, "[fd00::1]:443": false, "[fe80::1]:443": false,
	} {
		if (publicOnly("tcp", a, nil) == nil) != ok {
			t.Errorf("%s: allowed is not %v", a, ok)
		}
	}
}

func TestDiscordMessage(t *testing.T) {
	e := setup(t)
	var body string
	e.p.alerts = &http.Client{Transport: tripper(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		return &http.Response{StatusCode: 204, Body: http.NoBody, Request: r}, nil
	})}
	if err := e.p.post(context.Background(), "https://discord.com/api/webhooks/1/x", alertMessage{Text: "@everyone " + strings.Repeat("é", 3000)}); err != nil {
		t.Fatal(err)
	}
	var m struct {
		Content  string
		Mentions struct{ Parse []string } `json:"allowed_mentions"`
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil || len([]rune(m.Content)) != 1900 || m.Mentions.Parse == nil || len(m.Mentions.Parse) != 0 {
		t.Fatal(err, body)
	}
}

type tripper func(*http.Request) (*http.Response, error)

func (f tripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHeldModsStay(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	lib := "lib3"
	e.mods(&lib)
	base := "/api/servers/" + id + "/addons"
	plan := func() string {
		var s []string
		for _, u := range e.want(200, "", "GET", base+"/plan", "")["updates"].([]any) {
			s = append(s, u.(map[string]any)["title"].(string))
		}
		return strings.Join(s, " ")
	}
	e.want(204, "", "PUT", base+"/hold", `{"provider":"modrinth","project":"a","held":true}`)
	e.want(204, "", "PUT", base+"/hold", `{"provider":"modrinth","project":"a","held":true}`)
	if got := plan(); got != "Delta" {
		t.Fatal(got)
	}
	// One that is asked for by name is updated all the same.
	if out := e.want(200, "", "POST", base+"/update", `{"names":["a.jar"]}`); fmt.Sprint(out["updated"]) != "[a.jar]" {
		t.Fatal(out)
	}
	e.want(204, "", "PUT", base+"/hold", `{"provider":"modrinth","project":"a","held":false}`)
	if got := plan(); got != "Alpha Delta" {
		t.Fatal(got)
	}
	e.want(400, "bad_request", "PUT", base+"/hold", `{"provider":"x","project":"a","held":true}`)
}

func TestIconIsOnlyAPicture(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	e.kind = "paper"
	for name, want := range map[string]string{"image/png": "image/png", "text/html": "application/json", "image/svg+xml": "application/json"} {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/servers/"+id+"/addons/icon?folder=..&name="+strings.ReplaceAll(name, "+", "%2B"), nil)
		res, err := e.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if got := res.Header.Get("Content-Type"); got != want || string(b) != "plugins" {
			t.Errorf("%s: %s %s", name, got, b)
		}
	}
}

func TestAlertLanguages(t *testing.T) {
	files, err := filepath.Glob("../../web/src/i18n/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no languages found", err)
	}
	for _, f := range files {
		lang := strings.TrimSuffix(filepath.Base(f), ".json")
		w := alertText[lang]
		if strings.Count(w.test, "%s") != 1 || strings.Count(w.crash, "%s") != 1 || w.again == "" || w.off == "" ||
			strings.Count(w.up+w.down+w.lost, "%s") != 3 || strings.Count(w.schedule, "%s") != 2 || strings.Count(w.backup, "%s") != 2 || strings.Count(w.reason, "%s") != 1 {
			t.Errorf("%s: a text is missing", lang)
		}
		for reason := range alertText["en"].reasons {
			if w.reasons[reason] == "" {
				t.Errorf("%s: no text for %s", lang, reason)
			}
		}
	}
}
