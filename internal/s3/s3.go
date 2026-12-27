// Package s3 keeps files in Amazon S3, or in one of the many services that
// speak its language.
package s3

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Bucket says where files go and with which key.
type Bucket struct {
	Endpoint string `json:"endpoint"` // https://s3.eu-central-1.amazonaws.com
	Region   string `json:"region"`
	Name     string `json:"bucket"`
	Folder   string `json:"folder,omitempty"` // in front of every name
	KeyID    string `json:"key_id"`
	Secret   string `json:"secret"`
}

// Error is what the service said. Its text never contains the secret.
type Error struct {
	Status  int
	Code    string `xml:"Code"`
	Message string `xml:"Message"`
}

func (e *Error) Error() string {
	return strings.TrimSpace(fmt.Sprintf("HTTP %d %s %s", e.Status, e.Code, e.Message))
}

// NotFound reports whether err says that there is no such file.
func NotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

var client = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 2 * time.Minute, // joining the parts of a big file takes a while
		IdleConnTimeout:       30 * time.Second,
	},
	// A signature is for one address only, so following would fail anyway.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

const stall = time.Minute // without a single byte

var emptyHash = hex.EncodeToString(sha256.New().Sum(nil))

// escape is the encoding the signature asks for: everything but these.
func escape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (b Bucket) key(name string) string {
	if f := strings.Trim(b.Folder, "/"); f != "" {
		return f + "/" + name
	}
	return name
}

type body struct {
	io.ReadSeeker
	size int64
}

func (b Bucket) request(ctx context.Context, method, key string, query url.Values, in *body) (*http.Request, error) {
	u, err := url.Parse(strings.TrimRight(b.Endpoint, "/"))
	if err != nil || u.Host == "" {
		return nil, errors.New("the address of the storage is not right")
	}
	path := u.Path
	for part := range strings.SplitSeq(b.Name+"/"+key, "/") {
		path += "/" + escape(part)
	}
	path = strings.TrimSuffix(path, "/")
	var pairs []string
	for k, v := range query {
		pairs = append(pairs, escape(k)+"="+escape(v[0]))
	}
	slices.Sort(pairs)
	sum, size := emptyHash, int64(0)
	var from io.Reader
	if in != nil {
		h := sha256.New()
		if _, err := io.Copy(h, in); err != nil {
			return nil, err
		}
		if _, err := in.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		sum, size, from = hex.EncodeToString(h.Sum(nil)), in.size, io.NopCloser(in)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.Scheme+"://"+u.Host+path+"?"+strings.Join(pairs, "&"), from)
	if err != nil {
		return nil, err
	}
	if size == 0 {
		req.Body = nil
	}
	req.ContentLength = size
	b.sign(req, path, strings.Join(pairs, "&"), sum, time.Now().UTC())
	return req, nil
}

func mac(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	io.WriteString(h, s)
	return h.Sum(nil)
}

// sign adds a signature, version 4.
func (b Bucket) sign(req *http.Request, path, query, sum string, now time.Time) {
	at, day := now.Format("20060102T150405Z"), now.Format("20060102")
	req.Header.Set("X-Amz-Date", at)
	req.Header.Set("X-Amz-Content-Sha256", sum)
	const names = "host;x-amz-content-sha256;x-amz-date"
	what := strings.Join([]string{req.Method, path, query,
		"host:" + req.URL.Host, "x-amz-content-sha256:" + sum, "x-amz-date:" + at, "", names, sum}, "\n")
	hash := sha256.Sum256([]byte(what))
	scope := day + "/" + b.Region + "/s3/aws4_request"
	key := mac(mac(mac(mac([]byte("AWS4"+b.Secret), day), b.Region), "s3"), "aws4_request")
	signature := hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+at+"\n"+scope+"\n"+hex.EncodeToString(hash[:])))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+b.KeyID+"/"+scope+", SignedHeaders="+names+", Signature="+signature)
}

// do sends a request. The caller closes the body of a good answer.
func (b Bucket) do(ctx context.Context, method, key string, query url.Values, in *body) (*http.Response, error) {
	req, err := b.request(ctx, method, key, query, in)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the address says nothing new
		}
		return nil, err
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		e := &Error{}
		xml.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(e)
		e.Status = res.StatusCode
		return nil, e
	}
	return res, nil
}

func (b Bucket) simple(ctx context.Context, method, key string, query url.Values, in []byte, out any) (http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var from *body
	if in != nil {
		from = &body{bytes.NewReader(in), int64(len(in))}
	}
	res, err := b.do(ctx, method, key, query, from)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	text, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if out != nil {
		if err := xml.Unmarshal(text, out); err != nil {
			return nil, fmt.Errorf("the storage sent an unreadable answer: %w", err)
		}
	}
	return res.Header, nil
}

// PutBytes stores a small file.
func (b Bucket) PutBytes(ctx context.Context, name string, content []byte) error {
	_, err := b.simple(ctx, "PUT", b.key(name), nil, content, nil)
	return err
}

// Delete removes a file. One that is not there is no error.
func (b Bucket) Delete(ctx context.Context, name string) error {
	_, err := b.simple(ctx, "DELETE", b.key(name), nil, nil, nil)
	if NotFound(err) {
		return nil
	}
	return err
}

// Get opens a file and tells its size.
func (b Bucket) Get(ctx context.Context, name string) (io.ReadCloser, int64, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	res, err := b.do(ctx, "GET", b.key(name), nil, nil)
	if err != nil {
		cancel(nil)
		return nil, 0, err
	}
	t := time.AfterFunc(stall, func() { cancel(errStalled) })
	return &watched{res.Body, t, func() { t.Stop(); cancel(nil); res.Body.Close() }}, res.ContentLength, nil
}

var errStalled = errors.New("the storage stopped answering")

// watched gives up on a transfer that stands still.
type watched struct {
	io.Reader
	timer *time.Timer
	end   func()
}

func (w *watched) Read(b []byte) (int, error) {
	n, err := w.Reader.Read(b)
	if n > 0 {
		w.timer.Reset(stall)
	}
	return n, err
}

func (w *watched) Close() error { w.end(); return nil }

type File struct {
	Name string // without the folder of the bucket
	Size int64
}

// List finds every file whose name starts with prefix.
func (b Bucket) List(ctx context.Context, prefix string) ([]File, error) {
	var out []File
	q := url.Values{"list-type": {"2"}, "prefix": {b.key(prefix)}}
	for {
		var page struct {
			Contents []struct {
				Key  string
				Size int64
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		if _, err := b.simple(ctx, "GET", "", q, nil, &page); err != nil {
			return nil, err
		}
		for _, f := range page.Contents {
			out = append(out, File{strings.TrimPrefix(f.Key, b.key("")), f.Size})
		}
		if !page.IsTruncated || page.NextContinuationToken == "" || len(out) > 100_000 {
			return out, nil
		}
		q.Set("continuation-token", page.NextContinuationToken)
	}
}

// Check proves that files can be written, read and removed again.
func (b Bucket) Check(ctx context.Context) error {
	const name = "falcon-check.txt"
	if err := b.PutBytes(ctx, name, []byte("Falcon")); err != nil {
		return err
	}
	f, _, err := b.Get(ctx, name)
	if err != nil {
		return err
	}
	text, err := io.ReadAll(io.LimitReader(f, 100))
	f.Close()
	if err != nil {
		return err
	}
	if string(text) != "Falcon" {
		return errors.New("the storage gave back something else than it got")
	}
	if _, err := b.List(ctx, name); err != nil {
		return err
	}
	return b.Delete(ctx, name)
}

// The service wants parts of at least 5 MiB, and at most 10,000 of them.
var partSize int64 = 16 << 20

const tries = 4

// Put stores a file of any size. progress is told of every byte that left,
// also of ones that had to be sent again.
func (b Bucket) Put(ctx context.Context, name string, f *os.File, progress func(int64)) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size, key := info.Size(), b.key(name)
	if size <= partSize {
		_, err := b.send(ctx, key, nil, f, 0, size, progress)
		return err
	}
	var begun struct{ UploadId string }
	if _, err := b.simple(ctx, "POST", key, url.Values{"uploads": {""}}, nil, &begun); err != nil {
		return err
	}
	type part struct {
		PartNumber int
		ETag       string
	}
	done := struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Part    []part
	}{}
	err = func() error {
		each := max(partSize, size/9000+1)
		for at := int64(0); at < size; at += each {
			n := len(done.Part) + 1
			h, err := b.send(ctx, key, url.Values{"partNumber": {strconv.Itoa(n)}, "uploadId": {begun.UploadId}}, f, at, min(each, size-at), progress)
			if err != nil {
				return err
			}
			done.Part = append(done.Part, part{n, h.Get("ETag")})
		}
		text, err := xml.Marshal(done)
		if err != nil {
			return err
		}
		// A failure here can come with a status that says all is well.
		var end struct {
			XMLName xml.Name
			Error
		}
		if _, err := b.simple(ctx, "POST", key, url.Values{"uploadId": {begun.UploadId}}, text, &end); err != nil {
			return err
		}
		if end.XMLName.Local == "Error" {
			return &end.Error
		}
		return nil
	}()
	if err != nil {
		// Parts that nobody asks for again would cost money for ever.
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		b.simple(clean, "DELETE", key, url.Values{"uploadId": {begun.UploadId}}, nil, nil)
	}
	return err
}

type counted struct {
	io.ReadSeeker
	hashed bool // the first pass only computes the checksum
	tell   func(int64)
	timer  *time.Timer
}

func (c *counted) Seek(at int64, from int) (int64, error) {
	c.hashed = true
	return c.ReadSeeker.Seek(at, from)
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.ReadSeeker.Read(b)
	if n > 0 {
		c.timer.Reset(stall)
		if c.hashed && c.tell != nil {
			c.tell(int64(n))
		}
	}
	return n, err
}

// send stores one piece of a file, and tries again when that may help.
func (b Bucket) send(ctx context.Context, key string, query url.Values, f *os.File, at, size int64, progress func(int64)) (h http.Header, err error) {
	for n := range tries {
		if n > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryDelay << (2 * n)):
			}
		}
		h, err = func() (http.Header, error) {
			ctx, cancel := context.WithCancelCause(ctx)
			defer cancel(nil)
			// The answer may take longer than the pause between two bytes.
			t := time.AfterFunc(3*stall, func() { cancel(errStalled) })
			defer t.Stop()
			res, err := b.do(ctx, "PUT", key, query, &body{&counted{io.NewSectionReader(f, at, size), false, progress, t}, size})
			if err != nil {
				if c := context.Cause(ctx); c != nil {
					err = c
				}
				return nil, err
			}
			defer res.Body.Close()
			io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
			return res.Header, nil
		}()
		var e *Error
		if err == nil || ctx.Err() != nil || errors.As(err, &e) && e.Status < 500 && e.Status != 429 && e.Status != 408 {
			return h, err
		}
	}
	return h, err
}

var retryDelay = 500 * time.Millisecond
