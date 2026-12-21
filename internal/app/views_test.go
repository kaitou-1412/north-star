package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Date(2026, 1, 4, 9, 30, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	if err := s.SeedFromFile(context.Background(), "../../testdata/sample-seed.json"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPickNext(t *testing.T) {
	tasks := []store.Task{
		{ID: 1, Done: true},
		{ID: 2, Skipped: true, SkippedAt: "2026-01-04T10:00:00Z"},
		{ID: 3},
		{ID: 4, Skipped: true, SkippedAt: "2026-01-04T09:00:00Z"},
	}
	if n := PickNext(tasks); n == nil || n.ID != 3 {
		t.Fatalf("want 3, got %+v", n)
	}
	tasks[2].Done = true
	if n := PickNext(tasks); n == nil || n.ID != 4 {
		t.Fatalf("want the earliest skipped (4), got %+v", n)
	}
	for i := range tasks {
		tasks[i].Done = true
	}
	if n := PickNext(tasks); n != nil {
		t.Fatalf("want nil, got %+v", n)
	}
}

func TestFormatMinutes(t *testing.T) {
	for in, want := range map[int]string{5: "5 min", 60: "1 h", 95: "1 h 35 min"} {
		if got := FormatMinutes(in); got != want {
			t.Errorf("%d: got %q want %q", in, got, want)
		}
	}
}

func TestBuildHomeAndCareer(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	h, err := BuildHome(ctx, s, &PrepFiles{})
	if err != nil {
		t.Fatal(err)
	}
	if h.Greeting != "Good morning, Alex" {
		t.Errorf("greeting %q", h.Greeting)
	}
	if h.Next == nil || h.Next.Title != "LeetCode daily question" || !h.Tasks[0].IsNext {
		t.Errorf("next = %+v", h.Next)
	}
	if !strings.HasPrefix(h.Summary, "2 of 2 tasks left, about 35 min.") || !strings.Contains(h.Summary, "1 interview in progress") {
		t.Errorf("summary %q", h.Summary)
	}

	c, err := BuildCareer(ctx, s, &PrepFiles{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Funnel["interviewing"] != 1 || c.Funnel["applied"] != 1 || c.Funnel["drafted"] != 1 {
		t.Errorf("funnel %+v", c.Funnel)
	}
	// Globex has an undated action; Acme (09 Jan) and Initech (12 Jan) are later.
	if len(c.Needs) != 1 || c.Needs[0].Company != "Globex" || c.Needs[0].Due != "No date" {
		t.Errorf("needs %+v", c.Needs)
	}
}
