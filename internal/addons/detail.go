package addons

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Detail is everything a site's own page says about a project.
type Detail struct {
	Project
	Body       string    `json:"body"` // written by the author, so never to be trusted
	HTML       bool      `json:"html"` // otherwise Body is Markdown
	Gallery    []Picture `json:"gallery"`
	Links      []Link    `json:"links"`
	Categories []string  `json:"categories"`
	License    string    `json:"license,omitempty"`
	Followers  int64     `json:"followers,omitempty"`
	Created    time.Time `json:"created,omitzero"`
}

type Picture struct {
	Small string `json:"small"`
	Full  string `json:"full"`
	Title string `json:"title,omitempty"`
	About string `json:"about,omitempty"`
}

type Link struct {
	Kind string `json:"kind"` // source, issues, wiki or discord
	URL  string `json:"url"`
}

const longestBody = 200_000

var modrinthID = regexp.MustCompile(`^[\w-]{1,64}$`)

func shorten(s string) string {
	if len(s) > longestBody {
		s = strings.ToValidUTF8(s[:longestBody], "")
	}
	return s
}

// links keeps the web addresses out of pairs of kind and address.
func links(pairs ...string) []Link {
	out := []Link{}
	for i := 0; i+1 < len(pairs); i += 2 {
		if u, err := url.Parse(pairs[i+1]); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
			out = append(out, Link{pairs[i], pairs[i+1]})
		}
	}
	return out
}

func (m *ModrinthAPI) Detail(ctx context.Context, id string) (Detail, error) {
	if !modrinthID.MatchString(id) {
		return Detail{}, ErrNotFound
	}
	var p struct {
		ID, Slug, Title, Description, Body string
		Type                               string `json:"project_type"`
		Icon                               string `json:"icon_url"`
		Downloads, Followers               int64
		Published, Updated                 time.Time
		Categories                         []string
		License                            struct{ ID, Name string }
		Source                             string `json:"source_url"`
		Issues                             string `json:"issues_url"`
		Wiki                               string `json:"wiki_url"`
		Discord                            string `json:"discord_url"`
		Gallery                            []struct {
			URL                string
			Raw                string `json:"raw_url"`
			Title, Description string
		}
	}
	if err := call(ctx, m.HTTP, "GET", m.URL+"/project/"+id, "", nil, &p); err != nil {
		return Detail{}, err
	}
	d := Detail{
		Project:    Project{Provider: Modrinth, ID: p.ID, Title: p.Title, Summary: p.Description, Icon: p.Icon, Page: "https://modrinth.com/" + p.Type + "/" + p.Slug, Downloads: p.Downloads, Updated: p.Updated},
		Body:       shorten(p.Body),
		Gallery:    []Picture{},
		Links:      links("source", p.Source, "issues", p.Issues, "wiki", p.Wiki, "discord", p.Discord),
		Categories: append([]string{}, p.Categories...),
		License:    p.License.Name,
		Followers:  p.Followers,
		Created:    p.Published,
	}
	if d.License == "" {
		d.License = strings.ReplaceAll(strings.TrimPrefix(p.License.ID, "LicenseRef-"), "-", " ")
	}
	for _, g := range p.Gallery {
		if g.Raw == "" {
			g.Raw = g.URL
		}
		d.Gallery = append(d.Gallery, Picture{g.URL, g.Raw, g.Title, g.Description})
	}
	var team []struct{ User struct{ Username string } }
	if err := call(ctx, m.HTTP, "GET", m.URL+"/project/"+id+"/members", "", nil, &team); err != nil {
		slog.Warn("cannot read who made a project", "project", id, "err", err)
	}
	var names []string
	for _, t := range team[:min(len(team), 3)] {
		names = append(names, t.User.Username)
	}
	d.Author = strings.Join(names, ", ")
	return d, nil
}

func (f *CurseForgeAPI) Detail(ctx context.Context, id string) (Detail, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return Detail{}, ErrNotFound
	}
	var r struct {
		Data struct {
			cfMod
			Links struct {
				WebsiteURL, WikiURL, IssuesURL, SourceURL string
			}
			Categories    []struct{ Name string }
			ThumbsUpCount float64
			DateCreated   time.Time
			Screenshots   []struct{ Title, Description, ThumbnailURL, URL string }
		}
	}
	if err := f.call(ctx, "GET", fmt.Sprintf("/v1/mods/%d", n), nil, &r); err != nil {
		return Detail{}, err
	}
	var body struct{ Data string }
	if err := f.call(ctx, "GET", fmt.Sprintf("/v1/mods/%d/description", n), nil, &body); err != nil {
		return Detail{}, err
	}
	p := r.Data
	d := Detail{Project: p.project(), Body: shorten(body.Data), HTML: true, Gallery: []Picture{}, Categories: []string{},
		Links: links("source", p.Links.SourceURL, "issues", p.Links.IssuesURL, "wiki", p.Links.WikiURL), Followers: int64(p.ThumbsUpCount), Created: p.DateCreated}
	d.Page, d.Updated = p.Links.WebsiteURL, p.DateModified
	for _, c := range p.Categories {
		d.Categories = append(d.Categories, c.Name)
	}
	for _, s := range p.Screenshots {
		d.Gallery = append(d.Gallery, Picture{s.ThumbnailURL, s.URL, s.Title, s.Description})
	}
	return d, nil
}
