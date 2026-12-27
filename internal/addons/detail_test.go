package addons

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDetail(t *testing.T) {
	team := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project/P":
			io.WriteString(w, `{"id":"P","slug":"pe","project_type":"mod","title":"Pe","description":"s","body":"# Hi","downloads":5,"followers":2,"license":{"id":"LicenseRef-All-Rights-Reserved","name":""},"source_url":"https://a.example","issues_url":"javascript:alert(1)","wiki_url":null,"gallery":[{"url":"https://cdn.modrinth.com/s.webp","title":"T","description":null}],"categories":["storage"],"updated":"2026-05-01T00:00:00Z"}`)
		case "/project/P/members":
			if !team {
				w.WriteHeader(500)
				return
			}
			io.WriteString(w, `[{"user":{"username":"ani"}},{"user":{"username":"budi"}}]`)
		case "/v1/mods/7":
			io.WriteString(w, `{"data":{"id":7,"name":"A","summary":"s","links":{"websiteUrl":"https://www.curseforge.com/a","wikiUrl":"","issuesUrl":null,"sourceUrl":"https://b.example"},"authors":[{"name":"ani"}],"categories":[{"name":"Storage"}],"thumbsUpCount":3,"downloadCount":9.0,"dateModified":"2026-05-01T00:00:00Z","screenshots":[{"title":"T","thumbnailUrl":"https://media.forgecdn.net/s.png","url":"https://media.forgecdn.net/f.png"}]}}`)
		case "/v1/mods/7/description":
			io.WriteString(w, `{"data":"<p>Hi</p>"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	m, c := NewModrinth(srv.Client()), NewCurseForge(srv.Client(), func(context.Context) string { return "k" })
	m.URL, c.URL = srv.URL, srv.URL

	d, err := m.Detail(ctx, "P")
	if err != nil || d.Author != "ani, budi" || d.License != "All Rights Reserved" || d.HTML || d.Body != "# Hi" || d.Page != "https://modrinth.com/mod/pe" ||
		fmt.Sprint(d.Links) != "[{source https://a.example}]" || d.Gallery[0].Full != d.Gallery[0].Small || d.Updated.Month() != 5 {
		t.Errorf("%+v %v", d, err)
	}
	team = false // the page is worth showing without its authors
	if d, err = m.Detail(ctx, "P"); err != nil || d.Author != "" {
		t.Errorf("%+v %v", d, err)
	}
	d, err = c.Detail(ctx, "7")
	if err != nil || d.Title != "A" || !d.HTML || d.Body != "<p>Hi</p>" || d.Page != "https://www.curseforge.com/a" || fmt.Sprint(d.Links, d.Categories) != "[{source https://b.example}] [Storage]" ||
		d.Gallery[0].Full != "https://media.forgecdn.net/f.png" || d.Downloads != 9 || d.Followers != 3 {
		t.Errorf("%+v %v", d, err)
	}
	for _, id := range []string{"", "..", "P/members", "P?x"} {
		if _, err := m.Detail(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if _, err := c.Detail(ctx, "7/files"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}
