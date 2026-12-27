package software

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

var ctx = context.Background()

func fake(t *testing.T) *Catalog {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	reply := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, strings.ReplaceAll(body, "$URL", srv.URL)) })
	}
	reply("/manifest", `{"versions":[
		{"id":"26.4.1","type":"release","url":"$URL/v/26","releaseTime":"2026-12-17T14:36:40+00:00"},
		{"id":"26.4.1-rc-4","type":"snapshot","url":"$URL/v/x","releaseTime":"2026-12-16T14:36:40+00:00"},
		{"id":"1.17","type":"release","url":"$URL/v/117","releaseTime":"2021-06-08T00:00:00+00:00"},
		{"id":"1.16.5","type":"release","url":"$URL/v/old","releaseTime":"2021-01-14T00:00:00+00:00"},
		{"id":"1.0","type":"release","url":"$URL/v/old","releaseTime":"2011-11-17T00:00:00+00:00"}]}`)
	server := `"downloads":{"server":{"sha1":"abc","size":7,"url":"$URL/server.jar"}}`
	reply("/v/26", `{"javaVersion":{"majorVersion":25},`+server+`}`)
	reply("/v/117", `{"javaVersion":{"majorVersion":16},`+server+`}`)
	reply("/v/old", `{`+server+`}`)
	reply("/paper", `{"versions":{"1.21":["1.21.11","1.21.9","1.21.10","1.21.11-rc3"],"26.4":["26.4.1"],"1.16":["1.16.5"]}}`)
	build := func(ch string) string {
		return `{"id":91,"channel":"` + ch + `","downloads":{"server:default":{"name":"p.jar","checksums":{"sha256":"ff"},"size":9,"url":"$URL/p.jar"}}}`
	}
	reply("/paper/versions/26.4.1/builds/latest", build("BETA"))
	reply("/paper/versions/1.21.11/builds/latest", build("STABLE"))
	reply("/paper/versions/1.16.5/builds/latest", build("STABLE"))
	reply("/purpur", `{"metadata":{"current":"1.17"},"versions":["1.16.5","1.17","26.4.1"]}`)
	reply("/purpur/26.4.1/latest", `{"build":"2669","md5":"aa"}`)

	c := New(srv.Client())
	c.MojangURL, c.PaperURL, c.PurpurURL = srv.URL+"/manifest", srv.URL+"/paper", srv.URL+"/purpur"
	return c
}

func TestVersions(t *testing.T) {
	c := fake(t)
	for kind, want := range map[string][]Version{
		Vanilla: {{"26.4.1", true}, {"1.17", true}, {"1.16.5", true}},
		Paper:   {{"26.4.1", false}, {"1.21.11", true}, {"1.21.10", true}, {"1.21.9", true}, {"1.16.5", true}},
		Purpur:  {{"26.4.1", false}, {"1.17", true}, {"1.16.5", true}},
	} {
		if got, err := c.Versions(ctx, kind); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %v, %v", kind, got, err)
		}
	}
}

func TestResolve(t *testing.T) {
	c := fake(t)
	for _, tc := range []struct {
		kind, version string
		java          int
		algo, hash    string
	}{
		{Vanilla, "26.4.1", 25, "sha1", "abc"},
		{Vanilla, "1.17", 17, "sha1", "abc"},
		{Vanilla, "1.16.5", 8, "sha1", "abc"},
		{Paper, "26.4.1", 25, "sha256", "ff"},
		{Purpur, "26.4.1", 25, "md5", "aa"},
	} {
		b, err := c.Resolve(ctx, tc.kind, tc.version)
		if err != nil {
			t.Errorf("%s %s: %v", tc.kind, tc.version, err)
			continue
		}
		if b.JavaMajor != tc.java || b.Files[0].Algo != tc.algo || b.Files[0].Hash != tc.hash || b.Files[0].Path != b.Jar {
			t.Errorf("%s %s: got %+v", tc.kind, tc.version, b)
		}
	}
}

func TestResolveRefusesUnlistedVersion(t *testing.T) {
	c := fake(t)
	for _, v := range []string{"", "9.9", "../../x", "1.0", "26.4.1-rc-4"} {
		if _, err := c.Resolve(ctx, Vanilla, v); !errors.Is(err, ErrUnknownVersion) {
			t.Errorf("%q: got %v", v, err)
		}
	}
}

func TestLog4jPatch(t *testing.T) {
	for v, want := range map[string]string{
		"1.6.4": "", "1.7.10": "-Dlog4j.configurationFile=log4j2_17-111.xml", "1.12.2": "-Dlog4j.configurationFile=log4j2_112-116.xml",
		"1.16.5": "-Dlog4j.configurationFile=log4j2_112-116.xml", "1.18": "-Dlog4j2.formatMsgNoLookups=true", "1.21.1": "", "26.1": "",
	} {
		b := Build{Version: v}
		patchLog4j(&b)
		if got := strings.Join(b.JVMArgs, " "); got != want || (strings.Contains(want, ".xml")) != (len(b.Files) == 1) {
			t.Errorf("%s: got %q, %d files", v, got, len(b.Files))
		}
	}
}
