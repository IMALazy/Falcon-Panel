package addons

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/software"
)

const minecraftID = 432

type CurseForgeAPI struct {
	HTTP *http.Client
	URL  string
	// Key returns the admin's API key, or "".
	Key func(context.Context) string

	mu         sync.Mutex
	classes    map[string]int // by slug
	categories map[string]keptCategories
}

func NewCurseForge(c *http.Client, key func(context.Context) string) *CurseForgeAPI {
	return &CurseForgeAPI{HTTP: c, URL: "https://api.curseforge.com", Key: key}
}

func (f *CurseForgeAPI) call(ctx context.Context, method, path string, in, out any) error {
	key := f.Key(ctx)
	if key == "" {
		return ErrNoKey
	}
	return call(ctx, f.HTTP, method, f.URL+path, key, in, out)
}

// CheckKey asks CurseForge whether a key works.
func (f *CurseForgeAPI) CheckKey(ctx context.Context, key string) error {
	var r struct{}
	return call(ctx, f.HTTP, "GET", fmt.Sprintf("%s/v1/games/%d", f.URL, minecraftID), key, nil, &r)
}

// class looks up the number CurseForge gives to mods, plugins or modpacks.
func (f *CurseForgeAPI) class(ctx context.Context, slug string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.classes == nil {
		var r struct {
			Data []struct {
				ID   int
				Slug string
			}
		}
		if err := f.call(ctx, "GET", fmt.Sprintf("/v1/categories?gameId=%d&classesOnly=true", minecraftID), nil, &r); err != nil {
			return 0, err
		}
		m := map[string]int{}
		for _, c := range r.Data {
			m[c.Slug] = c.ID
		}
		f.classes = m
	}
	id, ok := f.classes[slug]
	if !ok {
		return 0, fmt.Errorf("CurseForge has no %q section", slug)
	}
	return id, nil
}

type cfMod struct {
	ID      int
	ClassID int
	Name    string
	Summary string
	Links   struct{ WebsiteURL string }
	Logo    *struct{ ThumbnailURL string }
	Authors []struct{ Name string }
	// Whole numbers, but sent as floating point at times.
	DownloadCount float64
	DateModified  time.Time
}

func (m cfMod) project() Project {
	p := Project{Provider: CurseForge, ID: strconv.Itoa(m.ID), Title: m.Name, Summary: m.Summary, Page: m.Links.WebsiteURL, Downloads: int64(m.DownloadCount)}
	if m.Logo != nil {
		p.Icon = m.Logo.ThumbnailURL
	}
	if len(m.Authors) > 0 {
		p.Author = m.Authors[0].Name
	}
	return p
}

func (f *CurseForgeAPI) search(ctx context.Context, class string, q url.Values, s Query) (Results, error) {
	id, err := f.class(ctx, class)
	if err != nil {
		return Results{}, err
	}
	q.Set("gameId", strconv.Itoa(minecraftID))
	q.Set("classId", strconv.Itoa(id))
	q.Set("searchFilter", s.Text)
	q.Set("sortField", "2") // popularity
	if o, ok := sorts[s.Sort]; ok {
		q.Set("sortField", o.curseForge)
	}
	if s.Category != "" {
		n, err := strconv.Atoi(s.Category)
		if err != nil {
			return Results{}, ErrNotFound
		}
		q.Set("categoryId", strconv.Itoa(n))
	}
	q.Set("sortOrder", "desc")
	q.Set("index", strconv.Itoa(s.Offset))
	q.Set("pageSize", strconv.Itoa(PageSize))
	var r struct {
		Data       []cfMod
		Pagination struct{ TotalCount int }
	}
	if err := f.call(ctx, "GET", "/v1/mods/search?"+q.Encode(), nil, &r); err != nil {
		return Results{}, err
	}
	out := Results{Projects: []Project{}, Total: min(r.Pagination.TotalCount, 10000)}
	for _, m := range r.Data {
		v := m.project()
		v.Updated = m.DateModified
		out.Projects = append(out.Projects, v)
	}
	return out, nil
}

// loader is CurseForge's number for the server's mod loader; plugins have none.
func (t Target) loader() string {
	return map[string]string{software.Forge: "1", software.Fabric: "4", software.NeoForge: "6"}[t.Kind]
}

func (t Target) query() url.Values {
	q := url.Values{"gameVersion": {t.Version}}
	if l := t.loader(); l != "" {
		q.Set("modLoaderType", l)
	}
	return q
}

func (f *CurseForgeAPI) Search(ctx context.Context, t Target, q Query) (Results, error) {
	if t.AnyGame() {
		return Results{Projects: []Project{}}, nil // it has nothing for proxies
	}
	return f.search(ctx, t.class(), t.query(), q)
}

// class is CurseForge's name for what the server takes.
func (t Target) class() string {
	if t.Plugins() {
		return "bukkit-plugins"
	}
	return "mc-mods"
}

func (f *CurseForgeAPI) SearchPacks(ctx context.Context, q Query) (Results, error) {
	return f.search(ctx, "modpacks", url.Values{}, q)
}

func (f *CurseForgeAPI) Projects(ctx context.Context, ids []string) (map[string]Project, error) {
	out := map[string]Project{}
	for part := range slices.Chunk(numbers(ids), 50) {
		var r struct{ Data []cfMod }
		if err := f.call(ctx, "POST", "/v1/mods", map[string]any{"modIds": part}, &r); err != nil {
			return nil, err
		}
		for _, m := range r.Data {
			out[strconv.Itoa(m.ID)] = m.project()
		}
	}
	return out, nil
}

func numbers(ids []string) []int {
	out := []int{}
	for _, s := range ids {
		if n, err := strconv.Atoi(s); err == nil {
			out = append(out, n)
		}
	}
	return out
}

type cfFile struct {
	ID, ModID        int
	DisplayName      string
	FileName         string
	ReleaseType      int
	FileDate         time.Time
	FileLength       int64
	DownloadURL      string
	GameVersions     []string
	IsServerPack     bool
	ServerPackFileID int
	Hashes           []struct {
		Value string
		Algo  int
	}
	Dependencies []struct {
		ModID        int
		RelationType int
	}
}

func (c cfFile) file(key string) File {
	out := File{
		Provider: CurseForge, Project: strconv.Itoa(c.ModID), ID: strconv.Itoa(c.ID), Name: c.DisplayName, FileName: SafeName(c.FileName),
		Published: c.FileDate, Channel: map[int]string{1: "release", 2: "beta", 3: "alpha"}[c.ReleaseType],
		ClientOnly: slices.Contains(c.GameVersions, "Client") && !slices.Contains(c.GameVersions, "Server"),
	}
	for _, v := range c.GameVersions {
		if v != "" && v[0] >= '0' && v[0] <= '9' { // the rest are loaders and sides
			out.Versions = append(out.Versions, v)
		}
	}
	if c.ServerPackFileID != 0 {
		out.ServerPack = strconv.Itoa(c.ServerPackFileID)
	}
	if c.DownloadURL != "" {
		out.Artifact = fetch.Artifact{URL: c.DownloadURL, Size: c.FileLength, APIKey: key}
		for _, h := range c.Hashes {
			switch {
			case h.Algo == 1:
				out.Artifact.Algo, out.Artifact.Hash = "sha1", h.Value
			case h.Algo == 2 && out.Artifact.Algo == "":
				out.Artifact.Algo, out.Artifact.Hash = "md5", h.Value
			}
		}
	}
	for _, d := range c.Dependencies {
		switch d.RelationType {
		case 3:
			out.Needs = append(out.Needs, Dependency{Project: strconv.Itoa(d.ModID)})
		case 5:
			out.Incompatible = append(out.Incompatible, strconv.Itoa(d.ModID))
		}
	}
	return out
}

func (f *CurseForgeAPI) files(ctx context.Context, project string, q url.Values) ([]File, error) {
	id, err := strconv.Atoi(project)
	if err != nil {
		return nil, ErrNotFound
	}
	q.Set("pageSize", "50")
	var r struct{ Data []cfFile }
	if err := f.call(ctx, "GET", fmt.Sprintf("/v1/mods/%d/files?%s", id, q.Encode()), nil, &r); err != nil {
		return nil, err
	}
	key := f.Key(ctx)
	out := []File{}
	for _, c := range r.Data {
		if v := c.file(key); !c.IsServerPack && !v.ClientOnly {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b File) int { return b.Published.Compare(a.Published) })
	return out, nil
}

func (f *CurseForgeAPI) Files(ctx context.Context, project string, t Target) ([]File, error) {
	return f.files(ctx, project, t.query())
}

func (f *CurseForgeAPI) PackFiles(ctx context.Context, project string) ([]File, error) {
	return f.files(ctx, project, url.Values{})
}

func (f *CurseForgeAPI) File(ctx context.Context, project, id string) (File, error) {
	m, err1 := strconv.Atoi(project)
	n, err2 := strconv.Atoi(id)
	if err1 != nil || err2 != nil {
		return File{}, ErrNotFound
	}
	var r struct{ Data cfFile }
	if err := f.call(ctx, "GET", fmt.Sprintf("/v1/mods/%d/files/%d", m, n), nil, &r); err != nil {
		return File{}, err
	}
	return r.Data.file(f.Key(ctx)), nil
}

// PackMods resolves a modpack's files to mods the server needs. missing are
// those whose authors only allow downloads from the site itself.
func (f *CurseForgeAPI) PackMods(ctx context.Context, refs []PackRef) (files []PackFile, missing []Project, err error) {
	mods, err := f.class(ctx, "mc-mods")
	if err != nil {
		return nil, nil, err
	}
	var fileIDs, projectIDs []int
	for _, r := range refs {
		fileIDs, projectIDs = append(fileIDs, r.File), append(projectIDs, r.Project)
	}
	found, err := f.ManyFiles(ctx, fileIDs)
	if err != nil {
		return nil, nil, err
	}
	projects := map[int]cfMod{}
	for part := range slices.Chunk(projectIDs, 50) {
		var r struct{ Data []cfMod }
		if err := f.call(ctx, "POST", "/v1/mods", map[string]any{"modIds": part}, &r); err != nil {
			return nil, nil, err
		}
		for _, m := range r.Data {
			projects[m.ID] = m
		}
	}
	for _, r := range refs {
		v, ok := found[r.File]
		m := projects[r.Project]
		if ok && (v.ClientOnly || m.ClassID != 0 && m.ClassID != mods) {
			continue // for players only, or a resource pack or shader
		}
		if !ok || !Allowed(v.Artifact.URL) {
			p := m.project()
			if p.Title == "" {
				p.Title = strconv.Itoa(r.Project)
			}
			if p.Page != "" {
				p.Page += "/files/" + strconv.Itoa(r.File) // the version the pack wants
			}
			missing = append(missing, p)
			continue
		}
		files = append(files, PackFile{"mods/" + v.FileName, v.Artifact})
	}
	return files, missing, nil
}

// ManyFiles looks up files by number, as modpacks list them.
func (f *CurseForgeAPI) ManyFiles(ctx context.Context, ids []int) (map[int]File, error) {
	key := f.Key(ctx)
	out := map[int]File{}
	for part := range slices.Chunk(ids, 200) {
		var r struct{ Data []cfFile }
		if err := f.call(ctx, "POST", "/v1/mods/files", map[string]any{"fileIds": part}, &r); err != nil {
			return nil, err
		}
		for _, c := range r.Data {
			out[c.ID] = c.file(key)
		}
	}
	return out, nil
}

// Updates returns the newest fitting file for each one, or nil if it is
// already the newest.
func (f *CurseForgeAPI) Updates(ctx context.Context, t Target, files []*File, _ []Installed) ([]*File, error) {
	out := make([]*File, len(files))
	ids := make([]string, len(files))
	for i, x := range files {
		ids[i] = x.Project
	}
	type index struct {
		GameVersion         string
		FileID, ReleaseType int
		ModLoader           int
	}
	newest := map[string]int{}
	for part := range slices.Chunk(numbers(ids), 50) {
		var r struct {
			Data []struct {
				ID                 int
				LatestFilesIndexes []index
			}
		}
		if err := f.call(ctx, "POST", "/v1/mods", map[string]any{"modIds": part}, &r); err != nil {
			return nil, err
		}
		for _, m := range r.Data {
			best := index{ReleaseType: 9}
			for _, x := range m.LatestFilesIndexes {
				if x.GameVersion != t.Version || t.loader() != "" && x.ModLoader != 0 && strconv.Itoa(x.ModLoader) != t.loader() {
					continue
				}
				// A release beats a newer beta.
				if x.ReleaseType < best.ReleaseType || x.ReleaseType == best.ReleaseType && x.FileID > best.FileID {
					best = x
				}
			}
			newest[strconv.Itoa(m.ID)] = best.FileID
		}
	}
	want := map[int][]int{}
	for i, x := range files {
		if n, _ := strconv.Atoi(x.ID); newest[x.Project] > n {
			want[newest[x.Project]] = append(want[newest[x.Project]], i)
		}
	}
	if len(want) == 0 {
		return out, nil
	}
	found, err := f.ManyFiles(ctx, slices.Collect(maps.Keys(want)))
	if err != nil {
		return nil, err
	}
	for id, at := range want {
		if v, ok := found[id]; ok && !v.ClientOnly {
			for _, i := range at {
				out[i] = &v
			}
		}
	}
	return out, nil
}

func (f *CurseForgeAPI) Identify(ctx context.Context, files []Installed) ([]*File, error) {
	out := make([]*File, len(files))
	if len(files) == 0 {
		return out, nil
	}
	prints := make([]uint32, len(files))
	for i, x := range files {
		prints[i] = x.Fingerprint
	}
	var r struct {
		Data struct {
			ExactMatches []struct {
				File struct {
					cfFile
					FileFingerprint uint32
				}
			}
		}
	}
	if err := f.call(ctx, "POST", fmt.Sprintf("/v1/fingerprints/%d", minecraftID), map[string]any{"fingerprints": prints}, &r); err != nil {
		return nil, err
	}
	key := f.Key(ctx)
	for _, m := range r.Data.ExactMatches {
		for i, p := range prints {
			if p == m.File.FileFingerprint {
				v := m.File.cfFile.file(key)
				out[i] = &v
			}
		}
	}
	return out, nil
}

// Slug-like names are the same across sites; compare them loosely.
func sameName(a, b string) bool {
	f := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, strings.ToLower(s))
	}
	return f(a) != "" && f(a) == f(b)
}
