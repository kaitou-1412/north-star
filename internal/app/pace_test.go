package app

import (
	"strings"
	"testing"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

func TestPaceFollowsTheTargetsDays(t *testing.T) {
	weekdays := store.ParseDays("Monday to Friday")
	weekend := store.ParseDays("Saturday, Sunday")
	cases := []struct {
		t    store.Target
		day  time.Weekday
		want string
		tone string
		exp  float64
	}{
		{store.Target{Label: "DSA problems", Goal: 10, Value: 6, Days: weekdays}, time.Wednesday, "On pace", "good", 6},
		{store.Target{Label: "Design answers", Goal: 10, Value: 4, Days: weekdays}, time.Wednesday, "2 behind today's pace", "warn", 6},
		{store.Target{Label: "Design answers", Goal: 10, Value: 4, Days: weekdays}, time.Sunday, "6 left, last day of the week", "warn", 10},
		{store.Target{Label: "Project hours", Goal: 6, Value: 0, Days: weekend}, time.Tuesday, "Planned from Saturday", "muted", 0},
		{store.Target{Label: "Project hours", Goal: 6, Value: 2, Days: weekend}, time.Saturday, "1 h behind today's pace", "warn", 3},
		{store.Target{Label: "Applications", Goal: 10, Value: 10, Days: weekdays}, time.Monday, "Done for the week", "good", 2},
	}
	for _, c := range cases {
		got := Pace(c.t, c.day)
		if got.Pace != c.want || got.Tone != c.tone || got.Expected != c.exp {
			t.Errorf("%s on %s: got %q/%s/%v, want %q/%s/%v", c.t.Label, c.day, got.Pace, got.Tone, got.Expected, c.want, c.tone, c.exp)
		}
	}
}

func TestDaysRoundTrip(t *testing.T) {
	for _, l := range []string{"Monday to Friday", "Monday, Wednesday, Friday", "Tuesday, Thursday", "Saturday", "Sunday", "Every day"} {
		if got := store.DaysLabel(store.ParseDays(l)); got != l {
			t.Errorf("%q -> %d -> %q", l, store.ParseDays(l), got)
		}
	}
}

func TestLearningNextPrefersProof(t *testing.T) {
	items := []store.LearningItem{{Title: "A", Status: "learning"}, {Title: "B", Status: "proof", Project: "Key-value store"}, {Title: "C", Status: "planned"}}
	if got := LearningNext(items); !strings.HasPrefix(got, "Ship the proof for B: key-value store") {
		t.Errorf("next = %q", got)
	}
	items[1].Status = "done"
	if got := LearningNext(items); got != "Keep going with A." {
		t.Errorf("next = %q", got)
	}
	if segs := LearningSegments(items); segs[0] != "done" || segs[2] != "planned" {
		t.Errorf("segments = %v", segs)
	}
}

func TestGoalWhen(t *testing.T) {
	now := time.Date(2026, 12, 20, 21, 0, 0, 0, time.Local)
	if got := goalWhen("2027-02-28", now); got != "by 28 Feb 2027 · 10 weeks left" {
		t.Errorf("got %q", got)
	}
}
