package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"falcon-panel/internal/software"
)

// loader makes a build whose installer behaves as mode says.
func loader(t *testing.T, mode string) software.Build {
	b := build(t, mode)
	b.Kind = "forge"
	b.Installer = &software.Installer{Artifact: b.Files[0].Artifact, ArgsDir: "libraries/loader/1", JarGlob: "forge-1*.jar"}
	b.Files, b.Jar = nil, ""
	return b
}

func TestLoaderInstall(t *testing.T) {
	t.Parallel()
	for mode, want := range map[string]string{"args": "@libraries/loader/1/", "jar": "-jar forge-1-universal.jar"} {
		m := manager(t, t.TempDir())
		must(t, m.Create(id, Spec{Name: "a", MemoryMB: 1024, Port: freePort(t, m)}, loader(t, mode), nil, false))
		i, _ := m.get(id)
		waitFor(t, i, Offline)
		must(t, i.start())
		waitFor(t, i, Running)
		if out := console(i); !strings.Contains(out, "installing "+mode) || !strings.Contains(out, want) || (mode == "args") != strings.Contains(out, "args @user_jvm_args.txt -Xms") {
			t.Fatal(out)
		}
		if left, _ := filepath.Glob(filepath.Join(i.dir, "*install*")); len(left) != 0 {
			t.Fatalf("left behind: %v", left)
		}
	}
}

func TestFailedLoaderUpdateKeepsTheOldVersion(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	must(t, m.Create(id, Spec{Name: "a", MemoryMB: 1024, Port: freePort(t, m)}, loader(t, "args"), nil, false))
	i, _ := m.get(id)
	waitFor(t, i, Offline)
	must(t, os.WriteFile(filepath.Join(i.dir, userArgs), []byte("-Dmine=1"), 0o644))
	must(t, i.install(loader(t, "fail"), nil, false))
	if s := waitFor(t, i, Offline); s.Reason != "install_failed" || !strings.Contains(s.Detail, "exit code 1") {
		t.Fatalf("%+v", s)
	}
	must(t, i.install(loader(t, "args"), nil, false))
	waitFor(t, i, Offline)
	if b, _ := os.ReadFile(filepath.Join(i.dir, userArgs)); string(b) != "-Dmine=1" {
		t.Fatalf("the user's Java arguments were replaced: %s", b)
	}
	must(t, i.start())
	waitFor(t, i, Running)
}
