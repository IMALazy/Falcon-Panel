package tunnel

import (
	"bufio"
	"crypto/tls"
	"errors"
	"net"
	"sync"
	"time"
)

// Listener shares one port between browsers and nodes. Nodes speak TLS, so
// their first byte is 0x16; no HTTP request starts with that.
type Listener struct {
	net.Listener
	config *tls.Config
	// Accept a node: check its hello and answer. ok false ends the connection.
	admit func(conn net.Conn, h Hello) (w Welcome, accepted func(*Client))

	web  chan net.Conn
	done chan struct{}
	once sync.Once
	slot chan struct{}
}

// Listen wraps l. admit decides about each node; its second result is called
// with the ready connection, and is nil when the node is refused.
func Listen(l net.Listener, cert tls.Certificate, admit func(net.Conn, Hello) (Welcome, func(*Client))) *Listener {
	s := &Listener{
		Listener: l, admit: admit,
		config: &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{alpn}, Certificates: []tls.Certificate{cert}},
		web:    make(chan net.Conn), done: make(chan struct{}),
		slot: make(chan struct{}, 256),
	}
	go s.run()
	return s
}

func (s *Listener) run() {
	defer s.Close()
	for {
		c, err := s.Listener.Accept()
		if err != nil {
			var temporary interface{ Temporary() bool }
			if errors.As(err, &temporary) && temporary.Temporary() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return
		}
		select {
		case s.slot <- struct{}{}: // a flood of silent connections must not pile up
			go func() {
				s.sort(c)
				<-s.slot
			}()
		default:
			c.Close()
		}
	}
}

type peeked struct {
	net.Conn
	r *bufio.Reader
}

func (p peeked) Read(b []byte) (int, error) { return p.r.Read(b) }

func (s *Listener) sort(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(handshakeTime))
	p := peeked{c, bufio.NewReader(c)}
	b, err := p.r.Peek(1)
	if err != nil {
		c.Close()
		return
	}
	c.SetReadDeadline(time.Time{})
	if b[0] != 0x16 {
		select {
		case s.web <- p:
		case <-s.done:
			c.Close()
		}
		return
	}
	t := tls.Server(p, s.config)
	t.SetDeadline(time.Now().Add(handshakeTime))
	var h Hello
	if t.Handshake() != nil || t.ConnectionState().NegotiatedProtocol != alpn || readMessage(t, &h) != nil {
		c.Close()
		return
	}
	w, accepted := Welcome{Error: "version"}, (func(*Client))(nil)
	if h.Protocol == Protocol {
		w, accepted = s.admit(t, h)
	}
	if writeMessage(t, w) != nil || accepted == nil {
		t.Close()
		return
	}
	t.SetDeadline(time.Time{})
	client, err := NewClient(t)
	if err != nil {
		t.Close()
		return
	}
	accepted(client)
}

func (s *Listener) Accept() (net.Conn, error) {
	select {
	case c := <-s.web:
		return c, nil
	case <-s.done:
		return nil, net.ErrClosed
	}
}

func (s *Listener) Close() error {
	s.once.Do(func() { close(s.done) })
	return s.Listener.Close()
}
