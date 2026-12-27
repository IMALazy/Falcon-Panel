package s3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The example "GET Bucket (List Objects)" of Amazon's documentation.
func TestSignature(t *testing.T) {
	b := Bucket{Region: "us-east-1", KeyID: "AKIAIOSFODNN7EXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	req, _ := http.NewRequest("GET", "https://examplebucket.s3.amazonaws.com/?max-keys=2&prefix=J", nil)
	b.sign(req, "/", "max-keys=2&prefix=J", emptyHash, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	if a := req.Header.Get("Authorization"); !strings.HasSuffix(a, "Signature=34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7") {
		t.Fatal(a)
	}
}

// fake is a small S3 that keeps files in memory.
type fake struct {
	files  map[string][]byte
	parts  map[string][]byte
	broken int // so many answers are errors
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	in, _ := io.ReadAll(r.Body)
	sum := sha256.Sum256(in)
	if r.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(sum[:]) || !strings.Contains(r.Header.Get("Authorization"), "Credential=kunci/") {
		w.WriteHeader(403)
		io.WriteString(w, "<Error><Code>AccessDenied</Code><Message>No.</Message></Error>")
		return
	}
	key, ok := strings.CutPrefix(r.URL.Path, "/dunia/")
	q := r.URL.Query()
	switch {
	case !ok && r.Method == "GET":
		type c struct {
			Key  string
			Size int
		}
		var l struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Contents []c
		}
		for k, v := range f.files {
			if strings.HasPrefix(k, q.Get("prefix")) {
				l.Contents = append(l.Contents, c{k, len(v)})
			}
		}
		xml.NewEncoder(w).Encode(l)
	case q.Has("uploads"):
		f.parts = map[string][]byte{}
		io.WriteString(w, "<R><UploadId>satu/2</UploadId></R>")
	case q.Has("partNumber"):
		if f.broken > 0 {
			f.broken--
			w.WriteHeader(503)
			return
		}
		f.parts[q.Get("partNumber")] = in
		w.Header().Set("ETag", `"`+q.Get("partNumber")+`"`)
	case r.Method == "POST":
		all := []byte{}
		for n := 1; f.parts[fmt.Sprint(n)] != nil; n++ {
			if !bytes.Contains(in, fmt.Appendf(nil, "<PartNumber>%d</PartNumber>", n)) {
				w.WriteHeader(400)
				return
			}
			all = append(all, f.parts[fmt.Sprint(n)]...)
		}
		f.files[key], f.parts = all, nil
		io.WriteString(w, "<CompleteMultipartUploadResult/>")
	case r.Method == "DELETE" && q.Has("uploadId"):
		f.parts = nil
	case r.Method == "PUT":
		f.files[key] = in
	case r.Method == "DELETE":
		delete(f.files, key)
	default:
		b, ok := f.files[key]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		w.Write(b)
	}
}

func TestStorage(t *testing.T) {
	partSize, retryDelay = 1000, time.Millisecond
	f := &fake{files: map[string][]byte{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	ctx := context.Background()
	b := Bucket{Endpoint: srv.URL + "/", Region: "auto", Name: "dunia", Folder: "/cadangan harian/", KeyID: "kunci", Secret: "x"}
	if err := b.Check(ctx); err != nil || len(f.files) != 0 {
		t.Fatal(err, f.files)
	}
	bad := b
	bad.KeyID = "salah"
	if err := bad.Check(ctx); err == nil || !strings.Contains(err.Error(), "AccessDenied") {
		t.Fatal(err)
	}
	for _, size := range []int{0, 10, 1000, 4321} {
		want := bytes.Repeat([]byte("abcdefg"), size/7+1)[:size]
		p := filepath.Join(t.TempDir(), "x")
		os.WriteFile(p, want, 0o600)
		file, _ := os.Open(p)
		defer file.Close()
		f.broken = 2
		var sent int64
		if err := b.Put(ctx, "a/b+c.zip", file, func(n int64) { sent += n }); err != nil {
			t.Fatal(size, err)
		}
		r, n, err := b.Get(ctx, "a/b+c.zip")
		if err != nil || n != int64(size) || sent < n {
			t.Fatal(size, n, sent, err)
		}
		got, _ := io.ReadAll(r)
		r.Close()
		if !bytes.Equal(got, want) || f.files["cadangan harian/a/b+c.zip"] == nil {
			t.Fatalf("%d bytes came back as %d", size, len(got))
		}
	}
	if l, err := b.List(ctx, "a/"); err != nil || len(l) != 1 || l[0].Name != "a/b+c.zip" {
		t.Fatal(l, err)
	}
	f.broken = 100
	p := filepath.Join(t.TempDir(), "x")
	os.WriteFile(p, make([]byte, 5000), 0o600)
	file, _ := os.Open(p)
	defer file.Close()
	if err := b.Put(ctx, "besar", file, nil); err == nil || f.parts != nil {
		t.Fatal("parts of a failed upload were left behind", err)
	}
	if _, _, err := b.Get(ctx, "besar"); !NotFound(err) {
		t.Fatal(err)
	}
}
