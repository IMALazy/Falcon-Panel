package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"falcon-panel/internal/panel"
	"falcon-panel/internal/service"
	"falcon-panel/internal/store"
)

var gamePorts = []service.Port{{From: 25565, To: 25665, Protocol: "tcp"}, {From: 19132, To: 19232, Protocol: "tcp"}, {From: 19132, To: 19232, Protocol: "udp"}}

// ports are the two an installed panel listens on. They are remembered, so an
// update does not move the panel to another address.
type ports struct {
	Panel int `json:"panel"`
	SFTP  int `json:"sftp"`
}

func (p ports) open() []service.Port {
	return append([]service.Port{{From: 80, Protocol: "tcp"}, {From: 443, Protocol: "tcp"}, {From: p.SFTP, Protocol: "tcp"}, {From: p.Panel, Protocol: "tcp"}}, gamePorts...)
}

func portsFile() string { return filepath.Join(service.DataDir, "ports.json") }

func savedPorts() (p ports, ok bool) {
	b, err := os.ReadFile(portsFile())
	return p, err == nil && json.Unmarshal(b, &p) == nil && p.Panel > 0 && p.SFTP > 0
}

// pickPorts takes the usual ports, or the next free ones if other programs
// have those already.
func pickPorts() ports {
	if p, ok := savedPorts(); ok {
		return p
	}
	return ports{Panel: freePort(8080), SFTP: freePort(2022)}
}

func freePort(from int) int {
	for p := from; p < from+100; p++ {
		free := true
		// A program that listens on this machine only still gets in the way:
		// "localhost" would lead to it.
		for _, a := range []string{"127.0.0.1", ""} {
			l, err := net.Listen("tcp", net.JoinHostPort(a, strconv.Itoa(p)))
			if err != nil {
				free = false
				break
			}
			l.Close()
		}
		if free {
			return p
		}
	}
	return from
}

var answers *bufio.Reader

// readLine asks the person at the terminal, also when this program's own input
// is a script that is being piped into a shell.
func readLine() string {
	if answers == nil {
		var in io.Reader = os.Stdin
		if t, err := os.Open("/dev/tty"); err == nil {
			in = t
		}
		answers = bufio.NewReader(in)
	}
	s, _ := answers.ReadString('\n')
	return strings.TrimSpace(s)
}

func confirm(o options, question string) bool {
	if o.yes {
		return true
	}
	fmt.Print(question + say("yes_no"))
	switch strings.ToLower(readLine()) {
	case "", "y", "ya", "yes":
		return true
	}
	return false
}

func progress(key string) { fmt.Println("- " + say(key)) }

func install(o options) error {
	if again, err := elevate(o, "install"); again || err != nil {
		return err
	}
	data := service.DataDir
	_, isNode := exists(membershipFile(data))
	if _, isPanel := exists(filepath.Join(data, "falcon.db")); isPanel && o.join != "" {
		return errors.New(say("is_panel"))
	}
	s := service.Options{Args: []string{"serve"}, Say: progress, Version: version}
	var at ports
	if o.join != "" || isNode {
		s.Args = []string{"node"}
	} else {
		at = pickPorts()
		s.Args = append(s.Args, "--listen", fmt.Sprintf(":%d", at.Panel), "--sftp", fmt.Sprintf(":%d", at.SFTP))
		s.URL = fmt.Sprintf("http://localhost:%d", at.Panel)
		s.Prepare = func(string) error {
			b, err := json.Marshal(at)
			if err != nil {
				return err
			}
			return os.WriteFile(portsFile(), b, 0o600)
		}
	}
	if o.join != "" {
		s.Prepare = func(dir string) error {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			_, conn, err := join(ctx, dir, o.join)
			if err == nil {
				conn.Close() // the service makes its own
			}
			return err
		}
	}
	node := s.Args[0] == "node"
	if err := service.Install(s); err != nil {
		if errors.Is(err, service.ErrRights) {
			return errors.New(say("sudo"))
		}
		return err
	}
	list := gamePorts
	if !node {
		list = at.open()
	}
	if service.FirewallActive() && confirm(o, "\n"+say("firewall")) {
		if err := service.OpenPorts(list); err != nil {
			fmt.Println(say("fw_failed"), err)
		}
	}
	if node {
		fmt.Println("\n" + say("done_node"))
		return nil
	}
	if !answersSoon(at.Panel) {
		fmt.Println("\n" + say("silent") + " " + logHint)
		return nil
	}
	code := ""
	if db, err := store.Open(filepath.Join(data, "falcon.db")); err == nil {
		code, _ = setupCode(context.Background(), db)
		db.Close()
	}
	link := func(host string) string {
		u := "http://" + net.JoinHostPort(host, strconv.Itoa(at.Panel))
		if code != "" {
			u += "/#/setup?code=" + code
		}
		return u
	}
	fmt.Println("\n" + say("done") + "\n  " + link("localhost"))
	for _, a := range panel.LANAddresses() {
		fmt.Println("  " + link(a))
	}
	if code != "" {
		fmt.Println("\n"+say("code"), code)
	}
	openBrowser(link("localhost"))
	return nil
}

func exists(path string) (os.FileInfo, bool) {
	s, err := os.Stat(path)
	return s, err == nil
}

// answersSoon waits for the new service to come up.
func answersSoon(port int) bool {
	c := http.Client{Timeout: 2 * time.Second}
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		if res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/bootstrap", port)); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return true
			}
		}
	}
	return false
}

func uninstall(o options) error {
	if again, err := elevate(o, "uninstall"); again || err != nil {
		return err
	}
	if !service.Installed() {
		return errors.New(say("not_there"))
	}
	if !confirm(o, say("remove")) {
		fmt.Println(say("cancelled"))
		return nil
	}
	at, _ := savedPorts()
	if err := service.Uninstall(progress); err != nil {
		if errors.Is(err, service.ErrRights) {
			return errors.New(strings.Replace(say("sudo"), "install", "uninstall", 1))
		}
		return err
	}
	if err := service.ClosePorts(at.open()); err != nil {
		fmt.Println(say("fw_failed"), err)
	}
	fmt.Println(say("gone"))
	purge := o.purge
	if !purge && !o.yes {
		fmt.Print("\n" + say("data_ask"))
		purge = readLine() == say("data_word")
	}
	if !purge {
		fmt.Println(say("data_kept", service.DataDir))
		return nil
	}
	if err := os.RemoveAll(service.DataDir); err != nil {
		return err
	}
	fmt.Println(say("data_gone"))
	return nil
}
