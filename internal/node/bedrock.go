package node

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"falcon-panel/internal/archive"
	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

// runsBedrock says whether Mojang's server program works on this machine: it
// is made for 64-bit Intel and AMD only, and on Linux needs glibc.
func runsBedrock() bool {
	if runtime.GOARCH != "amd64" {
		return false
	}
	if runtime.GOOS == "linux" {
		_, err := os.Stat("/lib64/ld-linux-x86-64.so.2")
		return err == nil
	}
	return runtime.GOOS == "windows"
}

var errNoBedrock = httpx.Err(http.StatusConflict, "bedrock_unsupported")

func bedrockProgram() string {
	if runtime.GOOS == "windows" {
		return "bedrock_server.exe"
	}
	return "bedrock_server"
}

// kept are files of the user's that every Bedrock download has a blank copy of.
var kept = map[string]bool{propsFile: true, "allowlist.json": true, "permissions.json": true}

func (i *instance) installBedrock(ctx context.Context, b *software.Build, p fetch.Progress) error {
	a, ok := b.Native[runtime.GOOS]
	if !ok {
		return errNoBedrock
	}
	tmp, err := os.MkdirTemp(i.dir, tempPrefix+"install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "server.zip")
	if err := fetch.File(ctx, i.m.HTTP, a, file, p); err != nil {
		return err
	}
	fresh := filepath.Join(tmp, "server")
	if err := os.Mkdir(fresh, 0o755); err != nil {
		return err
	}
	if err := unpack(ctx, file, fresh, max(1, i.m.free())); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Join(fresh, bedrockProgram()), 0o755); err != nil {
		return fmt.Errorf("the download has no server program: %w", err)
	}
	for f := range kept {
		if _, err := os.Stat(filepath.Join(i.dir, f)); err == nil {
			if err := os.Remove(filepath.Join(fresh, f)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	_, had := os.Stat(filepath.Join(i.dir, propsFile))
	if err := merge(fresh, i.dir); err != nil {
		return err
	}
	if had == nil {
		return nil
	}
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	i.mu.Lock()
	name := i.rec.Spec.Name
	i.mu.Unlock()
	return setProps(root, map[string]string{"server-name": strings.ReplaceAll(name, ";", " ")})
}

func unpack(ctx context.Context, file, dir string, limit int64) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return archive.Extract(f, root, archive.ExtractOptions{Context: ctx, Limit: limit})
}

// bedrockProps are the settings Falcon sets at every start. Bedrock listens
// on a second port for IPv6, and with LAN visibility also on the default
// ones, which keeps a second server from starting.
func bedrockProps(port int) map[string]string {
	return map[string]string{
		"server-port":           strconv.Itoa(port),
		"server-portv6":         strconv.Itoa(port + 1),
		"enable-lan-visibility": strconv.FormatBool(port == 19132),
	}
}

func canListenUDP(port int) bool {
	for _, p := range []struct {
		network string
		port    int
	}{{"udp4", port}, {"udp6", port + 1}} {
		c, err := net.ListenPacket(p.network, ":"+strconv.Itoa(p.port))
		if err != nil {
			var no *net.AddrError
			if p.network == "udp6" && (errors.As(err, &no) || strings.Contains(err.Error(), "address family not supported")) {
				continue // a machine without IPv6
			}
			return false
		}
		c.Close()
	}
	return true
}

// raknetMagic marks messages of the network library Bedrock uses.
const raknetMagic = "\x00\xff\xff\x00\xfe\xfe\xfe\xfe\xfd\xfd\xfd\xfd\x12\x34\x56\x78"

func pingBedrock(port int) (Players, error) {
	c, err := net.DialTimeout("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 2*time.Second)
	if err != nil {
		return Players{}, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write([]byte("\x01\x00\x00\x00\x00\x00\x00\x00\x00" + raknetMagic + "\x00\x00\x00\x00\x00\x00\x00\x01")); err != nil {
		return Players{}, err
	}
	b := make([]byte, 2048)
	n, err := c.Read(b)
	if err != nil {
		return Players{}, err
	}
	// 1 id, 8 time, 8 server id, 16 magic, 2 length, then text with ';'
	if n < 35 || b[0] != 0x1c || string(b[17:33]) != raknetMagic {
		return Players{}, errors.New("not a Bedrock answer")
	}
	f := strings.Split(string(b[35:n]), ";")
	if len(f) < 6 {
		return Players{}, errors.New("not a Bedrock answer")
	}
	on, err1 := strconv.Atoi(f[4])
	most, err2 := strconv.Atoi(f[5])
	return Players{on, most}, errors.Join(err1, err2)
}

// hold has a Bedrock server freeze its world on disk. While it is held, new
// data may be added to the files, so each has a length up to which it counts.
func (i *instance) hold(ctx context.Context, p *proc.Process) (map[string]int64, error) {
	var list string
	ready := false
	w := i.waitFor(func(line string) bool {
		if ready {
			list = line
			return true
		}
		ready = strings.Contains(line, "Files are now ready to be copied")
		return false
	})
	defer i.stopWaiting(w)
	ended := failure{"server_stopped", errors.New("the server stopped during the backup")}
	if err := p.Send("save hold"); err != nil {
		return nil, ended
	}
	limit := time.After(i.m.StopTimeout)
	for {
		ask := time.After(time.Second)
		select {
		case <-w.seen:
			return heldFiles(list)
		case <-ask:
			if err := p.Send("save query"); err != nil {
				return nil, ended
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-p.Done():
			return nil, ended
		case <-limit:
			return nil, failure{"save_failed", errors.New("the server did not get its world ready")}
		}
	}
}

var heldFile = regexp.MustCompile(`(.+?):(\d+)(?:, |$)`)

// heldFiles reads "Bedrock level/db/000050.ldb:2145, Bedrock level/level.dat:2209".
func heldFiles(s string) (map[string]int64, error) {
	out := map[string]int64{}
	for _, m := range heldFile.FindAllStringSubmatch(strings.TrimSpace(s), -1) {
		n, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil {
			return nil, err
		}
		out["worlds/"+m[1]] = n
	}
	if len(out) == 0 {
		return nil, failure{"save_failed", errors.New("the server did not list its world files")}
	}
	return out, nil
}
