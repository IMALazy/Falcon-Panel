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
	if os.Getenv("FALCON_EAT") != "" {
		var kept [][]byte
		for range 40 {
			b := make([]byte, 16<<20)
			for n := range b {
				b[n] = 1
			}
			kept = append(kept, b)
		}
		os.Exit(len(kept) - 40)
	}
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
		p, err := Start(self, nil, t.TempDir(), []string{"FALCON_BURN=1"}, Limits{CPU: limit}, func(string) {})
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

func TestMemoryLimit(t *testing.T) {
	if !CanLimitMemory() {
		t.Skip("this machine cannot limit the memory of a process")
	}
	self, _ := os.Executable()
	// The program takes 640 MB, but several times that with the race detector.
	for limit, fits := range map[int]bool{0: true, 8192: true, 300: false} {
		p, err := Start(self, nil, t.TempDir(), []string{"FALCON_EAT=1"}, Limits{MemoryMB: limit}, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		<-p.Done()
		if (p.ExitCode() == 0) != fits || p.OutOfMemory() == fits {
			t.Errorf("limit %d: exit code %d, out of memory %v", limit, p.ExitCode(), p.OutOfMemory())
		}
	}
}
