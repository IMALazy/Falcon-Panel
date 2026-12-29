package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	Program = "/usr/local/bin/falcon"
	DataDir = "/var/lib/falcon"
	account = "falcon"
)

// manager is the part of the system that starts services: systemd, or OpenRC
// on Alpine.
type manager struct {
	file string // describes the service
	mode fs.FileMode
	text func(args []string) string

	stop, start    []string
	enable         [][]string // also starts it
	disable, after [][]string // before and after the file is removed
}

var systemd = &manager{
	file: "/etc/systemd/system/falcon.service", mode: 0o644, text: unit,
	stop:    []string{"systemctl", "stop", "falcon"},
	start:   []string{"systemctl", "start", "falcon"},
	enable:  [][]string{{"systemctl", "daemon-reload"}, {"systemctl", "enable", "--now", "falcon"}},
	disable: [][]string{{"systemctl", "disable", "--now", "falcon"}},
	after:   [][]string{{"systemctl", "daemon-reload"}},
}

var openrc = &manager{
	file: "/etc/init.d/falcon", mode: 0o755, text: script,
	stop:    []string{"rc-service", "falcon", "stop"},
	start:   []string{"rc-service", "falcon", "start"},
	enable:  [][]string{{"rc-update", "add", "falcon", "default"}, {"rc-service", "falcon", "start"}},
	disable: [][]string{{"rc-service", "falcon", "stop"}, {"rc-update", "del", "falcon", "default"}},
}

// services finds the manager that runs this system, or nil.
func services() *manager {
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		return systemd
	}
	if _, err := os.Stat("/run/openrc/softlevel"); err == nil {
		return openrc
	}
	return nil
}

// Journal says whether the system keeps what a service writes. OpenRC does not.
func Journal() bool { return services() != openrc }

// script is for OpenRC. Its supervisor starts Falcon again after a crash, and
// waits while Falcon saves and stops the game servers.
func script(args []string) string {
	return `#!/sbin/openrc-run

name="Falcon Panel"
description="Runs Minecraft servers and the web panel to manage them"
supervisor="supervise-daemon"
command="` + Program + `"
command_args="` + strings.Join(args, " ") + ` --data ` + DataDir + ` --log"
command_user="` + account + `:` + account + `"
directory="` + DataDir + `"
error_log="` + DataDir + `/crash.log"
capabilities="^cap_net_bind_service"
no_new_privs="yes"
rc_ulimit="-n 65536"
respawn_delay=5
respawn_max=0
retry="TERM/300/KILL/10"

depend() {
	use net dns
	after net firewall
}
`
}

// unit keeps Falcon and the game servers away from the rest of the machine:
// they can write to their own folder and nothing else.
func unit(args []string) string {
	return `[Unit]
Description=Falcon Panel
After=network-online.target
Wants=network-online.target

[Service]
User=` + account + `
Group=` + account + `
ExecStart=` + Program + ` ` + strings.Join(args, " ") + ` --data ` + DataDir + `
WorkingDirectory=` + DataDir + `
Restart=on-failure
RestartSec=5
# Falcon saves and stops the game servers itself, which can take a while.
KillMode=mixed
TimeoutStopSec=5min
LimitNOFILE=65536
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
# Falcon limits how much CPU and memory a server gets with control groups of
# its own, below the one of this service. It has no rights to any other.
Delegate=cpu memory
ReadWritePaths=` + DataDir + `

[Install]
WantedBy=multi-user.target
`
}

func run(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.WaitDelay = 2 * time.Second // a service may keep the output open
	out, err := c.CombinedOutput()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func runAll(list [][]string) error {
	for _, c := range list {
		if err := run(c[0], c[1:]...); err != nil {
			return err
		}
	}
	return nil
}

func ready() (*manager, error) {
	if !Elevated() {
		return nil, ErrRights
	}
	if m := services(); m != nil {
		return m, nil
	}
	return nil, ErrUnsupported
}

// addAccount makes the account that the service runs as. Alpine only has
// BusyBox's own commands for that.
func addAccount() error {
	if _, err := user.Lookup(account); err == nil {
		return nil
	}
	if _, err := exec.LookPath("useradd"); err == nil {
		return run("useradd", "--system", "--user-group", "--home-dir", DataDir, "--no-create-home", "--shell", "/usr/sbin/nologin", account)
	}
	if _, err := user.LookupGroup(account); err != nil {
		if err := run("addgroup", "-S", account); err != nil {
			return err
		}
	}
	return run("adduser", "-S", "-D", "-H", "-h", DataDir, "-s", "/sbin/nologin", "-G", account, "-g", "Falcon Panel", account)
}

// AsRoot is how to run a command with full rights here.
func AsRoot(command string) string {
	for _, p := range []string{"sudo", "doas"} {
		if _, err := exec.LookPath(p); err == nil {
			return p + " " + command
		}
	}
	return command
}

// Told is what the installed service was given for a flag, or "".
func Told(flag string) string {
	for _, m := range []*manager{systemd, openrc} {
		if b, err := os.ReadFile(m.file); err == nil {
			return after(string(b), flag)
		}
	}
	return ""
}

// Elevated says whether this program may change the system.
func Elevated() bool { return os.Geteuid() == 0 }

// aside is for Windows; elsewhere a running program can be replaced.
func aside(string) error { return ErrUnsupported }

func Installed() bool {
	for _, m := range []*manager{systemd, openrc} {
		if _, err := os.Stat(m.file); err == nil {
			return true
		}
	}
	return false
}

func Install(o Options) error {
	m, err := ready()
	if err != nil {
		return err
	}
	if err := addAccount(); err != nil {
		return err
	}
	old := Installed()
	if old {
		o.Say("stopping")
		if err := run(m.stop[0], m.stop[1:]...); err != nil {
			return err
		}
	}
	o.Say("copying")
	if err := copyProgram(Program); err != nil {
		if old {
			run(m.start[0], m.start[1:]...) // better the old version than none
		}
		return err
	}
	if p, err := exec.LookPath("restorecon"); err == nil {
		run(p, Program) // for SELinux
	}
	if err := os.MkdirAll(DataDir, 0o700); err != nil {
		return err
	}
	if o.Prepare != nil {
		if err := o.Prepare(DataDir); err != nil {
			return err
		}
	}
	if err := Own(DataDir); err != nil {
		return err
	}
	if err := os.WriteFile(m.file, []byte(m.text(o.Args)), m.mode); err != nil {
		return err
	}
	o.Say("starting")
	return runAll(m.enable)
}

// Own gives the top of the data folder to the service's account. Work done as
// root there would otherwise lock the service out. The game servers' own
// files are left alone: they are many, and always belong to it already.
func Own(dir string) error {
	u, err := user.Lookup(account)
	if err != nil {
		return nil // not installed as a service
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	list, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if err := os.Lchown(dir, uid, gid); err != nil {
		return err
	}
	for _, e := range list {
		if err := os.Lchown(filepath.Join(dir, e.Name()), uid, gid); err != nil {
			return err
		}
	}
	return nil
}

// Uninstall removes the service and the program. The data folder stays.
func Uninstall(say func(string)) error {
	m, err := ready()
	if err != nil {
		return err
	}
	if Installed() {
		say("stopping")
		if err := runAll(m.disable); err != nil {
			return err
		}
	}
	for _, f := range []string{m.file, Program} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return runAll(m.after)
}

// firewall finds the firewall that is switched on, if any.
func firewall() string {
	if out, err := exec.Command("ufw", "status").Output(); err == nil && strings.Contains(string(out), "Status: active") {
		return "ufw"
	}
	if exec.Command("firewall-cmd", "--state").Run() == nil {
		return "firewalld"
	}
	return ""
}

// Port is a port, or a range of them, to open.
type Port struct {
	From, To int
	Protocol string // tcp or udp
}

func FirewallActive() bool { return firewall() != "" }

func OpenPorts(ports []Port) error { return setPorts(ports, true) }

func ClosePorts(ports []Port) error { return setPorts(ports, false) }

func setPorts(ports []Port, open bool) error {
	var errs []error
	kind := firewall()
	for _, p := range ports {
		switch kind {
		case "ufw":
			rule := strconv.Itoa(p.From)
			if p.To > p.From {
				rule += ":" + strconv.Itoa(p.To)
			}
			args := []string{"allow", rule + "/" + p.Protocol}
			if !open {
				args = append([]string{"delete"}, args...)
			}
			errs = append(errs, run("ufw", args...))
		case "firewalld":
			rule := strconv.Itoa(p.From)
			if p.To > p.From {
				rule += "-" + strconv.Itoa(p.To)
			}
			flag := "--add-port="
			if !open {
				flag = "--remove-port="
			}
			errs = append(errs, run("firewall-cmd", "--permanent", flag+rule+"/"+p.Protocol))
		}
	}
	if kind == "firewalld" {
		errs = append(errs, run("firewall-cmd", "--reload"))
	}
	return errors.Join(errs...)
}

// Run is for systems where services need special handling; Linux needs none.
func Run(func(context.Context) error) (bool, error) { return false, nil }
