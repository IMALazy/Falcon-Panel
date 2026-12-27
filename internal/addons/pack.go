package addons

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/software"
)

// Pack is what a modpack asks for.
type Pack struct {
	Provider  string `json:"provider"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Minecraft string `json:"minecraft"`
	Kind      string `json:"kind"`
	Loader    string `json:"loader"`

	// Files are downloads with a full address (Modrinth).
	Files []PackFile `json:"-"`
	// Wanted are CurseForge files, which the panel has to look up.
	Wanted []PackRef `json:"wanted,omitempty"`
	// Overrides are folders in the zip that are copied over, in this order.
	Overrides []string `json:"-"`
}

type PackRef struct {
	Project int `json:"projectID"`
	File    int `json:"fileID"`
}

type PackFile struct {
	Path string `json:"path"`
	fetch.Artifact
}

// PackPath checks where a modpack wants to put a file.
func PackPath(p string) (string, error) {
	clean := path.Clean(p)
	if p == "" || clean == "." || strings.ContainsAny(p, "\\:\x00") || !filepath.IsLocal(filepath.FromSlash(clean)) || path.IsAbs(p) || slices.Contains(strings.Split(p, "/"), "..") {
		return "", fmt.Errorf("%w: unsafe path %q", ErrBadPack, p)
	}
	return clean, nil
}

// ReadPack reads a Modrinth (.mrpack) or CurseForge (.zip) modpack and checks
// all of it, so a bad pack is refused before anything changes.
func ReadPack(f *os.File) (*Pack, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadPack, err)
	}
	read := func(name string, into any) (bool, error) {
		i := slices.IndexFunc(z.File, func(e *zip.File) bool { return e.Name == name })
		if i < 0 {
			return false, nil
		}
		r, err := z.File[i].Open()
		if err != nil {
			return true, fmt.Errorf("%w: %v", ErrBadPack, err)
		}
		defer r.Close()
		if err := json.NewDecoder(io.LimitReader(r, 32<<20)).Decode(into); err != nil {
			return true, fmt.Errorf("%w: %s: %v", ErrBadPack, name, err)
		}
		return true, nil
	}

	var m struct {
		FormatVersion int
		Game          string
		Name          string
		VersionID     string
		Files         []struct {
			Path      string
			Hashes    struct{ SHA512 string }
			Env       *struct{ Server string }
			Downloads []string
			FileSize  int64
		}
		Dependencies map[string]string
	}
	if ok, err := read("modrinth.index.json", &m); err != nil {
		return nil, err
	} else if ok {
		if m.FormatVersion != 1 || m.Game != "minecraft" {
			return nil, fmt.Errorf("%w: unknown format", ErrBadPack)
		}
		p := &Pack{Provider: Modrinth, Name: m.Name, Version: m.VersionID, Minecraft: m.Dependencies["minecraft"], Overrides: []string{"overrides", "server-overrides"}}
		for id, kind := range map[string]string{"fabric-loader": software.Fabric, "forge": software.Forge, "neoforge": software.NeoForge} {
			if v := m.Dependencies[id]; v != "" {
				p.Kind, p.Loader = kind, v
			}
		}
		for _, x := range m.Files {
			if x.Env != nil && x.Env.Server == "unsupported" {
				continue
			}
			to, err := PackPath(x.Path)
			if err != nil {
				return nil, err
			}
			i := slices.IndexFunc(x.Downloads, AllowedInPack)
			if i < 0 || x.Hashes.SHA512 == "" {
				return nil, fmt.Errorf("%w: %s has no download that can be trusted", ErrBadPack, x.Path)
			}
			p.Files = append(p.Files, PackFile{to, fetch.Artifact{URL: x.Downloads[i], Algo: "sha512", Hash: x.Hashes.SHA512, Size: x.FileSize}})
		}
		return p, p.check()
	}

	var c struct {
		Minecraft struct {
			Version    string
			ModLoaders []struct {
				ID      string
				Primary bool
			}
		}
		Name, Version, Overrides string
		Files                    []PackRef
	}
	if ok, err := read("manifest.json", &c); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("%w: it has no list of contents", ErrBadPack)
	}
	p := &Pack{Provider: CurseForge, Name: c.Name, Version: c.Version, Minecraft: c.Minecraft.Version, Wanted: c.Files}
	for _, l := range c.Minecraft.ModLoaders {
		if l.Primary || len(c.Minecraft.ModLoaders) == 1 {
			p.Kind, p.Loader, _ = strings.Cut(l.ID, "-")
		}
	}
	if c.Overrides != "" {
		to, err := PackPath(c.Overrides)
		if err != nil {
			return nil, err
		}
		p.Overrides = []string{to}
	}
	return p, p.check()
}

func (p *Pack) check() error {
	if p.Minecraft == "" {
		return fmt.Errorf("%w: it does not name a Minecraft version", ErrBadPack)
	}
	if p.Loader == "" || !slices.Contains([]string{software.Fabric, software.Forge, software.NeoForge}, p.Kind) {
		return ErrPackLoader
	}
	return nil
}
