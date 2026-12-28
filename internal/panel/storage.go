package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/s3"
	"falcon-panel/internal/store"
)

// Backups can also go to a storage outside all machines. The panel keeps the
// key to it, and lends it to a machine with each request about backups.

const storageKey = "storage"

// storage returns nil when none has been set up.
func (p *Panel) storage(ctx context.Context) *node.Storage {
	s, err := p.Store.Setting(ctx, storageKey)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("cannot read the backup storage", "err", err)
	}
	if s == "" {
		return nil
	}
	v := new(node.Storage)
	if err := json.Unmarshal([]byte(s), v); err != nil {
		slog.Error("cannot read the backup storage", "err", err)
		return nil
	}
	return v
}

// lender adds the storage to the requests that may need it. It also makes sure
// that nobody else can send one along.
type lender struct {
	http.RoundTripper
	p *Panel
}

func (l lender) RoundTrip(r *http.Request) (*http.Response, error) {
	needs := strings.Contains(r.URL.Path, "/backups")
	if needs || r.Header.Get(node.StorageHeader) != "" {
		r = r.Clone(r.Context())
		r.Header.Del(node.StorageHeader)
		if needs {
			if s := l.p.storage(r.Context()); s != nil {
				r.Header.Set(node.StorageHeader, s.Header())
			}
		}
	}
	return l.RoundTripper.RoundTrip(r)
}

type storageView struct {
	Set      bool   `json:"set"`
	Endpoint string `json:"endpoint"`
	Region   string `json:"region"`
	Bucket   string `json:"bucket"`
	Folder   string `json:"folder"`
	KeyID    string `json:"key_id"`
	Only     bool   `json:"only"`
}

func (p *Panel) storageStatus(w http.ResponseWriter, r *http.Request, _ *request) error {
	s := p.storage(r.Context())
	if s == nil {
		return httpx.OK(w, storageView{})
	}
	return httpx.OK(w, storageView{true, s.Endpoint, s.Region, s.Name, s.Folder, s.KeyID, s.Only})
}

var goodBucket = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,62}$`)

func (p *Panel) setStorage(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		Endpoint string `json:"endpoint"`
		Region   string `json:"region"`
		Bucket   string `json:"bucket"`
		Folder   string `json:"folder"`
		KeyID    string `json:"key_id"`
		Secret   string `json:"secret"` // empty keeps the one there is
		Only     bool   `json:"only"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	for _, s := range []*string{&in.Endpoint, &in.Region, &in.Bucket, &in.Folder, &in.KeyID, &in.Secret} {
		*s = strings.TrimSpace(*s)
		if len(*s) > 500 || strings.ContainsFunc(*s, func(c rune) bool { return c < ' ' }) {
			return httpx.Bad("bad_request")
		}
	}
	if !strings.Contains(in.Endpoint, "://") {
		in.Endpoint = "https://" + in.Endpoint
	}
	u, err := url.Parse(in.Endpoint)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || strings.Trim(u.Path, "/") != "" {
		return httpx.Bad("bad_endpoint")
	}
	if !goodBucket.MatchString(in.Bucket) {
		return httpx.Bad("bad_bucket")
	}
	if in.Region == "" {
		in.Region = "auto"
	}
	s := node.Storage{Bucket: s3.Bucket{Endpoint: u.Scheme + "://" + u.Host, Region: in.Region, Name: in.Bucket, Folder: strings.Trim(in.Folder, "/"), KeyID: in.KeyID, Secret: in.Secret}, Only: in.Only}
	// A secret must not go to an address that it was not entered for.
	if old := p.storage(r.Context()); s.Secret == "" && old != nil && old.Endpoint == s.Endpoint && old.KeyID == s.KeyID {
		s.Secret = old.Secret
	}
	if s.KeyID == "" || s.Secret == "" {
		return httpx.Bad("storage_key_needed")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.Check(ctx); err != nil {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "storage_failed", Detail: err.Error()}
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := p.Store.SetSetting(r.Context(), storageKey, string(b)); err != nil {
		return err
	}
	q.note = in.Bucket + ", " + u.Host
	return httpx.NoContent(w)
}

// dropStorage forgets the storage. What is in it stays there.
func (p *Panel) dropStorage(w http.ResponseWriter, r *http.Request, _ *request) error {
	if err := p.Store.SetSetting(r.Context(), storageKey, ""); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// storedBackup is a backup in the storage whose server is gone.
type storedBackup struct {
	Server string `json:"server"` // its id
	node.Backup
	Name string `json:"name"`
}

const mostStored = 1000

func (p *Panel) needStorage(ctx context.Context) (*node.Storage, error) {
	if s := p.storage(ctx); s != nil {
		return s, nil
	}
	return nil, httpx.Err(http.StatusConflict, "no_storage")
}

func storageFailed(err error) error {
	if s3.NotFound(err) {
		return httpx.Err(http.StatusNotFound, "backup_not_found")
	}
	return &httpx.Error{Status: http.StatusBadGateway, Code: "storage_failed", Detail: err.Error()}
}

// storedBackups lists what is left of servers that no longer exist. The others
// show theirs on their own page.
func (p *Panel) storedBackups(w http.ResponseWriter, r *http.Request, _ *request) error {
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	s, err := p.needStorage(ctx)
	if err != nil {
		return err
	}
	files, err := s.List(ctx, "")
	if err != nil {
		return storageFailed(err)
	}
	servers, err := p.Store.Servers(ctx)
	if err != nil {
		return err
	}
	out := []storedBackup{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	found := 0
	for _, f := range files {
		server, name, _ := strings.Cut(f.Name, "/")
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || !validStored(server, id) || slices.ContainsFunc(servers, func(v store.Server) bool { return v.ID == server }) {
			continue
		}
		if found++; found > mostStored {
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			b, err := describeStored(ctx, s, server, id)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			out = append(out, storedBackup{server, b, b.Server})
		})
	}
	wg.Wait()
	slices.SortFunc(out, func(a, b storedBackup) int { return int(b.At - a.At) })
	return httpx.OK(w, out)
}

var (
	serverID = regexp.MustCompile(`^[a-z0-9]{8}$`)
	backupID = regexp.MustCompile(`^\d{8}-\d{6}-[a-z0-9]{4}$`)
)

func validStored(server, id string) bool {
	return serverID.MatchString(server) && backupID.MatchString(id)
}

func describeStored(ctx context.Context, s *node.Storage, server, id string) (b node.Backup, err error) {
	f, _, err := s.Get(ctx, server+"/"+id+".json")
	if err != nil {
		return b, storageFailed(err)
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&b); err != nil {
		return b, storageFailed(err)
	}
	b.ID, b.Here, b.Stored = id, false, true
	return b, nil
}

func (p *Panel) deleteStored(w http.ResponseWriter, r *http.Request, q *request) error {
	server, id := r.PathValue("server"), r.PathValue("backup")
	if !validStored(server, id) {
		return httpx.Err(http.StatusNotFound, "backup_not_found")
	}
	if _, err := p.Store.Server(r.Context(), server); !errors.Is(err, store.ErrNotFound) {
		if err != nil {
			return err
		}
		return httpx.Err(http.StatusConflict, "server_exists") // it has a page of its own
	}
	s, err := p.needStorage(r.Context())
	if err != nil {
		return err
	}
	q.note = id
	if err := errors.Join(s.Delete(r.Context(), server+"/"+id+".zip"), s.Delete(r.Context(), server+"/"+id+".json")); err != nil {
		return storageFailed(err)
	}
	return httpx.NoContent(w)
}
