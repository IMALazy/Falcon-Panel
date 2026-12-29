package node

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestReadTicks(t *testing.T) {
	for text, want := range map[string]string{
		"TPS from last 1m, 5m, 15m: 19,4, 19,4, 19,4\nServer tick times (avg/min/max) from last 5s, 10s, 1m:\n◴ 2,9/1,3/35,6, 4,9/0,8/205,4, 4,9/0,8/205,4":   "19.4 2.9",
		"TPS from last 1m, 5m, 15m: *20.0, 20.0, 20.0\nUnknown command. Type \"/help\" for help.":                                                             "20 -",
		"The game is running normally\nTarget tick rate: 20.0 per second.\nAverage time per tick: 3.3ms (Target: 50.0ms)\nPercentiles: P50: 1.8ms P95: 6.9ms": "20 3.3",
		"Target tick rate: 20.0 per second.\nAverage time per tick: 100,0ms (Target: 50,0ms)":                                                                 "10 100",
		"Overall: 20.000 TPS (0.353 ms/tick)":                         "20 0.4",
		"Overall : Mean tick time: 61.250 ms. Mean TPS: 16.327":       "16.3 61.3",
		"Unknown or incomplete command. See below for error":          "none",
		"minecraft:overworld: 20.000 TPS (0.1 ms/tick)\ntps<--[HERE]": "none",
	} {
		lines := strings.Split(text, "\n")
		for _, l := range lines {
			if !isTickAnswer(l) {
				t.Errorf("would show up in the console: %q", l)
			}
		}
		got := "none"
		if r := readTicks(lines); r != nil {
			got = fmt.Sprint(r.TPS, " -")
			if r.MSPT != nil {
				got = fmt.Sprint(r.TPS, " ", *r.MSPT)
			}
		}
		if got != want {
			t.Errorf("%q: got %s, want %s", text, got, want)
		}
	}
	for _, l := range []string{"<Budi> TPS from last 1m, 5m, 15m: 1, 1, 1", "Budi joined the game", "10/20/30 players", "Done (0.1s)!"} {
		if isTickAnswer(l) {
			t.Errorf("would be missing from the console: %q", l)
		}
	}
}

func TestTicksWhileWatched(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	m.TickEvery = 50 * time.Millisecond
	i := create(t, m, "ok")
	must(t, i.start())
	waitFor(t, i, Running)
	time.Sleep(150 * time.Millisecond)
	if strings.Contains(console(i), "tps") {
		t.Fatal("asked although nobody looks:\n" + console(i))
	}
	i.mu.Lock()
	ch := i.feed.subscribe()
	i.mu.Unlock()
	tick := func() *Tick {
		i.mu.Lock()
		defer i.mu.Unlock()
		return i.tick
	}
	for end := time.Now().Add(8 * time.Second); tick() == nil && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if got := tick(); got == nil || got.TPS != 19.4 || got.MSPT == nil || *got.MSPT != 2.9 {
		t.Fatalf("%+v\n%s", got, console(i))
	}
	if strings.Contains(console(i), "TPS from") {
		t.Fatal("the answer is in the console")
	}
	i.mu.Lock()
	i.feed.unsubscribe(ch)
	i.mu.Unlock()
	for end := time.Now().Add(8 * time.Second); tick() != nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("an old number stays")
		}
	}
}
