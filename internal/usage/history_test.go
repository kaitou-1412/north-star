package usage

import (
	"testing"
	"time"
)

func TestDailyAddsUpByLocalDay(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	es := []entry{
		{At: time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC), Total: 100, CacheRd: 60}, // 21 Dec 01:30 IST
		{At: time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC), Total: 50, CacheRd: 10},
		{At: time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC), IsPrompt: true},
		{At: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), Total: 7},
	}
	d := Daily(es, ist)
	if d["2026-12-21"] != (DayTotal{150, 70}) || d["2026-12-20"] != (DayTotal{7, 0}) || len(d) != 2 {
		t.Fatalf("%+v", d)
	}
}

func TestBuildHistoryViews(t *testing.T) {
	loc := time.FixedZone("IST", 5*3600+1800)
	now := time.Date(2026, 12, 22, 15, 0, 0, 0, loc) // a Tuesday
	days := map[string]DayTotal{
		"2026-11-04": {1_000_000, 900_000}, // history starts here
		"2026-12-14": {8_000_000, 7_000_000},
		"2026-12-21": {2_000_000, 1_000_000},
		"2026-12-22": {3_000_000, 2_000_000},
	}
	h := BuildHistory(days, "day", now)
	if len(h.Points) != 30 || h.Points[29].Label != "Today so far" || !h.Points[29].Partial || h.Points[29].Lean != 1_000_000 {
		t.Fatalf("day: %d points, last %+v", len(h.Points), h.Points[len(h.Points)-1])
	}
	if h.Peak != "Mon 14 Dec, 8M" || h.Total != "13M" || h.Since != "4 Nov 2026" {
		t.Errorf("day summary: %q %q %q", h.Peak, h.Total, h.Since)
	}
	if h.AvgValue != 10_000_000/29 { // the running day is left out
		t.Errorf("avg %d", h.AvgValue)
	}

	w := BuildHistory(days, "week", now)
	// History starts Wed 4 Nov, so the first week shown is the week of Mon 2 Nov.
	if w.Points[0].Label != "Week of 2 Nov" || w.Points[len(w.Points)-1].Label != "This week so far" || len(w.Points) != 8 {
		t.Fatalf("week: %d points, first %+v", len(w.Points), w.Points[0])
	}
	if last := w.Points[len(w.Points)-1]; last.Total != 5_000_000 {
		t.Errorf("this week (Mon 21 + Tue 22): %d", last.Total)
	}

	m := BuildHistory(days, "month", now)
	if len(m.Points) != 2 || m.Points[0].Label != "November 2026" || m.Points[1].Label != "December so far" || m.Peak != "December so far, 13M" {
		t.Fatalf("month: %+v peak %q", m.Points, m.Peak)
	}

	if e := BuildHistory(nil, "day", now); len(e.Points) != 0 || e.Avg != "" {
		t.Errorf("no history: %+v", e)
	}
	if one := BuildHistory(map[string]DayTotal{"2026-12-22": {5, 1}}, "month", now); one.Avg != "" || len(one.Points) != 1 || one.Peak != "December so far, 5" {
		t.Errorf("only the running month: %+v", one)
	}
}

func TestFormatTokens(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 950: "950", 45_000: "45K", 2_140_000: "2.1M", 8_000_000: "8M", 17_940_000: "17.9M", 99_990_000: "100M", 271_040_000: "271M", 1_200_000_000: "1.2B"} {
		if got := FormatTokens(n); got != want {
			t.Errorf("FormatTokens(%d) = %q, want %q", n, got, want)
		}
	}
}
