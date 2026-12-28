package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName = "FalconPanel"
	// Windows makes this account for the service. It has no password and may
	// do little more than a guest.
	account    = `NT SERVICE\` + serviceName
	pathKey    = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
	programKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Falcon`
	ruleName   = "Falcon Panel"
	stopLimit  = 5 * time.Minute
)

var (
	folder  = filepath.Join(env("ProgramFiles", `C:\Program Files`), "Falcon")
	Program = filepath.Join(folder, "falcon.exe")
	DataDir = filepath.Join(env("ProgramData", `C:\ProgramData`), "Falcon")
	menu    = filepath.Join(env("ProgramData", `C:\ProgramData`), `Microsoft\Windows\Start Menu\Programs\Falcon Panel.url`)
)

func env(name, otherwise string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return otherwise
}

func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

func run(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// entry is what the registry says about the service. Asking the service
// manager with full access needs rights; reading this does not.
func entry() (command string, ok bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+serviceName, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	command, _, _ = k.GetStringValue("ImagePath")
	return command, true
}

func Installed() bool {
	_, ok := entry()
	return ok
}

// Told is what the installed service was given for a flag, or "".
func Told(flag string) string {
	command, _ := entry()
	return after(command, flag)
}

// AsRoot is for Linux: Windows asks by itself.
func AsRoot(command string) string { return command }

// stop ends the service and waits: it is saving worlds.
func stop(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil || st.State == svc.Stopped {
		return err
	}
	if st.State != svc.StopPending {
		if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return err
		}
	}
	for end := time.Now().Add(stopLimit + 30*time.Second); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		if st, err = s.Query(); err != nil || st.State == svc.Stopped {
			return err
		}
	}
	return errors.New("the service did not stop")
}

func Install(o Options) error {
	if !Elevated() {
		return ErrRights
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	args := append(append([]string{}, o.Args...), "--data", DataDir)
	cfg := mgr.Config{
		ServiceType: windows.SERVICE_WIN32_OWN_PROCESS, StartType: mgr.StartAutomatic, ErrorControl: mgr.ErrorNormal,
		DisplayName: "Falcon Panel", Description: "Runs Minecraft servers and the web panel to manage them.",
		ServiceStartName: account, DelayedAutoStart: true, SidType: windows.SERVICE_SID_TYPE_UNRESTRICTED,
	}
	s, err := m.OpenService(serviceName)
	if err == nil {
		defer s.Close()
		o.Say("stopping")
		if err := stop(s); err != nil {
			return err
		}
	}
	o.Say("copying")
	if err := copyProgram(Program); err != nil {
		if s != nil {
			s.Start() // better the old version than none
		}
		return err
	}
	if s == nil {
		if s, err = m.CreateService(serviceName, Program, cfg, args...); err != nil {
			return err
		}
		defer s.Close()
	} else {
		cfg.BinaryPathName = syscall.EscapeArg(Program)
		for _, a := range args {
			cfg.BinaryPathName += " " + syscall.EscapeArg(a)
		}
		if err := s.UpdateConfig(cfg); err != nil {
			return err
		}
	}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: 5 * time.Second}, {Type: mgr.ServiceRestart, Delay: 30 * time.Second}, {Type: mgr.ServiceRestart, Delay: time.Minute}}, 86400); err != nil {
		return err
	}
	// Time to save the worlds when Windows shuts down.
	wait := struct{ ms uint32 }{uint32(stopLimit.Milliseconds())}
	if err := windows.ChangeServiceConfig2(s.Handle, windows.SERVICE_CONFIG_PRESHUTDOWN_INFO, (*byte)(unsafe.Pointer(&wait))); err != nil {
		return err
	}

	if err := os.MkdirAll(DataDir, 0o700); err != nil {
		return err
	}
	// ProgramData is open to every user of the machine; this folder holds
	// password hashes and keys. The numbers are SYSTEM and Administrators,
	// whose names depend on the language of Windows.
	if err := run("icacls", DataDir, "/inheritance:r", "/grant:r", "*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F", account+":(OI)(CI)M"); err != nil {
		return err
	}
	if o.Prepare != nil {
		if err := o.Prepare(DataDir); err != nil {
			return err
		}
	}
	if err := errors.Join(changePath(true), register(o.Version)); err != nil {
		return err
	}
	if o.URL != "" {
		if err := os.WriteFile(menu, []byte("[InternetShortcut]\r\nURL="+o.URL+"\r\n"), 0o644); err != nil {
			return err
		}
	}
	o.Say("starting")
	return s.Start()
}

// changePath lets people type "falcon" in a new terminal.
func changePath(add bool) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, pathKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	old, kind, err := k.GetStringValue("Path")
	if err != nil {
		return err
	}
	fresh := editPath(old, folder, add)
	if fresh == old {
		return nil
	}
	if kind == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", fresh)
	} else {
		err = k.SetStringValue("Path", fresh)
	}
	if err != nil {
		return err
	}
	// Tell running programs, so new terminals notice.
	name, _ := windows.UTF16PtrFromString("Environment")
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(name)), 2, 2000, 0)
	return nil
}

func editPath(path, dir string, add bool) string {
	var out []string
	found := false
	for p := range strings.SplitSeq(path, ";") {
		if strings.EqualFold(strings.TrimRight(p, `\`), dir) {
			if !add || found {
				continue
			}
			found = true
		}
		out = append(out, p)
	}
	s := strings.Join(out, ";")
	if add && !found {
		s = strings.TrimRight(s, ";") + ";" + dir
	}
	return s
}

// register adds Falcon to the list of installed apps.
func register(version string) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, programKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return errors.Join(
		k.SetStringValue("DisplayName", "Falcon Panel"), k.SetStringValue("DisplayVersion", version), k.SetStringValue("Publisher", "Falcon"),
		k.SetStringValue("InstallLocation", folder), k.SetStringValue("DisplayIcon", Program),
		k.SetStringValue("UninstallString", `"`+Program+`" uninstall --pause`),
		k.SetDWordValue("NoModify", 1), k.SetDWordValue("NoRepair", 1))
}

// Own has nothing to do here: files take their rights from the folder.
func Own(string) error { return nil }

// Uninstall removes the service and the program. The data folder stays.
func Uninstall(say func(string)) error {
	if !Elevated() {
		return ErrRights
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		defer s.Close()
		say("stopping")
		if err := stop(s); err != nil {
			return err
		}
		if err := s.Delete(); err != nil {
			return err
		}
	}
	err = changePath(false)
	if e := registry.DeleteKey(registry.LOCAL_MACHINE, programKey); e != nil && !errors.Is(e, registry.ErrNotExist) {
		err = errors.Join(err, e)
	}
	if e := os.Remove(menu); e != nil && !errors.Is(e, fs.ErrNotExist) {
		err = errors.Join(err, e)
	}
	return errors.Join(err, removeProgram())
}

// removeProgram deletes the installed program, which may be the one running.
// Windows does not allow that, but it can be moved and deleted later.
// aside moves a program that is running out of the way: Windows allows that,
// but not to delete or replace it. The next start of Windows deletes it.
func aside(program string) error {
	old := filepath.Join(os.TempDir(), "falcon-removed-"+strconv.Itoa(os.Getpid())+".exe")
	if err := os.Rename(program, old); err != nil {
		return err
	}
	if p, err := windows.UTF16PtrFromString(old); err == nil {
		windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
	return nil
}

func removeProgram() error {
	if err := os.Remove(Program); err != nil && !errors.Is(err, fs.ErrNotExist) {
		if err := aside(Program); err != nil {
			return err
		}
	}
	os.Remove(folder) // only if empty
	return nil
}

type Port struct {
	From, To int
	Protocol string
}

func FirewallActive() bool { return true }

func OpenPorts(ports []Port) error {
	ClosePorts(ports) // no doubles after an update
	byProtocol := map[string][]string{}
	for _, p := range ports {
		s := strconv.Itoa(p.From)
		if p.To > p.From {
			s += "-" + strconv.Itoa(p.To)
		}
		byProtocol[p.Protocol] = append(byProtocol[p.Protocol], s)
	}
	var errs []error
	for proto, list := range byProtocol {
		errs = append(errs, run("netsh", "advfirewall", "firewall", "add", "rule", "name="+ruleName, "dir=in", "action=allow", "protocol="+proto, "localport="+strings.Join(list, ",")))
	}
	return errors.Join(errs...)
}

func ClosePorts([]Port) error {
	run("netsh", "advfirewall", "firewall", "delete", "rule", "name="+ruleName) // fails when there is none
	return nil
}

// ---- running as a service ----

type handler struct {
	run func(context.Context) error
	err error
}

// Run runs f under the Windows service manager, if that is what started this
// program. Otherwise it reports false.
func Run(f func(context.Context) error) (bool, error) {
	is, err := svc.IsWindowsService()
	if err != nil || !is {
		return false, err
	}
	h := &handler{run: f}
	if err := svc.Run(serviceName, h); err != nil {
		return true, err
	}
	return true, h.err
}

func (h *handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptPreShutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.run(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: accepts}
	var tick <-chan time.Time
	check := uint32(0)
	for {
		select {
		case h.err = <-done:
			if h.err != nil {
				return true, 1
			}
			return false, 0
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop, svc.PreShutdown:
				cancel()
				t := time.NewTicker(2 * time.Second)
				defer t.Stop()
				tick = t.C
				status <- svc.Status{State: svc.StopPending, WaitHint: 10000}
			}
		case <-tick:
			// Windows gives up on a service that shows no progress.
			check++
			status <- svc.Status{State: svc.StopPending, CheckPoint: check, WaitHint: 10000}
		}
	}
}
