// Package lock keeps two Falcons from using one data folder.
package lock

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrLocked = errors.New("another Falcon is already using this data folder")

// Dir locks a data folder until the file is closed or the process ends.
func Dir(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return acquire(filepath.Join(dir, "falcon.lock"))
}
