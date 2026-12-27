package panel

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"falcon-panel/internal/store"
)

func TestGrantNameEscapesWildcards(t *testing.T) {
	if got := grantName("s_ab_x"); got != "`s\\_ab\\_x`" {
		t.Fatal(got)
	}
}

func TestHostPort(t *testing.T) {
	for in, want := range map[string]string{"db.example.com": "db.example.com:3306", " 10.0.0.1:3307 ": "10.0.0.1:3307", "::1": "[::1]:3306", "[::1]:3307": "[::1]:3307", "a b": "", "": "", "x:99999": "", "x/y": ""} {
		if got, _ := hostPort(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestDatabaseHostThatIsOff(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.want(502, "db_unreachable", "POST", "/api/dbhosts", `{"name":"x","address":"127.0.0.1:1","username":"root"}`)
	e.want(400, "bad_address", "POST", "/api/dbhosts", `{"name":"x","address":"a b","username":"root"}`)
	// A game server can be deleted even while its database server is off.
	id := e.newServer()
	ctx := context.Background()
	e.p.Store.SaveDBHost(ctx, store.DBHost{Name: "mati", Address: "127.0.0.1:1", Public: "x:1", Username: "root", Password: "rahasia-host"})
	e.p.Store.CreateDatabase(ctx, store.Database{ServerID: id, HostID: 1, Name: "s_x"})
	e.want(409, "db_host_in_use", "DELETE", "/api/dbhosts/1", "")
	e.want(400, "db_password_again", "PUT", "/api/dbhosts/1", `{"name":"x","address":"127.0.0.1:2","username":"root"}`)
	res, _ := e.c.Get(e.srv.URL + "/api/dbhosts")
	b := make([]byte, 2000)
	n, _ := res.Body.Read(b)
	res.Body.Close()
	if strings.Contains(string(b[:n]), "rahasia-host") {
		t.Fatal("the host's password reaches the browser")
	}
	e.want(204, "", "DELETE", "/api/servers/"+id, "")
	if l, _ := e.p.Store.Activities(ctx, "", 0, 1); l[0].Action != "server_delete" {
		t.Fatalf("%+v", l)
	}
}

// Set FALCON_TEST_MYSQL to a server that root may enter without a password,
// such as 127.0.0.1:33306, to run this against a real one.
func TestRealDatabases(t *testing.T) {
	addr := os.Getenv("FALCON_TEST_MYSQL")
	if addr == "" {
		t.Skip("FALCON_TEST_MYSQL is not set")
	}
	e := setup(t)
	e.admin()
	ctx := context.Background()
	e.want(409, "db_login", "POST", "/api/dbhosts", fmt.Sprintf(`{"name":"x","address":%q,"username":"root","password":"salah"}`, addr))
	e.want(204, "", "POST", "/api/dbhosts", fmt.Sprintf(`{"name":"MySQL","address":%q,"username":"root"}`, addr))
	id := e.newServer()
	path := "/api/servers/" + id + "/databases"
	d := e.want(201, "", "POST", path, `{"host":1,"name":"luckperms"}`)
	e.want(409, "db_name_taken", "POST", path, `{"host":1,"name":"LuckPerms"}`)
	for _, n := range []string{"", "a-b", "a`b", "a b", strings.Repeat("a", 25)} {
		e.want(400, "bad_db_name", "POST", path, fmt.Sprintf(`{"host":1,"name":%q}`, n))
	}
	name, user, pw := d["name"].(string), d["username"].(string), d["password"].(string)
	as := func(user, pw string) func(string) error {
		db, err := e.p.mysql(store.DBHost{Address: addr, Username: user, Password: pw})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return func(q string) error { _, err := db.ExecContext(ctx, q); return err }
	}
	root, own := as("root", ""), as(user, pw)
	if err := own("CREATE TABLE " + quoteName(name) + ".t (id INT)"); err != nil {
		t.Fatal(err)
	}
	// A name that only a wildcard would match.
	alike := strings.ReplaceAll(name, "_", "x")
	if err := root("CREATE DATABASE " + quoteName(alike)); err != nil {
		t.Fatal(err)
	}
	defer root("DROP DATABASE " + quoteName(alike))
	if own("CREATE TABLE "+quoteName(alike)+".t (id INT)") == nil {
		t.Fatal("the user can write to another database with a similar name")
	}
	if own("CREATE DATABASE lain") == nil || own("SELECT * FROM mysql.user") == nil {
		t.Fatal("the user has too many rights")
	}
	e.want(204, "", "POST", path+"/1/password", "")
	if as(user, pw)("SELECT 1") == nil {
		t.Fatal("the old password still works")
	}
	l, _ := e.p.Store.Databases(ctx, id)
	if err := as(user, l[0].Password)("SELECT 1"); err != nil {
		t.Fatal(err)
	}
	e.want(201, "", "POST", path, `{"host":1,"name":"kedua"}`)
	e.want(204, "", "DELETE", path+"/1", "")
	if root("USE "+quoteName(name)) == nil {
		t.Fatal("the database is still there")
	}
	second := "s_" + id + "_kedua"
	if err := root("USE " + quoteName(second)); err != nil {
		t.Fatal(err)
	}
	e.want(204, "", "DELETE", "/api/servers/"+id, "")
	if root("USE "+quoteName(second)) == nil {
		t.Fatal("deleting the server left its database")
	}
}
