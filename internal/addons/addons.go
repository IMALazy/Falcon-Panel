// Package addons finds mods and plugins on Modrinth and CurseForge.
package addons

import (
	"context"
	"errors"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/software"
)

var (
	ErrNoKey      = errors.New("no CurseForge key")
	ErrBadKey     = errors.New("CurseForge refused the key")
	ErrNotFound   = errors.New("not found")
	ErrNoVersion  = errors.New("no version for this server")
	ErrBlocked    = errors.New("the author does not allow downloads outside the site")
	ErrConflict   = errors.New("does not work together with it")
	ErrBadPack    = errors.New("not a usable modpack")
	ErrPackLoader = errors.New("the modpack needs an unsupported mod loader")
)

const (
	Modrinth   = "modrinth"
	CurseForge = "curseforge"
)

// Target is the server something has to fit.
type Target struct {
	Kind    string // as in package software
	Version string // of Minecraft
}

// Plugins says whether the server takes plugins rather than mods.
func (t Target) Plugins() bool {
	return t.Kind == software.Paper || t.Kind == software.Purpur || t.Kind == software.Velocity
}

// AnyGame says that the server's own version is not one of Minecraft, so an
// add-on cannot be chosen by it.
func (t Target) AnyGame() bool { return t.Kind == software.Velocity }

// Folder is where add-ons go, or "" if the server takes none.
func (t Target) Folder() string {
	switch t.Kind {
	case software.Paper, software.Purpur, software.Velocity:
		return "plugins"
	case software.Fabric, software.Forge, software.NeoForge:
		return "mods"
	}
	return ""
}

type Project struct {
	Provider  string `json:"provider"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Author    string `json:"author"`
	Icon      string `json:"icon"`
	Page      string `json:"page"`
	Downloads int64  `json:"downloads"`
	// Updated is only known for search results.
	Updated time.Time `json:"updated,omitzero"`
}

type Results struct {
	Projects []Project `json:"projects"`
	Total    int       `json:"total"`
}

type Dependency struct {
	Project string // may be empty when only File is known
	File    string // an exact version, or empty for any that fits
}

// File is one published version of a project.
type File struct {
	Provider  string    `json:"provider"`
	Project   string    `json:"project"`
	ID        string    `json:"id"`
	Name      string    `json:"name"` // the version, for people
	FileName  string    `json:"file_name"`
	Channel   string    `json:"channel"` // release, beta or alpha
	Published time.Time `json:"published"`
	Versions  []string  `json:"versions"`

	Artifact     fetch.Artifact `json:"-"` // no URL when the author blocks it
	Needs        []Dependency   `json:"-"`
	Incompatible []string       `json:"-"`
	ServerPack   string         `json:"-"`
	ClientOnly   bool           `json:"-"`
}

// Installed is a file on the server, described by its hashes.
type Installed struct {
	SHA512      string
	Fingerprint uint32
}

type Provider interface {
	Search(ctx context.Context, t Target, q Query) (Results, error)
	SearchPacks(ctx context.Context, q Query) (Results, error)
	Categories(ctx context.Context, t Target, packs bool) ([]Category, error)
	Changelog(ctx context.Context, project, id string) (string, error)
	Detail(ctx context.Context, project string) (Detail, error)
	Projects(ctx context.Context, ids []string) (map[string]Project, error)
	// Files lists versions that fit the server, newest first.
	Files(ctx context.Context, project string, t Target) ([]File, error)
	// PackFiles lists all versions of a modpack, newest first.
	PackFiles(ctx context.Context, project string) ([]File, error)
	File(ctx context.Context, project, id string) (File, error)
	// Identify finds which published files these are. The result has the same
	// order, with nil for those the site does not know.
	Identify(ctx context.Context, files []Installed) ([]*File, error)
	// Updates finds a newer version for each identified file; nil means none.
	Updates(ctx context.Context, t Target, files []*File, have []Installed) ([]*File, error)
}

// PageSize is how many results a search returns.
const PageSize = 20

// Best picks the newest release, or the newest at all if there is none.
func Best(files []File) (File, error) {
	if len(files) == 0 {
		return File{}, ErrNoVersion
	}
	for _, f := range files {
		if f.Channel == "release" {
			return f, nil
		}
	}
	return files[0], nil
}

var badName = regexp.MustCompile(`[\x00-\x1f<>:"/\\|?*]`)

// SafeName makes a published file name safe to use on any system.
func SafeName(s string) string {
	s = strings.Trim(badName.ReplaceAllString(path.Base(strings.ReplaceAll(s, `\`, "/")), "_"), ". ")
	if s == "" {
		return "file"
	}
	return s
}

// hosts are the only places add-ons are downloaded from.
var hosts = []string{"cdn.modrinth.com", "edge.forgecdn.net", "mediafilez.forgecdn.net"}

// packHosts are allowed inside modpacks too, as Modrinth's rules say.
var packHosts = append([]string{"github.com", "raw.githubusercontent.com", "gitlab.com"}, hosts...)

func fromHost(raw string, allowed []string) bool {
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	return err == nil && req.URL.Scheme == "https" && req.URL.User == nil && slices.Contains(allowed, req.URL.Host)
}

// Allowed reports whether an add-on may be downloaded from the address.
func Allowed(url string) bool { return fromHost(url, hosts) }

// AllowedInPack is Allowed for files a modpack lists.
func AllowedInPack(url string) bool { return fromHost(url, packHosts) }
