// Package panel is the web side of Falcon: sign-in, permissions and the API
// the interface uses. It never touches server files itself; nodes do.
package panel

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/addons"
	"falcon-panel/internal/auth"
	"falcon-panel/internal/https"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
	"falcon-panel/internal/tunnel"
)

type Config struct {
	Store     *store.Store
	Catalog   *software.Catalog
	UI        fs.FS
	Version   string
	SetupCode string // needed to create the first admin
	HTTP      *http.Client
	Port      int // where nodes and browsers connect
	SFTPPort  int // 0 when it is off
	// Release is where installers are published, such as
	// https://github.com/someone/falcon/releases/latest/download, or "".
	Release string
	// Language is the one people see until they pick their own, or "".
	Language string
	NodePin  string // fingerprint of the certificate nodes see
}

type Panel struct {
	Config
	perAccount *auth.Limiter // address + username
	perAddress *auth.Limiter
	perCode    *auth.Limiter // user id: codes of two-step login
	questions  questions     // passkeys being made or used right now

	mu      sync.Mutex
	nodes   map[string]*tunnel.Client
	sockets map[*socket]struct{}
	moves   map[string]*move // by server

	Modrinth   *addons.ModrinthAPI
	CurseForge *addons.CurseForgeAPI
	HTTPS      *https.Manager
	identified map[string]identified // installed files, by SHA-512

	quiet map[string]int // looks in a row at which a machine did not answer

	alerts     *http.Client
	alertRetry time.Duration // the pause after the first try; it grows

	logs     logSite
	pictures *http.Client
	fetching chan struct{} // holds one for each picture being fetched
}

func New(c Config) *Panel {
	p := &Panel{
		Config:     c,
		perAccount: auth.NewLimiter(5, time.Minute),
		perAddress: auth.NewLimiter(30, time.Minute),
		perCode:    auth.NewLimiter(5, 5*time.Minute),
		nodes:      map[string]*tunnel.Client{},
		sockets:    map[*socket]struct{}{},
		moves:      map[string]*move{},
		quiet:      map[string]int{},
		Modrinth:   addons.NewModrinth(c.HTTP),
		identified: map[string]identified{},
		alerts:     alertClient(),
		alertRetry: 2 * time.Second,
		logs:       mclogs(),
		pictures:   pictureClient(),
		fetching:   make(chan struct{}, picturesNow),
	}
	p.CurseForge = addons.NewCurseForge(c.HTTP, p.Key)
	return p
}

type access int

const (
	public access = iota // no sign-in
	member               // any signed-in user
	self                 // a user's own account: in a browser, never with an API key
	admin
	owner    // admin things that could open other doors: never with an API key
	onServer // needs the route's permission on the server in the path
)

type handler func(http.ResponseWriter, *http.Request, *request) error

type route struct {
	pattern string
	access  access
	perm    string
	log     string // action to record in the activity log when it succeeds
	handle  handler
}

// request carries what the checks have already looked up.
type request struct {
	user   store.User
	token  string
	server store.Server
	perms  []string // what the user may do on server
	note   string   // detail for the activity log
	key    string   // name of the API key that was used, if any
}

func (p *Panel) routes() []route {
	return []route{
		{"GET /api/bootstrap", public, "", "", p.bootstrap},
		{"POST /api/setup", public, "", "setup", p.setup},
		{"POST /api/login", public, "", "login", p.login},
		{"POST /api/login/passkey", public, "", "", p.askPasskey},
		{"PUT /api/login/passkey", public, "", "login", p.passkeyLogin},
		{"POST /api/logout", self, "", "", p.logout},
		{"POST /api/password", self, "", "password", p.changePassword},

		{"GET /api/account", self, "", "", p.account},
		{"POST /api/account/totp", self, "", "", p.newTOTP},
		{"PUT /api/account/totp", self, "", "two_step_on", p.enableTOTP},
		{"POST /api/account/totp/off", self, "", "two_step_off", p.disableTOTP},
		{"POST /api/account/passkeys", self, "", "", p.newPasskey},
		{"PUT /api/account/passkeys", self, "", "passkey_add", p.addPasskey},
		{"DELETE /api/account/passkeys/{passkey}", self, "", "passkey_delete", p.deletePasskey},
		{"POST /api/account/keys", self, "", "key_create", p.createKey},
		{"DELETE /api/account/keys/{key}", self, "", "key_delete", p.deleteKey},
		{"DELETE /api/account/sessions", self, "", "sessions_end", p.endOtherSessions},
		{"DELETE /api/account/sessions/{session}", self, "", "sessions_end", p.endSession},

		{"GET /api/users", admin, "", "", p.listUsers},
		{"POST /api/users", owner, "", "user_create", p.createUser},
		{"PATCH /api/users/{user}", owner, "", "user_update", p.updateUser},
		{"DELETE /api/users/{user}", owner, "", "user_delete", p.deleteUser},
		{"GET /api/activity", admin, "", "", p.activity},

		{"GET /api/update", admin, "", "", p.findUpdate},

		{"GET /api/curseforge", member, "", "", p.curseForgeStatus},
		{"PUT /api/curseforge", admin, "", "curseforge_key", p.setCurseForgeKey},

		{"GET /api/storage", admin, "", "", p.storageStatus},
		{"PUT /api/storage", owner, "", "storage", p.setStorage},
		{"DELETE /api/storage", owner, "", "storage_off", p.dropStorage},
		{"GET /api/storage/backups", admin, "", "", p.storedBackups},
		{"DELETE /api/storage/backups/{server}/{backup}", admin, "", "backup_delete", p.deleteStored},

		{"GET /api/https", admin, "", "", p.domainStatus},
		{"PUT /api/https", admin, "", "domain", p.setDomain},
		{"GET /api/dbhosts", member, "", "", p.listDBHosts},
		{"POST /api/dbhosts", admin, "", "dbhost_create", p.saveDBHost},
		{"PUT /api/dbhosts/{host}", admin, "", "dbhost_update", p.saveDBHost},
		{"DELETE /api/dbhosts/{host}", admin, "", "dbhost_delete", p.deleteDBHost},
		{"GET /api/nodes", admin, "", "", p.listNodes},
		{"POST /api/nodes/join", admin, "", "node_code", p.joinNode},
		{"PATCH /api/nodes/{node}", admin, "", "node_update", p.updateNode},
		{"DELETE /api/nodes/{node}", admin, "", "node_delete", p.deleteNode},
		{"GET /api/node", member, "", "", p.nodeInfo},
		{"GET /api/software", member, "", "", p.kinds},
		{"GET /api/software/{kind}/versions", member, "", "", p.versions},
		{"GET /api/software/{kind}/versions/{version}/loaders", member, "", "", p.loaders},

		{"POST /api/uploads", admin, "", "", p.uploadServer},
		{"DELETE /api/uploads/{upload}", admin, "", "", p.dropUpload},

		{"GET /api/packs", member, "", "", p.searchPacks},
		{"GET /api/picture", member, "", "", p.picture},
		{"GET /api/packs/categories", member, "", "", p.packCategories},
		{"GET /api/packs/versions", member, "", "", p.packVersions},

		{"GET /api/servers", member, "", "", p.listServers},
		{"POST /api/servers", admin, "", "server_create", p.createServer},
		{"GET /api/servers/{id}", onServer, seeServer, "", p.getServer},
		{"PATCH /api/servers/{id}", onServer, editSettings, "settings", p.updateServer},
		{"DELETE /api/servers/{id}", onServer, adminOnly, "server_delete", p.deleteServer},
		{"POST /api/servers/{id}/move", onServer, adminOnly, "", p.moveServer},
		{"GET /api/servers/{id}/icon", onServer, seeServer, "", p.icon},
		{"PUT /api/servers/{id}/icon", onServer, editSettings, "icon", p.pass("icon")},
		{"DELETE /api/servers/{id}/icon", onServer, editSettings, "icon", p.pass("icon")},
		{"GET /api/servers/{id}/proxy", onServer, editSettings, "", p.getProxy},
		{"PUT /api/servers/{id}/proxy", onServer, editSettings, "proxy", p.setProxy},
		{"POST /api/servers/{id}/install", onServer, editSettings, "install", p.installServer},
		{"POST /api/servers/{id}/pack", onServer, useAddons, "pack", p.installPack},
		{"POST /api/servers/{id}/power", onServer, usePower, "power", p.power},
		{"POST /api/servers/{id}/command", onServer, sendCommands, "command", p.command},
		{"GET /api/servers/{id}/commands", onServer, sendCommands, "", p.pass("commands")},
		{"GET /api/servers/{id}/players", onServer, viewConsole, "", p.pass("players")},
		{"POST /api/servers/{id}/share", onServer, viewConsole, "log_share", p.shareLog},
		{"DELETE /api/servers/{id}/share", onServer, viewConsole, "log_unshare", p.unshareLog},
		{"GET /api/servers/{id}/alert", onServer, editSettings, "", p.alertStatus},
		{"PUT /api/servers/{id}/alert", onServer, editSettings, "alert", p.setAlert},
		{"GET /api/servers/{id}/ws", onServer, seeServer, "", p.watch},

		{"GET /api/servers/{id}/files", onServer, readFiles, "", p.pass("files")},
		{"GET /api/servers/{id}/search", onServer, readFiles, "", p.pass("search")},
		{"POST /api/servers/{id}/files", onServer, writeFiles, "files", p.changeFiles},
		{"GET /api/servers/{id}/file", onServer, readFiles, "", p.downloadFile},
		{"PUT /api/servers/{id}/file", onServer, writeFiles, "file_write", p.uploadFile},
		{"GET /api/servers/{id}/zip", onServer, readFiles, "", p.downloadFolder},
		{"GET /api/servers/{id}/props", onServer, editSettings, "", p.pass("props")},
		{"PATCH /api/servers/{id}/props", onServer, editSettings, "props", p.pass("props")},

		{"GET /api/servers/{id}/addons", onServer, useAddons, "", p.listAddons},
		{"GET /api/servers/{id}/addons/search", onServer, useAddons, "", p.searchAddons},
		{"GET /api/servers/{id}/addons/categories", onServer, useAddons, "", p.addonCategories},
		{"GET /api/servers/{id}/addons/project", onServer, useAddons, "", p.addonDetail},
		{"GET /api/servers/{id}/addons/icon", onServer, useAddons, "", p.addonIcon},
		{"GET /api/servers/{id}/addons/changelog", onServer, useAddons, "", p.addonChangelog},
		{"PUT /api/servers/{id}/addons/hold", onServer, useAddons, "", p.holdAddon},
		{"GET /api/servers/{id}/addons/versions", onServer, useAddons, "", p.addonVersions},
		{"GET /api/servers/{id}/addons/updates", onServer, useAddons, "", p.addonUpdates},
		{"GET /api/servers/{id}/addons/plan", onServer, useAddons, "", p.addonPlan},
		{"POST /api/servers/{id}/addons/install", onServer, useAddons, "addon_install", p.installAddon},
		{"POST /api/servers/{id}/addons/update", onServer, useAddons, "addon_update", p.updateAddons},
		{"POST /api/servers/{id}/addons/change", onServer, useAddons, "addon_change", p.changeAddons},

		{"GET /api/servers/{id}/databases", onServer, useDatabases, "", p.listDatabases},
		{"POST /api/servers/{id}/databases", onServer, useDatabases, "database_create", p.createDatabase},
		{"DELETE /api/servers/{id}/databases/{database}", onServer, useDatabases, "database_delete", p.deleteDatabase},
		{"POST /api/servers/{id}/databases/{database}/password", onServer, useDatabases, "database_password", p.rotateDatabase},

		{"GET /api/servers/{id}/node", onServer, seeServer, "", p.serverNode},
		{"GET /api/servers/{id}/usage", onServer, seeServer, "", p.pass("usage")},
		{"GET /api/servers/{id}/backups", onServer, useBackups, "", p.pass("backups")},
		{"POST /api/servers/{id}/backups", onServer, useBackups, "backup", p.createBackup},
		{"POST /api/servers/{id}/backups/cancel", onServer, useBackups, "backup_cancel", p.pass("backups/cancel")},
		{"GET /api/servers/{id}/backups/{backup}", onServer, useBackups, "backup_download", p.downloadBackup},
		{"DELETE /api/servers/{id}/backups/{backup}", onServer, useBackups, "backup_delete", p.onBackup("")},
		{"POST /api/servers/{id}/backups/{backup}/restore", onServer, useBackups, "backup_restore", p.restoreBackup},

		{"GET /api/servers/{id}/schedules", onServer, editSchedules, "", p.listSchedules},
		{"POST /api/servers/{id}/schedules", onServer, editSchedules, "schedule_create", p.createSchedule},
		{"PUT /api/servers/{id}/schedules/{schedule}", onServer, editSchedules, "schedule_update", p.updateSchedule},
		{"DELETE /api/servers/{id}/schedules/{schedule}", onServer, editSchedules, "schedule_delete", p.deleteSchedule},
		{"POST /api/servers/{id}/schedules/{schedule}/run", onServer, editSchedules, "", p.runScheduleNow},

		{"GET /api/servers/{id}/access", onServer, adminOnly, "", p.listAccess},
		{"PUT /api/servers/{id}/access/{user}", onServer, adminOnly, "access", p.setAccess},
	}
}

func (p *Panel) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, r := range p.routes() {
		mux.Handle(r.pattern, p.guard(r))
	}
	mux.Handle("/api/", httpx.Handler(func(http.ResponseWriter, *http.Request) error {
		return httpx.Err(http.StatusNotFound, "not_found")
	}))
	mux.Handle("/", p.static())
	return p.toHTTPS(headers(http.NewCrossOriginProtection().Handler(mux)))
}

// guard is the one place where access is decided.
func (p *Panel) guard(rt route) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		q := &request{}
		if err := p.check(rt, w, r, q); err != nil {
			return err
		}
		if rt.log == "" {
			return rt.handle(w, r, q)
		}
		rec := &recorder{ResponseWriter: w}
		if err := rt.handle(rec, r, q); err != nil {
			return err
		}
		if rec.status < 400 {
			p.record(r.Context(), q.who(), q.server, rt.log, q.note)
		}
		return nil
	}
}

func (p *Panel) check(rt route, w http.ResponseWriter, r *http.Request, q *request) (err error) {
	if rt.access == public {
		return nil
	}
	if key, ok := bearer(r); ok {
		if err := p.withKey(rt, r, q, key); err != nil {
			return err
		}
	} else if q.user, q.token, err = p.session(w, r); err != nil {
		return err
	}
	switch rt.access {
	case member, self:
		return nil
	case admin, owner:
		if q.user.Admin {
			return nil
		}
	case onServer:
		q.server, err = p.Store.Server(r.Context(), r.PathValue("id"))
		if err == nil {
			q.perms, err = p.permsOn(r.Context(), q.user, q.server.ID)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		// The same answer either way, so ids cannot be probed.
		if err != nil || len(q.perms) == 0 {
			return httpx.Err(http.StatusNotFound, "not_found")
		}
		if rt.perm == seeServer || slices.Contains(q.perms, rt.perm) {
			if m := p.moveOf(q.server.ID); m != nil && m.Error == "" && r.Method != "GET" {
				return errMoving
			}
			return nil
		}
	}
	return httpx.Err(http.StatusForbidden, "forbidden")
}

// record writes to the activity log. A full disk must not undo what the user
// just did, so a failure is only reported.
func (p *Panel) record(ctx context.Context, user string, v store.Server, action, detail string) {
	if len(detail) > 500 {
		detail = strings.ToValidUTF8(detail[:500], "") + "..."
	}
	a := store.Activity{Username: user, ServerID: v.ID, ServerName: v.Name, Action: action, Detail: detail}
	if err := p.Store.AddActivity(context.WithoutCancel(ctx), a); err != nil {
		slog.Error("cannot write the activity log", "err", err)
	}
}

// recorder remembers the status, because a forwarded request can fail without
// returning an error here.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(s int) { r.status = s; r.ResponseWriter.WriteHeader(s) }

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https://cdn.modrinth.com https://media.forgecdn.net; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func (p *Panel) static() http.Handler {
	files := http.FileServerFS(p.UI)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if path.Clean(r.URL.Path) == "/" {
			if _, err := fs.Stat(p.UI, "index.html"); err != nil {
				http.Error(w, "The interface was not built. Run: npm run build (in web/)", http.StatusInternalServerError)
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}

// sameOrigin guards WebSockets, which browsers let any site open.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // not a browser
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}
