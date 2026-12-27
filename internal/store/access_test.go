package store

import (
	"errors"
	"slices"
	"testing"
)

func TestLastAdminStays(t *testing.T) {
	s := open(t)
	a, _ := s.CreateUser(ctx, "satu", "h", true)
	b, _ := s.CreateUser(ctx, "dua", "h", true)
	c, _ := s.CreateUser(ctx, "tiga", "h", false)
	if err := s.SetAdmin(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAdmin(ctx, b.ID, false); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote: %v", err)
	}
	if err := s.DeleteUser(ctx, b.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeleteUser(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

func TestAccessGoesWithUserAndServer(t *testing.T) {
	s := open(t)
	s.EnsureNode(ctx, "local", "x")
	u, _ := s.CreateUser(ctx, "budi", "h", false)
	for _, id := range []string{"aaaa1111", "bbbb2222"} {
		if err := s.CreateServer(ctx, Server{ID: id, NodeID: "local", Name: id}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetAccess(ctx, id, u.ID, []string{"power", "backups"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateSchedule(ctx, Schedule{ServerID: id, Name: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	s.SetAccess(ctx, "aaaa1111", u.ID, []string{"power"})
	a, err := s.Access(ctx, u.ID)
	if err != nil || len(a) != 2 || !slices.Equal(a["aaaa1111"], []string{"power"}) {
		t.Fatalf("%v %v", a, err)
	}
	s.DeleteServer(ctx, "aaaa1111")
	if a, _ = s.Access(ctx, u.ID); len(a) != 1 {
		t.Fatalf("access outlived its server: %v", a)
	}
	if l, _ := s.Schedules(ctx, ""); len(l) != 1 {
		t.Fatalf("schedules outlived their server: %v", l)
	}
	s.DeleteUser(ctx, u.ID)
	if g, _ := s.Grants(ctx, "bbbb2222"); len(g) != 0 {
		t.Fatalf("access outlived its user: %v", g)
	}
}

func TestActivityPages(t *testing.T) {
	s := open(t)
	for _, id := range []string{"a", "b", "a", "a"} {
		if err := s.AddActivity(ctx, Activity{ServerID: id, Action: "power"}); err != nil {
			t.Fatal(err)
		}
	}
	first, _ := s.Activities(ctx, "a", 0, 2)
	rest, err := s.Activities(ctx, "a", first[1].ID, 2)
	if err != nil || len(first) != 2 || first[0].ID != 4 || len(rest) != 1 || rest[0].ID != 1 {
		t.Fatalf("%v %v %v", first, rest, err)
	}
}
