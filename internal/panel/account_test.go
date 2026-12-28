package panel

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"falcon-panel/internal/store"
)

func (e *env) withKey(key, method, path, body string) (int, string) {
	e.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// appCode is what an authenticator app shows during a time step. It is worked
// out here, not by the code under test.
func appCode(t *testing.T, secret string, step int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	h := hmac.New(sha1.New, key)
	h.Write(binary.BigEndian.AppendUint64(nil, uint64(step)))
	sum := h.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

func TestTwoStepLogin(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	secret := e.want(200, "", "POST", "/api/account/totp", "")["secret"].(string)
	// Both codes come from one reading of the clock, so the test does not mind
	// when a new 30 seconds begins on the way.
	at := time.Now().Unix() / 30
	first, next := appCode(t, secret, at), appCode(t, secret, at+1)
	on := func(password, code string) string {
		return fmt.Sprintf(`{"password":%q,"secret":%q,"code":%q}`, password, secret, code)
	}
	e.want(403, "wrong_password", "PUT", "/api/account/totp", on("salah123", first))
	e.want(400, "wrong_otp", "PUT", "/api/account/totp", on("rahasia123", "12"))
	codes := e.want(200, "", "PUT", "/api/account/totp", on("rahasia123", first))["recovery"].([]any)

	login := func(otp string) (int, any) {
		c, out := e.do(e.browser(), "POST", "/api/login", fmt.Sprintf(`{"username":"budi","password":"rahasia123","otp":%q}`, otp))
		return c, out["error"]
	}
	for _, x := range []struct {
		otp, code string
		status    int
	}{
		{"", "otp_required", 401},
		{first, "wrong_otp", 401}, // it was used to turn this on
		{next, "", 200},
		{codes[0].(string), "", 200},
		{codes[0].(string), "wrong_otp", 401},
	} {
		if got, code := login(x.otp); got != x.status || x.code != "" && code != x.code {
			t.Fatalf("%q: %d %v", x.otp, got, code)
		}
	}
	for range 4 {
		login("000000")
	}
	if got, code := login(codes[1].(string)); got != 429 {
		t.Fatalf("codes can be guessed: %d %v", got, code)
	}
	if u, _, _, err := e.p.sftpLogin(context.Background(), addr("1.2.3.4:5"), "budi."+e.newServer(), "rahasia123"); err == nil {
		t.Fatalf("SFTP let %s in without a code", u.Username)
	}
	if v := e.want(200, "", "GET", "/api/account", ""); v["two_step"] != true || v["recovery_left"] != 7.0 {
		t.Fatal(v)
	}
	e.want(204, "", "POST", "/api/account/totp/off", `{"password":"rahasia123"}`)
	if got, _ := login(""); got != 200 {
		t.Fatal(got)
	}
}

type addr string

func (addr) Network() string  { return "tcp" }
func (a addr) String() string { return string(a) }

func TestDevices(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	other := e.browser()
	for range 2 {
		e.do(other, "POST", "/api/login", `{"username":"budi","password":"rahasia123"}`)
	}
	list := func() (ids []string) {
		for _, s := range e.want(200, "", "GET", "/api/account", "")["sessions"].([]any) {
			if s := s.(map[string]any); s["current"] == false {
				ids = append(ids, s["id"].(string))
			}
		}
		return
	}
	ids := list()
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	// Someone else cannot sign them out.
	guest, _ := e.guest()
	if got, _ := e.do(guest, "DELETE", "/api/account/sessions/"+ids[0], ""); got != 404 {
		t.Fatal(got)
	}
	e.want(204, "", "DELETE", "/api/account/sessions/"+ids[0], "")
	e.want(204, "", "DELETE", "/api/account/sessions", "")
	if got, _ := e.do(other, "GET", "/api/account", ""); got != 401 || len(list()) != 0 {
		t.Fatalf("still signed in: %d", got)
	}
}

func TestAPIKeys(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	key := func(more string) string {
		return e.want(201, "", "POST", "/api/account/keys", `{"password":"rahasia123","name":"bot"`+more+`}`)["key"].(string)
	}
	full, read := key(""), key(`,"read_only":true,"days":30`)
	for _, x := range []struct {
		key, method, path, body, want string
		status                        int
	}{
		{full, "GET", "/api/servers", "", id, 200},
		{full, "POST", "/api/servers/" + id + "/power", `{"action":"start"}`, "", 204},
		{read, "GET", "/api/servers", "", id, 200},
		{read, "POST", "/api/servers/" + id + "/power", `{"action":"start"}`, "read_only_key", 403},
		{"falcon_salah", "GET", "/api/servers", "", "wrong_key", 401},
		{"salah", "GET", "/api/servers", "", "wrong_key", 401},
	} {
		if got, body := e.withKey(x.key, x.method, x.path, x.body); got != x.status || !strings.Contains(body, x.want) {
			t.Errorf("%s %s: %d %s", x.method, x.path, got, body)
		}
	}
	// A key must not be able to make another way in.
	for _, r := range e.p.routes() {
		if r.access != self && r.access != owner {
			if strings.Contains(r.pattern, "/users") && !strings.HasPrefix(r.pattern, "GET") || strings.Contains(r.pattern, "/account") {
				t.Errorf("%s can be used with a key", r.pattern)
			}
			continue
		}
		m, path := paths(r, id, "1")
		if got, body := e.withKey(full, m, path, "{}"); got != 403 || !strings.Contains(body, "not_with_key") {
			t.Errorf("%s: %d %s", r.pattern, got, body)
		}
	}
	a, _ := e.p.Store.Activities(context.Background(), id, 0, 10)
	if !slices.ContainsFunc(a, func(a store.Activity) bool { return a.Username == "budi (bot)" && a.Action == "power" }) {
		t.Errorf("%+v", a)
	}

	if _, _, perms, err := e.p.sftpLogin(context.Background(), addr("1.2.3.4:5"), "budi."+id, read); err != nil || slices.Contains(perms, writeFiles) {
		t.Errorf("%v %v", perms, err)
	}
	keys, _ := e.p.Store.APIKeys(context.Background(), 1)
	e.want(204, "", "DELETE", fmt.Sprintf("/api/account/keys/%d", keys[0].ID), "")
	if got, _ := e.withKey(full, "GET", "/api/servers", ""); got != 401 {
		t.Error("a deleted key still works")
	}
}

func TestPasskeyLogin(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	e.want(400, "passkey_needs_name", "POST", "/api/account/passkeys", `{"password":"rahasia123"}`)
	// The same server under a name.
	ip := e.srv.URL
	e.srv.URL = strings.Replace(ip, "127.0.0.1", "localhost", 1)
	e.want(200, "", "POST", "/api/login", `{"username":"budi","password":"rahasia123"}`)

	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	b64 := base64.RawURLEncoding.EncodeToString
	host := sha256.Sum256([]byte("localhost"))
	client := func(kind string, c any) []byte {
		return fmt.Appendf(nil, `{"type":"webauthn.%s","challenge":%q,"origin":%q}`, kind, c, e.srv.URL)
	}
	q := e.want(200, "", "POST", "/api/account/passkeys", `{"password":"rahasia123"}`)
	data := append(append(append([]byte{}, host[:]...), 0x45, 0, 0, 0, 0), make([]byte, 16)...)
	data = append(data, 0, 2, 'i', 'd')
	add := fmt.Sprintf(`{"name":"Ponsel","credential":%q,"client":%q,"data":%q,"key":%q}`, b64([]byte("id")), b64(client("create", q["challenge"])), b64(data), b64(der))
	e.want(204, "", "PUT", "/api/account/passkeys", add)
	e.want(400, "passkey_failed", "PUT", "/api/account/passkeys", add) // each question counts once

	c := e.browser()
	answer := func() string {
		_, q := e.do(c, "POST", "/api/login/passkey", "")
		cl, d := client("get", q["challenge"]), append(append([]byte{}, host[:]...), 0x05, 0, 0, 0, 0)
		h := sha256.Sum256(cl)
		sum := sha256.Sum256(append(append([]byte{}, d...), h[:]...))
		sig, _ := ecdsa.SignASN1(rand.Reader, priv, sum[:])
		return fmt.Sprintf(`{"credential":%q,"client":%q,"data":%q,"signature":%q}`, b64([]byte("id")), b64(cl), b64(d), b64(sig))
	}
	a := answer()
	if got, out := e.do(c, "PUT", "/api/login/passkey", a); got != 200 || out["username"] != "budi" {
		t.Fatalf("%d %v", got, out)
	}
	if got, _ := e.do(e.browser(), "PUT", "/api/login/passkey", a); got != 401 {
		t.Fatalf("an answer worked twice: %d", got)
	}
}

// A web server in front of the panel may ask for a password of its own. The
// browser then sends that one along with everything, and it is not ours.
func TestPasswordOfAnotherServerIsNoKey(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	get := func(c *http.Client, header string) int {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/servers", nil)
		req.Header.Set("Authorization", header)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for _, h := range []string{"Basic YnVkaTpyYWhhc2lh", "Bearer eyJhbGciOi.from.elsewhere"} {
		if got := get(e.c, h); got != 200 {
			t.Errorf("signed in, with %q: %d", h, got)
		}
		if got := get(e.browser(), h); got != 401 {
			t.Errorf("not signed in, with %q: %d", h, got)
		}
	}
	// A key counts for itself, also in a browser that is signed in.
	if got := get(e.c, "Bearer falcon_salah"); got != 401 {
		t.Errorf("a wrong key fell back to the session: %d", got)
	}
}
