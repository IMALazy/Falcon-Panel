package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"falcon-panel/internal/panel"
	"falcon-panel/internal/service"
	"falcon-panel/internal/store"
	"falcon-panel/internal/updates"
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

// errElsewhere means that another window goes on with the work.
var errElsewhere = errors.New("continued in another window")

// installed is the version on this computer, or "" if there is none.
func installed() string {
	if !service.Installed() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, service.Program, "version").Output()
	if v := strings.TrimSpace(string(out)); err == nil && v != "" {
		return v
	}
	return "?"
}

// menu asks what to do, starting with what most people came for.
func menu(o *options) (cmd string, err error) {
	now := installed()
	list := []string{say("m_install"), say("m_join"), say("m_quit")}
	does := []string{"install", "join", ""}
	head := say("m_new")
	if now != "" {
		first := say("m_again", version)
		if now != "?" && updates.Older(now, version) {
			first = say("m_update", now, version)
		}
		head = say("m_have", now)
		list, does = []string{first, say("m_remove"), say("m_quit")}, []string{"install", "uninstall", ""}
	}
	n := console.choose(head, list)
	if n < 0 || does[n] == "" {
		fmt.Println(say("cancelled"))
		return "", nil
	}
	if does[n] == "join" {
		if o.join = console.line(say("m_code") + " "); o.join == "" {
			fmt.Println(say("cancelled"))
			return "", nil
		}
		return "install", nil
	}
	return does[n], nil
}

// pickLanguage asks for the language of the installer and, until somebody
// picks another one there, of the panel. It reports false if they gave up.
func pickLanguage(o *options) bool {
	if o.lang != "" {
		return true
	}
	names := make([]string, len(languages))
	at := 0
	for i, l := range languages {
		names[i] = l.name
		if l.code == speaking {
			at = i
		}
	}
	n := console.chooseFrom(say("language"), names, at)
	if n < 0 {
		return false
	}
	o.lang = languages[n].code
	speaking = o.lang
	return true
}

func confirm(o options, question string) bool {
	return o.yes || console.choose(question, []string{say("yes"), say("no")}) == 0
}

func install(o options) error {
	asking := !o.yes && !o.chosen && console.real()
	if asking {
		if !canElevate && !service.Elevated() {
			return errors.New(say("root", service.AsRoot(os.Args[0]+" install")))
		}
		console.title("Falcon Panel", version)
		if !pickLanguage(&o) {
			fmt.Println(say("cancelled"))
			return nil
		}
	}
	if asking && o.join == "" {
		cmd, err := menu(&o)
		if cmd == "" || err != nil {
			return err
		}
		o.chosen = true
		if cmd == "uninstall" {
			return uninstall(o)
		}
	}
	if again, err := elevate(o, "install"); again || err != nil {
		return cmp.Or(err, errElsewhere)
	}
	updating := service.Installed()
	defer console.stop(false)
	data := service.DataDir
	_, isNode := exists(membershipFile(data))
	if _, isPanel := exists(filepath.Join(data, "falcon.db")); isPanel && o.join != "" {
		return errors.New(say("is_panel"))
	}
	s := service.Options{Args: []string{"serve"}, Say: func(key string) { console.step(say(key)) }, Version: version}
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
	s.Args = append(s.Args, "--lang", speaking) // also what the next update speaks
	if err := service.Install(s); err != nil {
		if errors.Is(err, service.ErrRights) {
			return errors.New(say("root", service.AsRoot(os.Args[0]+" install")))
		}
		return err
	}
	console.stop(true)
	list := gamePorts
	if !node {
		list = at.open()
	}
	// The answer was given when Falcon was installed.
	if !o.updating && service.FirewallActive() && confirm(o, say("firewall")) {
		console.step(say("opening"))
		err := service.OpenPorts(list)
		console.stop(err == nil)
		if err != nil {
			fmt.Println(say("fw_failed"), err)
		}
	}
	if node {
		fmt.Println("\n" + say("done_node"))
		return nil
	}
	console.step(say("waiting"))
	up := answersSoon(at.Panel)
	console.stop(up)
	if !up {
		fmt.Println("\n" + say("silent") + " " + logHint())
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
	done := "done"
	if updating {
		done = "updated"
	}
	fmt.Println("\n" + say(done, version) + "\n\n  " + link("localhost"))
	for _, a := range panel.LANAddresses() {
		fmt.Println("  " + link(a))
	}
	if code != "" {
		fmt.Println("\n"+say("code"), code)
	}
	if !o.updating {
		openBrowser(link("localhost"))
	}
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
		return cmp.Or(err, errElsewhere)
	}
	if !service.Installed() {
		return errors.New(say("not_there"))
	}
	if !o.yes && !console.real() {
		return errors.New(say("need_yes")) // silence is not a yes to removing things
	}
	if !confirm(o, say("remove")) {
		fmt.Println(say("cancelled"))
		return nil
	}
	at, _ := savedPorts()
	err := service.Uninstall(func(key string) { console.step(say(key)) })
	console.stop(err == nil)
	if err != nil {
		if errors.Is(err, service.ErrRights) {
			return errors.New(say("root", service.AsRoot(os.Args[0]+" uninstall")))
		}
		return err
	}
	if err := service.ClosePorts(at.open()); err != nil {
		fmt.Println(say("fw_failed"), err)
	}
	fmt.Println(say("gone"))
	purge := o.purge
	if !purge && !o.yes {
		purge = console.choose(say("data_ask"), []string{say("data_keep"), say("data_drop")}) == 1 && console.line(say("data_type")+" ") == say("data_word")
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
