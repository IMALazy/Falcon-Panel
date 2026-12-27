package lock

import (
	"errors"
	"testing"
)

func TestSecondLockIsRefused(t *testing.T) {
	dir := t.TempDir()
	f, err := Dir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Dir(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("got %v", err)
	}
	f.Close()
	if f, err = Dir(dir); err != nil {
		t.Fatal(err)
	}
	f.Close()
}
