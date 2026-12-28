package panel

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"falcon-panel/internal/auth"
	"falcon-panel/internal/node"
	"falcon-panel/internal/store"
)

// HostKey loads the key SFTP clients remember this panel by, or makes one.
func HostKey(dir string) (ssh.Signer, error) {
	file := filepath.Join(dir, "sftp-key.pem")
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		block, err := ssh.MarshalPrivateKey(key, "falcon")
		if err != nil {
			return nil, err
		}
		b = pem.EncodeToMemory(block)
		if err := os.WriteFile(file, b, 0o600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(b)
}

var errSFTP = errors.New("wrong username, password or server")

// sftpLogin checks "name.serverid" and a password.
func (p *Panel) sftpLogin(ctx context.Context, from net.Addr, login, password string) (u store.User, v store.Server, perms []string, err error) {
	name, id, ok := strings.Cut(login, ".")
	if !ok || len(login) > 64 || len(password) > 256 {
		return u, v, nil, errSFTP
	}
	ip := addressKey(from.String())
	if _, ok := p.perAddress.Take(ip); !ok {
		return u, v, nil, errSFTP
	}
	key := ip + "|" + strings.ToLower(name)
	if _, ok := p.perAccount.Take(key); !ok {
		return u, v, nil, errSFTP
	}
	readOnly := false
	if strings.HasPrefix(password, keyPrefix) {
		var k store.APIKey
		u, k, err = p.keyUser(ctx, password)
		if err != nil || !strings.EqualFold(u.Username, name) {
			return store.User{}, v, nil, errSFTP
		}
		readOnly = k.ReadOnly
	} else {
		u, err = p.Store.UserByName(ctx, name)
		hash := u.PasswordHash
		if err != nil {
			hash = dummyHash()
		}
		// SFTP cannot ask for a code, so with two-step login only a key opens it.
		if !auth.Verify(hash, password) || err != nil || u.TOTP != "" {
			p.record(ctx, u.Username, store.Server{}, "login_failed", ip)
			return u, v, nil, errSFTP
		}
	}
	p.perAccount.Reset(key)
	if v, err = p.Store.Server(ctx, strings.ToLower(id)); err != nil {
		return u, v, nil, errSFTP
	}
	if perms, err = p.permsOn(ctx, u, v.ID); err != nil || !slices.Contains(perms, readFiles) {
		return u, v, nil, errSFTP
	}
	if readOnly {
		perms = []string{readFiles}
	}
	return u, v, perms, nil
}

type sftpSession struct {
	user   store.User
	server store.Server
	write  bool
}

// ServeSFTP answers SFTP clients until l is closed.
func (p *Panel) ServeSFTP(l net.Listener, key ssh.Signer) error {
	slots := make(chan struct{}, 100)
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				p.sftpConn(c, key)
			}()
		default:
			c.Close()
		}
	}
}

func (p *Panel) sftpConn(c net.Conn, key ssh.Signer) {
	defer c.Close()
	var s sftpSession
	cfg := &ssh.ServerConfig{
		MaxAuthTries:  3,
		ServerVersion: "SSH-2.0-Falcon",
		PasswordCallback: func(m ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			u, v, perms, err := p.sftpLogin(ctx, m.RemoteAddr(), m.User(), string(password))
			if err != nil {
				return nil, errSFTP
			}
			s = sftpSession{u, v, slices.Contains(perms, writeFiles)}
			return nil, nil
		},
	}
	cfg.AddHostKey(key)
	c.SetDeadline(time.Now().Add(time.Minute))
	conn, channels, requests, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Changing a password or taking away access ends open sessions too.
	defer p.addSocket(&socket{user: s.user.ID, cancel: cancel})()
	context.AfterFunc(ctx, func() { conn.Close() })
	p.record(ctx, s.user.Username, s.server, "sftp_login", addressKey(c.RemoteAddr().String()))

	for ch := range channels {
		if ch.ChannelType() != "session" {
			ch.Reject(ssh.UnknownChannelType, "only SFTP is offered here")
			continue
		}
		channel, reqs, err := ch.Accept()
		if err != nil {
			return
		}
		go func() {
			defer channel.Close()
			for r := range reqs {
				ok := r.Type == "subsystem" && string(r.Payload[min(4, len(r.Payload)):]) == "sftp"
				r.Reply(ok, nil)
				if ok {
					go ssh.DiscardRequests(reqs)
					p.sftpPipe(ctx, s, channel)
					return
				}
			}
		}()
	}
}

// sftpPipe connects a client with the machine its server is on.
func (p *Panel) sftpPipe(ctx context.Context, s sftpSession, client io.ReadWriteCloser) {
	if m := p.moveOf(s.server.ID); m != nil && m.Error == "" {
		return
	}
	tr, err := p.transport(s.server.NodeID)
	if err != nil {
		return
	}
	url := "http://node/servers/" + s.server.ID + "/sftp"
	if s.write {
		url += "?write=1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", node.SFTPUpgrade)
	res, err := tr.RoundTrip(req)
	if err != nil {
		slog.Warn("cannot reach the node for SFTP", "node", s.server.NodeID, "err", err)
		return
	}
	defer res.Body.Close()
	far, ok := res.Body.(io.ReadWriteCloser)
	if res.StatusCode != http.StatusSwitchingProtocols || !ok {
		return
	}
	go func() {
		io.Copy(far, client)
		far.Close()
	}()
	io.Copy(client, far)
}
