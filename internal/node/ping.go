package node

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"time"

	"falcon-panel/internal/software"
)

type Players struct {
	Online int `json:"online"`
	Max    int `json:"max"`
}

// ping asks a Java server for its player count the way the game's server
// list does.
func ping(port int) (Players, error) {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return Players{}, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))

	var hs bytes.Buffer
	hs.WriteByte(0)                                 // handshake packet
	hs.Write(binary.AppendUvarint(nil, 0xffffffff)) // protocol -1: just asking
	hs.WriteByte(9)
	hs.WriteString("127.0.0.1")
	binary.Write(&hs, binary.BigEndian, uint16(port))
	hs.WriteByte(1) // next: status
	msg := append(binary.AppendUvarint(nil, uint64(hs.Len())), hs.Bytes()...)
	if _, err := c.Write(append(msg, 1, 0)); err != nil {
		return Players{}, err
	}

	r := bufio.NewReader(c)
	if _, err := binary.ReadUvarint(r); err != nil { // packet length
		return Players{}, err
	}
	if id, err := binary.ReadUvarint(r); err != nil || id != 0 {
		return Players{}, errors.Join(errors.New("not a Minecraft status answer"), err)
	}
	n, err := binary.ReadUvarint(r)
	if err != nil {
		return Players{}, err
	}
	if n > 1<<20 {
		return Players{}, errors.New("status answer is too large")
	}
	var s struct{ Players *Players }
	if err := json.NewDecoder(io.LimitReader(r, int64(n))).Decode(&s); err != nil {
		return Players{}, err
	}
	if s.Players == nil {
		// Old Forge answers "still starting" in the same shape.
		return Players{}, errors.New("the server is not ready yet")
	}
	return *s.Players, nil
}

// portFree reports whether a server could listen on the port right now.
//
// It tries a few times. On Linux, a server being started at the same moment
// holds a copy of our test socket until its program is loaded, which makes a
// free port look taken for a few milliseconds.
func portFree(kind string, port int) bool {
	free := canListen
	if kind == software.Bedrock {
		free = canListenBedrock
	}
	for try := range 5 {
		if try > 0 {
			time.Sleep(20 * time.Millisecond)
		}
		if free(port) {
			return true
		}
	}
	return false
}

// canListen tries IPv4 on its own too, because a program holding only that
// still conflicts.
func canListen(port int) bool {
	for _, network := range []string{"tcp4", "tcp"} {
		l, err := net.Listen(network, ":"+strconv.Itoa(port))
		if err != nil {
			return false
		}
		l.Close()
	}
	return true
}
