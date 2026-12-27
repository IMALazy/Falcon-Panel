package panel

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/store"
)

const maxDatabases = 20 // per server

func (p *Panel) mysql(h store.DBHost) (*sql.DB, error) {
	c := mysql.NewConfig()
	c.Net, c.Addr, c.User, c.Passwd = "tcp", h.Address, h.Username, h.Password
	c.Timeout, c.ReadTimeout, c.WriteTimeout = 5*time.Second, 20*time.Second, 20*time.Second
	c.TLSConfig = "preferred"
	c.InterpolateParams = true // CREATE USER takes no placeholders
	k, err := mysql.NewConnector(c)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(k)
	db.SetMaxOpenConns(2)
	return db, nil
}

func mysqlError(err error) error {
	var m *mysql.MySQLError
	if errors.As(err, &m) {
		switch m.Number {
		case 1045:
			return httpx.Err(http.StatusConflict, "db_login")
		case 1044, 1227, 1410:
			return httpx.Err(http.StatusConflict, "db_rights")
		}
	}
	slog.Warn("database server failed", "err", err)
	return &httpx.Error{Status: http.StatusBadGateway, Code: "db_unreachable", Detail: err.Error()}
}

// ---- hosts ----

type dbHostView struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address,omitempty"`
	Public   string `json:"public_address"`
	Username string `json:"username,omitempty"`
}

// listDBHosts shows everyone the names to choose from, and admins the rest.
// The password is never shown.
func (p *Panel) listDBHosts(w http.ResponseWriter, r *http.Request, q *request) error {
	list, err := p.Store.DBHosts(r.Context())
	if err != nil {
		return err
	}
	out := []dbHostView{}
	for _, h := range list {
		v := dbHostView{ID: h.ID, Name: h.Name, Public: h.Public}
		if q.user.Admin {
			v.Address, v.Username = h.Address, h.Username
		}
		out = append(out, v)
	}
	return httpx.OK(w, out)
}

// hostPort completes "db.example.com" to "db.example.com:3306".
func hostPort(s string) (string, bool) {
	s = strings.TrimSpace(s)
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host, port = strings.Trim(s, "[]"), "3306"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || !goodAddress.MatchString(host) && net.ParseIP(host) == nil {
		return "", false
	}
	return net.JoinHostPort(host, port), true
}

func (p *Panel) saveDBHost(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Name     string `json:"name"`
		Address  string `json:"address"`
		Public   string `json:"public_address"`
		Username string `json:"username"`
		Password string `json:"password"` // empty keeps the old one
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	name, err := checkName(in.Name)
	if err != nil {
		return err
	}
	h := store.DBHost{Name: name, Username: strings.TrimSpace(in.Username), Password: in.Password}
	var ok1, ok2 bool
	h.Address, ok1 = hostPort(in.Address)
	if strings.TrimSpace(in.Public) == "" {
		in.Public = in.Address
	}
	h.Public, ok2 = hostPort(in.Public)
	if !ok1 || !ok2 {
		return httpx.Bad("bad_address")
	}
	if id := r.PathValue("host"); id != "" {
		old, err := p.pathDBHost(r)
		if err != nil {
			return err
		}
		h.ID = old.ID
		if h.Password == "" {
			// Never send a saved password to an address it was not meant for.
			if h.Address != old.Address || h.Username != old.Username {
				return httpx.Bad("db_password_again")
			}
			h.Password = old.Password
		}
	}
	if err := p.checkDBHost(r.Context(), h); err != nil {
		return err
	}
	q.note = h.Name
	if err := p.Store.SaveDBHost(r.Context(), h); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// checkDBHost tries what creating a database will need.
func (p *Panel) checkDBHost(ctx context.Context, h store.DBHost) error {
	db, err := p.mysql(h)
	if err != nil {
		return mysqlError(err)
	}
	defer db.Close()
	d := store.Database{Name: "falcon_test_" + strings.ToLower(rand.Text()[:8]), Username: "falcon_t_" + strings.ToLower(rand.Text()[:8]), Password: rand.Text()}
	if err := makeDatabase(ctx, db, d); err != nil {
		return mysqlError(err)
	}
	if err := dropDatabase(ctx, db, d); err != nil {
		return mysqlError(err)
	}
	return nil
}

func (p *Panel) pathDBHost(r *http.Request) (store.DBHost, error) {
	id, _ := strconv.ParseInt(r.PathValue("host"), 10, 64)
	h, err := p.Store.DBHost(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return h, httpx.Err(http.StatusNotFound, "no_such_db_host")
	}
	return h, err
}

func (p *Panel) deleteDBHost(w http.ResponseWriter, r *http.Request, q *request) error {
	h, err := p.pathDBHost(r)
	if err != nil {
		return err
	}
	q.note = h.Name
	err = p.Store.DeleteDBHost(r.Context(), h.ID)
	if errors.Is(err, store.ErrInUse) {
		return httpx.Err(http.StatusConflict, "db_host_in_use")
	}
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// ---- databases ----

func quoteName(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

// grantName is quoteName for GRANT, where _ and % match any character. Without
// the escapes, the user of "s_ab_x" could also open "s1ab1x".
func grantName(s string) string {
	return quoteName(strings.NewReplacer(`\`, `\\`, "_", `\_`, "%", `\%`).Replace(s))
}

func makeDatabase(ctx context.Context, db *sql.DB, d store.Database) error {
	if _, err := db.ExecContext(ctx, "CREATE DATABASE "+quoteName(d.Name)+" CHARACTER SET utf8mb4"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "CREATE USER ?@'%' IDENTIFIED BY ?", d.Username, d.Password)
	if err == nil {
		_, err = db.ExecContext(ctx, "GRANT ALL PRIVILEGES ON "+grantName(d.Name)+".* TO ?@'%'", d.Username)
	}
	if err != nil {
		// Leave nothing half made.
		return errors.Join(err, dropDatabase(context.WithoutCancel(ctx), db, d))
	}
	return nil
}

func dropDatabase(ctx context.Context, db *sql.DB, d store.Database) error {
	// The user first: it must not make tables while the database goes.
	_, err1 := db.ExecContext(ctx, "DROP USER IF EXISTS ?@'%'", d.Username)
	_, err2 := db.ExecContext(ctx, "DROP DATABASE IF EXISTS "+quoteName(d.Name))
	return errors.Join(err1, err2)
}

type databaseView struct {
	ID       int64  `json:"id"`
	Host     string `json:"host"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (p *Panel) listDatabases(w http.ResponseWriter, r *http.Request, q *request) error {
	list, err := p.Store.Databases(r.Context(), q.server.ID)
	if err != nil {
		return err
	}
	hosts, err := p.Store.DBHosts(r.Context())
	if err != nil {
		return err
	}
	public := map[int64]string{}
	for _, h := range hosts {
		public[h.ID] = h.Public
	}
	out := []databaseView{}
	for _, d := range list {
		out = append(out, databaseView{d.ID, public[d.HostID], d.Name, d.Username, d.Password})
	}
	return httpx.OK(w, out)
}

var goodDatabase = regexp.MustCompile(`^[a-z0-9_]{1,24}$`)

func (p *Panel) createDatabase(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Host int64  `json:"host"`
		Name string `json:"name"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.ToLower(strings.TrimSpace(in.Name))
	if !goodDatabase.MatchString(in.Name) {
		return httpx.Bad("bad_db_name")
	}
	h, err := p.Store.DBHost(r.Context(), in.Host)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Err(http.StatusNotFound, "no_such_db_host")
	}
	if err != nil {
		return err
	}
	have, err := p.Store.Databases(r.Context(), q.server.ID)
	if err != nil {
		return err
	}
	if len(have) >= maxDatabases {
		return httpx.Err(http.StatusConflict, "too_many_databases")
	}
	// The server's id in front keeps servers apart. User names may only have
	// 32 characters, so those are made up.
	d := store.Database{ServerID: q.server.ID, HostID: h.ID, Name: "s_" + q.server.ID + "_" + in.Name, Username: "u_" + q.server.ID + "_" + strings.ToLower(rand.Text()[:8]), Password: rand.Text()}
	for _, x := range have {
		if x.HostID == h.ID && x.Name == d.Name {
			return httpx.Err(http.StatusConflict, "db_name_taken")
		}
	}
	db, err := p.mysql(h)
	if err != nil {
		return mysqlError(err)
	}
	defer db.Close()
	ctx := context.WithoutCancel(r.Context()) // both sides or neither
	if err := makeDatabase(ctx, db, d); err != nil {
		return mysqlError(err)
	}
	if d.ID, err = p.Store.CreateDatabase(ctx, d); err != nil {
		return errors.Join(err, dropDatabase(ctx, db, d))
	}
	q.note = d.Name
	return httpx.JSON(w, http.StatusCreated, databaseView{d.ID, h.Public, d.Name, d.Username, d.Password})
}

func (p *Panel) pathDatabase(r *http.Request, q *request) (store.Database, *sql.DB, error) {
	id, _ := strconv.ParseInt(r.PathValue("database"), 10, 64)
	d, err := p.Store.Database(r.Context(), q.server.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return d, nil, httpx.Err(http.StatusNotFound, "no_such_database")
	}
	if err != nil {
		return d, nil, err
	}
	q.note = d.Name
	h, err := p.Store.DBHost(r.Context(), d.HostID)
	if err != nil {
		return d, nil, err
	}
	db, err := p.mysql(h)
	return d, db, err
}

func (p *Panel) deleteDatabase(w http.ResponseWriter, r *http.Request, q *request) error {
	d, db, err := p.pathDatabase(r, q)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.WithoutCancel(r.Context())
	if err := dropDatabase(ctx, db, d); err != nil {
		return mysqlError(err)
	}
	if err := p.Store.DeleteDatabase(ctx, d.ID); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) rotateDatabase(w http.ResponseWriter, r *http.Request, q *request) error {
	d, db, err := p.pathDatabase(r, q)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.WithoutCancel(r.Context())
	fresh := rand.Text()
	if _, err := db.ExecContext(ctx, "ALTER USER ?@'%' IDENTIFIED BY ?", d.Username, fresh); err != nil {
		return mysqlError(err)
	}
	if err := p.Store.SetDatabasePassword(ctx, d.ID, fresh); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// dropServerDatabases removes a deleted server's databases. A database server
// that is off must not keep people from deleting a game server, so what could
// not be removed is only reported.
func (p *Panel) dropServerDatabases(ctx context.Context, v store.Server) {
	list, err := p.Store.Databases(ctx, v.ID)
	if err != nil {
		slog.Error("cannot list databases", "server", v.ID, "err", err)
	}
	for _, d := range list {
		h, err := p.Store.DBHost(ctx, d.HostID)
		if err == nil {
			var db *sql.DB
			if db, err = p.mysql(h); err == nil {
				err = dropDatabase(ctx, db, d)
				db.Close()
			}
		}
		if err != nil {
			slog.Warn("a database was left behind", "database", d.Name, "err", err)
			p.record(ctx, "", v, "database_left", d.Name)
		}
	}
}
