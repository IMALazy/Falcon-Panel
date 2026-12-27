package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/javart"
	"falcon-panel/internal/lock"
	"falcon-panel/internal/node"
	"falcon-panel/internal/tunnel"
)

// membership is how a node finds and convinces its panel.
type membership struct {
	Addresses []string `json:"addresses"`
	Pin       string   `json:"pin"`
	ID        string   `json:"id"`
	Secret    string   `json:"secret"`
}

func membershipFile(dir string) string { return filepath.Join(dir, "node.json") }

func hello() tunnel.Hello {
	host, _ := os.Hostname()
	return tunnel.Hello{Version: version, Hostname: host, OS: runtime.GOOS, Arch: runtime.GOARCH}
}

// dial tries each address of the panel, the one that worked last time first.
func (m *membership) dial(ctx context.Context, h tunnel.Hello) (net.Conn, tunnel.Welcome, error) {
	var errs []error
	for i, a := range m.Addresses {
		conn, w, err := tunnel.Connect(ctx, a, m.Pin, h)
		if err == nil {
			if i > 0 {
				m.Addresses = append([]string{a}, slices.Delete(slices.Clone(m.Addresses), i, i+1)...)
			}
			return conn, w, nil
		}
		// These are the panel's own answer; no other address will differ.
		if errors.Is(err, tunnel.ErrCode) || errors.Is(err, tunnel.ErrRefused) || errors.Is(err, tunnel.ErrVersion) {
			return nil, w, err
		}
		errs = append(errs, fmt.Errorf("%s: %w", a, err))
	}
	return nil, tunnel.Welcome{}, errors.Join(errs...)
}

func (m *membership) save(dir string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	file := membershipFile(dir)
	if err := os.WriteFile(file+".tmp", b, 0o600); err != nil {
		return err
	}
	return fetch.Rename(file+".tmp", file)
}

// join uses a code to make this machine a node, and remembers it in dir.
func join(ctx context.Context, dir, text string) (m membership, conn net.Conn, err error) {
	if _, err := os.Stat(membershipFile(dir)); err == nil {
		return m, nil, fmt.Errorf("this machine has joined a panel already; to join another, delete %s first", membershipFile(dir))
	}
	code, err := tunnel.ParseCode(text)
	if err != nil {
		return m, nil, err
	}
	m = membership{Addresses: code.Addresses, Pin: code.Pin}
	h := hello()
	h.Token = code.Token
	conn, w, err := m.dial(ctx, h)
	if err != nil {
		return m, nil, fmt.Errorf("cannot join the panel: %w", err)
	}
	m.ID, m.Secret = w.ID, w.Secret
	if err := m.save(dir); err != nil {
		conn.Close()
		return m, nil, err
	}
	return m, conn, nil
}

// nodeCommand handles "falcon node" and "falcon node join CODE".
func nodeCommand(ctx context.Context, dir string, args []string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	fetch.UserAgent = "falcon-panel/" + version
	l, err := lock.Dir(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	defer l.Close()

	var m membership
	var conn net.Conn
	switch {
	case len(args) == 2 && args[0] == "join":
		var err error
		if m, conn, err = join(ctx, dir, args[1]); err != nil {
			return err
		}
		fmt.Println("This machine has joined the panel. Next time, start it with: falcon node")
	case len(args) == 0:
		b, err := os.ReadFile(membershipFile(dir))
		if errors.Is(err, fs.ErrNotExist) {
			return errors.New("this machine has not joined a panel yet; copy the command from the Machines page of your panel")
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("%s: %w", membershipFile(dir), err)
		}
	default:
		return errors.New("usage: falcon node [join CODE] [--data DIR]")
	}

	web := webClient()
	servers, err := node.New(dir, javart.New(filepath.Join(dir, "java"), web), web)
	if err != nil {
		return err
	}
	servers.Resume()
	go m.stay(ctx, dir, conn, servers.Handler())
	<-ctx.Done()
	return shutdown(servers)
}

// stay keeps the connection to the panel up. Servers do not depend on it.
func (m *membership) stay(ctx context.Context, dir string, conn net.Conn, h http.Handler) {
	wait := time.Second
	said := ""
	for ctx.Err() == nil {
		if conn == nil {
			hi := hello()
			hi.ID, hi.Secret = m.ID, m.Secret
			var err error
			first := m.Addresses[0]
			if conn, _, err = m.dial(ctx, hi); err != nil {
				if s := err.Error(); s != said && ctx.Err() == nil {
					slog.Warn("cannot reach the panel; servers keep running", "err", err)
					said = s
				}
				if errors.Is(err, tunnel.ErrRefused) || errors.Is(err, tunnel.ErrVersion) {
					wait = max(wait, 30*time.Second) // it will not change soon
				}
				select {
				case <-ctx.Done():
				case <-time.After(wait):
				}
				wait = min(2*wait, time.Minute)
				continue
			}
			if m.Addresses[0] != first {
				m.save(dir)
			}
		}
		slog.Info("connected to the panel", "address", m.Addresses[0])
		wait, said = time.Second, ""
		done := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				conn.Close()
			case <-done:
			}
		}()
		tunnel.Serve(conn, h)
		close(done)
		conn.Close()
		conn = nil
		if ctx.Err() == nil {
			slog.Warn("lost the connection to the panel; servers keep running")
			time.Sleep(time.Second)
		}
	}
}
