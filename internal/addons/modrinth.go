package addons

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

type ModrinthAPI struct {
	HTTP *http.Client
	URL  string

	mu         sync.Mutex
	categories map[string]keptCategories // by project type
}

func NewModrinth(c *http.Client) *ModrinthAPI {
	return &ModrinthAPI{HTTP: c, URL: "https://api.modrinth.com/v2"}
}

// call sends a JSON request and reads a JSON answer.
func call(ctx context.Context, c *http.Client, method, address, key string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	res, err := fetch.Do(c, req, key)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case key != "" && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden):
		return ErrBadKey
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%s answered HTTP %d", req.URL.Host, res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(out); err != nil {
		return fmt.Errorf("%s sent an unreadable answer: %w", req.URL.Host, err)
	}
	return nil
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

// loaders are the Modrinth names of what a server can load.
func (t Target) loaders() []string {
	switch t.Kind {
	case software.Paper:
		return []string{"paper", "spigot", "bukkit"}
	case software.Purpur:
		return []string{"purpur", "paper", "spigot", "bukkit"}
	}
	return []string{t.Kind}
}

func (m *ModrinthAPI) search(ctx context.Context, facets [][]string, s Query) (Results, error) {
	if s.Category != "" {
		facets = append(facets, []string{"categories:" + s.Category})
	}
	q := url.Values{"query": {s.Text}, "facets": {js(facets)}, "limit": {strconv.Itoa(PageSize)}, "offset": {strconv.Itoa(s.Offset)}}
	if o, ok := sorts[s.Sort]; ok {
		q.Set("index", o.modrinth)
	} else if s.Text == "" {
		q.Set("index", "downloads")
	}
	var r struct {
		Total int `json:"total_hits"`
		Hits  []struct {
			ID          string    `json:"project_id"`
			Slug        string    `json:"slug"`
			Type        string    `json:"project_type"`
			Title       string    `json:"title"`
			Description string    `json:"description"`
			Author      string    `json:"author"`
			Icon        string    `json:"icon_url"`
			Downloads   int64     `json:"downloads"`
			Modified    time.Time `json:"date_modified"`
		} `json:"hits"`
	}
	if err := call(ctx, m.HTTP, "GET", m.URL+"/search?"+q.Encode(), "", nil, &r); err != nil {
		return Results{}, err
	}
	out := Results{Projects: []Project{}, Total: r.Total}
	for _, h := range r.Hits {
		out.Projects = append(out.Projects, Project{Modrinth, h.ID, h.Title, h.Description, h.Author, h.Icon, "https://modrinth.com/" + h.Type + "/" + h.Slug, h.Downloads, h.Modified})
	}
	return out, nil
}

func facet(key string, values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = key + ":" + v
	}
	return out
}

func (m *ModrinthAPI) Search(ctx context.Context, t Target, q Query) (Results, error) {
	kind := "mod"
	if t.Plugins() {
		kind = "plugin"
	}
	facets := [][]string{{"project_type:" + kind}, facet("categories", t.loaders())}
	if !t.AnyGame() {
		facets = append(facets, []string{"versions:" + t.Version})
	}
	return m.search(ctx, append(facets, []string{"server_side!=unsupported"}), q)
}

func (m *ModrinthAPI) SearchPacks(ctx context.Context, q Query) (Results, error) {
	return m.search(ctx, [][]string{{"project_type:modpack"}, facet("categories", []string{software.Fabric, software.Forge, software.NeoForge}), {"server_side!=unsupported"}}, q)
}

func (m *ModrinthAPI) Projects(ctx context.Context, ids []string) (map[string]Project, error) {
	out := map[string]Project{}
	for part := range slices.Chunk(ids, 100) {
		var list []struct {
			ID, Slug, Title, Description string
			Type                         string `json:"project_type"`
			Icon                         string `json:"icon_url"`
			Downloads                    int64
		}
		if err := call(ctx, m.HTTP, "GET", m.URL+"/projects?"+url.Values{"ids": {js(part)}}.Encode(), "", nil, &list); err != nil {
			return nil, err
		}
		for _, p := range list {
			v := Project{Provider: Modrinth, ID: p.ID, Title: p.Title, Summary: p.Description, Icon: p.Icon, Page: "https://modrinth.com/" + p.Type + "/" + p.Slug, Downloads: p.Downloads}
			// People and packs refer to projects either way.
			out[p.ID], out[p.Slug] = v, v
		}
	}
	return out, nil
}

type modrinthVersion struct {
	ID           string
	Project      string `json:"project_id"`
	Name         string
	Number       string    `json:"version_number"`
	Type         string    `json:"version_type"`
	Published    time.Time `json:"date_published"`
	GameVersions []string  `json:"game_versions"`
	Environment  string
	Files        []struct {
		URL, Filename string
		Primary       bool
		Size          int64
		Hashes        struct{ SHA512 string }
	}
	Dependencies []struct {
		Project string `json:"project_id"`
		Version string `json:"version_id"`
		Type    string `json:"dependency_type"`
	}
}

func (v modrinthVersion) file() (File, bool) {
	if len(v.Files) == 0 {
		return File{}, false
	}
	f := v.Files[0]
	for _, x := range v.Files {
		if x.Primary {
			f = x
			break
		}
	}
	out := File{
		Provider: Modrinth, Project: v.Project, ID: v.ID, Name: v.Number, FileName: SafeName(f.Filename), Channel: v.Type,
		Published: v.Published, Versions: v.GameVersions,
		Artifact:   fetch.Artifact{URL: f.URL, Algo: "sha512", Hash: f.Hashes.SHA512, Size: f.Size},
		ClientOnly: v.Environment == "client_only" || v.Environment == "singleplayer_only",
	}
	for _, d := range v.Dependencies {
		switch d.Type {
		case "required":
			out.Needs = append(out.Needs, Dependency{d.Project, d.Version})
		case "incompatible":
			if d.Project != "" {
				out.Incompatible = append(out.Incompatible, d.Project)
			}
		}
	}
	return out, true
}

func (m *ModrinthAPI) versions(ctx context.Context, project string, q url.Values) ([]File, error) {
	q.Set("include_changelog", "false")
	var list []modrinthVersion
	if err := call(ctx, m.HTTP, "GET", m.URL+"/project/"+url.PathEscape(project)+"/version?"+q.Encode(), "", nil, &list); err != nil {
		return nil, err
	}
	out := []File{}
	for _, v := range list {
		if f, ok := v.file(); ok && !f.ClientOnly {
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b File) int { return b.Published.Compare(a.Published) })
	return out, nil
}

func (m *ModrinthAPI) Files(ctx context.Context, project string, t Target) ([]File, error) {
	q := url.Values{"loaders": {js(t.loaders())}}
	if !t.AnyGame() {
		q.Set("game_versions", js([]string{t.Version}))
	}
	return m.versions(ctx, project, q)
}

func (m *ModrinthAPI) PackFiles(ctx context.Context, project string) ([]File, error) {
	files, err := m.versions(ctx, project, url.Values{"loaders": {js([]string{software.Fabric, software.Forge, software.NeoForge})}})
	return slices.DeleteFunc(files, func(f File) bool { return !strings.HasSuffix(f.FileName, ".mrpack") }), err
}

func (m *ModrinthAPI) File(ctx context.Context, _, id string) (File, error) {
	var v modrinthVersion
	if err := call(ctx, m.HTTP, "GET", m.URL+"/version/"+url.PathEscape(id), "", nil, &v); err != nil {
		return File{}, err
	}
	f, ok := v.file()
	if !ok {
		return f, ErrNotFound
	}
	return f, nil
}

func (m *ModrinthAPI) Identify(ctx context.Context, files []Installed) ([]*File, error) {
	out := make([]*File, len(files))
	if len(files) == 0 {
		return out, nil
	}
	hashes := make([]string, len(files))
	for i, f := range files {
		hashes[i] = f.SHA512
	}
	var found map[string]modrinthVersion
	err := call(ctx, m.HTTP, "POST", m.URL+"/version_files", "", map[string]any{"hashes": hashes, "algorithm": "sha512"}, &found)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	for i, h := range hashes {
		if v, ok := found[h]; ok {
			if f, ok := v.file(); ok {
				out[i] = &f
			}
		}
	}
	return out, nil
}

func (m *ModrinthAPI) Updates(ctx context.Context, t Target, files []*File, have []Installed) ([]*File, error) {
	out := make([]*File, len(files))
	// People on a release stay on releases.
	groups := map[bool][]int{}
	for i, f := range files {
		stable := f.Channel == "release"
		groups[stable] = append(groups[stable], i)
	}
	for stable, list := range groups {
		hashes := make([]string, len(list))
		for n, i := range list {
			hashes[n] = have[i].SHA512
		}
		q := map[string]any{"hashes": hashes, "algorithm": "sha512", "loaders": t.loaders()}
		if !t.AnyGame() {
			q["game_versions"] = []string{t.Version}
		}
		if stable {
			q["version_types"] = []string{"release"}
		}
		var found map[string]modrinthVersion
		if err := call(ctx, m.HTTP, "POST", m.URL+"/version_files/update", "", q, &found); err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		for n, i := range list {
			v, ok := found[hashes[n]]
			if !ok || v.ID == files[i].ID || !v.Published.After(files[i].Published) {
				continue
			}
			if f, ok := v.file(); ok && !f.ClientOnly {
				out[i] = &f
			}
		}
	}
	return out, nil
}
