package node

import (
	"bytes"
	"errors"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
)

// iconFile is what players see in their server list. The game wants exactly
// 64 by 64 pixels.
const iconFile = "server-icon.png"

// findIcon looks for the picture, which may also be put there by hand. The
// caller holds the lock, or is the only one who knows the server.
func (i *instance) findIcon() {
	i.icon = 0
	if s, err := os.Stat(filepath.Join(i.dir, iconFile)); err == nil && s.Mode().IsRegular() && i.kind != software.Bedrock {
		i.icon = s.ModTime().UnixMilli()
	}
}

func getIcon(w http.ResponseWriter, _ *http.Request, i *instance) error {
	root, err := i.open(false)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(iconFile)
	if err != nil {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return fileError(err)
	}
	if !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		return httpx.Err(http.StatusNotFound, "not_found")
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(b)
	return nil
}

func putIcon(w http.ResponseWriter, r *http.Request, i *instance) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<18))
	if err != nil {
		return httpx.Bad("upload_interrupted")
	}
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width != 64 || c.Height != 64 {
		return httpx.Bad("bad_icon")
	}
	if err := i.fits(int64(len(b))); err != nil {
		return err
	}
	return i.changeIcon(w, func(root *os.Root) error { return root.WriteFile(iconFile, b, 0o644) })
}

func deleteIcon(w http.ResponseWriter, _ *http.Request, i *instance) error {
	return i.changeIcon(w, func(root *os.Root) error {
		if err := root.Remove(iconFile); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
}

func (i *instance) changeIcon(w http.ResponseWriter, change func(*os.Root) error) error {
	root, err := i.open(true)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := change(root); err != nil {
		return fileError(err)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.findIcon()
	i.publish()
	return httpx.NoContent(w)
}
