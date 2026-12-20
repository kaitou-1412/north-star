package usage

import (
	"testing"
	"time"
)

func TestPillShowsTheLimitThatMatters(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	snap := func(s, w float64, age time.Duration) *Limits {
		return &Limits{FiveHour: &Window{UsedPercentage: s, ResetsAt: now.Add(2 * time.Hour).Unix()},
			SevenDay: &Window{UsedPercentage: w, ResetsAt: now.Add(48 * time.Hour).Unix()}, CapturedAt: now.Add(-age).Format(time.RFC3339)}
	}
	cases := []struct {
		s, w  float64
		text  string
		tone  string
		stale bool
		age   time.Duration
	}{
		{38, 46, "38%", "ok", false, 4 * time.Minute}, // week higher but under 80%: session shown
		{84, 46, "84%", "low", false, 0},
		{20, 88, "88% week", "low", false, 0},
		{97, 85, "97%", "out", false, 0},
		{100, 60, "resets " + now.Add(2*time.Hour).Format("3:04 PM"), "out", false, 0},
		{38, 46, "38%", "ok", true, 2 * time.Hour},
	}
	for _, c := range cases {
		p := Pill(snap(c.s, c.w, c.age), now)
		if p.Text != c.text || p.Tone != c.tone || p.Stale != c.stale {
			t.Errorf("s=%v w=%v: got %q %s stale=%v (%s)", c.s, c.w, p.Text, p.Tone, p.Stale, p.Aria)
		}
	}
	if p := Pill(nil, now); p.HasData || p.Text != "no data yet" {
		t.Errorf("nil limits: %+v", p)
	}
}
