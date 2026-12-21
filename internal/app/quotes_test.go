package app

import (
	"strings"
	"testing"
)

func TestQuotesFile(t *testing.T) {
	if len(Quotes) < 1000 {
		t.Fatalf("only %d quotes", len(Quotes))
	}
	per := map[string]int{}
	for _, q := range Quotes {
		if strings.ContainsAny(q.Text+q.By, "—\t") || q.Text == "" || q.By == "" {
			t.Errorf("bad quote %q (%s)", q.Text, q.By)
		}
		for _, m := range q.Moods {
			if !has(MoodNames, m) {
				t.Errorf("unknown mood %q on %q", m, q.Text)
			}
			per[m]++
		}
	}
	for _, m := range MoodNames {
		if per[m] < 60 {
			t.Errorf("mood %s has %d quotes", m, per[m])
		}
	}
	t.Logf("%d quotes; per mood %v", len(Quotes), per)
}

func TestCandidatesSkipSeenAndCoverMoods(t *testing.T) {
	seen := map[int]bool{Quotes[0].ID: true}
	c := Candidates(seen, 3, 42)
	if len(c) < 3*len(MoodNames)-3 {
		t.Errorf("only %d candidates", len(c))
	}
	ids := map[int]bool{}
	for _, q := range c {
		if seen[q.ID] && len(unseen(q.Moods[0], seen)) > 1 {
			t.Errorf("seen quote offered: %q", q.Text)
		}
		if ids[q.ID] {
			t.Errorf("offered twice: %q", q.Text)
		}
		ids[q.ID] = true
	}
	if !strings.HasPrefix(Menu(c), "1. ") {
		t.Error("menu should be numbered from 1")
	}
	// When every quote for a mood is seen, they come back.
	all := map[int]bool{}
	for _, q := range Quotes {
		all[q.ID] = true
	}
	if q := QuoteForMood("rest", all, 1); !has(q.Moods, "rest") {
		t.Errorf("exhausted mood should start over, got %q", q.Text)
	}
}
