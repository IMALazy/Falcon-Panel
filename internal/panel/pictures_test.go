package panel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPicture(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	png := "\x89PNG\r\n\x1a\n...."
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Go names the picture that redirected, which is no secret.
		if r.Header.Get("Cookie") != "" || strings.Contains(r.Header.Get("Referer"), "panel.example") {
			t.Error("told the site who is looking")
		}
		switch r.URL.Path {
		case "/a.png":
			io.WriteString(w, png)
		case "/moved":
			http.Redirect(w, r, "/a.png", http.StatusFound)
		case "/down":
			http.Redirect(w, r, "http://"+r.Host+"/a.png", http.StatusFound)
		case "/page":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, "<html><script>alert(1)</script>")
		case "/x.svg":
			io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)
		case "/big":
			io.WriteString(w, png+strings.Repeat("x", maxPicture))
		default:
			w.WriteHeader(404)
		}
	}))
	defer site.Close()
	get := func(c *http.Client, u string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/picture?url="+url.QueryEscape(u), nil)
		req.Header.Set("Referer", "https://panel.example/")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, string(b)
	}
	if res, _ := get(e.c, site.URL+"/a.png"); res.StatusCode != 404 {
		t.Fatalf("reached the panel's own network: %d", res.StatusCode)
	}
	redirects := e.p.pictures.CheckRedirect
	e.p.pictures = site.Client()
	e.p.pictures.CheckRedirect = redirects
	for path, want := range map[string]int{"/a.png": 200, "/moved": 200, "/down": 404, "/page": 404, "/x.svg": 404, "/big": 404, "/none": 404} {
		res, b := get(e.c, site.URL+path)
		if res.StatusCode != want || want == 200 && (b != png || res.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(res.Header.Get("Content-Security-Policy"), "sandbox")) {
			t.Errorf("%s: %d %v", path, res.StatusCode, res.Header)
		}
	}
	for _, u := range []string{"http://example.com/a.png", "file:///etc/passwd", ""} {
		if res, _ := get(e.c, u); res.StatusCode != 400 {
			t.Errorf("%q: %d", u, res.StatusCode)
		}
	}
	if res, _ := get(e.browser(), site.URL+"/a.png"); res.StatusCode != 401 {
		t.Errorf("without signing in: %d", res.StatusCode)
	}
}
