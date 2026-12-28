package node

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func (w *web) write(name, body string) {
	w.Helper()
	p := filepath.Join(w.dir, name)
	must(w.T, os.MkdirAll(filepath.Dir(p), 0o755))
	must(w.T, os.WriteFile(p, []byte(body), 0o644))
}

func (w *web) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(w.dir, name))
	return string(b)
}

func (w *web) backups() (l []Backup) {
	w.Helper()
	must(w.T, json.Unmarshal([]byte(w.want(200, "", "GET", "/backups", "")), &l))
	return
}

func TestBackupOfRunningServer(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.write("world/level.dat", "dunia")
	w.write("world/session.lock", "x")
	must(t, w.i.start())
	waitFor(t, w.i, Running)
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	order := regexp.MustCompile(`(?s)got save-off.*got save-all flush.*Saved the game.*got save-on`)
	for end := time.Now().Add(5 * time.Second); !order.MatchString(console(w.i)); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(console(w.i))
		}
	}
	l := w.backups()
	if len(l) != 1 || l[0].Size == 0 || l[0].Auto || l[0].Build.Version != "26.4.1" || len(l[0].Skipped) != 0 {
		t.Fatalf("%+v", l)
	}
	body := w.want(200, "", "GET", "/backups/"+l[0].ID, "")
	z, err := zip.NewReader(bytes.NewReader([]byte(body)), int64(len(body)))
	must(t, err)
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	if s := strings.Join(names, " "); !strings.Contains(s, "world/level.dat") || strings.Contains(s, "session.lock") {
		t.Fatal(s)
	}
}

func TestWorldSavedLines(t *testing.T) {
	for line, want := range map[string]bool{
		"[12:56:39] [Server thread/INFO]: System chat: Saved the game":                            true, // Vanilla 26.4.1
		"[12:42:01 INFO]: Saved the game":                                                         true, // Paper 1.21.11
		"[12:00:00] [Server thread/INFO]: Saved the world":                                        true, // 1.12
		"[12:00:00] [Server thread/INFO]: <budi> Saved the game":                                  false,
		"[12:56:39] [Server thread/INFO]: System chat: Saving the game (this may take a moment!)": false,
	} {
		if worldSaved.MatchString(line) != want {
			t.Errorf("%q: want %v", line, want)
		}
	}
}

func TestBackupFailsIfTheWorldIsNotSaved(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "nosave")
	w := &web{t, m.Handler(), i.dir, i}
	m.StopTimeout = 100 * time.Millisecond
	must(t, i.start())
	waitFor(t, i, Running)
	w.want(409, "save_failed", "POST", "/backups", `{"wait":true}`)
	m.StopTimeout = 5 * time.Second
	if len(w.backups()) != 0 || !strings.Contains(console(i), "got save-all flush") {
		t.Fatal("a backup without a saved world was kept")
	}
	if s := waitFor(t, i, Running); s.BackupError != "save_failed" || s.Backup != nil {
		t.Fatalf("%+v", s)
	}
}

func TestNothingElseHappensDuringABackup(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "nosave") // the backup waits for a save that never comes
	w := &web{t, m.Handler(), i.dir, i}
	must(t, i.start())
	waitFor(t, i, Running)
	w.want(204, "", "POST", "/backups", `{}`)
	for _, c := range [][3]string{{"POST", "/backups", `{}`}, {"POST", "/power", `{"action":"stop"}`}, {"POST", "/power", `{"action":"restart"}`}, {"DELETE", "", ""}} {
		w.want(409, "backup_running", c[0], c[1], c[2])
	}
	w.want(204, "", "POST", "/backups/cancel", "")
	if s := waitFor(t, i, Running); s.BackupError != "cancelled" {
		t.Fatalf("%+v", s)
	}
	if left, _ := filepath.Glob(filepath.Join(i.backupDir(), "*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	w.want(204, "", "POST", "/power", `{"action":"stop"}`)
}

func TestServerDyingDuringBackupFailsIt(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "nosave")
	w := &web{t, m.Handler(), i.dir, i}
	must(t, i.start())
	waitFor(t, i, Running)
	done, err := i.startBackup(BackupRequest{}, nil)
	must(t, err)
	must(t, i.kill())
	if err := <-done; codeOf(err, "") != "server_stopped" || len(w.backups()) != 0 {
		t.Fatal(err)
	}
}

func TestOnlyAutomaticBackupsArePruned(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	manual := w.backups()[0].ID
	for _, day := range []string{"20260101", "20260102", "20260103"} {
		must(t, os.WriteFile(filepath.Join(w.i.backupDir(), day+"-000000-aaaa.zip"), nil, 0o600))
		must(t, os.WriteFile(filepath.Join(w.i.backupDir(), day+"-000000-aaaa.json"), []byte(`{"auto":true}`), 0o600))
	}
	w.want(204, "", "POST", "/backups", `{"auto":true,"keep":2,"wait":true}`)
	var ids []string
	for _, b := range w.backups() {
		ids = append(ids, b.ID)
	}
	if len(ids) != 3 || !strings.Contains(strings.Join(ids, " "), manual) || ids[2] != "20260103-000000-aaaa" {
		t.Fatal(ids)
	}
	if j, _ := filepath.Glob(filepath.Join(w.i.backupDir(), "*.json")); len(j) != 3 {
		t.Fatal(j)
	}
}

func TestRestore(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.write("world/level.dat", "lama")
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	b := w.backups()[0].ID
	w.write("world/level.dat", "rusak")
	w.write("world/baru.dat", "x")
	must(t, w.i.start())
	waitFor(t, w.i, Running)
	w.want(409, "wrong_state", "POST", "/backups/"+b+"/restore", "")
	must(t, w.i.stop(false, false))
	waitFor(t, w.i, Offline)
	w.want(404, "backup_not_found", "POST", "/backups/20260101-000000-zzzz/restore", "")
	w.want(404, "backup_not_found", "GET", "/backups/..%2F..%2Fsecret", "")
	w.want(204, "", "POST", "/backups/"+b+"/restore", "")
	waitFor(t, w.i, Offline)
	if w.read("world/level.dat") != "lama" || w.read("world/baru.dat") != "" {
		t.Fatalf("got %q", w.read("world/level.dat"))
	}
	must(t, w.i.start())
	waitFor(t, w.i, Running)
}

func TestBrokenBackupLeavesTheWorldAlone(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.write("world/level.dat", "sekarang")
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	b := w.backups()[0].ID
	f := filepath.Join(w.i.backupDir(), b+".zip")
	z, _ := os.ReadFile(f)
	// Half a file is no zip at all, which is told before anything starts.
	must(t, os.WriteFile(f, z[:len(z)/2], 0o600))
	w.want(409, "bad_archive", "POST", "/backups/"+b+"/restore", "")
	if s := waitFor(t, w.i, Offline); s.Reason != "" || w.read("world/level.dat") != "sekarang" {
		t.Fatalf("%+v %q", s, w.read("world/level.dat"))
	}
	// Damage inside only shows while unpacking.
	name := bytes.Index(z, []byte("world/level.dat"))
	at := name + len("world/level.dat") + int(z[name-2]) // behind the extra field
	for n := range 4 {
		z[at+n] ^= 0xff
	}
	must(t, os.WriteFile(f, z, 0o600))
	w.want(204, "", "POST", "/backups/"+b+"/restore", "")
	if s := waitFor(t, w.i, Offline); s.Reason != "restore_failed" || w.read("world/level.dat") != "sekarang" {
		t.Fatalf("%+v %q", s, w.read("world/level.dat"))
	}
	if left, _ := filepath.Glob(filepath.Join(w.i.m.files, ".*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestInterruptedRestoreIsUndone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	m := manager(t, dir)
	i := create(t, m, "ok")
	must(t, os.WriteFile(filepath.Join(i.dir, "level.dat"), []byte("lama"), 0o644))
	// Falcon ended after the old folder was moved away.
	must(t, os.Rename(i.dir, i.aside("old")))
	must(t, os.MkdirAll(i.aside("restore"), 0o755))
	m = manager(t, dir)
	m.Resume()
	i, err := m.get(id)
	must(t, err)
	if b, _ := os.ReadFile(filepath.Join(i.dir, "level.dat")); string(b) != "lama" {
		t.Fatal("the world is gone")
	}
	if left, _ := filepath.Glob(filepath.Join(m.files, ".*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestDeletingAServerDeletesItsBackups(t *testing.T) {
	t.Parallel()
	w := site(t)
	w.want(204, "", "POST", "/backups", `{"wait":true}`)
	w.want(204, "", "DELETE", "", "")
	if _, err := os.Stat(w.i.backupDir()); !os.IsNotExist(err) {
		t.Fatal("backups left")
	}
}
