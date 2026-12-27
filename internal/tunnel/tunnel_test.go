package tunnel

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func local(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	c, err := Local(h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestParallelRequests(t *testing.T) {
	c := local(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Write(b)
	})
	hc := &http.Client{Transport: c.Transport(), Timeout: 10 * time.Second}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			want := strings.Repeat(fmt.Sprint(i, ","), 50_000)
			res, err := hc.Post("http://node/", "text/plain", strings.NewReader(want))
			if err != nil {
				t.Error(err)
				return
			}
			defer res.Body.Close()
			if got, err := io.ReadAll(res.Body); err != nil || string(got) != want {
				t.Errorf("request %d: %d bytes, want %d (%v)", i, len(got), len(want), err)
			}
		})
	}
	wg.Wait()
}

func TestWebSocketThroughReverseProxy(t *testing.T) {
	c := local(t, func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ws.Write(r.Context(), websocket.MessageText, []byte("hello"))
		ws.CloseRead(r.Context())
	})
	proxy := &httputil.ReverseProxy{Transport: c.Transport(), Rewrite: func(p *httputil.ProxyRequest) {
		p.Out.URL.Scheme, p.Out.URL.Host = "http", "node"
	}}
	front := httptest.NewServer(proxy)
	defer front.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, front.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if _, msg, err := ws.Read(ctx); err != nil || string(msg) != "hello" {
		t.Fatalf("got %q, %v", msg, err)
	}
}

func TestClosedTunnelFailsFast(t *testing.T) {
	c := local(t, func(http.ResponseWriter, *http.Request) {})
	c.Close()
	start := time.Now()
	if _, err := (&http.Client{Transport: c.Transport()}).Get("http://node/"); err == nil {
		t.Fatal("request over a closed tunnel succeeded")
	}
	if time.Since(start) > time.Second {
		t.Fatal("took too long to fail")
	}
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("Done not signalled")
	}
}
