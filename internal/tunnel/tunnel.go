// Package tunnel carries HTTP from the panel to a node over one connection
// that the node opened. The node on the panel's own machine uses the same
// path over an in-memory pipe, so there is only one way to talk to a node.
package tunnel

import (
	"context"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/hashicorp/yamux"
)

func config() *yamux.Config {
	c := yamux.DefaultConfig()
	c.LogOutput = io.Discard
	c.KeepAliveInterval = 15 * time.Second
	c.ConnectionWriteTimeout = 20 * time.Second
	// Uploads to a far machine would otherwise wait for every 256 KB.
	c.MaxStreamWindowSize = 4 << 20
	return c
}

// Serve answers the panel's requests on conn. It returns when conn closes.
func Serve(conn net.Conn, h http.Handler) error {
	sess, err := yamux.Server(conn, config())
	if err != nil {
		return err
	}
	defer sess.Close()
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second}
	defer srv.Close()
	return srv.Serve(sess)
}

type Client struct {
	sess *yamux.Session
	tr   *http.Transport
}

func NewClient(conn net.Conn) (*Client, error) {
	sess, err := yamux.Client(conn, config())
	if err != nil {
		return nil, err
	}
	return &Client{sess, &http.Transport{
		DialContext:        func(context.Context, string, string) (net.Conn, error) { return sess.Open() },
		MaxIdleConns:       4,
		IdleConnTimeout:    30 * time.Second,
		DisableCompression: true,
	}}, nil
}

// Local connects a node handler running in this process.
func Local(h http.Handler) (*Client, error) {
	panel, node := net.Pipe()
	go Serve(node, h)
	return NewClient(panel)
}

func (c *Client) Transport() http.RoundTripper { return c.tr }
func (c *Client) Done() <-chan struct{}        { return c.sess.CloseChan() }
func (c *Client) Close() error {
	c.tr.CloseIdleConnections()
	return c.sess.Close()
}
