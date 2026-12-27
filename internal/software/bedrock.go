package software

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"falcon-panel/internal/fetch"
)

const Bedrock = "bedrock"

var bedrockFile = regexp.MustCompile(`/bedrock-server-([0-9.]+)\.zip$`)

// bedrockLinks returns the newest version and its download per system. Mojang
// offers no older ones: players' games update by themselves.
func (c *Catalog) bedrockLinks(ctx context.Context) (string, map[string]string, error) {
	type links struct {
		version string
		urls    map[string]string
	}
	l, err := cached(c, "bedrock", func() (links, error) {
		var r struct {
			Result struct {
				Links []struct{ DownloadType, DownloadURL string }
			}
		}
		if err := fetch.JSON(ctx, c.HTTP, c.BedrockURL, &r); err != nil {
			return links{}, err
		}
		out := links{urls: map[string]string{}}
		for _, l := range r.Result.Links {
			goos := map[string]string{"serverBedrockWindows": "windows", "serverBedrockLinux": "linux"}[l.DownloadType]
			m := bedrockFile.FindStringSubmatch(l.DownloadURL)
			if goos != "" && m != nil {
				out.version, out.urls[goos] = m[1], l.DownloadURL
			}
		}
		if len(out.urls) != 2 {
			return out, fmt.Errorf("the Bedrock download list has changed")
		}
		return out, nil
	})
	return l.version, l.urls, err
}

func (c *Catalog) bedrockVersions(ctx context.Context) ([]Version, error) {
	v, _, err := c.bedrockLinks(ctx)
	return []Version{{v, true}}, err
}

func (c *Catalog) bedrockBuild(ctx context.Context, b *Build) error {
	_, urls, err := c.bedrockLinks(ctx)
	if err != nil {
		return err
	}
	b.Jar, b.Native = "", map[string]fetch.Artifact{}
	for goos, u := range urls {
		// The only published checksum is the one the server sends along.
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
		if err != nil {
			return err
		}
		res, err := fetch.Do(c.HTTP, req, "")
		if err != nil {
			return err
		}
		res.Body.Close()
		sum, err := base64.StdEncoding.DecodeString(res.Header.Get("Content-MD5"))
		if res.StatusCode != http.StatusOK || err != nil || len(sum) != 16 {
			return fmt.Errorf("%s did not tell the checksum of Bedrock %s", strings.TrimPrefix(req.URL.Host, "www."), b.Version)
		}
		b.Native[goos] = fetch.Artifact{URL: u, Algo: "md5", Hash: hex.EncodeToString(sum), Size: res.ContentLength}
	}
	return nil
}
