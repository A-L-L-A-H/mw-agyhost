package scheduler

import (
	"context"
	"testing"
	"time"
)

func TestParseHHMM(t *testing.T) {
	h, m, err := parseHHMM("08:00")
	if err != nil || h != 8 || m != 0 {
		t.Fatalf("unexpected %d:%d %v", h, m, err)
	}
	if _, _, err := parseHHMM("25:00"); err == nil {
		t.Fatal("expected invalid")
	}
}

func TestScheduleNext(t *testing.T) {
	s := New()
	id, err := s.AddAt(context.Background(), "08:00", func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	next := s.Next(id)
	if next.IsZero() || !next.After(time.Now()) {
		t.Fatalf("unexpected next %v", next)
	}
}
