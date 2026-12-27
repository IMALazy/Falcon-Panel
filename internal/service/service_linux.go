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
)

const (
	Program  = "/usr/local/bin/falcon"
	DataDir  = "/var/lib/falcon"
	unitFile = "/etc/systemd/system/falcon.service"
	account  = "falcon"
)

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
ProtectControlGroups=true
ReadWritePaths=` + DataDir + `

[Install]
WantedBy=multi-user.target
`
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func ready() error {
	if !Elevated() {
		return ErrRights
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return ErrUnsupported
	}
	return nil
}

// Elevated says whether this program may change the system.
func Elevated() bool { return os.Geteuid() == 0 }

// aside is for Windows; elsewhere a running program can be replaced.
func aside(string) error { return ErrUnsupported }

func Installed() bool { _, err := os.Stat(unitFile); return err == nil }

func Install(o Options) error {
	if err := ready(); err != nil {
		return err
	}
	if _, err := user.Lookup(account); err != nil {
		if err := run("useradd", "--system", "--user-group", "--home-dir", DataDir, "--no-create-home", "--shell", "/usr/sbin/nologin", account); err != nil {
			return err
		}
	}
	old := Installed()
	if old {
		o.Say("stopping")
		if err := run("systemctl", "stop", "falcon"); err != nil {
			return err
		}
	}
	o.Say("copying")
	if err := copyProgram(Program); err != nil {
		if old {
			run("systemctl", "start", "falcon") // better the old version than none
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
	if err := os.WriteFile(unitFile, []byte(unit(o.Args)), 0o644); err != nil {
		return err
	}
	o.Say("starting")
	if err := run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return run("systemctl", "enable", "--now", "falcon")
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
	if err := ready(); err != nil {
		return err
	}
	if Installed() {
		say("stopping")
		if err := run("systemctl", "disable", "--now", "falcon"); err != nil {
			return err
		}
	}
	for _, f := range []string{unitFile, Program} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return run("systemctl", "daemon-reload")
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

// Run is for systems where services need special handling; systemd needs none.
func Run(func(context.Context) error) (bool, error) { return false, nil }
