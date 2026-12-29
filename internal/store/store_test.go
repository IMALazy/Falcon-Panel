package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var ctx = context.Background()

func open(t *testing.T) *Store {
	t.Helper()
	// The space and '#' check that the path is escaped in the DSN.
	s, err := Open(filepath.Join(t.TempDir(), "my data #1", "falcon.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestUsernameIsUniqueIgnoringCase(t *testing.T) {
	s := open(t)
	if _, err := s.CreateUser(ctx, "Budi", "h", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "budi", "h", false); !errors.Is(err, ErrConflict) {
		t.Fatalf("got %v, want ErrConflict", err)
	}
	if u, err := s.UserByName(ctx, "BUDI"); err != nil || u.Username != "Budi" {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestOnlyOneFirstAdmin(t *testing.T) {
	s := open(t)
	var won atomic.Int32
	var wg sync.WaitGroup
	for _, n := range []string{"a", "b", "c", "d"} {
		wg.Go(func() {
			if _, err := s.CreateFirstAdmin(ctx, n, "h"); err == nil {
				won.Add(1)
			} else if !errors.Is(err, ErrConflict) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("%d setups won, want 1", won.Load())
	}
}

func TestSessions(t *testing.T) {
	s := open(t)
	u, _ := s.CreateUser(ctx, "budi", "h", true)
	s.CreateSession(ctx, "live", u.ID, Session{ExpiresAt: time.Now().Add(time.Hour)})
	s.CreateSession(ctx, "old", u.ID, Session{ExpiresAt: time.Now().Add(-time.Hour)})
	if got, _, err := s.SessionUser(ctx, "live"); err != nil || got.ID != u.ID || !got.Admin {
		t.Fatalf("live session: %+v, %v", got, err)
	}
	if _, _, err := s.SessionUser(ctx, "old"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: got %v", err)
	}
	if err := s.SetPassword(ctx, u.ID, "h2"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SessionUser(ctx, "live"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session after password change: got %v", err)
	}
}

func TestServersSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "falcon.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.EnsureNode(ctx, "local", "x")
	in := Server{ID: "ab12", NodeID: "local", Name: "Survival", Kind: "paper", Version: "26.4.1", MemoryMB: 2048, Port: 25565, AutoStart: true, CPULimit: 150, DiskMB: 4096, SleepMinutes: 10, Lang: "id", BackupSkip: "plugins/dynmap\n*.log", MemLimitMB: 4096, Loader: "0.20.1"}
	if err := s.CreateServer(ctx, in); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Server(ctx, "ab12")
	got.CreatedAt = time.Time{}
	if err != nil || got != in {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := s.DeleteServer(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestDatabaseIsCopiedBeforeAnUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "falcon.db")
	all := migrations
	defer func() { migrations = all }()
	migrations = all[:1]
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.CreateUser(ctx, "budi", "h", true)
	s.Close()
	migrations = all
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	s.Close()
	migrations = all[:1]
	old, err := Open(fmt.Sprintf("%s.before-%d", path, len(all)))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if n, err := old.CountUsers(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestHoldsAndAlertsGoWithTheServer(t *testing.T) {
	s := open(t)
	if err := s.EnsureNode(ctx, "n", "pc"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateServer(ctx, Server{ID: "a", NodeID: "n", Name: "A"}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(s.Hold(ctx, "a", "modrinth", "x", true), s.SetAlert(ctx, Alert{ServerID: "a", URL: "https://x", Lang: "id", Seen: -1})); err != nil {
		t.Fatal(err)
	}
	if held, err := s.Held(ctx, "a"); err != nil || !held["modrinth/x"] {
		t.Fatal(held, err)
	}
	for _, want := range []bool{true, false} { // only one look may deal with a crash
		if mine, err := s.AlertSeen(ctx, "a", -1, 4); err != nil || mine != want {
			t.Fatal(mine, err)
		}
	}
	if err := s.DeleteServer(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	held, err1 := s.Held(ctx, "a")
	alerts, err2 := s.Alerts(ctx)
	if err1 != nil || err2 != nil || len(held)+len(alerts) != 0 {
		t.Fatal(held, alerts, err1, err2)
	}
}
