package addons

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Query is what someone looks for.
type Query struct {
	Text     string
	Offset   int
	Sort     string // "" for the site's own order, else a key of sorts
	Category string // ID of a Category, or "" for all
}

// Category is one of a site's own groups. IDs mean nothing on the other site.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// sorts are the orders both sites know, in each one's words.
var sorts = map[string]struct{ modrinth, curseForge string }{
	"downloads": {"downloads", "6"},
	"updated":   {"updated", "3"},
	"newest":    {"newest", "11"},
}

// categoriesKept is how long a list of categories is good for.
const categoriesKept = 24 * time.Hour

type keptCategories struct {
	list []Category
	at   time.Time
}

func byName(l []Category) {
	slices.SortFunc(l, func(a, b Category) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
}

// Categories lists Modrinth's groups. Plugins share those of mods.
func (m *ModrinthAPI) Categories(ctx context.Context, _ Target, packs bool) ([]Category, error) {
	kind := "mod"
	if packs {
		kind = "modpack"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if k, ok := m.categories[kind]; ok && time.Since(k.at) < categoriesKept {
		return k.list, nil
	}
	var r []struct {
		Name   string
		Type   string `json:"project_type"`
		Header string
	}
	if err := call(ctx, m.HTTP, "GET", m.URL+"/tag/category", "", nil, &r); err != nil {
		return nil, err
	}
	out := []Category{}
	for _, c := range r {
		if c.Type == kind && c.Header == "categories" {
			out = append(out, Category{c.Name, c.Name})
		}
	}
	byName(out)
	if m.categories == nil {
		m.categories = map[string]keptCategories{}
	}
	m.categories[kind] = keptCategories{out, time.Now()}
	return out, nil
}

// Categories lists CurseForge's groups, without the finer ones inside them.
func (f *CurseForgeAPI) Categories(ctx context.Context, t Target, packs bool) ([]Category, error) {
	class := t.class()
	if packs {
		class = "modpacks"
	}
	id, err := f.class(ctx, class)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if k, ok := f.categories[class]; ok && time.Since(k.at) < categoriesKept {
		return k.list, nil
	}
	var r struct {
		Data []struct {
			ID, ParentCategoryID int
			Name                 string
		}
	}
	if err := f.call(ctx, "GET", fmt.Sprintf("/v1/categories?gameId=%d&classId=%d", minecraftID, id), nil, &r); err != nil {
		return nil, err
	}
	out := []Category{}
	for _, c := range r.Data {
		if c.ID != id && (c.ParentCategoryID == id || c.ParentCategoryID == 0) {
			out = append(out, Category{strconv.Itoa(c.ID), c.Name})
		}
	}
	byName(out)
	if f.categories == nil {
		f.categories = map[string]keptCategories{}
	}
	f.categories[class] = keptCategories{out, time.Now()}
	return out, nil
}

// Changelog is what the author wrote about a version, as Markdown.
func (m *ModrinthAPI) Changelog(ctx context.Context, _, id string) (string, error) {
	var v struct{ Changelog string }
	err := call(ctx, m.HTTP, "GET", m.URL+"/version/"+url.PathEscape(id), "", nil, &v)
	return plain(v.Changelog), err
}

func (f *CurseForgeAPI) Changelog(ctx context.Context, project, id string) (string, error) {
	m, err1 := strconv.Atoi(project)
	n, err2 := strconv.Atoi(id)
	if err1 != nil || err2 != nil {
		return "", ErrNotFound
	}
	var r struct{ Data string }
	err := f.call(ctx, "GET", fmt.Sprintf("/v1/mods/%d/files/%d/changelog", m, n), nil, &r)
	return plain(r.Data), err
}
