package software

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"falcon-panel/internal/fetch"
)

type manifest struct {
	Versions []struct {
		ID, Type, URL string
		ReleaseTime   time.Time
	}
}

func (c *Catalog) manifest(ctx context.Context) (*manifest, error) {
	return cached(c, "mojang", func() (*manifest, error) {
		m := new(manifest)
		return m, fetch.JSON(ctx, c.HTTP, c.MojangURL, m)
	})
}

type mojangVersion struct {
	Downloads struct {
		Server *struct {
			SHA1, URL string
			Size      int64
		}
	}
	JavaVersion struct{ MajorVersion int }
}

func (c *Catalog) mojangVersion(ctx context.Context, id string) (*mojangVersion, error) {
	m, err := c.manifest(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range m.Versions {
		if v.ID == id {
			return cached(c, "mojang/"+id, func() (*mojangVersion, error) {
				d := new(mojangVersion)
				return d, fetch.JSON(ctx, c.HTTP, v.URL, d)
			})
		}
	}
	return nil, ErrUnknownVersion
}

func (c *Catalog) javaMajor(ctx context.Context, id string) (int, error) {
	d, err := c.mojangVersion(ctx, id)
	if err != nil {
		return 0, err
	}
	switch n := d.JavaVersion.MajorVersion; n {
	case 0:
		return 8, nil // very old versions do not say
	case 16:
		return 17, nil // 16 is no longer maintained; 1.17 runs on 17
	default:
		return n, nil
	}
}

// 1.2.5 is the first version Mojang offers a server download for.
var firstServer = time.Date(2012, 3, 29, 0, 0, 0, 0, time.UTC)

func (c *Catalog) vanillaVersions(ctx context.Context) ([]Version, error) {
	m, err := c.manifest(ctx)
	if err != nil {
		return nil, err
	}
	out := []Version{}
	for _, v := range m.Versions {
		if v.Type == "release" && !v.ReleaseTime.Before(firstServer) {
			out = append(out, Version{v.ID, true})
		}
	}
	return out, nil
}

func (c *Catalog) vanillaBuild(ctx context.Context, b *Build) error {
	d, err := c.mojangVersion(ctx, b.Version)
	if err != nil {
		return err
	}
	s := d.Downloads.Server
	if s == nil {
		return fmt.Errorf("Minecraft %s has no server download", b.Version)
	}
	b.Files = []File{{b.Jar, fetch.Artifact{URL: s.URL, Algo: "sha1", Hash: s.SHA1, Size: s.Size}}}
	return nil
}

type paperBuild struct {
	ID        int
	Channel   string
	Downloads map[string]struct {
		Name, URL string
		Size      int64
		Checksums struct{ SHA256 string }
	}
}

// paperLatest is the newest build of a version of Paper or Velocity.
func (c *Catalog) paperLatest(ctx context.Context, project, version string) (*paperBuild, error) {
	b := new(paperBuild)
	return b, fetch.JSON(ctx, c.HTTP, project+"/versions/"+url.PathEscape(version)+"/builds/latest", b)
}

func (c *Catalog) paperVersions(ctx context.Context) ([]Version, error) {
	var p struct{ Versions map[string][]string }
	if err := fetch.JSON(ctx, c.HTTP, c.PaperURL, &p); err != nil {
		return nil, err
	}
	out := []Version{}
	for _, group := range p.Versions {
		for _, id := range group {
			if !strings.Contains(id, "-") { // -rc and -pre builds
				out = append(out, Version{id, true})
			}
		}
	}
	sortNewestFirst(out)
	// Paper serves brand-new Minecraft versions as beta for a few weeks. Mark
	// those, so beginners are offered a stable one first.
	for i := range out[:min(len(out), 6)] {
		b, err := c.paperLatest(ctx, c.PaperURL, out[i].ID)
		if err != nil {
			return nil, err
		}
		if b.Channel == "STABLE" || b.Channel == "RECOMMENDED" {
			break
		}
		out[i].Stable = false
	}
	return out, nil
}

func (c *Catalog) paperBuild(ctx context.Context, b *Build) error {
	return c.paperFile(ctx, c.PaperURL, b)
}

func (c *Catalog) paperFile(ctx context.Context, project string, b *Build) error {
	p, err := c.paperLatest(ctx, project, b.Version)
	if err != nil {
		return err
	}
	d, ok := p.Downloads["server:default"]
	if !ok {
		return fmt.Errorf("%s %s has no download", b.Kind, b.Version)
	}
	b.Number = fmt.Sprint(p.ID)
	b.Files = []File{{b.Jar, fetch.Artifact{URL: d.URL, Algo: "sha256", Hash: d.Checksums.SHA256, Size: d.Size}}}
	return nil
}

func (c *Catalog) velocityVersions(ctx context.Context) ([]Version, error) {
	var p struct{ Versions map[string][]string }
	if err := fetch.JSON(ctx, c.HTTP, c.VelocityURL, &p); err != nil {
		return nil, err
	}
	out := []Version{}
	for _, group := range p.Versions {
		for _, id := range group {
			// A snapshot is what Velocity calls the version in the making.
			if name, snapshot := strings.CutSuffix(id, "-SNAPSHOT"); !snapshot || !slices.Contains(group, name) {
				out = append(out, Version{id, !snapshot})
			}
		}
	}
	slices.SortFunc(out, func(a, b Version) int {
		return compareVersions(strings.TrimSuffix(b.ID, "-SNAPSHOT"), strings.TrimSuffix(a.ID, "-SNAPSHOT"))
	})
	return out, nil
}

func (c *Catalog) velocityBuild(ctx context.Context, b *Build) error {
	var v struct {
		Version struct {
			Java struct{ Version struct{ Minimum int } }
		}
	}
	if err := fetch.JSON(ctx, c.HTTP, c.VelocityURL+"/versions/"+url.PathEscape(b.Version), &v); err != nil {
		return err
	}
	b.JavaMajor = max(21, v.Version.Java.Version.Minimum)
	return c.paperFile(ctx, c.VelocityURL, b)
}

func (c *Catalog) purpurVersions(ctx context.Context) ([]Version, error) {
	var p struct {
		Metadata struct{ Current string }
		Versions []string
	}
	if err := fetch.JSON(ctx, c.HTTP, c.PurpurURL, &p); err != nil {
		return nil, err
	}
	out := []Version{}
	for _, id := range p.Versions {
		// "current" is the newest version Purpur itself recommends.
		out = append(out, Version{id, p.Metadata.Current == "" || compareVersions(id, p.Metadata.Current) <= 0})
	}
	sortNewestFirst(out)
	return out, nil
}

func (c *Catalog) purpurBuild(ctx context.Context, b *Build) error {
	var p struct{ Build, MD5 string }
	base := c.PurpurURL + "/" + url.PathEscape(b.Version)
	if err := fetch.JSON(ctx, c.HTTP, base+"/latest", &p); err != nil {
		return err
	}
	b.Number = p.Build
	b.Files = []File{{b.Jar, fetch.Artifact{URL: base + "/" + url.PathEscape(p.Build) + "/download", Algo: "md5", Hash: p.MD5}}}
	return nil
}

func sortNewestFirst(v []Version) {
	slices.SortStableFunc(v, func(a, b Version) int { return compareVersions(b.ID, a.ID) })
}

// compareVersions orders dotted versions by number, so 26.1 > 1.21.10 > 1.21.9.
func compareVersions(a, b string) int {
	for a != "" || b != "" {
		var x, y string
		x, a, _ = strings.Cut(a, ".")
		y, b, _ = strings.Cut(b, ".")
		if r := cmp.Compare(leadingInt(x), leadingInt(y)); r != 0 {
			return r
		}
	}
	return 0
}

func leadingInt(s string) (n int) {
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
