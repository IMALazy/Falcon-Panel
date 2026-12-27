package tunnel

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"testing"
	"time"
)

// An upload must survive the trip browser -> panel -> node.
func TestBigUploadThroughReverseProxy(t *testing.T) {
	c := local(t, func(w http.ResponseWriter, r *http.Request) {
		h := sha256.New()
		n, err := io.Copy(h, r.Body)
		fmt.Fprintf(w, "%d %x %v", n, h.Sum(nil), err)
	})
	var fail error
	front := httptest.NewServer(&httputil.ReverseProxy{Transport: c.Transport(), Rewrite: func(p *httputil.ProxyRequest) {
		p.Out.URL.Scheme, p.Out.URL.Host = "http", "node"
	}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) { fail = err; w.WriteHeader(503) }})
	defer front.Close()
	data := bytes.Repeat([]byte("falcon!"), 9<<20)
	req, _ := http.NewRequest("PUT", front.URL, bytes.NewReader(data))
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, _ := io.ReadAll(res.Body)
	if want := fmt.Sprintf("%d %x <nil>", len(data), sha256.Sum256(data)); string(got) != want {
		t.Fatalf("got %d %s (%v)", res.StatusCode, got, fail)
	}
}
