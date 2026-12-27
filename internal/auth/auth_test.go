package auth

import (
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	h := Hash("rahasia-123")
	if !Verify(h, "rahasia-123") {
		t.Fatal("correct password rejected")
	}
	if Verify(h, "rahasia-124") {
		t.Fatal("wrong password accepted")
	}
	if h == Hash("rahasia-123") {
		t.Fatal("same salt used twice")
	}
	for _, bad := range []string{"", "x", "$argon2id$v=19$m=1,t=0,p=0$AA$AA", "$argon2id$v=19$m=8,t=1,p=1$AA$"} {
		if Verify(bad, "") {
			t.Fatalf("malformed hash %q accepted", bad)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(5, time.Minute)
	l.now = func() time.Time { return now }
	for i := range 5 {
		if _, ok := l.Take("k"); !ok {
			t.Fatalf("attempt %d blocked", i+1)
		}
	}
	if wait, ok := l.Take("k"); ok || wait != time.Minute {
		t.Fatalf("6th attempt: wait %v ok %v", wait, ok)
	}
	if _, ok := l.Take("other"); !ok {
		t.Fatal("other key blocked")
	}
	now = now.Add(time.Minute)
	if _, ok := l.Take("k"); !ok {
		t.Fatal("still blocked after the window")
	}
	l.Reset("k")
	for range 5 {
		if _, ok := l.Take("k"); !ok {
			t.Fatal("blocked after reset")
		}
	}
}
