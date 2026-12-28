package node

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"falcon-panel/internal/software"
)

// A server that nobody plays on can sleep: its program ends and gives back the
// memory, and Falcon answers on its port instead. The first player who tries
// to join wakes it.

type sleepWords struct{ list, join string }

var sleepText = map[string]sleepWords{
	"en": {"Asleep. Join to wake it up.", "The server is waking up. Try again in about a minute."},
	"id": {"Sedang tidur. Masuk untuk membangunkannya.", "Server sedang bangun. Coba lagi sekitar satu menit lagi."},
	"es": {"Durmiendo. Entra para despertarlo.", "El servidor se está despertando. Inténtalo de nuevo en un minuto."},
	"fr": {"En veille. Rejoignez-le pour le réveiller.", "Le serveur se réveille. Réessayez dans une minute environ."},
	"ja": {"スリープ中です。参加すると起動します。", "サーバーを起動しています。1分ほどしてからもう一度お試しください。"},
	"zh": {"休眠中。加入即可唤醒。", "服务器正在唤醒，请在大约一分钟后重试。"},
}

func canSleep(kind string) bool { return kind != software.Bedrock && kind != software.Velocity }

// mayDoze puts the server to sleep once nobody has played for long enough.
func (i *instance) mayDoze(played time.Time) {
	i.mu.Lock()
	after := time.Duration(i.rec.Spec.SleepMinutes) * i.m.SleepUnit
	if after == 0 || time.Since(played) < after || i.state != Running || i.backup != nil || i.task != nil || !canSleep(i.kind) {
		i.mu.Unlock()
		return
	}
	i.dozing = true
	i.mu.Unlock()
	if i.stop(false, true) != nil {
		i.mu.Lock()
		i.dozing = false
		i.mu.Unlock()
	}
}

type gate struct {
	net.Listener
	i     *instance
	words sleepWords
	most  int             // players, as the server list shows
	icon  string          // for the same list
	known map[string]bool // who may wake it; nil for everyone
}

// openGate starts to answer on the server's port. The caller holds the lock.
func (i *instance) openGate() bool {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(i.rec.Spec.Port))
	if err != nil {
		slog.Warn("cannot listen for a sleeping server", "server", i.rec.ID, "err", err)
		return false
	}
	words, ok := sleepText[i.rec.Spec.Lang]
	if !ok {
		words = sleepText["en"]
	}
	g := &gate{Listener: l, i: i, words: words, most: 20}
	if root, err := os.OpenRoot(i.dir); err == nil {
		defer root.Close()
		if p, err := readProps(root); err == nil {
			if n, err := strconv.Atoi(p["max-players"]); err == nil {
				g.most = n
			}
			if p["white-list"] == "true" {
				g.known = whitelisted(i.dir)
			}
		}
		if b, err := root.ReadFile(iconFile); err == nil && len(b) < 32<<10 {
			g.icon = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	i.gate = g
	go g.serve()
	return true
}

func whitelisted(dir string) map[string]bool {
	var list []struct{ Name string }
	b, err := os.ReadFile(filepath.Join(dir, "whitelist.json"))
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil
	}
	out := map[string]bool{}
	for _, p := range list {
		out[strings.ToLower(p.Name)] = true
	}
	return out
}

// closeGate frees the port. The caller holds the lock.
func (i *instance) closeGate() {
	if i.gate != nil {
		i.gate.Close()
		i.gate = nil
	}
}

func (g *gate) serve() {
	slots := make(chan struct{}, 50)
	for {
		c, err := g.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				defer c.Close()
				c.SetDeadline(time.Now().Add(10 * time.Second))
				if g.answer(c) {
					g.wake()
				}
			}()
		default:
			c.Close()
		}
	}
}

func (g *gate) wake() {
	i := g.i
	i.mu.Lock()
	mine := i.gate == g && i.state == Asleep
	if mine {
		i.feed.line("sys", "woken")
	}
	i.mu.Unlock()
	if mine {
		if err := i.start(); err != nil {
			slog.Warn("cannot wake a server", "server", i.rec.ID, "err", err)
		}
	}
}

var errPacket = errors.New("not a Minecraft client")

// readPacket reads a short packet, as clients send before they are in.
func readPacket(r *bufio.Reader) (id uint64, body *bytes.Reader, err error) {
	n, err := binary.ReadUvarint(r)
	if err != nil {
		return 0, nil, err
	}
	if n == 0 || n > 2048 {
		return 0, nil, errPacket
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, nil, err
	}
	body = bytes.NewReader(b)
	id, err = binary.ReadUvarint(body)
	return id, body, err
}

func readString(r *bytes.Reader, most int) (string, error) {
	n, err := binary.ReadUvarint(r)
	if err != nil || n > uint64(most) || n > uint64(r.Len()) {
		return "", errPacket
	}
	b := make([]byte, n)
	_, err = io.ReadFull(r, b)
	return string(b), err
}

func writePacket(w io.Writer, id byte, body []byte) error {
	b := binary.AppendUvarint(nil, uint64(len(body)+1))
	_, err := w.Write(append(append(b, id), body...))
	return err
}

func packetString(v any) []byte {
	s, _ := json.Marshal(v)
	return append(binary.AppendUvarint(nil, uint64(len(s))), s...)
}

// answer talks to one client and reports whether it is a player who may wake
// the server. Looking at the server list is not enough: that happens all day.
func (g *gate) answer(c net.Conn) bool {
	r := bufio.NewReader(c)
	id, hello, err := readPacket(r)
	if err != nil || id != 0 {
		return false
	}
	version, err := binary.ReadUvarint(hello)
	if err != nil {
		return false
	}
	if _, err := readString(hello, 1024); err != nil { // the address; mods add to it
		return false
	}
	var port uint16
	if binary.Read(hello, binary.BigEndian, &port) != nil {
		return false
	}
	next, err := binary.ReadUvarint(hello)
	if err != nil {
		return false
	}
	switch next {
	case 1:
		for range 2 {
			id, body, err := readPacket(r)
			if err != nil {
				return false
			}
			if id == 1 { // how long does an answer take?
				b, _ := io.ReadAll(body)
				writePacket(c, 1, b)
				return false
			}
			status := map[string]any{
				// The client's own version, or it would call the server outdated.
				"version":     map[string]any{"name": "Falcon", "protocol": int32(version)},
				"players":     map[string]int{"max": g.most, "online": 0},
				"description": map[string]string{"text": g.words.list},
			}
			if g.icon != "" {
				status["favicon"] = g.icon
			}
			if writePacket(c, 0, packetString(status)) != nil {
				return false
			}
		}
	case 2, 3: // joining, or sent here by another server
		id, body, err := readPacket(r)
		if err != nil || id != 0 {
			return false
		}
		name, err := readString(body, 64)
		if err != nil || name == "" {
			return false
		}
		writePacket(c, 0, packetString(map[string]string{"text": g.words.join}))
		return g.known == nil || g.known[strings.ToLower(name)]
	}
	return false
}
