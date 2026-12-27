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
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/javart"
	"falcon-panel/internal/lock"
	"falcon-panel/internal/node"
	"falcon-panel/internal/panel"
	"falcon-panel/internal/software"
	"falcon-panel/internal/store"
	"falcon-panel/internal/tunnel"
	"falcon-panel/web"
)

var version = "dev" // set by the release build

const usage = `Falcon Panel

  falcon [serve] [--data DIR] [--listen ADDR] [--sftp ADDR]   run the panel
  falcon node join CODE [--data DIR]            add this machine to a panel
  falcon node [--data DIR]                      run a machine that has joined
  falcon reset-password [--data DIR] USERNAME   give a user a new password
  falcon version
`

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("falcon", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	data := fs.String("data", "falcon-data", "")
	listen := fs.String("listen", ":8080", "")
	sftpAddr := fs.String("sftp", ":2022", "")
	// Flags may come before or after the other words.
	var words []string
	for fs.Parse(args); fs.NArg() > 0; fs.Parse(args) {
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}

	var err error
	switch cmd {
	case "serve":
		err = serve(*data, *listen, *sftpAddr)
	case "reset-password":
		name := ""
		if len(words) > 0 {
			name = words[0]
		}
		err = resetPassword(*data, name)
	case "node":
		err = nodeCommand(*data, words)
	case "version":
		fmt.Println(version)
	default:
		fs.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "falcon:", err)
		os.Exit(1)
	}
}

func serve(dir, addr, sftpAddr string) error {
	// Falcon should leave the memory to Minecraft.
	debug.SetGCPercent(50)
	fetch.UserAgent = "falcon-panel/" + version

	dir, err := filepath.Abs(dir)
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Take the port before touching any server, so a failed start changes nothing.
	ln, err := net.Listen("tcp", addr)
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

	p := panel.New(panel.Config{Store: db, Catalog: software.New(web1), UI: web.Files(), Version: version, SetupCode: code, HTTP: web1, Port: ln.Addr().(*net.TCPAddr).Port, NodePin: tunnel.Fingerprint(cert)})
	p.AttachNode(panel.LocalNode, link)
	if sftpAddr != "" && sftpAddr != "off" {
		// The panel is useful without SFTP, so a taken port is no reason to stop.
		key, err := panel.HostKey(dir)
		if err != nil {
			return err
		}
		if sl, err := net.Listen("tcp", sftpAddr); err != nil {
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
	servers.Resume()
	timer, stopTimer := context.WithCancel(context.Background())
	scheduled := make(chan struct{})
	go func() { defer close(scheduled); p.RunSchedules(timer) }()
	defer func() { stopTimer(); <-scheduled }()
	announce(ln.Addr(), code)

	select {
	case err := <-failed:
		servers.Shutdown(context.Background())
		return err
	case <-ctx.Done():
	}
	stop()      // a second Ctrl+C ends Falcon at once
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
	slog.Info("password changed", "user", u.Username)
	fmt.Printf("New password for %s: %s\nChange it after signing in.\n", u.Username, pw)
	return nil
}
