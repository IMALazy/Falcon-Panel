package software

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"falcon-panel/internal/fetch"
)

// checksum fetches the checksum a Maven repository publishes next to a file.
func (c *Catalog) checksum(ctx context.Context, file, algo string) (fetch.Artifact, error) {
	h, err := fetch.Text(ctx, c.HTTP, file+"."+algo)
	return fetch.Artifact{URL: file, Algo: algo, Hash: h}, err
}

func first(list []string, want func(string) bool) (string, bool) {
	i := slices.IndexFunc(list, want)
	if i < 0 {
		return "", false
	}
	return list[i], true
}

// HasLoader says whether servers of this kind have a mod loader with versions
// of its own.
func HasLoader(kind string) bool { return kind == Fabric || kind == Forge || kind == NeoForge }

// Loader is one version of a mod loader. The recommended one is what Falcon
// takes when nobody chooses.
type Loader struct {
	ID          string `json:"id"`
	Recommended bool   `json:"recommended"`
}

// Loaders lists the versions of a mod loader that fit a Minecraft version,
// newest first.
func (c *Catalog) Loaders(ctx context.Context, kind, version string) ([]Loader, error) {
	var ids []string // newest first
	var pick string
	switch kind {
	case Fabric:
		list, err := c.fabricLoaders(ctx, version)
		if err != nil {
			return nil, err
		}
		if pick, err = newest(list); err != nil {
			return nil, err
		}
		for _, v := range list {
			ids = append(ids, v.Version)
		}
	case Forge:
		index, err := c.forgeIndex(ctx)
		if err != nil {
			return nil, err
		}
		if pick, err = c.forgePick(ctx, version); err != nil {
			return nil, err
		}
		for _, full := range slices.Backward(index[version]) {
			// Some old ones repeat the Minecraft version at the end.
			id, _, _ := strings.Cut(strings.TrimPrefix(full, version+"-"), "-")
			ids = append(ids, id)
		}
	case NeoForge:
		index, err := c.neoIndex(ctx)
		if err != nil {
			return nil, err
		}
		if len(index[version]) > 0 {
			ids, pick = slices.Clone(index[version]), neoPick(index[version])
			slices.Reverse(ids)
		}
	}
	if len(ids) == 0 {
		return nil, ErrUnknownVersion
	}
	out := make([]Loader, len(ids))
	for n, id := range ids {
		out[n] = Loader{id, id == pick}
	}
	return out, nil
}

// ---- Fabric ----

type fabricVersion struct {
	Version string
	Stable  bool
}

func (c *Catalog) fabricVersions(ctx context.Context) ([]Version, error) {
	var list []fabricVersion
	if err := fetch.JSON(ctx, c.HTTP, c.FabricMeta+"/game", &list); err != nil {
		return nil, err
	}
	out := []Version{}
	for _, v := range list {
		if v.Stable {
			out = append(out, Version{v.Version, true})
		}
	}
	return out, nil
}

// newest returns the newest stable entry, or simply the newest.
func newest(list []fabricVersion) (string, error) {
	for _, v := range list {
		if v.Stable {
			return v.Version, nil
		}
	}
	if len(list) == 0 {
		return "", ErrUnknownVersion
	}
	return list[0].Version, nil
}

// fabricLoaders lists the loaders for a Minecraft version, newest first.
func (c *Catalog) fabricLoaders(ctx context.Context, version string) ([]fabricVersion, error) {
	return cached(c, "fabric/"+version, func() ([]fabricVersion, error) {
		var found []struct{ Loader fabricVersion }
		if err := fetch.JSON(ctx, c.HTTP, c.FabricMeta+"/loader/"+url.PathEscape(version), &found); err != nil {
			return nil, err
		}
		var out []fabricVersion
		for _, f := range found {
			out = append(out, f.Loader)
		}
		return out, nil
	})
}

func (c *Catalog) fabricBuild(ctx context.Context, b *Build, loader string) error {
	loaders, err := c.fabricLoaders(ctx, b.Version)
	if err != nil {
		return err
	}
	var installers []fabricVersion
	if loader == "" {
		if loader, err = newest(loaders); err != nil {
			return err
		}
	} else if !slices.ContainsFunc(loaders, func(v fabricVersion) bool { return v.Version == loader }) {
		return ErrUnknownVersion
	}
	if err := fetch.JSON(ctx, c.HTTP, c.FabricMeta+"/installer", &installers); err != nil {
		return err
	}
	inst, err := newest(installers)
	if err != nil {
		return err
	}
	inst = url.PathEscape(inst)
	a, err := c.checksum(ctx, fmt.Sprintf("%s/net/fabricmc/fabric-installer/%s/fabric-installer-%s.jar", c.FabricMaven, inst, inst), "sha256")
	if err != nil {
		return err
	}
	b.Number, b.Jar = loader, "fabric-server-launch.jar"
	b.Installer = &Installer{Artifact: a, Args: []string{"server", "-mcversion", b.Version, "-loader", loader, "-downloadMinecraft"}, JarGlob: b.Jar}
	return nil
}

// ---- Forge ----

// forgeIndex maps Minecraft versions to full Forge versions, oldest first.
func (c *Catalog) forgeIndex(ctx context.Context) (map[string][]string, error) {
	return cached(c, "forge", func() (map[string][]string, error) {
		var m map[string][]string
		return m, fetch.JSON(ctx, c.HTTP, c.ForgeFiles+"/maven-metadata.json", &m)
	})
}

func (c *Catalog) forgePromos(ctx context.Context) (map[string]string, error) {
	return cached(c, "forge/promos", func() (map[string]string, error) {
		var p struct{ Promos map[string]string }
		err := fetch.JSON(ctx, c.HTTP, c.ForgeFiles+"/promotions_slim.json", &p)
		return p.Promos, err
	})
}

func (c *Catalog) forgeVersions(ctx context.Context) ([]Version, error) {
	index, err := c.forgeIndex(ctx)
	if err != nil {
		return nil, err
	}
	promos, err := c.forgePromos(ctx)
	if err != nil {
		return nil, err
	}
	out := []Version{}
	for id := range index {
		// 1.7.10 is the oldest version that people still build mods for, and
		// its installer is the oldest that works without a window.
		if strings.ContainsAny(id, "_-") || CompareVersions(id, "1.7.10") < 0 {
			continue
		}
		out = append(out, Version{id, promos[id+"-recommended"] != ""})
	}
	sortNewestFirst(out)
	return out, nil
}

// forgePick is the version Forge itself recommends, or else its newest.
func (c *Catalog) forgePick(ctx context.Context, version string) (string, error) {
	promos, err := c.forgePromos(ctx)
	return cmp.Or(promos[version+"-recommended"], promos[version+"-latest"]), err
}

func (c *Catalog) forgeBuild(ctx context.Context, b *Build, loader string) error {
	index, err := c.forgeIndex(ctx)
	if err != nil {
		return err
	}
	if loader == "" {
		if loader, err = c.forgePick(ctx, b.Version); err != nil {
			return err
		}
	}
	// Some old ones repeat the Minecraft version at the end.
	full, ok := first(index[b.Version], func(s string) bool {
		return s == b.Version+"-"+loader || strings.HasPrefix(s, b.Version+"-"+loader+"-")
	})
	if !ok {
		return ErrUnknownVersion
	}
	a, err := c.checksum(ctx, fmt.Sprintf("%s/net/minecraftforge/forge/%s/forge-%s-installer.jar", c.ForgeMaven, full, full), "sha1")
	if err != nil {
		return err
	}
	b.Number, b.Jar = loader, ""
	b.Installer = &Installer{Artifact: a, Args: []string{"--installServer"}, ArgsDir: "libraries/net/minecraftforge/forge/" + full, JarGlob: "forge-" + full + "*.jar"}
	return nil
}

// ---- NeoForge ----

var neoVersion = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:\.(\d+))?(-beta)?$`)

// NeoMinecraft tells which Minecraft a NeoForge version is for: 21.1.200 is
// for 1.21.1, 21.0.10 for 1.21, 26.4.1.7 for 26.4.1 and 26.3.0.5 for 26.3.
func NeoMinecraft(v string) string {
	m := neoVersion.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	parts := []string{"1", m[1], m[2]}
	if m[4] != "" {
		parts = []string{m[1], m[2], m[3]}
	}
	if parts[2] == "0" {
		parts = parts[:2]
	}
	return strings.Join(parts, ".")
}

// neoIndex maps Minecraft versions to NeoForge versions, oldest first.
func (c *Catalog) neoIndex(ctx context.Context) (map[string][]string, error) {
	return cached(c, "neoforge", func() (map[string][]string, error) {
		var p struct{ Versions []string }
		if err := fetch.JSON(ctx, c.HTTP, c.NeoForgeMaven+"/api/maven/versions/releases/net/neoforged/neoforge", &p); err != nil {
			return nil, err
		}
		out := map[string][]string{}
		for _, v := range p.Versions {
			if mc := NeoMinecraft(v); mc != "" {
				out[mc] = append(out[mc], v)
			}
		}
		return out, nil
	})
}

func neoPick(list []string) string {
	for _, v := range slices.Backward(list) {
		if !strings.Contains(v, "-") {
			return v
		}
	}
	return list[len(list)-1]
}

func (c *Catalog) neoforgeVersions(ctx context.Context) ([]Version, error) {
	index, err := c.neoIndex(ctx)
	if err != nil {
		return nil, err
	}
	out := []Version{}
	for id, list := range index {
		out = append(out, Version{id, !strings.Contains(neoPick(list), "-")})
	}
	sortNewestFirst(out)
	return out, nil
}

func (c *Catalog) neoforgeBuild(ctx context.Context, b *Build, loader string) error {
	index, err := c.neoIndex(ctx)
	if err != nil {
		return err
	}
	list := index[b.Version]
	if len(list) == 0 {
		return ErrUnknownVersion
	}
	if loader == "" {
		loader = neoPick(list)
	} else if !slices.Contains(list, loader) {
		return ErrUnknownVersion
	}
	a, err := c.checksum(ctx, fmt.Sprintf("%s/releases/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", c.NeoForgeMaven, loader, loader), "sha256")
	if err != nil {
		return err
	}
	b.Number, b.Jar = loader, ""
	b.Installer = &Installer{Artifact: a, Args: []string{"--installServer"}, ArgsDir: "libraries/net/neoforged/neoforge/" + loader, JarGlob: "neoforge-" + loader + "*.jar"}
	return nil
}
