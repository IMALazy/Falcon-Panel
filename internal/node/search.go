package node

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"falcon-panel/internal/httpx"
)

const (
	maxHits      = 200     // files
	maxHitLines  = 5       // lines of one file
	maxSearched  = 2 << 20 // what the editor opens; longer files are data or logs
	searchTime   = 10 * time.Second
	beforeSearch = 60 // bytes shown before a match in a long line
	longestHit   = 240
)

// Hit is a file or folder that matches a search, by its name or its text.
type Hit struct {
	Path  string    `json:"path"` // from the server's folder
	Dir   bool      `json:"dir"`
	Lines []HitLine `json:"lines,omitempty"`
}

type HitLine struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

type Found struct {
	Hits []Hit `json:"hits"`
	More bool  `json:"more"` // stopped before everything was looked at
}

// packed files hold no text worth reading, and there can be thousands.
var packed = map[string]bool{".mca": true, ".mcc": true, ".jar": true, ".zip": true, ".gz": true, ".dat": true, ".dat_old": true, ".nbt": true, ".png": true, ".ldb": true, ".db": true}

func searchFiles(w http.ResponseWriter, r *http.Request, i *instance) error {
	v := r.URL.Query()
	dir, err := rel(v.Get("path"))
	if err != nil {
		return err
	}
	q := strings.ToLower(strings.TrimSpace(v.Get("q")))
	if q == "" || len(q) > 200 {
		return httpx.Bad("bad_request")
	}
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	if s, err := root.Stat(dir); err != nil {
		return fileError(err)
	} else if !s.IsDir() {
		return httpx.Bad("bad_path")
	}
	ctx, cancel := context.WithTimeout(r.Context(), searchTime)
	defer cancel()
	return httpx.OK(w, search(ctx, root.FS(), dir, q, v.Get("in") == "text"))
}

// search looks through dir and everything below it for q, in lower case.
func search(ctx context.Context, files fs.FS, dir, q string, text bool) Found {
	out := Found{Hits: []Hit{}}
	fs.WalkDir(files, dir, func(name string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			out.More = true
			return fs.SkipAll
		}
		if err != nil || name == dir || isScratch(name) {
			return nil // one folder that cannot be read does not end the search
		}
		h := Hit{Path: name, Dir: d.IsDir()}
		if !text {
			if !strings.Contains(strings.ToLower(d.Name()), q) {
				return nil
			}
		} else {
			if !d.Type().IsRegular() || packed[strings.ToLower(path.Ext(name))] {
				return nil
			}
			if h.Lines = searchText(files, name, []byte(q)); h.Lines == nil {
				return nil
			}
		}
		if len(out.Hits) == maxHits {
			out.More = true
			return fs.SkipAll
		}
		out.Hits = append(out.Hits, h)
		return nil
	})
	return out
}

func searchText(files fs.FS, name string, q []byte) (out []HitLine) {
	f, err := files.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	if s, err := f.Stat(); err != nil || s.Size() > maxSearched {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(f, maxSearched))
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		return nil
	}
	n := 0
	for line := range bytes.Lines(b) {
		n++
		at := bytes.Index(bytes.ToLower(line), q)
		if at < 0 {
			continue
		}
		out = append(out, HitLine{n, around(line, at)})
		if len(out) == maxHitLines {
			break
		}
	}
	return out
}

// around cuts a long line down to what is near the match.
func around(line []byte, at int) string {
	from := 0
	if len(line) > longestHit {
		// Lower case can be longer than the line itself.
		from = min(max(0, at-beforeSearch), len(line)-longestHit)
		for from > 0 && !utf8.RuneStart(line[from]) {
			from--
		}
		line = line[from:min(len(line), from+longestHit)]
	}
	s := strings.TrimSpace(strings.ToValidUTF8(string(line), ""))
	if from > 0 {
		s = "…" + s
	}
	return s
}
