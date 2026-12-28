package panel

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/store"
)

const (
	cookieName  = "falcon_session"
	sessionLife = 30 * 24 * time.Hour
)

// dummyHash makes an unknown username take as long as a wrong password.
var dummyHash = sync.OnceValue(func() string { return auth.Hash(rand.Text()) })

var errSignedOut = httpx.Err(http.StatusUnauthorized, "signed_out")

type userView struct {
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
}

func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func setCookie(w http.ResponseWriter, r *http.Request, token string, life time.Duration) {
	c := &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode, MaxAge: int(life.Seconds())}
	if life <= 0 {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (p *Panel) session(w http.ResponseWriter, r *http.Request) (store.User, string, error) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return store.User{}, "", errSignedOut
	}
	u, s, err := p.Store.SessionUser(r.Context(), c.Value)
	if errors.Is(err, store.ErrNotFound) {
		return u, "", errSignedOut
	}
	if err != nil {
		return u, "", err
	}
	if from := clientKey(r); time.Since(s.SeenAt) > 5*time.Minute || from != s.Address {
		if err := p.Store.SessionSeen(r.Context(), c.Value, from, agentOf(r)); err != nil {
			slog.Warn("cannot note that a session was used", "err", err)
		}
	}
	if time.Until(s.ExpiresAt) < sessionLife-24*time.Hour {
		if err := p.Store.ExtendSession(r.Context(), c.Value, time.Now().Add(sessionLife)); err == nil {
			setCookie(w, r, c.Value, sessionLife)
		}
	}
	return u, c.Value, nil
}

func (p *Panel) signIn(w http.ResponseWriter, r *http.Request, u store.User) error {
	token := rand.Text()
	s := store.Session{Address: clientKey(r), Agent: agentOf(r), ExpiresAt: time.Now().Add(sessionLife)}
	if err := p.Store.CreateSession(r.Context(), token, u.ID, s); err != nil {
		return err
	}
	setCookie(w, r, token, sessionLife)
	return httpx.OK(w, userView{u.Username, u.Admin})
}

func (p *Panel) bootstrap(w http.ResponseWriter, r *http.Request, _ *request) error {
	out := struct {
		Version  string    `json:"version"`
		Language string    `json:"language"`
		Setup    bool      `json:"setup"`
		SFTP     int       `json:"sftp_port"` // 0 when it is off
		User     *userView `json:"user"`
	}{Version: p.Version, Language: p.Language, SFTP: p.SFTPPort}
	if u, _, err := p.session(w, r); err == nil {
		out.User = &userView{u.Username, u.Admin}
	} else if n, err := p.Store.CountUsers(r.Context()); err != nil {
		return err
	} else {
		out.Setup = n == 0
	}
	return httpx.OK(w, out)
}

// clientKey groups an IPv6 network as one address: a single home has billions.
func clientKey(r *http.Request) string { return addressKey(r.RemoteAddr) }

func addressKey(address string) string {
	host, _, _ := net.SplitHostPort(address)
	a, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	a = a.Unmap().WithZone("")
	if a.Is6() {
		if n, err := a.Prefix(64); err == nil {
			return n.String()
		}
	}
	return a.String()
}

func (p *Panel) throttle(w http.ResponseWriter, r *http.Request, account string) error {
	ip := clientKey(r)
	wait, ok := p.perAddress.Take(ip)
	if ok {
		wait, ok = p.perAccount.Take(ip + "|" + strings.ToLower(account))
	}
	if ok {
		return nil
	}
	return tooMany(w, wait)
}

func tooMany(w http.ResponseWriter, wait time.Duration) error {
	secs := strconv.Itoa(int(math.Ceil(wait.Seconds())))
	w.Header().Set("Retry-After", secs)
	return &httpx.Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts", Detail: secs}
}

type credentials struct {
	Code     string `json:"code,omitempty"`
	Username string `json:"username"`
	Password string `json:"password"`
	OTP      string `json:"otp,omitempty"` // two-step login: from an app, or a recovery code
}

var goodName = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

func checkPassword(s string) error {
	if n := len(s); n < 8 || n > 256 {
		return httpx.Bad("bad_password")
	}
	return nil
}

func (p *Panel) setup(w http.ResponseWriter, r *http.Request, rq *request) error {
	var q credentials
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	if n, err := p.Store.CountUsers(r.Context()); err != nil {
		return err
	} else if n > 0 {
		return httpx.Err(http.StatusConflict, "already_set_up")
	}
	if err := p.throttle(w, r, "setup"); err != nil {
		return err
	}
	given := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(q.Code), "-", ""))
	want := strings.ReplaceAll(p.SetupCode, "-", "")
	if want == "" || subtle.ConstantTimeCompare([]byte(given), []byte(want)) != 1 {
		return httpx.Err(http.StatusForbidden, "wrong_code")
	}
	p.perAccount.Reset(clientKey(r) + "|setup")
	if !goodName.MatchString(q.Username) {
		return httpx.Bad("bad_username")
	}
	if err := checkPassword(q.Password); err != nil {
		return err
	}
	u, err := p.Store.CreateFirstAdmin(r.Context(), q.Username, auth.Hash(q.Password))
	if errors.Is(err, store.ErrConflict) {
		return httpx.Err(http.StatusConflict, "already_set_up")
	}
	if err != nil {
		return err
	}
	rq.user, rq.note = u, clientKey(r)
	return p.signIn(w, r, u)
}

func (p *Panel) login(w http.ResponseWriter, r *http.Request, rq *request) error {
	var q credentials
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	if len(q.Password) > 256 || len(q.Username) > 64 {
		return httpx.Err(http.StatusUnauthorized, "wrong_login")
	}
	if err := p.throttle(w, r, q.Username); err != nil {
		return err
	}
	u, err := p.Store.UserByName(r.Context(), q.Username)
	hash := u.PasswordHash
	if errors.Is(err, store.ErrNotFound) {
		hash = dummyHash()
	} else if err != nil {
		return err
	}
	if !auth.Verify(hash, q.Password) || err != nil {
		// The name is recorded only if it exists: people sometimes type their
		// password into the wrong box.
		p.record(r.Context(), u.Username, store.Server{}, "login_failed", clientKey(r))
		return httpx.Err(http.StatusUnauthorized, "wrong_login")
	}
	p.perAccount.Reset(clientKey(r) + "|" + strings.ToLower(q.Username))
	if u.TOTP != "" {
		if err := p.secondStep(w, r, u, q.OTP); err != nil {
			return err
		}
	}
	rq.user, rq.note = u, clientKey(r)
	return p.signIn(w, r, u)
}

func (p *Panel) logout(w http.ResponseWriter, r *http.Request, q *request) error {
	if err := p.Store.DeleteSession(r.Context(), q.token); err != nil {
		return err
	}
	p.dropSockets(func(s *socket) bool { return s.token == q.token })
	setCookie(w, r, "", 0)
	return httpx.NoContent(w)
}

func (p *Panel) changePassword(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if err := checkPassword(in.New); err != nil {
		return err
	}
	if err := p.confirm(w, r, q, in.Old); err != nil {
		return err
	}
	if err := p.Store.SetPassword(r.Context(), q.user.ID, auth.Hash(in.New)); err != nil {
		return err
	}
	p.dropUser(q.user.ID)
	return p.signIn(w, r, q.user)
}

// confirm asks for the password again before a change that would let someone
// who found an open browser stay in.
func (p *Panel) confirm(w http.ResponseWriter, r *http.Request, q *request, password string) error {
	if err := p.throttle(w, r, q.user.Username); err != nil {
		return err
	}
	if len(password) > 256 || !auth.Verify(q.user.PasswordHash, password) {
		return httpx.Err(http.StatusForbidden, "wrong_password")
	}
	p.perAccount.Reset(clientKey(r) + "|" + strings.ToLower(q.user.Username))
	return nil
}

// socket is an open console. Signing out must close it, not just stop the
// next request.
type socket struct {
	user   int64
	token  string
	cancel context.CancelFunc
}

func (p *Panel) addSocket(s *socket) (remove func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sockets[s] = struct{}{}
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.sockets, s)
	}
}

func (p *Panel) dropSockets(match func(*socket) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for s := range p.sockets {
		if match(s) {
			s.cancel()
		}
	}
}

// agentOf is what the browser calls itself. Some, such as Edge, only give
// their own name at the very end.
func agentOf(r *http.Request) string { return clipTo(r.UserAgent(), 300) }
