package panel

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/store"
)

// keyPrefix marks an API key, for people and for programs that look for
// leaked secrets.
const keyPrefix = "falcon_"

// keyUser finds whose key this is.
func (p *Panel) keyUser(ctx context.Context, key string) (store.User, store.APIKey, error) {
	u, k, err := p.Store.APIKeyUser(ctx, key)
	if err == nil && time.Since(k.UsedAt) > 5*time.Minute {
		if err := p.Store.APIKeyUsed(ctx, k.ID); err != nil {
			slog.Warn("cannot note that a key was used", "err", err)
		}
	}
	return u, k, err
}

// bearer finds the key in "Authorization: Bearer falcon_…". A web server in
// front of the panel may use that header for a password or token of its own,
// which browsers send along; whoever is signed in must not be stopped by it.
func bearer(r *http.Request) (key string, ok bool) {
	kind, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(kind, "Bearer") {
		return "", false
	}
	_, err := r.Cookie(cookieName)
	return key, strings.HasPrefix(key, keyPrefix) || err != nil
}

// withKey lets a program in that sends a key. It may do what its user may,
// except for accounts: a leaked key must not be enough to make a way in that
// stays.
func (p *Panel) withKey(rt route, r *http.Request, q *request, key string) error {
	wrong := httpx.Err(http.StatusUnauthorized, "wrong_key")
	if !strings.HasPrefix(key, keyPrefix) {
		return wrong
	}
	u, k, err := p.keyUser(r.Context(), key)
	if errors.Is(err, store.ErrNotFound) {
		return wrong
	}
	if err != nil {
		return err
	}
	if rt.access == self || rt.access == owner {
		return httpx.Err(http.StatusForbidden, "not_with_key")
	}
	if k.ReadOnly && r.Method != http.MethodGet {
		return httpx.Err(http.StatusForbidden, "read_only_key")
	}
	q.user, q.token, q.key = u, keyToken(k.ID), k.Name
	return nil
}

// keyToken is how an open console remembers that a key opened it.
func keyToken(id int64) string { return "key " + strconv.FormatInt(id, 10) }

// who names the user for the activity log, with the key that acted for them.
func (q *request) who() string {
	if q.key != "" {
		return q.user.Username + " (" + q.key + ")"
	}
	return q.user.Username
}

type sessionRow struct {
	ID      string `json:"id"`
	Current bool   `json:"current"`
	Created int64  `json:"created_at"`
	Seen    int64  `json:"seen_at"`
	Address string `json:"address"`
	Agent   string `json:"agent"`
}

type passkeyRow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Host    string `json:"host"`
	Created int64  `json:"created_at"`
	Used    int64  `json:"used_at"`
}

type keyRow struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ReadOnly bool   `json:"read_only"`
	Created  int64  `json:"created_at"`
	Used     int64  `json:"used_at"`
	Expires  int64  `json:"expires_at"`
}

// milli is 0 for a time that never was.
func milli(t time.Time) int64 {
	if t.IsZero() || t.Unix() == 0 {
		return 0
	}
	return t.UnixMilli()
}

func (p *Panel) account(w http.ResponseWriter, r *http.Request, q *request) error {
	ctx, id := r.Context(), q.user.ID
	left, err1 := p.Store.RecoveryLeft(ctx, id)
	sessions, err2 := p.Store.Sessions(ctx, id)
	passkeys, err3 := p.Store.Passkeys(ctx, id)
	keys, err4 := p.Store.APIKeys(ctx, id)
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		return err
	}
	out := struct {
		TwoStep  bool         `json:"two_step"`
		Recovery int          `json:"recovery_left"`
		Sessions []sessionRow `json:"sessions"`
		Passkeys []passkeyRow `json:"passkeys"`
		Keys     []keyRow     `json:"keys"`
	}{q.user.TOTP != "", left, []sessionRow{}, []passkeyRow{}, []keyRow{}}
	here := store.SessionID(q.token)
	for _, s := range sessions {
		out.Sessions = append(out.Sessions, sessionRow{s.ID, s.ID == here, milli(s.CreatedAt), milli(s.SeenAt), s.Address, s.Agent})
	}
	for _, k := range passkeys {
		out.Passkeys = append(out.Passkeys, passkeyRow{k.ID, k.Name, k.Host, milli(k.CreatedAt), milli(k.UsedAt)})
	}
	for _, k := range keys {
		out.Keys = append(out.Keys, keyRow{k.ID, k.Name, k.ReadOnly, milli(k.CreatedAt), milli(k.UsedAt), milli(k.ExpiresAt)})
	}
	return httpx.OK(w, out)
}

// ---- devices ----

func (p *Panel) endSession(w http.ResponseWriter, r *http.Request, q *request) error {
	id := r.PathValue("session")
	err := p.Store.EndSession(r.Context(), q.user.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	if err != nil {
		return err
	}
	p.dropSockets(func(s *socket) bool { return s.user == q.user.ID && store.SessionID(s.token) == id })
	return httpx.NoContent(w)
}

func (p *Panel) endOtherSessions(w http.ResponseWriter, r *http.Request, q *request) error {
	if err := p.Store.EndOtherSessions(r.Context(), q.user.ID, q.token); err != nil {
		return err
	}
	p.dropSockets(func(s *socket) bool { return s.user == q.user.ID && s.token != q.token })
	return httpx.NoContent(w)
}

// ---- two-step login ----

// secondStep checks the code of someone whose password was right.
func (p *Panel) secondStep(w http.ResponseWriter, r *http.Request, u store.User, otp string) error {
	if strings.TrimSpace(otp) == "" {
		return httpx.Err(http.StatusUnauthorized, "otp_required")
	}
	// Counted for the account, not the address: a password that is known must
	// not let many computers guess the code together.
	key := strconv.FormatInt(u.ID, 10)
	if wait, ok := p.perCode.Take(key); !ok {
		return tooMany(w, wait)
	}
	ok, err := p.checkCode(r.Context(), u, otp)
	if err != nil {
		return err
	}
	if !ok {
		p.record(r.Context(), u.Username, store.Server{}, "login_failed", clientKey(r))
		return httpx.Err(http.StatusUnauthorized, "wrong_otp")
	}
	p.perCode.Reset(key)
	return nil
}

func (p *Panel) checkCode(ctx context.Context, u store.User, otp string) (bool, error) {
	var err error
	if step, ok := auth.CheckCode(u.TOTP, otp, time.Now()); ok {
		err = p.Store.UseTOTP(ctx, u.ID, step)
	} else if c := auth.CleanRecovery(otp); c != "" {
		err = p.Store.UseRecovery(ctx, u.ID, c)
	} else {
		return false, nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

type sureInput struct {
	Password string `json:"password"`
}

// newTOTP makes a secret. Nothing is kept until a code proves that the app
// has it.
func (p *Panel) newTOTP(w http.ResponseWriter, r *http.Request, q *request) error {
	s := auth.NewSecret()
	return httpx.OK(w, map[string]string{"secret": s, "url": auth.SecretURL(s, q.user.Username, "Falcon "+hostOf(r))})
}

func (p *Panel) enableTOTP(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		sureInput
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if err := p.confirm(w, r, q, in.Password); err != nil {
		return err
	}
	step, ok := auth.CheckCode(in.Secret, in.Code, time.Now())
	if !ok {
		return httpx.Bad("wrong_otp")
	}
	codes := auth.RecoveryCodes()
	if err := p.Store.SetTOTP(r.Context(), q.user.ID, in.Secret, step, codes); err != nil {
		return err
	}
	return httpx.OK(w, map[string][]string{"recovery": codes})
}

func (p *Panel) disableTOTP(w http.ResponseWriter, r *http.Request, q *request) error {
	var in sureInput
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if err := p.confirm(w, r, q, in.Password); err != nil {
		return err
	}
	if err := p.Store.SetTOTP(r.Context(), q.user.ID, "", 0, nil); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// ---- passkeys ----

// questions are random values a passkey has to sign. Each is used once, and
// soon.
type questions struct {
	mu   sync.Mutex
	open map[string]question
}

type question struct {
	user  int64 // who makes a new key; 0 for signing in
	until time.Time
}

const (
	answerTime    = 5 * time.Minute
	mostQuestions = 10000
)

func (q *questions) ask(user int64) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := time.Now()
	if q.open == nil {
		q.open = map[string]question{}
	}
	if len(q.open) >= mostQuestions {
		for k, v := range q.open {
			if now.After(v.until) {
				delete(q.open, k)
			}
		}
		if len(q.open) >= mostQuestions {
			return "", httpx.Err(http.StatusTooManyRequests, "too_many_attempts")
		}
	}
	b := make([]byte, 32)
	rand.Read(b)
	c := base64.RawURLEncoding.EncodeToString(b)
	q.open[c] = question{user, now.Add(answerTime)}
	return c, nil
}

func (q *questions) take(challenge string, user int64) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	v, ok := q.open[challenge]
	delete(q.open, challenge)
	return ok && v.user == user && time.Now().Before(v.until)
}

// hostOf is the address in the browser, without the port.
func hostOf(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		return strings.ToLower(strings.Trim(h, "[]"))
	}
	return strings.ToLower(strings.Trim(r.Host, "[]"))
}

func originOf(r *http.Request) string {
	if secure(r) {
		return "https://" + strings.ToLower(r.Host)
	}
	return "http://" + strings.ToLower(r.Host)
}

var errPasskey = httpx.Err(http.StatusUnauthorized, "wrong_passkey")

func (p *Panel) newPasskey(w http.ResponseWriter, r *http.Request, q *request) error {
	var in sureInput
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if err := p.confirm(w, r, q, in.Password); err != nil {
		return err
	}
	// Browsers tie a passkey to a name; a bare IP address has none.
	if net.ParseIP(hostOf(r)) != nil {
		return httpx.Bad("passkey_needs_name")
	}
	c, err := p.questions.ask(q.user.ID)
	if err != nil {
		return err
	}
	known, err := p.Store.Passkeys(r.Context(), q.user.ID)
	if err != nil {
		return err
	}
	have := []string{}
	for _, k := range known {
		if k.Host == hostOf(r) {
			have = append(have, k.Credential)
		}
	}
	return httpx.OK(w, map[string]any{
		"challenge": c, "host": hostOf(r), "username": q.user.Username, "have": have,
		"user": base64.RawURLEncoding.EncodeToString([]byte("falcon-" + strconv.FormatInt(q.user.ID, 10))),
	})
}

func (p *Panel) addPasskey(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Name       string       `json:"name"`
		Credential auth.Encoded `json:"credential"`
		Client     auth.Encoded `json:"client"`
		Data       auth.Encoded `json:"data"`
		Key        auth.Encoded `json:"key"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	name, err := checkName(in.Name)
	if err != nil {
		return err
	}
	challenge := auth.Challenge(in.Client)
	if !p.questions.take(challenge, q.user.ID) {
		return httpx.Bad("passkey_failed")
	}
	count, err := auth.CheckNewPasskey(challenge, originOf(r), hostOf(r), in.Client, in.Data, in.Credential, in.Key)
	if err != nil {
		return httpx.Bad("passkey_failed")
	}
	q.note = name
	k := store.Passkey{UserID: q.user.ID, Credential: base64.RawURLEncoding.EncodeToString(in.Credential), Host: hostOf(r), Name: name, PublicKey: in.Key, Count: count}
	if err := p.Store.AddPasskey(r.Context(), k); errors.Is(err, store.ErrConflict) {
		return httpx.Err(http.StatusConflict, "already_exists")
	} else if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) deletePasskey(w http.ResponseWriter, r *http.Request, q *request) error {
	id, _ := strconv.ParseInt(r.PathValue("passkey"), 10, 64)
	err := p.Store.DeletePasskey(r.Context(), q.user.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) askPasskey(w http.ResponseWriter, r *http.Request, _ *request) error {
	if wait, ok := p.perAddress.Take(clientKey(r)); !ok {
		return tooMany(w, wait)
	}
	c, err := p.questions.ask(0)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"challenge": c, "host": hostOf(r)})
}

// passkeyLogin needs no password and no code: the device has checked the
// person already.
func (p *Panel) passkeyLogin(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Credential auth.Encoded `json:"credential"`
		Client     auth.Encoded `json:"client"`
		Data       auth.Encoded `json:"data"`
		Signature  auth.Encoded `json:"signature"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if wait, ok := p.perAddress.Take(clientKey(r)); !ok {
		return tooMany(w, wait)
	}
	challenge := auth.Challenge(in.Client)
	if !p.questions.take(challenge, 0) {
		return errPasskey
	}
	k, err := p.Store.PasskeyByCredential(r.Context(), base64.RawURLEncoding.EncodeToString(in.Credential))
	if errors.Is(err, store.ErrNotFound) {
		return errPasskey
	}
	if err != nil {
		return err
	}
	u, err := p.Store.User(r.Context(), k.UserID)
	if err != nil {
		return err
	}
	count, err := auth.CheckPasskey(challenge, originOf(r), k.Host, in.Client, in.Data, in.Signature, k.PublicKey, k.Count)
	if err != nil {
		p.record(r.Context(), u.Username, store.Server{}, "login_failed", clientKey(r))
		return errPasskey
	}
	if err := p.Store.PasskeyUsed(r.Context(), k.ID, count); err != nil {
		return err
	}
	q.user, q.note = u, clientKey(r)
	return p.signIn(w, r, u)
}

// ---- API keys ----

var keyDays = []int{0, 30, 90, 365} // 0 never ends

func (p *Panel) createKey(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		sureInput
		Name     string `json:"name"`
		ReadOnly bool   `json:"read_only"`
		Days     int    `json:"days"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	name, err := checkName(in.Name)
	if err != nil {
		return err
	}
	if !slices.Contains(keyDays, in.Days) {
		return httpx.Bad("bad_request")
	}
	if err := p.confirm(w, r, q, in.Password); err != nil {
		return err
	}
	k := store.APIKey{UserID: q.user.ID, Name: name, ReadOnly: in.ReadOnly}
	if in.Days > 0 {
		k.ExpiresAt = time.Now().AddDate(0, 0, in.Days)
	}
	key := keyPrefix + rand.Text()
	if _, err := p.Store.CreateAPIKey(r.Context(), key, k); err != nil {
		return err
	}
	q.note = name
	// The only time it is shown: only a digest of it is kept.
	return httpx.JSON(w, http.StatusCreated, map[string]string{"key": key})
}

func (p *Panel) deleteKey(w http.ResponseWriter, r *http.Request, q *request) error {
	id, _ := strconv.ParseInt(r.PathValue("key"), 10, 64)
	err := p.Store.DeleteAPIKey(r.Context(), q.user.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	if err != nil {
		return err
	}
	p.dropSockets(func(s *socket) bool { return s.token == keyToken(id) })
	return httpx.NoContent(w)
}
