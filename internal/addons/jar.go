package addons

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// Label is what a mod or plugin says about itself inside its file. It is the
// only thing known about one that neither site has.
type Label struct {
	Title   string
	Version string
	Icon    string // where in the file its picture is
}

const (
	maxLabel = 1 << 20
	maxIcon  = 1 << 20
)

var errTooBig = errors.New("the entry is too large")

// entry reads one file of an archive. Its size is checked while reading, since
// an archive can lie about it.
func entry(z *zip.Reader, name string, most int64) ([]byte, error) {
	for _, f := range z.File {
		if f.Name != name {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, most+1))
		if err == nil && int64(len(b)) > most {
			err = errTooBig
		}
		return b, err
	}
	return nil, ErrNotFound
}

// value finds `key = "value"` or `key: value` at the start of a line. That is
// all these files need, and it accepts the many that are not quite valid.
func value(b []byte, key, sep string) string {
	m := regexp.MustCompile(`(?m)^[ \t]*` + key + `[ \t]*` + sep + `[ \t]*(?:"([^"\r\n]*)"|'([^'\r\n]*)'|([^\s#"'][^\r\n#]*))`).FindSubmatch(b)
	if m == nil {
		return ""
	}
	return string(bytes.Join(m[1:], nil))
}

// tidy makes a text from inside a file fit to show, or drops it.
func tidy(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
	if strings.Contains(s, "${") || len(s) > 200 { // never filled in, or no name at all
		return ""
	}
	return s
}

// ReadLabel looks for the descriptions the mod loaders and Paper use. A file
// without any gives an empty label.
func ReadLabel(r io.ReaderAt, size int64) Label {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return Label{}
	}
	var l Label
	manifest := func() string {
		b, _ := entry(z, "META-INF/MANIFEST.MF", maxLabel)
		return value(b, "Implementation-Version", ":")
	}
	for _, name := range []string{"fabric.mod.json", "quilt.mod.json", "META-INF/neoforge.mods.toml", "META-INF/mods.toml", "paper-plugin.yml", "plugin.yml"} {
		b, err := entry(z, name, maxLabel)
		if err != nil {
			continue
		}
		switch path.Ext(name) {
		case ".json":
			type about struct {
				Name string
				Icon any // a path, or one for each size
			}
			var v struct {
				about
				Version string
				Quilt   struct {
					Version  string
					Metadata about
				} `json:"quilt_loader"`
			}
			if json.Unmarshal(b, &v) != nil {
				continue
			}
			if name == "quilt.mod.json" {
				v.about, v.Version = v.Quilt.Metadata, v.Quilt.Version
			}
			l = Label{Title: v.Name, Version: v.Version}
			switch i := v.Icon.(type) {
			case string:
				l.Icon = i
			case map[string]any:
				for _, x := range i {
					if s, ok := x.(string); ok && (l.Icon == "" || s < l.Icon) {
						l.Icon = s
					}
				}
			}
		case ".toml":
			// The first [[mods]] is the mod itself.
			if _, after, ok := bytes.Cut(b, []byte("[[mods]]")); ok {
				l = Label{Title: value(after, "displayName", "="), Version: value(after, "version", "="), Icon: value(after, "logoFile", "=")}
			}
			if l.Icon == "" {
				l.Icon = value(b, "logoFile", "=")
			}
			if strings.Contains(l.Version, "${") {
				l.Version = manifest()
			}
		case ".yml":
			l = Label{Title: value(b, "name", ":"), Version: value(b, "version", ":")}
		}
		if l.Title = tidy(l.Title); l.Title != "" {
			break
		}
	}
	l.Version = tidy(l.Version)
	l.Icon = strings.TrimPrefix(strings.TrimPrefix(tidy(l.Icon), "./"), "/")
	if l.Title == "" {
		return Label{}
	}
	return l
}

// ReadIcon returns the picture a label names, and its type.
func ReadIcon(r io.ReaderAt, size int64, name string) ([]byte, string, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, "", ErrNotFound
	}
	b, err := entry(z, name, maxIcon)
	if err != nil {
		return nil, "", ErrNotFound
	}
	// Told by its bytes: a file may contain anything under the name of a picture.
	switch kind := http.DetectContentType(b); kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return b, kind, nil
	}
	return nil, "", ErrNotFound
}
