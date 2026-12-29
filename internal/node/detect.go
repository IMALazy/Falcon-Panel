package node

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/software"
)

// Detected is what an archive says about the server in it. What it does not say
// is empty, for the person to fill in.
type Detected struct {
	Kind    string `json:"kind"`
	Version string `json:"version"`
	Loader  string `json:"loader"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Size    int64  `json:"size"` // unpacked
}

// clues are files worth reading. Anything bigger than this is not one of them.
const maxClue = 8 << 20

func isClue(name string) bool {
	switch path.Base(name) {
	case propsFile, "level.dat", "version_history.json":
		return strings.Count(name, "/") <= 4
	}
	return false
}

// survey is everything that is known about an archive after one pass.
type survey struct {
	names []string
	clues map[string][]byte
	size  int64
}

func (s *survey) visit(name string, size int64, open func() (io.ReadCloser, error)) error {
	s.size += size
	s.names = append(s.names, name)
	if len(s.names) > 5_000_000 {
		return archive.ErrTooBig
	}
	if !isClue(name) || size > maxClue || len(s.clues) > 200 {
		return nil
	}
	r, err := open()
	if err != nil {
		return err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxClue))
	if err != nil {
		return err
	}
	s.clues[name] = b
	return nil
}

// root finds the folder the server is in: the topmost one with something only
// a server has.
func (s *survey) root() (string, bool) {
	best, found := "", false
	for _, sign := range []func(string) bool{
		func(b string) bool { return b == propsFile || b == "velocity.toml" },
		func(b string) bool { return b == "eula.txt" || b == "bedrock_server" || b == "bedrock_server.exe" },
	} {
		for _, n := range s.names {
			if !sign(path.Base(n)) {
				continue
			}
			dir := path.Dir(n)
			if dir == "." {
				return "", true
			}
			if depth := strings.Count(dir, "/"); !found || depth < strings.Count(best, "/") {
				best, found = dir, true
			}
		}
		if found {
			return best, true
		}
	}
	return "", false
}

const dotted = `(\d+(?:\.\d+)+)`

var (
	neoforgeLib = regexp.MustCompile(`^libraries/net/neoforged/neoforge/([^/]+)/`)
	forgeLib    = regexp.MustCompile(`^libraries/net/minecraftforge/forge/` + dotted + `-([^/-]+)[^/]*/`)
	forgeJar    = regexp.MustCompile(`^forge-` + dotted + `-(\d[^-]*?)(?:-[^/]*)?\.jar$`)
	fabricLib   = regexp.MustCompile(`^libraries/net/fabricmc/fabric-loader/([^/]+)/`)
	fabricJar   = regexp.MustCompile(`^fabric-server-mc\.` + dotted + `-loader\.` + dotted + `-`)
	fabricGame  = regexp.MustCompile(`^\.fabric/server/` + dotted + `-server\.jar$`)
	versionDir  = regexp.MustCompile(`^versions/` + dotted + `/`)
	namedJar    = regexp.MustCompile(`^(paper|purpur|folia|spigot|craftbukkit|vanilla|minecraft_server|server)[-._]` + dotted + `[^/]*\.jar$`)
	historyGame = regexp.MustCompile(`"currentVersion"\s*:\s*"[^"]*MC: ` + dotted)
)

// signs maps files that only one kind of server has to that kind.
var signs = map[string]string{
	"velocity.toml": software.Velocity, "bedrock_server": software.Bedrock, "bedrock_server.exe": software.Bedrock,
	"fabric-server-launch.jar": software.Fabric, "purpur.yml": software.Purpur,
	"config/paper-global.yml": software.Paper, "paper.yml": software.Paper, "spigot.yml": software.Paper, "bukkit.yml": software.Paper,
}

// detect works out which server is in the folder root of an archive.
func (s *survey) detect(root string) Detected {
	seen := map[string]bool{}     // kinds
	loaders := map[string]pairs{} // of each kind
	var games []string            // Minecraft versions that something is named after
	plugins, mods := false, false
	for _, n := range s.names {
		if root != "" {
			var in bool
			if n, in = strings.CutPrefix(n, root+"/"); !in {
				continue
			}
		}
		if k := signs[n]; k != "" {
			seen[k] = true
		}
		plugins = plugins || strings.HasPrefix(n, "plugins/")
		mods = mods || strings.HasPrefix(n, "mods/")
		add := func(kind, game, loader string) {
			seen[kind] = true
			if loader != "" {
				loaders[kind] = append(loaders[kind], pair{game, loader})
			}
			if game != "" {
				games = append(games, game)
			}
		}
		if m := neoforgeLib.FindStringSubmatch(n); m != nil {
			add(software.NeoForge, software.NeoMinecraft(m[1]), m[1])
		} else if m := forgeLib.FindStringSubmatch(n); m != nil {
			add(software.Forge, m[1], m[2])
		} else if m := forgeJar.FindStringSubmatch(n); m != nil {
			add(software.Forge, m[1], m[2])
		} else if m := fabricLib.FindStringSubmatch(n); m != nil {
			add(software.Fabric, "", m[1])
		} else if m := fabricJar.FindStringSubmatch(n); m != nil {
			add(software.Fabric, m[1], m[2])
		} else if m := fabricGame.FindStringSubmatch(n); m != nil {
			add(software.Fabric, m[1], "")
		} else if m := versionDir.FindStringSubmatch(n); m != nil {
			games = append(games, m[1])
		} else if m := namedJar.FindStringSubmatch(n); m != nil {
			games = append(games, m[2])
			switch m[1] {
			case "purpur":
				seen[software.Purpur] = true
			case "paper", "folia", "spigot", "craftbukkit":
				seen[software.Paper] = true
			}
		}
	}

	f := Detected{Size: s.size}
	for _, k := range []string{software.Velocity, software.Bedrock, software.NeoForge, software.Forge, software.Fabric, software.Purpur, software.Paper} {
		if seen[k] {
			f.Kind = k
			break
		}
	}
	if f.Kind == "" && !mods {
		f.Kind = software.Vanilla
		if plugins {
			f.Kind = software.Paper
		}
	}

	world := "world"
	if b := s.clues[path.Join(root, propsFile)]; b != nil {
		p := parseProps(b)
		world = cmp.Or(p["level-name"], world)
		f.Name = strings.TrimSpace(colours.ReplaceAllString(cmp.Or(p["server-name"], p["motd"]), ""))
		if n, err := strconv.Atoi(p["server-port"]); err == nil && n >= minPort && n <= maxPort {
			f.Port = n
		}
	}
	if f.Name == "A Minecraft Server" || f.Name == "Dedicated Server" || strings.ContainsAny(f.Name, "\n\r") {
		f.Name = ""
	}
	if r := []rune(f.Name); len(r) > 50 {
		f.Name = strings.TrimSpace(string(r[:50]))
	}
	if f.Kind == software.Velocity || f.Kind == software.Bedrock {
		return f // the newest one opens what the older ones wrote
	}

	// The world knows best which version last opened it. Files of versions
	// from before an update often stay around.
	f.Version = worldVersion(s.clues[path.Join(root, world, "level.dat")])
	if m := historyGame.FindSubmatch(s.clues[path.Join(root, "version_history.json")]); f.Version == "" && m != nil {
		f.Version = string(m[1])
	}
	if f.Version == "" && len(games) > 0 {
		f.Version = slices.MaxFunc(games, software.CompareVersions)
	}
	if software.HasLoader(f.Kind) {
		f.Loader = loaders[f.Kind].best(f.Version)
	}
	return f
}

// pair is a version of a mod loader and the Minecraft it is for, if known.
type pair struct{ game, loader string }
type pairs []pair

// best is the newest one for that Minecraft.
func (p pairs) best(game string) string {
	out := ""
	for _, x := range p {
		if (x.game == "" || x.game == game) && (out == "" || software.CompareVersions(x.loader, out) > 0) {
			out = x.loader
		}
	}
	return out
}

// worldVersion reads the name of the Minecraft version from a level.dat, which
// has it since 1.9. It looks for "Version" and then the text "Name" in it.
func worldVersion(b []byte) string {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	b, _ = io.ReadAll(io.LimitReader(z, 8*maxClue))
	_, b, ok := bytes.Cut(b, []byte("\x0a\x00\x07Version"))
	if !ok {
		return ""
	}
	_, b, ok = bytes.Cut(b[:min(len(b), 300)], []byte("\x08\x00\x04Name\x00"))
	if !ok || len(b) < 1 || len(b) < 1+int(b[0]) {
		return ""
	}
	if v := string(b[1 : 1+int(b[0])]); plainVersion.MatchString(v) {
		return v
	}
	return "" // a snapshot, which has no server of its own here
}

var plainVersion = regexp.MustCompile(`^` + dotted + `$`)
