package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShareLog(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	path := "/api/servers/" + e.newServer() + "/share"
	var content, answer string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("sent the session along")
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /1/log":
			var in struct{ Content, Source string }
			json.NewDecoder(r.Body).Decode(&in)
			content = in.Content
			io.WriteString(w, answer)
		case "DELETE /1/log/Ab1":
			if r.Header.Get("Authorization") != "Bearer 0f" {
				w.WriteHeader(403)
				io.WriteString(w, `{"success":false,"error":"Invalid token."}`)
				return
			}
			io.WriteString(w, `{"success":true}`)
		default:
			t.Error(r.Method, r.URL.Path)
		}
	}))
	defer site.Close()
	e.p.logs = logSite{site.Client(), site.URL}

	answer = `{"success":true,"id":"Ab1","url":"https://evil.example/","token":"0f","expires":1777373979}`
	log := "[12:00:00] [Server thread/INFO]: Done \"quoted\" é\n"
	out := e.want(200, "", "POST", path, log)
	if content != log || out["url"] != "https://mclo.gs/Ab1" || out["token"] != "0f" || out["expires"] != 1777373979.0 {
		t.Fatalf("%q %v", content, out)
	}
	if out := e.want(502, "share_failed", "DELETE", path, `{"id":"Ab1","token":"00"}`); out["detail"] != "Invalid token." {
		t.Error(out)
	}
	e.want(204, "", "DELETE", path, `{"id":"Ab1","token":"0f"}`)
	for _, in := range [][2]string{{"../x", "0f"}, {"Ab1", "a b"}, {"", ""}} {
		e.want(400, "bad_request", "DELETE", path, fmt.Sprintf(`{"id":%q,"token":%q}`, in[0], in[1]))
	}

	answer = `{"success":true,"id":"../../x"}`
	e.want(502, "share_failed", "POST", path, "a")
	answer = "<html>"
	e.want(502, "share_failed", "POST", path, "a")
	content = "none"
	e.want(400, "bad_request", "POST", path, " \n")
	e.want(400, "bad_request", "POST", path, strings.Repeat("a", maxShared+1))
	if content != "none" {
		t.Error("sent what it refused")
	}
	site.Close()
	e.want(502, "share_failed", "POST", path, "a")
}
