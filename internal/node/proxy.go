package node

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"strings"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
)

// Velocity is one door to several servers. It checks who the players are, and
// tells the servers behind it with a secret they share.

const (
	proxyFile  = "velocity.toml"
	secretFile = "forwarding.secret"
	paperFile  = "config/paper-global.yml"
)

// Backend is a server behind the proxy.
type Backend struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type ProxyRequest struct {
	Servers []Backend `json:"servers"` // players start at the first one that is up
}

type BehindRequest struct {
	Secret string `json:"secret"` // empty lets players in directly again
}

const proxyStart = `# Falcon wrote this file. It sets "bind" and [servers] itself; the rest is yours.
# https://docs.papermc.io/velocity/configuration
config-version = "2.7"
bind = "0.0.0.0:25565"
motd = "<white>A Minecraft network"
show-max-players = 500
online-mode = true
force-key-authentication = true
prevent-client-proxy-connections = false
player-info-forwarding-mode = "modern"
forwarding-secret-file = "forwarding.secret"
announce-forge = false
kick-existing-players = false
ping-passthrough = "DISABLED"
enable-player-address-logging = true

[servers]
try = []

[forced-hosts]

[advanced]
compression-threshold = 256
compression-level = -1
login-ratelimit = 3000
connection-timeout = 5000
read-timeout = 30000
haproxy-protocol = false
tcp-fast-open = false
bungee-plugin-message-channel = true
show-ping-requests = false
failover-on-unexpected-server-disconnect = true
announce-proxy-commands = true
log-command-executions = false
log-player-connections = true

[query]
enabled = false
port = 25565
map = "Velocity"
show-plugins = false
`

var bindLine = regexp.MustCompile(`(?m)^[ \t]*bind[ \t]*=.*$`)

func readProxy(root *os.Root) (string, error) {
	b, err := root.ReadFile(proxyFile)
	if errors.Is(err, fs.ErrNotExist) {
		return proxyStart, nil
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), err
}

// setProxyPort makes sure that there are settings, with this port.
func setProxyPort(root *os.Root, port int) error {
	s, err := readProxy(root)
	if err != nil {
		return err
	}
	bind := fmt.Sprintf(`bind = "0.0.0.0:%d"`, port)
	if bindLine.MatchString(s) {
		s = bindLine.ReplaceAllLiteralString(s, bind)
	} else {
		s = bind + "\n" + s
	}
	if _, err := proxySecret(root); err != nil {
		return err
	}
	return root.WriteFile(proxyFile, []byte(s), 0o644)
}

func proxySecret(root *os.Root) (string, error) {
	b, err := root.ReadFile(secretFile)
	if s := strings.TrimSpace(string(b)); err == nil && s != "" {
		return s, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	s := rand.Text()
	return s, root.WriteFile(secretFile, []byte(s), 0o600)
}

var goodBackend = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// setServers replaces the [servers] part and leaves every other line alone.
func setServers(s string, list []Backend) string {
	names := make([]string, len(list))
	var part strings.Builder
	part.WriteString("[servers]\n")
	for n, b := range list {
		fmt.Fprintf(&part, "%s = %q\n", b.Name, b.Address)
		names[n] = fmt.Sprintf("%q", b.Name)
	}
	fmt.Fprintf(&part, "try = [%s]\n", strings.Join(names, ", "))
	var out []string
	inside, done := false, false
	for l := range strings.SplitSeq(strings.TrimRight(s, "\n"), "\n") {
		head := strings.HasPrefix(strings.TrimSpace(l), "[") && strings.Contains(l, "]") && !strings.Contains(l, "=")
		// A list over several lines has a "]" at its end, but not "[" in front.
		if head {
			if inside {
				out = append(out, "")
			}
			inside = strings.HasPrefix(strings.TrimSpace(l), "[servers]")
			if inside {
				out, done = append(out, strings.TrimRight(part.String(), "\n")), true
			}
		}
		if !inside {
			out = append(out, l)
		}
	}
	if !done {
		out = append(out, "", strings.TrimRight(part.String(), "\n"))
	}
	return strings.Join(out, "\n") + "\n"
}

// setProxied tells the proxy which servers are behind it, and answers with the
// secret that they need.
func setProxied(w http.ResponseWriter, r *http.Request, i *instance) error {
	var q ProxyRequest
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	for _, b := range q.Servers {
		if !goodBackend.MatchString(b.Name) || b.Name == "try" || b.Address == "" || strings.ContainsAny(b.Address, "\"\\\r\n") {
			return httpx.Bad("bad_request")
		}
	}
	i.mu.Lock()
	kind, p, state := i.kind, i.proc, i.state
	i.mu.Unlock()
	if kind != software.Velocity {
		return httpx.Bad("bad_request")
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	s, err := readProxy(root)
	if err != nil {
		return fileError(err)
	}
	secret, err := proxySecret(root)
	if err != nil {
		return fileError(err)
	}
	if err := root.WriteFile(proxyFile, []byte(setServers(s, q.Servers)), 0o644); err != nil {
		return fileError(err)
	}
	if p != nil && state == Running {
		p.Send("velocity reload")
	}
	return httpx.OK(w, map[string]string{"secret": secret})
}

// setBehind makes a Paper server trust the proxy, and nobody else.
func setBehind(w http.ResponseWriter, r *http.Request, i *instance) error {
	var q BehindRequest
	if err := httpx.Read(w, r, &q); err != nil {
		return err
	}
	if len(q.Secret) > 200 || strings.ContainsAny(q.Secret, "'\r\n") {
		return httpx.Bad("bad_request")
	}
	i.mu.Lock()
	kind := i.kind
	i.mu.Unlock()
	if kind != software.Paper && kind != software.Purpur {
		return httpx.Err(http.StatusConflict, "proxy_kind")
	}
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	on := q.Secret != ""
	b, err := root.ReadFile(paperFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fileError(err)
	}
	if err := root.MkdirAll("config", 0o755); err != nil {
		return fileError(err)
	}
	text := setYAML(strings.ReplaceAll(string(b), "\r\n", "\n"), []string{"proxies", "velocity"}, [][2]string{
		{"enabled", fmt.Sprint(on)}, {"online-mode", "true"}, {"secret", "'" + q.Secret + "'"},
	})
	if err := root.WriteFile(paperFile, []byte(text), 0o600); err != nil {
		return fileError(err)
	}
	// With the proxy the names are checked there; without it, here again. An
	// open server that checks nobody would let anyone be the admin.
	if err := setProps(root, map[string]string{"online-mode": fmt.Sprint(!on)}); err != nil {
		return fileError(err)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.behind = i.proc != nil
	i.publish()
	return httpx.NoContent(w)
}

// setYAML sets values in a nested part of a file, and keeps every other line.
// It understands the plain style in which Paper writes its settings.
func setYAML(s string, path []string, values [][2]string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if strings.TrimSpace(s) == "" {
		lines = nil
	}
	indent := func(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }
	blank := func(l string) bool { t := strings.TrimSpace(l); return t == "" || strings.HasPrefix(t, "#") }
	// find looks for a key among the lines from and to that are this deep. It
	// returns its line and where what belongs to it ends.
	find := func(key string, from, to, deep int) (at, end int) {
		for n := from; n < to; n++ {
			if blank(lines[n]) || indent(lines[n]) != deep || !strings.HasPrefix(lines[n][deep:], key+":") {
				continue
			}
			end = n + 1
			for end < to && (blank(lines[end]) || indent(lines[end]) > deep) {
				end++
			}
			for end > n+1 && blank(lines[end-1]) {
				end--
			}
			return n, end
		}
		return -1, to
	}
	put := func(at int, l string) { lines = append(lines[:at], append([]string{l}, lines[at:]...)...) }
	from, to, deep := 0, len(lines), 0
	for _, key := range path {
		at, end := find(key, from, to, deep)
		if at < 0 {
			put(to, strings.Repeat(" ", deep)+key+":")
			at, end = to, to+1
		} else {
			lines[at] = strings.Repeat(" ", deep) + key + ":" // "{}" may follow
		}
		from, to = at+1, end
		deep += 2
		for n := from; n < to; n++ {
			if !blank(lines[n]) {
				deep = indent(lines[n])
				break
			}
		}
	}
	for _, v := range values {
		l := strings.Repeat(" ", deep) + v[0] + ": " + v[1]
		if at, _ := find(v[0], from, to, deep); at >= 0 {
			lines[at] = l
		} else {
			put(to, l)
			to++
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// proxyCommands are Velocity's own; it has no help to ask for.
func proxyCommands(of string) []Command {
	out := []Command{}
	for _, c := range []string{
		"glist [all]", "send <player> <server>", "shutdown [<reason>]",
		"velocity dump", "velocity heap", "velocity info", "velocity plugins", "velocity reload",
	} {
		name, _, _ := strings.Cut(c, " ")
		if of == "" {
			if len(out) == 0 || out[len(out)-1].Text != name {
				out = append(out, Command{Text: name})
			}
		} else if name == strings.Fields(of)[0] {
			out = append(out, Command{Text: c})
		}
	}
	return out
}
