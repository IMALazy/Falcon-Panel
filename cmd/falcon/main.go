// Falcon is a Minecraft server panel in one program.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/https"
	"falcon-panel/internal/javart"
	"falcon-panel/internal/lock"
	"falcon-panel/internal/node"
	"falcon-panel/internal/panel"
	"falcon-panel/internal/service"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
	"falcon-panel/internal/tunnel"
	"falcon-panel/web"
)

var version = "dev" // set by the release build

// release is the address installers are downloaded from; see scripts/release.sh.
var release = ""

const usage = `Falcon Panel

  falcon [serve] [--data DIR] [--listen ADDR] [--sftp ADDR]   run the panel
  falcon install                                install, update or remove the service, with a menu
  falcon install --yes                          install or update without questions
  falcon install --join CODE                    the same, as a machine of another panel
  falcon install --lang LANGUAGE                without asking for the language: en, id, es, fr, ja or zh
  falcon update                                 install the newest version, if there is one
  falcon update --check                         only say whether there is one
  falcon uninstall                              remove the service, keep the worlds
  falcon node join CODE [--data DIR]            add this machine to a panel
  falcon node [--data DIR]                      run a machine that has joined
  falcon reset-password [--data DIR] USERNAME   give a user a new password
  falcon version
`

type options struct {
	data, listen, sftp string
	join, lang         string
	yes, pause, purge  bool
	chosen             bool // the person has picked from the menu already
	log                bool // write to a file in the data folder
	check              bool // only look for a new version
	updating           bool // "falcon update" runs this
}

func main() {
	args := os.Args[1:]
	if l := service.Told("--lang"); known(l) {
		speaking = l
	}
	if len(args) == 0 && doubleClicked() {
		wizard()
		return
	}
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var o options
	fs := flag.NewFlagSet("falcon", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	fs.StringVar(&o.data, "data", "", "")
	fs.StringVar(&o.listen, "listen", ":8080", "")
	fs.StringVar(&o.sftp, "sftp", ":2022", "")
	fs.StringVar(&o.join, "join", "", "")
	fs.Func("lang", "", func(l string) error {
		if !known(l) {
			return errors.New("choose en, id, es, fr, ja or zh")
		}
		o.lang, speaking = l, l
		return nil
	})
	fs.BoolVar(&o.yes, "yes", false, "")
	fs.BoolVar(&o.pause, "pause", false, "")
	fs.BoolVar(&o.purge, "delete-data", false, "")
	fs.BoolVar(&o.chosen, "chosen", false, "")
	fs.BoolVar(&o.log, "log", false, "")
	fs.BoolVar(&o.check, "check", false, "")
	fs.BoolVar(&o.updating, "updating", false, "")
	// Flags may come before or after the other words.
	var words []string
	for fs.Parse(args); fs.NArg() > 0; fs.Parse(args) {
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}

	var err error
	switch cmd {
	case "serve":
		err = running(o, func(ctx context.Context) error { return serve(ctx, o) })
	case "node":
		err = running(o, func(ctx context.Context) error { return nodeCommand(ctx, o.folder(), words) })
	case "install":
		err = install(o)
	case "update":
		err = update(o)
	case "uninstall":
		err = uninstall(o)
	case "reset-password":
		if o.data == "" && service.Installed() {
			o.data = service.DataDir // where the panel really is
		}
		name := ""
		if len(words) > 0 {
			name = words[0]
		}
		err = resetPassword(o.folder(), name)
	case "version":
		fmt.Println(version)
	default:
		fs.Usage()
		os.Exit(2)
	}
	if errors.Is(err, errElsewhere) {
		return
	}
	var said *exec.ExitError // the other program has told what went wrong
	if err != nil && !errors.As(err, &said) {
		fmt.Fprintln(os.Stderr, "falcon:", err)
	}
	if o.pause {
		fmt.Print("\n" + say("enter"))
		fmt.Scanln()
	}
	if err != nil {
		os.Exit(1)
	}
}

func (o options) folder() string {
	if o.data == "" {
		return "falcon-data"
	}
	return o.data
}

// running calls f with a context that ends when Falcon should stop: at Ctrl+C,
// or when the service manager says so.
func running(o options, f func(context.Context) error) error {
	logged := func(ctx context.Context) error {
		// Nobody sees a service's output, so it goes to a file.
		if w, err := newLog(filepath.Join(o.folder(), "falcon.log")); err == nil {
			defer w.Close()
			slog.SetDefault(slog.New(slog.NewTextHandler(w, nil)))
		}
		err := f(ctx)
		if err != nil {
			slog.Error("Falcon stopped", "err", err)
		}
		return err
	}
	if is, err := service.Run(logged); is || err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second Ctrl+C ends Falcon at once
	if o.log {
		return logged(ctx)
	}
	return f(ctx)
}

func serve(ctx context.Context, o options) error {
	// Falcon should leave the memory to Minecraft.
	debug.SetGCPercent(50)
	fetch.UserAgent = "falcon-panel/" + version

	dir, err := filepath.Abs(o.folder())
	if err != nil {
		return err
	}
	l, err := lock.Dir(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	defer l.Close()
	db, err := store.Open(filepath.Join(dir, "falcon.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	// Take the port before touching any server, so a failed start changes nothing.
	ln, err := net.Listen("tcp", o.listen)
	if err != nil {
		return err
	}
	defer ln.Close()

	cert, err := tunnel.Identity(dir)
	if err != nil {
		return err
	}
	code, err := setupCode(ctx, db)
	if err != nil {
		return err
	}
	web1 := webClient()
	servers, err := node.New(dir, javart.New(filepath.Join(dir, "java"), web1), web1)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	if err := db.EnsureNode(ctx, panel.LocalNode, host); err != nil {
		return err
	}
	link, err := tunnel.Local(servers.Handler())
	if err != nil {
		return err
	}
	defer link.Close()

	p := panel.New(panel.Config{Store: db, Catalog: software.New(web1), UI: web.Files(), Version: version, SetupCode: code, HTTP: web1, Port: ln.Addr().(*net.TCPAddr).Port, NodePin: tunnel.Fingerprint(cert), Release: release, Language: speaking})
	p.HTTPS = https.New(dir, p.Handler())
	defer p.HTTPS.Close()
	p.AttachNode(panel.LocalNode, link)
	if o.sftp != "" && o.sftp != "off" {
		// The panel is useful without SFTP, so a taken port is no reason to stop.
		key, err := panel.HostKey(dir)
		if err != nil {
			return err
		}
		if sl, err := net.Listen("tcp", o.sftp); err != nil {
			slog.Warn("SFTP is off", "err", err)
		} else {
			defer sl.Close()
			p.SFTPPort = sl.Addr().(*net.TCPAddr).Port
			go p.ServeSFTP(sl, key)
		}
	}
	srv := &http.Server{Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	failed := make(chan error, 1)
	shared := tunnel.Listen(ln, cert, p.Admit)
	go func() { failed <- srv.Serve(shared) }()
	p.StartHTTPS(ctx)
	servers.Resume()
	timer, stopTimer := context.WithCancel(context.Background())
	scheduled := make(chan struct{})
	go func() { defer close(scheduled); p.RunSchedules(timer) }()
	alerted := make(chan struct{})
	go func() { defer close(alerted); p.RunAlerts(timer) }()
	defer func() { stopTimer(); <-scheduled; <-alerted }()
	announce(ln.Addr(), code)

	select {
	case err := <-failed:
		servers.Shutdown(context.Background())
		return err
	case <-ctx.Done():
	}
	stopTimer() // nothing new may start now
	shutdown(servers)
	quick, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	if srv.Shutdown(quick) != nil {
		srv.Close()
	}
	return nil
}

// setupCode returns the code that proves whoever opens the panel first is the
// person who installed it. It is empty once an admin exists.
func setupCode(ctx context.Context, db *store.Store) (string, error) {
	n, err := db.CountUsers(ctx)
	if err != nil || n > 0 {
		return "", err
	}
	code, err := db.Setting(ctx, "setup_code")
	if errors.Is(err, store.ErrNotFound) {
		t := rand.Text()
		code = t[:5] + "-" + t[5:10]
		err = db.SetSetting(ctx, "setup_code", code)
	}
	return code, err
}

func announce(addr net.Addr, code string) {
	port := addr.(*net.TCPAddr).Port
	hosts := []string{"localhost"}
	if ip := addr.(*net.TCPAddr).IP; !ip.IsLoopback() {
		hosts = append(hosts, panel.LANAddresses()...)
	}
	fmt.Println("\nFalcon Panel is running. Open one of these in your browser:")
	for _, h := range hosts {
		u := fmt.Sprintf("http://%s", net.JoinHostPort(h, fmt.Sprint(port)))
		if code != "" {
			u += "/#/setup?code=" + code
		}
		fmt.Println("  " + u)
	}
	if code != "" {
		fmt.Println("\nSetup code:", code)
	}
	fmt.Println()
}

func webClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}}
}

// shutdown saves and stops every server on this machine.
func shutdown(servers *node.Manager) error {
	fmt.Println("Stopping. Saving worlds, please wait...")
	end, cancel := context.WithTimeout(context.Background(), 2*servers.StopTimeout+10*time.Second)
	defer cancel()
	servers.Shutdown(end)
	return nil
}

func resetPassword(dir, username string) error {
	if username == "" {
		return errors.New("give the username: falcon reset-password USERNAME")
	}
	path := filepath.Join(dir, "falcon.db")
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("no Falcon data in %s (use --data)", dir)
	}
	db, err := store.Open(path)
	if err != nil {
		return err
	}
	defer service.Own(dir)
	defer db.Close()
	ctx := context.Background()
	u, err := db.UserByName(ctx, username)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("there is no user %q", username)
	}
	if err != nil {
		return err
	}
	pw := rand.Text()[:16]
	if err := db.SetPassword(ctx, u.ID, auth.Hash(pw)); err != nil {
		return err
	}
	// Whoever runs this has lost their way in, and often the phone too.
	if err := errors.Join(db.SetTOTP(ctx, u.ID, "", 0, nil), db.DeletePasskeys(ctx, u.ID)); err != nil {
		return err
	}
	slog.Info("password changed", "user", u.Username)
	if u.TOTP != "" {
		fmt.Println("Two-step login is off now.")
	}
	fmt.Printf("New password for %s: %s\nChange it after signing in.\n", u.Username, pw)
	return nil
}
