package proc

import (
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// group is a job object. Windows ends everything in it when Falcon exits,
// even if Falcon crashes, so no server is ever left running unseen.
type group struct {
	mu   sync.Mutex
	job  windows.Handle
	news windows.Handle // where Windows says that the memory limit was reached, or 0
	over atomic.Bool
}

// CanLimit says whether a limit on the CPU is more than advice here.
func CanLimit() bool { return true }

// CanLimitMemory says the same about the memory.
func CanLimitMemory() bool { return true }

func (g *group) start(cmd *exec.Cmd, l Limits) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if l.MemoryMB > 0 {
		info.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		info.JobMemoryLimit = uintptr(l.MemoryMB) << 20
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return err
	}
	if l.CPU > 0 {
		const enable, hardCap = 1, 4
		rate := struct{ flags, share uint32 }{enable | hardCap, uint32(min(10000, max(1, l.CPU*100/runtime.NumCPU())))}
		if _, err := windows.SetInformationJobObject(job, windows.JobObjectCpuRateControlInformation, uintptr(unsafe.Pointer(&rate)), uint32(unsafe.Sizeof(rate))); err != nil {
			windows.CloseHandle(job)
			return err
		}
	}
	var news windows.Handle
	if l.MemoryMB > 0 {
		if news, err = watchJob(job); err != nil {
			windows.CloseHandle(job)
			return err
		}
	}
	// A new process group keeps Ctrl+C in Falcon's console away from the server.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		windows.CloseHandle(news)
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		windows.CloseHandle(job)
		windows.CloseHandle(news)
		return err
	}
	g.job, g.news = job, news
	if news != 0 {
		go g.listen(news)
	}
	return nil
}

// watchJob asks Windows to report on a job.
func watchJob(job windows.Handle) (windows.Handle, error) {
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return 0, err
	}
	to := struct{ key, port windows.Handle }{0, port}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectAssociateCompletionPortInformation, uintptr(unsafe.Pointer(&to)), uint32(unsafe.Sizeof(to))); err != nil {
		windows.CloseHandle(port)
		return 0, err
	}
	return port, nil
}

var nextNews = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetQueuedCompletionStatus")

const (
	overMemory = 10 // JOB_OBJECT_MSG_JOB_MEMORY_LIMIT
	noMore     = 1 << 20
)

// listen ends a server that wants more memory than it may have. Windows only
// refuses to give it more, and a program that cannot get any often hangs
// instead of ending.
func (g *group) listen(news windows.Handle) {
	defer windows.CloseHandle(news)
	for {
		var what uint32
		var key, pid uintptr
		// Not the ready-made function: Windows puts the number of a process where
		// that has a pointer, which Go does not forgive.
		if ok, _, _ := nextNews.Call(uintptr(news), uintptr(unsafe.Pointer(&what)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&pid)), windows.INFINITE); ok == 0 || what == noMore {
			return
		}
		if what == overMemory {
			g.over.Store(true)
			g.kill(nil)
		}
	}
}

func (g *group) kill(*exec.Cmd) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job != 0 {
		windows.TerminateJobObject(g.job, 1)
	}
}

// close reports whether the server ran into its limit on the memory.
func (g *group) close() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job != 0 {
		windows.CloseHandle(g.job)
		g.job = 0
		if g.news != 0 {
			windows.PostQueuedCompletionStatus(g.news, noMore, 0, nil)
		}
	}
	return g.over.Load()
}

func Terminate(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
