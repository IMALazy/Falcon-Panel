package main

import (
	"os"
	"sync"
)

const logSize = 5 << 20

// logFile starts over when it gets big, and keeps the one before.
type logFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	n    int64
}

func newLog(path string) (*logFile, error) {
	l := &logFile{path: path}
	return l, l.open()
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	l.f = f
	if s, err := f.Stat(); err == nil {
		l.n = s.Size()
	}
	return nil
}

func (l *logFile) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.n > logSize {
		l.f.Close()
		os.Rename(l.path, l.path+".old")
		l.n = 0
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(b)
	l.n += int64(n)
	return n, err
}

func (l *logFile) Close() error { return l.f.Close() }
