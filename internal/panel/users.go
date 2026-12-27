package panel

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/store"
)

// What a user can be allowed to do on a server. Having any of these also lets
// them see it.
const (
	viewConsole   = "console_view"
	sendCommands  = "console_send"
	usePower      = "power"
	readFiles     = "files_read"
	writeFiles    = "files_write"
	useBackups    = "backups"
	editSchedules = "schedules"
	editSettings  = "settings"
	useAddons     = "addons"
	useDatabases  = "databases"

	seeServer = "" // any access at all
	adminOnly = "admin"
)

var grantable = []string{viewConsole, sendCommands, usePower, readFiles, writeFiles, useAddons, useBackups, editSchedules, useDatabases, editSettings}

var allPerms = append(slices.Clone(grantable), adminOnly)

func (p *Panel) permsOn(ctx context.Context, u store.User, serverID string) ([]string, error) {
	perms, err := p.permsEverywhere(ctx, u)
	if err != nil {
		return nil, err
	}
	return perms(serverID), nil
}

func (p *Panel) permsEverywhere(ctx context.Context, u store.User) (func(serverID string) []string, error) {
	if u.Admin {
		return func(string) []string { return allPerms }, nil
	}
	a, err := p.Store.Access(ctx, u.ID)
	return func(id string) []string { return a[id] }, err
}

type userRow struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
	Created  int64  `json:"created_at"`
	TwoStep  bool   `json:"two_step"`
}

func showUser(u store.User) userRow {
	return userRow{u.ID, u.Username, u.Admin, u.CreatedAt.UnixMilli(), u.TOTP != ""}
}

func (p *Panel) listUsers(w http.ResponseWriter, r *http.Request, _ *request) error {
	list, err := p.Store.Users(r.Context())
	if err != nil {
		return err
	}
	out := make([]userRow, 0, len(list))
	for _, u := range list {
		out = append(out, showUser(u))
	}
	return httpx.OK(w, out)
}

func (p *Panel) createUser(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Admin    bool   `json:"admin"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	if !goodName.MatchString(in.Username) {
		return httpx.Bad("bad_username")
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	u, err := p.Store.CreateUser(r.Context(), in.Username, auth.Hash(in.Password), in.Admin)
	if errors.Is(err, store.ErrConflict) {
		return httpx.Err(http.StatusConflict, "username_taken")
	}
	if err != nil {
		return err
	}
	q.note = u.Username
	return httpx.JSON(w, http.StatusCreated, showUser(u))
}

// target loads the user named in the path.
func (p *Panel) target(r *http.Request) (store.User, error) {
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return store.User{}, httpx.Err(http.StatusNotFound, "no_such_user")
	}
	u, err := p.Store.User(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return u, httpx.Err(http.StatusNotFound, "no_such_user")
	}
	return u, err
}

func userError(err error) error {
	switch {
	case errors.Is(err, store.ErrLastAdmin):
		return httpx.Err(http.StatusConflict, "last_admin")
	case errors.Is(err, store.ErrNotFound):
		return httpx.Err(http.StatusNotFound, "no_such_user")
	}
	return err
}

func (p *Panel) updateUser(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Admin    *bool   `json:"admin"`
		Password *string `json:"password"`
		// Someone who lost their phone can only be let in without its codes.
		TwoStep *bool `json:"two_step"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	u, err := p.target(r)
	if err != nil {
		return err
	}
	if in.Password != nil {
		if err := checkPassword(*in.Password); err != nil {
			return err
		}
	}
	if in.TwoStep != nil && *in.TwoStep {
		return httpx.Bad("bad_request") // only they can turn it on
	}
	q.note = u.Username
	if in.Admin != nil {
		if err := p.Store.SetAdmin(r.Context(), u.ID, *in.Admin); err != nil {
			return userError(err)
		}
	}
	if in.Password != nil {
		if err := p.Store.SetPassword(r.Context(), u.ID, auth.Hash(*in.Password)); err != nil {
			return userError(err)
		}
	}
	if in.TwoStep != nil {
		if err := p.Store.SetTOTP(r.Context(), u.ID, "", 0, nil); err != nil {
			return userError(err)
		}
	}
	p.dropUser(u.ID)
	return httpx.NoContent(w)
}

func (p *Panel) deleteUser(w http.ResponseWriter, r *http.Request, q *request) error {
	u, err := p.target(r)
	if err != nil {
		return err
	}
	if u.ID == q.user.ID {
		return httpx.Err(http.StatusConflict, "delete_self")
	}
	q.note = u.Username
	if err := p.Store.DeleteUser(r.Context(), u.ID); err != nil {
		return userError(err)
	}
	p.dropUser(u.ID)
	return httpx.NoContent(w)
}

// dropUser closes a user's consoles. Their browser reconnects, and whatever
// they are no longer allowed to see is refused then.
func (p *Panel) dropUser(id int64) {
	p.dropSockets(func(s *socket) bool { return s.user == id })
}

type accessRow struct {
	ID       int64    `json:"id"`
	Username string   `json:"username"`
	Perms    []string `json:"perms"`
}

// listAccess returns every user who is not an admin; admins can do everything.
func (p *Panel) listAccess(w http.ResponseWriter, r *http.Request, q *request) error {
	users, err := p.Store.Users(r.Context())
	if err != nil {
		return err
	}
	grants, err := p.Store.Grants(r.Context(), q.server.ID)
	if err != nil {
		return err
	}
	has := map[int64][]string{}
	for _, g := range grants {
		has[g.UserID] = g.Perms
	}
	out := []accessRow{}
	for _, u := range users {
		if !u.Admin {
			out = append(out, accessRow{u.ID, u.Username, append([]string{}, has[u.ID]...)})
		}
	}
	return httpx.OK(w, out)
}

func (p *Panel) setAccess(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Perms []string `json:"perms"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	u, err := p.target(r)
	if err != nil {
		return err
	}
	// Keep a fixed order and drop repeats; refuse anything unknown.
	var perms []string
	for _, k := range grantable {
		if slices.Contains(in.Perms, k) {
			perms = append(perms, k)
		}
	}
	for _, k := range in.Perms {
		if !slices.Contains(grantable, k) {
			return httpx.Bad("bad_request")
		}
	}
	// Changing files means seeing them, and sending commands means seeing the answer.
	for _, need := range [][2]string{{writeFiles, readFiles}, {sendCommands, viewConsole}} {
		if slices.Contains(perms, need[0]) && !slices.Contains(perms, need[1]) {
			perms = append(perms, need[1])
		}
	}
	if err := p.Store.SetAccess(r.Context(), q.server.ID, u.ID, perms); err != nil {
		return err
	}
	q.note = u.Username
	p.dropUser(u.ID)
	return httpx.NoContent(w)
}

type activityRow struct {
	ID         int64  `json:"id"`
	At         int64  `json:"at"`
	Username   string `json:"username"`
	ServerID   string `json:"server_id"`
	ServerName string `json:"server_name"`
	Action     string `json:"action"`
	Detail     string `json:"detail"`
}

func (p *Panel) activity(w http.ResponseWriter, r *http.Request, _ *request) error {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, err := p.Store.Activities(r.Context(), r.URL.Query().Get("server"), before, 100)
	if err != nil {
		return err
	}
	out := make([]activityRow, 0, len(list))
	for _, a := range list {
		out = append(out, activityRow{a.ID, a.At.UnixMilli(), a.Username, a.ServerID, a.ServerName, a.Action, a.Detail})
	}
	return httpx.OK(w, out)
}
