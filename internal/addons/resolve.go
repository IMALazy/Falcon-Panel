package addons

import (
	"context"
	"errors"
	"slices"
)

// Problem is a failure about one particular project.
type Problem struct {
	Project Project
	Err     error
}

func (p *Problem) Error() string { return p.Project.Title + ": " + p.Err.Error() }
func (p *Problem) Unwrap() error { return p.Err }

// Have describes what is on the server already.
type Have struct {
	Projects []string // ids at the provider in use
	Titles   []string // names, to spot the same mod from the other site
}

const maxInstall = 60

// Resolve returns the file together with everything it needs that is not on
// the server yet. The file itself comes first.
func Resolve(ctx context.Context, p Provider, t Target, root File, have Have) ([]File, map[string]Project, error) {
	out := []File{root}
	seen := map[string]bool{root.Project: true}
	titles := map[string]Project{}
	name := func(ids ...string) error {
		ids = slices.DeleteFunc(ids, func(id string) bool { _, ok := titles[id]; return ok })
		if len(ids) == 0 {
			return nil
		}
		found, err := p.Projects(ctx, ids)
		for k, v := range found {
			titles[k] = v
		}
		return err
	}
	if err := name(root.Project); err != nil {
		return nil, nil, err
	}
	problem := func(id string, err error) error {
		v, ok := titles[id]
		if !ok {
			v = Project{ID: id, Title: id}
		}
		return &Problem{v, err}
	}
	// out grows while it is walked, which follows needs of needs.
	for n := 0; n < len(out); n++ {
		f := out[n]
		if f.Artifact.URL == "" || !Allowed(f.Artifact.URL) {
			return nil, nil, problem(f.Project, ErrBlocked)
		}
		for _, bad := range f.Incompatible {
			if slices.Contains(have.Projects, bad) || seen[bad] {
				if err := name(bad); err != nil {
					return nil, nil, err
				}
				return nil, nil, problem(bad, ErrConflict)
			}
		}
		for _, d := range f.Needs {
			var exact *File
			if d.File != "" {
				x, err := p.File(ctx, d.Project, d.File)
				if err != nil && !errors.Is(err, ErrNotFound) {
					return nil, nil, err
				}
				if err == nil {
					d.Project = x.Project
					if t.AnyGame() || slices.Contains(x.Versions, t.Version) {
						exact = &x
					}
				}
			}
			if d.Project == "" || seen[d.Project] || slices.Contains(have.Projects, d.Project) {
				continue
			}
			seen[d.Project] = true
			if err := name(d.Project); err != nil {
				return nil, nil, err
			}
			if slices.ContainsFunc(have.Titles, func(s string) bool { return sameName(s, titles[d.Project].Title) }) {
				continue
			}
			if exact == nil {
				list, err := p.Files(ctx, d.Project, t)
				if err != nil {
					return nil, nil, err
				}
				best, err := Best(list)
				if err != nil {
					return nil, nil, problem(d.Project, err)
				}
				exact = &best
			}
			if out = append(out, *exact); len(out) > maxInstall {
				return nil, nil, problem(root.Project, errors.New("needs too many other files"))
			}
		}
	}
	return out, titles, nil
}
