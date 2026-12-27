// Package software knows which server programs exist and where to get them.
package software

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/fetch"
)

const (
	Vanilla = "vanilla"
	Paper   = "paper"
	Purpur  = "purpur"

	Fabric   = "fabric"
	Forge    = "forge"
	NeoForge = "neoforge"

	Velocity = "velocity" // a proxy in front of other servers
)

// Kinds is in the order the panel shows them.
var Kinds = []string{Paper, Purpur, Vanilla, Fabric, Forge, NeoForge, Bedrock, Velocity}

var ErrUnknownVersion = errors.New("unknown version")

type Version struct {
	ID     string `json:"id"`
	Stable bool   `json:"stable"`
}

type File struct {
	Path string `json:"path"`
	fetch.Artifact
}

// Build is everything a node needs to install one server.
type Build struct {
	Kind      string   `json:"kind"`
	Version   string   `json:"version"`
	Number    string   `json:"number,omitempty"`
	JavaMajor int      `json:"java_major"`
	Jar       string   `json:"jar"`
	Files     []File   `json:"files"`
	JVMArgs   []string `json:"jvm_args,omitempty"`

	// Native is a program that is not Java, as a zip file per system.
	Native map[string]fetch.Artifact `json:"native,omitempty"`

	// Mod loaders come with a program that sets the server up.
	Installer *Installer `json:"installer,omitempty"`
	// ArgsFile replaces Jar for loaders that start from a list of arguments.
	// The node fills it in, since it differs between Windows and Linux.
	ArgsFile string `json:"args_file,omitempty"`
}

type Installer struct {
	fetch.Artifact
	Args []string `json:"args"`
	// ArgsDir may hold win_args.txt and unix_args.txt afterwards. If not, the
	// server is the jar in the top folder that matches JarGlob.
	ArgsDir string `json:"args_dir,omitempty"`
	JarGlob string `json:"jar_glob,omitempty"`
}

type Catalog struct {
	HTTP                           *http.Client
	MojangURL, PaperURL, PurpurURL string
	VelocityURL                    string
	FabricMeta, FabricMaven        string
	ForgeFiles, ForgeMaven         string
	NeoForgeMaven                  string
	BedrockURL                     string

	mu    sync.Mutex
	cache map[string]*entry
}

func New(c *http.Client) *Catalog {
	return &Catalog{
		HTTP:          c,
		MojangURL:     "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json",
		PaperURL:      "https://fill.papermc.io/v3/projects/paper",
		VelocityURL:   "https://fill.papermc.io/v3/projects/velocity",
		PurpurURL:     "https://api.purpurmc.org/v2/purpur",
		FabricMeta:    "https://meta.fabricmc.net/v2/versions",
		FabricMaven:   "https://maven.fabricmc.net",
		ForgeFiles:    "https://files.minecraftforge.net/net/minecraftforge/forge",
		ForgeMaven:    "https://maven.minecraftforge.net",
		NeoForgeMaven: "https://maven.neoforged.net",
		BedrockURL:    "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links",
		cache:         map[string]*entry{},
	}
}

const cacheFor = 15 * time.Minute

type entry struct {
	mu  sync.Mutex
	at  time.Time
	val any
}

// cached keeps version lists for a while. If a refresh fails, the old list is
// better than none.
func cached[T any](c *Catalog, key string, load func() (T, error)) (T, error) {
	c.mu.Lock()
	e := c.cache[key]
	if e == nil {
		e = &entry{}
		c.cache[key] = e
	}
	c.mu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()
	old, have := e.val.(T)
	if have && time.Since(e.at) < cacheFor {
		return old, nil
	}
	v, err := load()
	if err != nil {
		if have {
			return old, nil
		}
		return v, err
	}
	e.val, e.at = v, time.Now()
	return v, nil
}

// Versions lists installable versions, newest first.
func (c *Catalog) Versions(ctx context.Context, kind string) ([]Version, error) {
	return cached(c, "versions/"+kind, func() ([]Version, error) {
		switch kind {
		case Vanilla:
			return c.vanillaVersions(ctx)
		case Paper:
			return c.paperVersions(ctx)
		case Purpur:
			return c.purpurVersions(ctx)
		case Fabric:
			return c.fabricVersions(ctx)
		case Forge:
			return c.forgeVersions(ctx)
		case NeoForge:
			return c.neoforgeVersions(ctx)
		case Bedrock:
			return c.bedrockVersions(ctx)
		case Velocity:
			return c.velocityVersions(ctx)
		}
		return nil, fmt.Errorf("unknown server type %q", kind)
	})
}

func (c *Catalog) Resolve(ctx context.Context, kind, version string) (Build, error) {
	return c.ResolveLoader(ctx, kind, version, "")
}

// ResolveLoader is Resolve with an exact loader version, as modpacks ask for.
// An empty one picks the recommended or newest.
func (c *Catalog) ResolveLoader(ctx context.Context, kind, version, loader string) (Build, error) {
	// Only versions from the list ever reach a URL.
	list, err := c.Versions(ctx, kind)
	if err != nil {
		return Build{}, err
	}
	known := false
	for _, v := range list {
		known = known || v.ID == version
	}
	if !known {
		return Build{}, ErrUnknownVersion
	}
	b := Build{Kind: kind, Version: version, Jar: "server.jar"}
	switch kind {
	case Vanilla:
		err = c.vanillaBuild(ctx, &b)
	case Paper:
		err = c.paperBuild(ctx, &b)
	case Purpur:
		err = c.purpurBuild(ctx, &b)
	case Fabric:
		err = c.fabricBuild(ctx, &b, loader)
	case Forge:
		err = c.forgeBuild(ctx, &b, loader)
	case NeoForge:
		err = c.neoforgeBuild(ctx, &b, loader)
	case Bedrock:
		err = c.bedrockBuild(ctx, &b)
		return b, err
	case Velocity:
		err = c.velocityBuild(ctx, &b)
		return b, err
	}
	if err != nil {
		return Build{}, err
	}
	if b.JavaMajor, err = c.javaMajor(ctx, version); err != nil {
		return Build{}, err
	}
	patchLog4j(&b)
	return b, nil
}

// patchLog4j closes Log4Shell (CVE-2021-44228) on old versions the way Mojang
// advises: a replacement logging config up to 1.16.5, a flag for 1.17 to 1.18.
func patchLog4j(b *Build) {
	minor, ok := legacyMinor(b.Version)
	if !ok || minor < 7 || minor > 18 {
		return
	}
	if b.Kind == Forge && minor >= 12 {
		return // Forge ships the fixed Log4j itself for these
	}
	const base = "https://launcher.mojang.com/v1/objects/"
	var name, sha string
	switch {
	case minor <= 11:
		name, sha = "log4j2_17-111.xml", "4bb89a97a66f350bc9f73b3ca8509632682aea2e"
	case minor <= 16:
		name, sha = "log4j2_112-116.xml", "02937d122c86ce73319ef9975b58896fc1b491d1"
	default:
		b.JVMArgs = append(b.JVMArgs, "-Dlog4j2.formatMsgNoLookups=true")
		return
	}
	b.Files = append(b.Files, File{Path: name, Artifact: fetch.Artifact{URL: base + sha + "/" + name, Algo: "sha1", Hash: sha}})
	b.JVMArgs = append(b.JVMArgs, "-Dlog4j.configurationFile="+name)
}

// legacyMinor returns 16 for "1.16.5". Since 2026 versions look like "26.1"
// and have no such number.
func legacyMinor(v string) (int, bool) {
	rest, ok := strings.CutPrefix(v, "1.")
	if !ok {
		return 0, false
	}
	rest, _, _ = strings.Cut(rest, ".")
	rest, _, _ = strings.Cut(rest, "-")
	n, err := strconv.Atoi(rest)
	return n, err == nil
}
