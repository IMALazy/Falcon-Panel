package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"falcon-panel/internal/addons"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/store"
)

const curseForgeKey = "curseforge_key"

// Key returns the CurseForge key the admin entered, or "".
func (p *Panel) Key(ctx context.Context) string {
	k, err := p.Store.Setting(ctx, curseForgeKey)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("cannot read the CurseForge key", "err", err)
	}
	return k
}

func (p *Panel) curseForgeStatus(w http.ResponseWriter, r *http.Request, _ *request) error {
	// Whether there is one, never the key itself.
	return httpx.OK(w, map[string]bool{"set": p.Key(r.Context()) != ""})
}

func (p *Panel) setCurseForgeKey(w http.ResponseWriter, r *http.Request, _ *request) error {
	var q struct {
		Key string `json:"key"`
	}
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	q.Key = strings.TrimSpace(q.Key)
	if len(q.Key) > 200 || strings.ContainsFunc(q.Key, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return httpx.Bad("bad_key")
	}
	if q.Key != "" {
		if err := p.CurseForge.CheckKey(r.Context(), q.Key); err != nil {
			return addonError(err)
		}
	}
	if err := p.Store.SetSetting(r.Context(), curseForgeKey, q.Key); err != nil {
		return err
	}
	// Files looked up without CurseForge have to be looked up again.
	p.mu.Lock()
	clear(p.identified)
	p.mu.Unlock()
	return httpx.NoContent(w)
}

func addonError(err error) error {
	var h *httpx.Error
	if err == nil || errors.As(err, &h) {
		return err
	}
	detail := ""
	var pr *addons.Problem
	if errors.As(err, &pr) {
		detail = pr.Project.Title
	}
	for _, k := range []struct {
		err    error
		status int
		code   string
	}{
		{addons.ErrNoKey, http.StatusConflict, "no_curseforge_key"},
		{addons.ErrBadKey, http.StatusBadGateway, "bad_key"},
		{addons.ErrNoVersion, http.StatusConflict, "no_fitting_version"},
		{addons.ErrBlocked, http.StatusConflict, "download_blocked"},
		{addons.ErrConflict, http.StatusConflict, "addon_conflict"},
		{addons.ErrNotFound, http.StatusNotFound, "addon_not_found"},
	} {
		if errors.Is(err, k.err) {
			return &httpx.Error{Status: k.status, Code: k.code, Detail: detail}
		}
	}
	slog.Warn("mod site failed", "err", err)
	return &httpx.Error{Status: http.StatusBadGateway, Code: "source_unavailable", Detail: err.Error()}
}

func (p *Panel) provider(name string) (addons.Provider, error) {
	switch name {
	case addons.Modrinth:
		return p.Modrinth, nil
	case addons.CurseForge:
		return p.CurseForge, nil
	}
	return nil, httpx.Bad("bad_request")
}

// target finds out what is installed on a server and where its add-ons go.
func (p *Panel) addonTarget(ctx context.Context, v store.Server) (addons.Target, error) {
	var s node.Status
	if err := p.call(ctx, v.NodeID, "GET", "/servers/"+v.ID, nil, &s); err != nil {
		return addons.Target{}, err
	}
	t := addons.Target{Kind: s.Kind, Version: s.Version}
	if t.Folder() == "" {
		return t, httpx.Err(http.StatusConflict, "no_addons")
	}
	return t, nil
}

func searchQuery(r *http.Request) addons.Query {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	return addons.Query{Text: q.Get("q"), Offset: max(0, offset), Sort: q.Get("sort"), Category: q.Get("category")}
}

func (p *Panel) searchAddons(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	res, err := pr.Search(r.Context(), t, searchQuery(r))
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, res)
}

func (p *Panel) addonVersions(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	files, err := pr.Files(r.Context(), r.URL.Query().Get("project"), t)
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, files)
}

func (p *Panel) addonCategories(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	list, err := pr.Categories(r.Context(), t, false)
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, list)
}

func (p *Panel) addonChangelog(w http.ResponseWriter, r *http.Request, _ *request) error {
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	text, err := pr.Changelog(r.Context(), r.URL.Query().Get("project"), r.URL.Query().Get("file"))
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, map[string]string{"text": text})
}

func (p *Panel) addonDetail(w http.ResponseWriter, r *http.Request, _ *request) error {
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	d, err := pr.Detail(r.Context(), r.URL.Query().Get("project"))
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, d)
}

// addonIcon passes on the picture inside a file, and only a picture.
func (p *Panel) addonIcon(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	query := url.Values{"folder": {t.Folder()}, "name": {r.URL.Query().Get("name")}}.Encode()
	return p.forward(w, r, q.server, "addons/icon", query, onlyPicture)
}

func onlyPicture(res *http.Response) error {
	switch res.Header.Get("Content-Type") {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		res.Header.Set("Content-Type", "application/json")
	}
	return nil
}

func (p *Panel) icon(w http.ResponseWriter, r *http.Request, q *request) error {
	return p.forward(w, r, q.server, "icon", "", onlyPicture)
}

// holdAddon keeps a mod at its version when everything else is updated.
func (p *Panel) holdAddon(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Provider string `json:"provider"`
		Project  string `json:"project"`
		Held     bool   `json:"held"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	pr, err := p.provider(in.Provider)
	if err != nil {
		return err
	}
	if in.Project == "" || len(in.Project) > 100 {
		return httpx.Bad("bad_request")
	}
	if err := p.Store.Hold(r.Context(), q.server.ID, in.Provider, in.Project, in.Held); err != nil {
		return err
	}
	title := in.Project
	if found, err := pr.Projects(r.Context(), []string{in.Project}); err == nil && found[in.Project].Title != "" {
		title = found[in.Project].Title
	}
	action := "addon_release"
	if in.Held {
		action = "addon_hold"
	}
	p.record(r.Context(), q.user.Username, q.server, action, title)
	return httpx.NoContent(w)
}

// known is an installed file and what the sites say about it.
type known struct {
	node.Addon
	files map[string]*addons.File // by provider
}

// best is the site to show and update the file from.
func (k known) best() *addons.File {
	if f := k.files[addons.Modrinth]; f != nil {
		return f
	}
	return k.files[addons.CurseForge]
}

type identified struct {
	files map[string]*addons.File
	at    time.Time
}

// identify looks files up at both sites. A site that is down only means less
// information, so its errors are logged and not returned.
func (p *Panel) identify(ctx context.Context, list []node.Addon) []known {
	out := make([]known, len(list))
	var ask []int
	p.mu.Lock()
	for i, a := range list {
		out[i].Addon = a
		c, ok := p.identified[a.SHA512]
		// Something unknown today may be published tomorrow.
		if ok && (len(c.files) > 0 || time.Since(c.at) < 10*time.Minute) {
			out[i].files = c.files
		} else {
			out[i].files = map[string]*addons.File{}
			ask = append(ask, i)
		}
	}
	p.mu.Unlock()
	if len(ask) == 0 {
		return out
	}
	have := make([]addons.Installed, len(ask))
	for n, i := range ask {
		have[n] = addons.Installed{SHA512: list[i].SHA512, Fingerprint: list[i].Fingerprint}
	}
	complete := true
	for _, name := range []string{addons.Modrinth, addons.CurseForge} {
		pr, _ := p.provider(name)
		found, err := pr.Identify(ctx, have)
		if errors.Is(err, addons.ErrNoKey) {
			continue
		}
		if err != nil {
			slog.Warn("cannot identify installed files", "site", name, "err", err)
			complete = false
			continue
		}
		for n, i := range ask {
			if found[n] != nil {
				out[i].files[name] = found[n]
			}
		}
	}
	if complete {
		p.mu.Lock()
		defer p.mu.Unlock()
		if len(p.identified) > 5000 {
			clear(p.identified)
		}
		for _, i := range ask {
			p.identified[list[i].SHA512] = identified{out[i].files, time.Now()}
		}
	}
	return out
}

func (p *Panel) installed(ctx context.Context, v store.Server, t addons.Target) ([]known, error) {
	var list []node.Addon
	if err := p.call(ctx, v.NodeID, "GET", "/servers/"+v.ID+"/addons?folder="+t.Folder(), nil, &list); err != nil {
		return nil, err
	}
	return p.identify(ctx, list), nil
}

// projects names the projects behind installed files, per site.
func (p *Panel) projects(ctx context.Context, list []known) map[string]addons.Project {
	ids := map[string][]string{}
	for _, k := range list {
		if f := k.best(); f != nil && !slices.Contains(ids[f.Provider], f.Project) {
			ids[f.Provider] = append(ids[f.Provider], f.Project)
		}
	}
	out := map[string]addons.Project{}
	for name, l := range ids {
		pr, _ := p.provider(name)
		found, err := pr.Projects(ctx, l)
		if err != nil {
			slog.Warn("cannot read mod details", "site", name, "err", err)
			continue
		}
		for id, v := range found {
			out[name+"/"+id] = v
		}
	}
	return out
}

type addonRow struct {
	Name    string          `json:"name"`
	Enabled bool            `json:"enabled"`
	Size    int64           `json:"size"`
	Version string          `json:"version,omitempty"`
	Project *addons.Project `json:"project,omitempty"`
	File    string          `json:"file,omitempty"` // the installed version's id
	Held    bool            `json:"held,omitempty"`
	// For files neither site knows: what they say about themselves.
	Title string `json:"title,omitempty"`
	Icon  bool   `json:"icon,omitempty"`
}

func (p *Panel) listAddons(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	list, err := p.installed(r.Context(), q.server, t)
	if err != nil {
		return err
	}
	held, err := p.Store.Held(r.Context(), q.server.ID)
	if err != nil {
		return err
	}
	projects := p.projects(r.Context(), list)
	out := make([]addonRow, 0, len(list))
	for _, k := range list {
		row := addonRow{Name: k.Name, Enabled: k.Enabled, Size: k.Size}
		if f := k.best(); f != nil {
			row.Version, row.File, row.Held = f.Name, f.ID, held[f.Provider+"/"+f.Project]
			if v, ok := projects[f.Provider+"/"+f.Project]; ok {
				row.Project = &v
			}
		}
		if row.Project == nil {
			row.Title, row.Icon = k.Title, k.Icon
			if row.Version == "" {
				row.Version = k.Addon.Version
			}
		}
		out = append(out, row)
	}
	return httpx.OK(w, out)
}

// updates finds newer versions, as a map from file name to the new file.
func (p *Panel) updates(ctx context.Context, t addons.Target, list []known) (map[string]*addons.File, error) {
	out := map[string]*addons.File{}
	for _, name := range []string{addons.Modrinth, addons.CurseForge} {
		var names []string
		var files []*addons.File
		var have []addons.Installed
		for _, k := range list {
			if f := k.best(); f != nil && f.Provider == name {
				names, files = append(names, k.Name), append(files, f)
				have = append(have, addons.Installed{SHA512: k.SHA512, Fingerprint: k.Fingerprint})
			}
		}
		if len(files) == 0 {
			continue
		}
		pr, _ := p.provider(name)
		found, err := pr.Updates(ctx, t, files, have)
		if err != nil {
			return nil, addonError(err)
		}
		for i, f := range found {
			if f != nil {
				out[names[i]] = f
			}
		}
	}
	return out, nil
}

func (p *Panel) addonUpdates(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	list, err := p.installed(r.Context(), q.server, t)
	if err != nil {
		return err
	}
	found, err := p.updates(r.Context(), t, list)
	if err != nil {
		return err
	}
	out := map[string]string{}
	for name, f := range found {
		out[name] = f.Name
	}
	return httpx.OK(w, out)
}

func artifact(f addons.File, replaces string) node.AddonFile {
	a := f.Artifact
	return node.AddonFile{Artifact: fetch.Artifact{URL: a.URL, Algo: a.Algo, Hash: a.Hash, Size: a.Size, APIKey: a.APIKey}, Name: f.FileName, Replaces: replaces}
}

func (p *Panel) installAddon(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Provider string `json:"provider"`
		Project  string `json:"project"`
		File     string `json:"file"` // empty for the newest that fits
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), longJob)
	defer cancel()
	t, err := p.addonTarget(ctx, q.server)
	if err != nil {
		return err
	}
	pr, err := p.provider(in.Provider)
	if err != nil {
		return err
	}
	files, err := pr.Files(ctx, in.Project, t)
	if err != nil {
		return addonError(err)
	}
	var root addons.File
	if in.File == "" {
		if root, err = addons.Best(files); err != nil {
			return addonError(err)
		}
	} else if n := slices.IndexFunc(files, func(f addons.File) bool { return f.ID == in.File }); n >= 0 {
		root = files[n]
	} else {
		return addonError(addons.ErrNoVersion)
	}
	list, err := p.installed(ctx, q.server, t)
	if err != nil {
		return err
	}
	var have addons.Have
	replaces := ""
	for _, k := range list {
		if f := k.files[in.Provider]; f != nil {
			have.Projects = append(have.Projects, f.Project)
			if f.Project == root.Project {
				replaces = k.Name // another version of the same thing
			}
		}
	}
	for _, v := range p.projects(ctx, list) {
		have.Titles = append(have.Titles, v.Title)
	}
	files, titles, err := addons.Resolve(ctx, pr, t, root, have)
	if err != nil {
		return addonError(err)
	}
	job := node.AddonInstall{Folder: t.Folder()}
	names := []string{}
	for i, f := range files {
		job.Files = append(job.Files, artifact(f, ""))
		if i == 0 {
			job.Files[0].Replaces = replaces
		}
		names = append(names, titles[f.Project].Title)
	}
	if err := p.call(ctx, q.server.NodeID, "POST", "/servers/"+q.server.ID+"/addons", job, nil); err != nil {
		return err
	}
	q.note = strings.Join(names, ", ")
	return httpx.OK(w, map[string][]string{"installed": names})
}

// updateRow is one installed file in an update plan.
type updateRow struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
	Page  string `json:"page,omitempty"`
	// Reason is the error code of an update that is left out.
	Reason string `json:"reason,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type addedRow struct {
	Title   string `json:"title"`
	Version string `json:"version"`
}

// updatePlan is what an update would do. Token names exactly these files, so
// the interface can ask for what it showed and nothing else.
type updatePlan struct {
	Token   string      `json:"token"`
	Updates []updateRow `json:"updates"`
	Added   []addedRow  `json:"added"`
	Skipped []updateRow `json:"skipped"`

	files []node.AddonFile
}

// news leaves only what the new version asks for and the installed one did
// not. Whatever the installed one lacks or clashes with, the owner lives with.
func news(f, old addons.File, have []string) addons.File {
	f.Needs = slices.DeleteFunc(slices.Clone(f.Needs), func(d addons.Dependency) bool {
		return d.Project != "" && slices.Contains(have, d.Project) || slices.ContainsFunc(old.Needs, func(o addons.Dependency) bool {
			return o == d || d.Project != "" && o.Project == d.Project
		})
	})
	f.Incompatible = slices.DeleteFunc(slices.Clone(f.Incompatible), func(id string) bool { return slices.Contains(old.Incompatible, id) })
	return f
}

// planUpdates works out which files to replace, what the new versions need
// besides, and which updates cannot be done. No names means all but the ones
// that are held.
func (p *Panel) planUpdates(ctx context.Context, v store.Server, t addons.Target, only []string) (*updatePlan, error) {
	list, err := p.installed(ctx, v, t)
	if err != nil {
		return nil, err
	}
	found, err := p.updates(ctx, t, list)
	if err != nil {
		return nil, err
	}
	held, err := p.Store.Held(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	projects := p.projects(ctx, list)
	have := map[string][]string{} // project ids by site
	var titles []string
	for _, k := range list {
		for site, f := range k.files {
			have[site] = append(have[site], f.Project)
		}
	}
	for _, x := range projects {
		titles = append(titles, x.Title)
	}
	out := &updatePlan{Updates: []updateRow{}, Added: []addedRow{}, Skipped: []updateRow{}}
	sum := sha256.New()
	add := func(f addons.File, replaces string) {
		out.files = append(out.files, artifact(f, replaces))
		fmt.Fprintf(sum, "%q %q %q\n", replaces, f.Provider, f.ID)
	}
	for _, k := range list {
		f := found[k.Name]
		if f == nil || len(only) > 0 && !slices.Contains(only, k.Name) {
			continue
		}
		old := k.best()
		if len(only) == 0 && held[old.Provider+"/"+old.Project] {
			continue
		}
		row := updateRow{Name: k.Name, Title: k.Name, From: old.Name, To: f.Name}
		if x, ok := projects[old.Provider+"/"+old.Project]; ok {
			row.Title, row.Page = x.Title, x.Page
		}
		if !addons.Allowed(f.Artifact.URL) {
			row.Reason = "download_blocked"
			out.Skipped = append(out.Skipped, row)
			continue
		}
		if fresh := news(*f, *old, have[f.Provider]); len(fresh.Needs)+len(fresh.Incompatible) > 0 {
			pr, err := p.provider(f.Provider)
			if err != nil {
				return nil, err
			}
			files, names, err := addons.Resolve(ctx, pr, t, fresh, addons.Have{Projects: have[f.Provider], Titles: titles})
			var problem *addons.Problem
			if errors.As(err, &problem) {
				var h *httpx.Error
				errors.As(addonError(err), &h)
				row.Reason, row.Detail = h.Code, problem.Project.Title
				out.Skipped = append(out.Skipped, row)
				continue
			}
			if err != nil {
				return nil, addonError(err)
			}
			for _, d := range files[1:] {
				title := names[d.Project].Title
				have[f.Provider], titles = append(have[f.Provider], d.Project), append(titles, title)
				out.Added = append(out.Added, addedRow{title, d.Name})
				add(d, "")
			}
		}
		out.Updates = append(out.Updates, row)
		add(*f, k.Name)
	}
	out.Token = hex.EncodeToString(sum.Sum(nil))
	return out, nil
}

func (p *Panel) addonPlan(w http.ResponseWriter, r *http.Request, q *request) error {
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	plan, err := p.planUpdates(r.Context(), q.server, t, nil)
	if err != nil {
		return err
	}
	return httpx.OK(w, plan)
}

func (p *Panel) updateAddons(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Names  []string `json:"names"` // empty for all
		Backup bool     `json:"backup"`
		// Plan is the token of the plan the person agreed to, if they saw one.
		Plan string `json:"plan"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	// Halfway through is the worst place to stop, so finish even if the
	// browser goes away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), longJob)
	defer cancel()
	t, err := p.addonTarget(ctx, q.server)
	if err != nil {
		return err
	}
	plan, err := p.planUpdates(ctx, q.server, t, in.Names)
	if err != nil {
		return err
	}
	if in.Plan != "" && in.Plan != plan.Token {
		return httpx.Err(http.StatusConflict, "plan_changed")
	}
	names, added := []string{}, []string{}
	for _, u := range plan.Updates {
		names = append(names, u.Name)
	}
	for _, a := range plan.Added {
		added = append(added, a.Title)
	}
	out := map[string]any{"updated": names, "added": added, "skipped": plan.Skipped}
	if len(plan.files) == 0 {
		if len(plan.Skipped) > 0 {
			s := plan.Skipped[0]
			if s.Detail == "" {
				s.Detail = s.Title
			}
			return &httpx.Error{Status: http.StatusConflict, Code: s.Reason, Detail: s.Detail}
		}
		return httpx.OK(w, out)
	}
	base := "/servers/" + q.server.ID
	if in.Backup {
		if err := p.call(ctx, q.server.NodeID, "POST", base+"/backups", node.BackupRequest{Wait: true}, nil); err != nil {
			return err
		}
	}
	if err := p.call(ctx, q.server.NodeID, "POST", base+"/addons", node.AddonInstall{Folder: t.Folder(), Files: plan.files}, nil); err != nil {
		return err
	}
	q.note = strings.Join(append(names, added...), ", ")
	return httpx.OK(w, out)
}

func (p *Panel) changeAddons(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Op    string   `json:"op"`
		Names []string `json:"names"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	t, err := p.addonTarget(r.Context(), q.server)
	if err != nil {
		return err
	}
	q.note = in.Op + " " + strings.Join(in.Names, ", ")
	if err := p.call(r.Context(), q.server.NodeID, "POST", "/servers/"+q.server.ID+"/addons/change", node.AddonChange{Folder: t.Folder(), Op: in.Op, Names: in.Names}, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}
