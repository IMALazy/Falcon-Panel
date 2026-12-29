package node

import (
	"net/http"
	"os"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
)

var errDiskLimit = httpx.Err(http.StatusInsufficientStorage, "disk_limit")

// measure adds up the server's files. Reading a big folder takes a while, so
// a result that is not older than recent is good enough.
func (i *instance) measure(recent time.Duration) int64 {
	i.mu.Lock()
	size, fresh := i.size, time.Since(i.sized) < recent
	i.mu.Unlock()
	if fresh {
		return size
	}
	root, err := os.OpenRoot(i.dir)
	if err != nil {
		return 0
	}
	defer root.Close()
	size = folderSize(root, nil)
	i.mu.Lock()
	defer i.mu.Unlock()
	i.size, i.sized = size, time.Now()
	return size
}

// room is how much more the server may write: what the disk has left, and what
// its own limit allows.
func (i *instance) room() int64 {
	i.mu.Lock()
	limit := int64(i.rec.Spec.DiskMB) << 20
	i.mu.Unlock()
	free := i.m.free()
	if limit == 0 {
		return free
	}
	return min(free, limit-i.measure(5*time.Second))
}

func (i *instance) fits(size int64) error {
	switch {
	case size > i.m.free():
		return errDiskFull
	case size > i.room():
		return errDiskLimit
	}
	return nil
}

// checkSize stops a running server that has grown past its limit. Nothing can
// keep the game from writing, and a warning alone would be no limit.
func (i *instance) checkSize() {
	i.mu.Lock()
	limit := int64(i.rec.Spec.DiskMB) << 20
	i.mu.Unlock()
	if limit == 0 || i.measure(0) <= limit {
		return
	}
	i.mu.Lock()
	if i.state != Running || i.copying() {
		i.mu.Unlock()
		return // the next look will find it again
	}
	i.over = "disk_limit"
	i.feed.line("sys", i.over)
	i.mu.Unlock()
	i.stop(false, false)
}

// checkMemory does the same for the memory, where the system cannot hold a
// server to its limit.
func (i *instance) checkMemory(used uint64) {
	if proc.CanLimitMemory() {
		return
	}
	i.mu.Lock()
	limit := uint64(i.active.MemLimitMB) << 20
	if limit == 0 || used <= limit || i.state != Running || i.copying() {
		i.mu.Unlock()
		return
	}
	i.over = "memory_limit"
	i.feed.line("sys", i.over)
	i.mu.Unlock()
	i.stop(false, false)
}
