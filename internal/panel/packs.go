package panel

import (
	"context"
	"net/http"

	"falcon-panel/internal/addons"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
)

// packChoice names one version of a modpack.
type packChoice struct {
	Provider string `json:"provider"`
	Project  string `json:"project"`
	File     string `json:"file"`
	// Go ahead without the mods that can only be downloaded by hand.
	SkipMissing bool `json:"skip_missing"`
}

func (p *Panel) searchPacks(w http.ResponseWriter, r *http.Request, _ *request) error {
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	res, err := pr.SearchPacks(r.Context(), searchQuery(r))
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, res)
}

func (p *Panel) packCategories(w http.ResponseWriter, r *http.Request, _ *request) error {
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	list, err := pr.Categories(r.Context(), addons.Target{}, true)
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, list)
}

func (p *Panel) packVersions(w http.ResponseWriter, r *http.Request, _ *request) error {
	pr, err := p.provider(r.URL.Query().Get("provider"))
	if err != nil {
		return err
	}
	files, err := pr.PackFiles(r.Context(), r.URL.Query().Get("project"))
	if err != nil {
		return addonError(err)
	}
	return httpx.OK(w, files)
}

// missingMods is an answer the interface turns into a list of links.
type missingMods struct {
	Error   string           `json:"error"`
	Missing []addons.Project `json:"missing"`
}

// preparePack has the node fetch a modpack, and works out what to install. If
// some mods cannot be downloaded it answers the request itself and returns nil.
func (p *Panel) preparePack(ctx context.Context, w http.ResponseWriter, nodeID string, q packChoice) (*node.PackInstall, software.Build, error) {
	var none software.Build
	pr, err := p.provider(q.Provider)
	if err != nil {
		return nil, none, err
	}
	f, err := pr.File(ctx, q.Project, q.File)
	if err != nil {
		return nil, none, addonError(err)
	}
	if !addons.Allowed(f.Artifact.URL) {
		return nil, none, addonError(addons.ErrBlocked)
	}
	var info node.PackInfo
	if err := p.call(ctx, nodeID, "POST", "/packs", f.Artifact, &info); err != nil {
		return nil, none, err
	}
	pack := &node.PackInstall{ID: info.ID, PackLabel: node.PackLabel{Provider: q.Provider, Project: f.Project, File: f.ID, Name: info.Name, Version: f.Name}}
	if len(info.Wanted) > 0 {
		var missing []addons.Project
		if pack.Files, missing, err = p.CurseForge.PackMods(ctx, info.Wanted); err != nil {
			return nil, none, addonError(err)
		}
		if f.ServerPack != "" {
			if s, err := pr.File(ctx, q.Project, f.ServerPack); err == nil && addons.Allowed(s.Artifact.URL) {
				pack.ServerPack = &s.Artifact
				missing = nil // the author's server version brings its own mods
			}
		}
		if len(missing) > 0 && !q.SkipMissing {
			return nil, none, httpx.JSON(w, http.StatusConflict, missingMods{"pack_missing", missing})
		}
	}
	b, err := p.Catalog.ResolveLoader(ctx, info.Kind, info.Minecraft, info.Loader)
	if err != nil {
		return nil, none, sourceError(err)
	}
	return pack, b, nil
}

// installPack puts a modpack on an existing server, after a backup.
func (p *Panel) installPack(w http.ResponseWriter, r *http.Request, q *request) error {
	var in packChoice
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), longJob)
	defer cancel()
	base := "/servers/" + q.server.ID
	var s node.Status
	if err := p.call(ctx, q.server.NodeID, "GET", base, nil, &s); err != nil {
		return err
	}
	if s.State != node.Offline && s.State != node.Asleep && s.State != node.Crashed && s.State != node.InstallFailed {
		return &httpx.Error{Status: http.StatusConflict, Code: "wrong_state", Detail: string(s.State)}
	}
	pack, b, err := p.preparePack(ctx, w, q.server.NodeID, in)
	if err != nil || pack == nil {
		return err
	}
	if s.Installed {
		if err := p.call(ctx, q.server.NodeID, "POST", base+"/backups", node.BackupRequest{Wait: true}, nil); err != nil {
			return err
		}
	}
	if err := p.call(ctx, q.server.NodeID, "POST", base+"/install", node.InstallRequest{Build: b, Pack: pack}, nil); err != nil {
		return err
	}
	v := q.server
	v.Kind, v.Version, v.Loader = b.Kind, b.Version, loaderOf(b)
	q.note = pack.Name + " " + pack.Version
	if err := p.Store.UpdateServer(ctx, v); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// loaderOf is the version of the mod loader in a build, if it has one.
func loaderOf(b software.Build) string {
	if !software.HasLoader(b.Kind) {
		return ""
	}
	return b.Number
}

// createFromPack fills in what a new server needs when it starts as a modpack.
func (p *Panel) createFromPack(ctx context.Context, w http.ResponseWriter, v *store.Server, in packChoice) (*node.PackInstall, software.Build, error) {
	pack, b, err := p.preparePack(ctx, w, v.NodeID, in)
	if err == nil && pack != nil {
		v.Kind, v.Version, v.Loader = b.Kind, b.Version, loaderOf(b)
	}
	return pack, b, err
}
