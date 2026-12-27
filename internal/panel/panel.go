// Package panel is the web side of Falcon: sign-in, permissions and the API
// the interface uses. It never touches server files itself; nodes do.
package panel

import (
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/auth"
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
}

type Panel struct {
	Config
	perAccount *auth.Limiter // address + username
	perAddress *auth.Limiter

	mu      sync.Mutex
	nodes   map[string]*tunnel.Client
	sockets map[*socket]struct{}
}

func New(c Config) *Panel {
	return &Panel{
		Config:     c,
		perAccount: auth.NewLimiter(5, time.Minute),
		perAddress: auth.NewLimiter(30, time.Minute),
		nodes:      map[string]*tunnel.Client{},
		sockets:    map[*socket]struct{}{},
	}
}

func (p *Panel) AttachNode(id string, c *tunnel.Client) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nodes[id] = c
}

type access int

const (
	public access = iota // no sign-in
	member               // any signed-in user
	admin
	onServer // needs the route's permission on the server in the path
)

type perm string

const (
	seeServer    perm = "view"
	sendCommands perm = "console"
	usePower     perm = "power"
	editSettings perm = "settings"
)

type route struct {
	pattern string
	access  access
	perm    perm
	handle  func(http.ResponseWriter, *http.Request, *request) error
}

// request carries what the checks have already looked up.
type request struct {
	user   store.User
	token  string
	server store.Server
}

func (p *Panel) routes() []route {
	return []route{
		{"GET /api/bootstrap", public, "", p.bootstrap},
		{"POST /api/setup", public, "", p.setup},
		{"POST /api/login", public, "", p.login},
		{"POST /api/logout", member, "", p.logout},
		{"POST /api/password", member, "", p.changePassword},

		{"GET /api/node", admin, "", p.nodeInfo},
		{"GET /api/software", admin, "", p.kinds},
		{"GET /api/software/{kind}/versions", admin, "", p.versions},

		{"GET /api/servers", member, "", p.listServers},
		{"POST /api/servers", admin, "", p.createServer},
		{"GET /api/servers/{id}", onServer, seeServer, p.getServer},
		{"PATCH /api/servers/{id}", onServer, editSettings, p.updateServer},
		{"DELETE /api/servers/{id}", admin, "", p.deleteServer},
		{"POST /api/servers/{id}/install", onServer, editSettings, p.installServer},
		{"POST /api/servers/{id}/power", onServer, usePower, p.toNode("power")},
		{"POST /api/servers/{id}/command", onServer, sendCommands, p.toNode("command")},
		{"GET /api/servers/{id}/ws", onServer, seeServer, p.watch},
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
	return headers(http.NewCrossOriginProtection().Handler(mux))
}

// guard is the one place where access is decided.
func (p *Panel) guard(rt route) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		q := &request{}
		if rt.access == public {
			return rt.handle(w, r, q)
		}
		var err error
		if q.user, q.token, err = p.session(w, r); err != nil {
			return err
		}
		switch rt.access {
		case member:
		case admin:
			if !q.user.Admin {
				return httpx.Err(http.StatusForbidden, "forbidden")
			}
		case onServer:
			q.server, err = p.Store.Server(r.Context(), r.PathValue("id"))
			if err != nil && err != store.ErrNotFound {
				return err
			}
			// The same answer either way, so ids cannot be probed.
			if err != nil || !p.allowed(q.user, q.server, rt.perm) {
				return httpx.Err(http.StatusNotFound, "not_found")
			}
		default:
			return httpx.Err(http.StatusForbidden, "forbidden")
		}
		return rt.handle(w, r, q)
	}
}

// allowed says whether the user has a permission on a server.
func (p *Panel) allowed(u store.User, _ store.Server, _ perm) bool { return u.Admin }

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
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
