package proc

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// The test program burns CPU when it is started with this in its environment.
func TestMain(m *testing.M) {
	if os.Getenv("FALCON_BURN") != "" {
		for range 2 {
			go func() {
				for {
				}
			}()
		}
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

func TestCPULimit(t *testing.T) {
	if !CanLimit() || runtime.NumCPU() < 2 {
		t.Skip("this machine cannot limit the CPU of a process")
	}
	self, _ := os.Executable()
	used := func(limit int) float64 {
		p, err := Start(self, nil, t.TempDir(), []string{"FALCON_BURN=1"}, limit, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { p.Kill(); <-p.Done() }()
		time.Sleep(3 * time.Second)
		s, err := process.NewProcess(int32(p.PID()))
		if err != nil {
			t.Fatal(err)
		}
		c, err := s.Times()
		if err != nil {
			t.Fatal(err)
		}
		return (c.User + c.System) / 3 * 100
	}
	free, held := used(0), used(50)
	t.Logf("without a limit %.0f%%, with 50%%: %.0f%%", free, held)
	if free < 100 {
		t.Skip("the machine is too busy to tell")
	}
	if held > 80 {
		t.Fatalf("it used %.0f%%", held)
	}
}
