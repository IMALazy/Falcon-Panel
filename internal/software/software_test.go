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

	reply("/fabric/game", `[{"version":"26.4.1","stable":true},{"version":"26.4.1-rc-4","stable":false},{"version":"1.16.5","stable":true}]`)
	reply("/fabric/loader/26.4.1", `[{"loader":{"version":"0.21.0","stable":false}},{"loader":{"version":"0.20.1","stable":true}},{"loader":{"version":"0.19.0","stable":true}}]`)
	reply("/fabric/installer", `[{"version":"2.0.1","stable":true}]`)
	reply("/maven/net/fabricmc/fabric-installer/2.0.1/fabric-installer-2.0.1.jar.sha256", "fa")
	reply("/forge/maven-metadata.json", `{"1.4.7":["1.4.7-6"],"1.7.10":["1.7.10-10.13.4.1614-1.7.10"],"1.7.10_pre4":["x"],"1.16.5":["1.16.5-36.2.34","1.16.5-36.2.42"],"26.4.1":["26.4.1-68.0.1","26.4.1-68.0.2"]}`)
	reply("/forge/promotions_slim.json", `{"promos":{"1.7.10-recommended":"10.13.4.1614","1.16.5-recommended":"36.2.34","1.16.5-latest":"36.2.42","26.4.1-latest":"68.0.2"}}`)
	for _, v := range []string{"1.7.10-10.13.4.1614-1.7.10", "1.16.5-36.2.34", "1.16.5-36.2.42", "26.4.1-68.0.2"} {
		reply("/maven/net/minecraftforge/forge/"+v+"/forge-"+v+"-installer.jar.sha1", "f0")
	}
	reply("/maven/api/maven/versions/releases/net/neoforged/neoforge", `{"versions":["0.25w14craftmine.5-beta","20.2.93","21.0.167","21.1.268","21.1.269","26.1.0.0-alpha.1+snapshot-1","26.4.0.34-beta","26.4.1.6-beta","26.4.1.7-beta"]}`)
	reply("/maven/releases/net/neoforged/neoforge/26.4.1.7-beta/neoforge-26.4.1.7-beta-installer.jar.sha256", "ne")
	mux.HandleFunc("/bedrock", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"result":{"links":[{"downloadType":"serverBedrockWindows","downloadUrl":"%[1]s/w/bedrock-server-1.26.71.1.zip"},{"downloadType":"serverBedrockLinux","downloadUrl":"%[1]s/l/bedrock-server-1.26.71.1.zip"},{"downloadType":"serverJar","downloadUrl":"x"}]}}`, srv.URL)
	})
	for _, p := range []string{"/w/", "/l/"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-MD5", "0HmaVja8jMJjofFNAC2Dbw==")
			w.Header().Set("Content-Length", "93")
		})
	}
	c := New(srv.Client())
	c.BedrockURL = srv.URL + "/bedrock"
	c.FabricMeta, c.FabricMaven, c.ForgeFiles, c.ForgeMaven, c.NeoForgeMaven = srv.URL+"/fabric", srv.URL+"/maven", srv.URL+"/forge", srv.URL+"/maven", srv.URL+"/maven"
	c.MojangURL, c.PaperURL, c.PurpurURL = srv.URL+"/manifest", srv.URL+"/paper", srv.URL+"/purpur"
	return c
}

func TestVersions(t *testing.T) {
	c := fake(t)
	for kind, want := range map[string][]Version{
		Vanilla:  {{"26.4.1", true}, {"1.17", true}, {"1.16.5", true}},
		Paper:    {{"26.4.1", false}, {"1.21.11", true}, {"1.21.10", true}, {"1.21.9", true}, {"1.16.5", true}},
		Purpur:   {{"26.4.1", false}, {"1.17", true}, {"1.16.5", true}},
		Fabric:   {{"26.4.1", true}, {"1.16.5", true}},
		Forge:    {{"26.4.1", false}, {"1.16.5", true}, {"1.7.10", true}},
		NeoForge: {{"26.4.1", false}, {"26.4", false}, {"1.21.1", true}, {"1.21", true}, {"1.20.2", true}},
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

func TestLoaders(t *testing.T) {
	c := fake(t)
	for _, tc := range []struct{ kind, version, loader, number, hash, args, dir string }{
		{Fabric, "26.4.1", "", "0.20.1", "fa", "server -mcversion 26.4.1 -loader 0.20.1 -downloadMinecraft", ""},
		{Fabric, "26.4.1", "0.19.0", "0.19.0", "fa", "server -mcversion 26.4.1 -loader 0.19.0 -downloadMinecraft", ""},
		{Forge, "1.16.5", "", "36.2.34", "f0", "--installServer", "libraries/net/minecraftforge/forge/1.16.5-36.2.34"},
		{Forge, "1.16.5", "36.2.42", "36.2.42", "f0", "--installServer", "libraries/net/minecraftforge/forge/1.16.5-36.2.42"},
		{Forge, "26.4.1", "", "68.0.2", "f0", "--installServer", "libraries/net/minecraftforge/forge/26.4.1-68.0.2"},
		{NeoForge, "26.4.1", "", "26.4.1.7-beta", "ne", "--installServer", "libraries/net/neoforged/neoforge/26.4.1.7-beta"},
	} {
		b, err := c.ResolveLoader(ctx, tc.kind, tc.version, tc.loader)
		if err != nil {
			t.Errorf("%s %s: %v", tc.kind, tc.version, err)
			continue
		}
		i := b.Installer
		if b.Number != tc.number || i.Hash != tc.hash || strings.Join(i.Args, " ") != tc.args || i.ArgsDir != tc.dir {
			t.Errorf("%s %s: %+v %+v", tc.kind, tc.version, b, i)
		}
	}
	for _, tc := range [][3]string{{Fabric, "26.4.1", "9"}, {Forge, "1.16.5", "36"}, {NeoForge, "26.4.1", "../x"}} {
		if _, err := c.ResolveLoader(ctx, tc[0], tc[1], tc[2]); !errors.Is(err, ErrUnknownVersion) {
			t.Errorf("%v: %v", tc, err)
		}
	}
}

func TestBedrock(t *testing.T) {
	c := fake(t)
	v, err := c.Versions(ctx, Bedrock)
	if err != nil || len(v) != 1 || v[0].ID != "1.26.71.1" {
		t.Fatalf("%v %v", v, err)
	}
	b, err := c.Resolve(ctx, Bedrock, v[0].ID)
	if a := b.Native["linux"]; err != nil || a.Algo != "md5" || a.Hash != "d0799a5636bc8cc263a1f14d002d836f" || a.Size != 93 || !strings.Contains(a.URL, "/l/") || b.JavaMajor != 0 {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestLoaderVersions(t *testing.T) {
	c := fake(t)
	for _, tc := range []struct {
		kind, version string
		want          []Loader
	}{
		{Fabric, "26.4.1", []Loader{{"0.21.0", false}, {"0.20.1", true}, {"0.19.0", false}}},
		{Forge, "1.16.5", []Loader{{"36.2.42", false}, {"36.2.34", true}}},
		{Forge, "1.7.10", []Loader{{"10.13.4.1614", true}}},
		{NeoForge, "1.21.1", []Loader{{"21.1.269", true}, {"21.1.268", false}}},
	} {
		got, err := c.Loaders(ctx, tc.kind, tc.version)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s %s: got %v, %v", tc.kind, tc.version, got, err)
		}
		// Whatever is offered can also be installed.
		for _, l := range got {
			b := Build{Kind: tc.kind, Version: tc.version}
			err := map[string]func(context.Context, *Build, string) error{Fabric: c.fabricBuild, Forge: c.forgeBuild, NeoForge: c.neoforgeBuild}[tc.kind](ctx, &b, l.ID)
			if errors.Is(err, ErrUnknownVersion) {
				t.Errorf("%s %s is offered but unknown", tc.kind, l.ID)
			}
		}
	}
	for _, k := range []string{Forge, NeoForge, Paper} {
		if _, err := c.Loaders(ctx, k, "9.9"); !errors.Is(err, ErrUnknownVersion) {
			t.Errorf("%s: %v", k, err)
		}
	}
}
