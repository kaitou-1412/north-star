package store

import (
	"context"
	"testing"
	"time"
)

func contestImport() ImportFile {
	all := []int{0, 1, 2, 3, 4, 5, 6}
	return ImportFile{
		RoutineTasks: []RoutineTask{
			{Weekdays: []int{1, 2, 3, 4, 5}, Title: "Virtual contest", EstMin: 90, Starts: "2026-12-22", Ends: "2027-02-28"},
			{Weekdays: []int{6}, Title: "Virtual contest", EstMin: 90, Starts: "2026-12-26", Ends: "2027-02-28", EveryWeeks: 2},
			{Weekdays: []int{6}, Title: "LeetCode Biweekly Contest", EstMin: 90, Starts: "2027-01-02", Ends: "2027-02-28", EveryWeeks: 2},
			{Weekdays: []int{0}, Title: "LeetCode Weekly Contest", EstMin: 90, Starts: "2026-12-27", Ends: "2027-02-28"},
			{Weekdays: all, Title: "Upsolve the contest", EstMin: 30, Starts: "2026-12-22", Ends: "2027-02-28"},
		},
		Routine: []RoutineItem{{Days: 127, What: "A contest a day until 28 Feb"}},
	}
}

func titlesOn(t *testing.T, s *Store, date string) map[string]int {
	t.Helper()
	rows, err := s.DB.Query(`SELECT title FROM tasks WHERE plan_date = ?`, date)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var x string
		rows.Scan(&x)
		out[x]++
	}
	return out
}

func TestDatedRoutineTasks(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 0, 30, 0, 0, time.Local) // a Tuesday
	s.Now = func() time.Time { return now }
	// Days already planned before the routine changed.
	for _, d := range []string{"2026-12-21", "2026-12-22", "2026-12-26"} {
		if _, err := s.AddTask(ctx, s.DB, NewTask{PlanDate: d, Title: "NeetCode revision", EstMin: 90}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Import(ctx, contestImport()); err != nil {
		t.Fatal(err)
	}
	if err := s.Import(ctx, contestImport()); err != nil { // safe to repeat
		t.Fatal(err)
	}
	if got := titlesOn(t, s, "2026-12-22"); got["Virtual contest"] != 1 || got["Upsolve the contest"] != 1 || got["NeetCode revision"] != 1 {
		t.Errorf("today, already planned: %v", got)
	}
	if got := titlesOn(t, s, "2026-12-21"); got["Virtual contest"] != 0 {
		t.Errorf("yesterday must not change: %v", got)
	}
	if got := titlesOn(t, s, "2026-12-26"); got["Virtual contest"] != 1 || got["LeetCode Biweekly Contest"] != 0 {
		t.Errorf("Sat 26 Dec is a virtual-contest Saturday: %v", got)
	}
	want := map[string][]string{
		"2027-01-02": {"LeetCode Biweekly Contest", "Upsolve the contest"}, // Saturday: biweekly
		"2027-01-09": {"Virtual contest", "Upsolve the contest"},           // next Saturday: virtual
		"2027-01-16": {"LeetCode Biweekly Contest"},
		"2027-01-03": {"LeetCode Weekly Contest"}, // Sunday
		"2027-02-26": {"Virtual contest"},         // a Friday
		"2027-02-27": {"LeetCode Biweekly Contest"},
		"2027-02-28": {"LeetCode Weekly Contest", "Upsolve the contest"}, // the last day
	}
	for d, titles := range want {
		if _, err := s.PlanFromRoutine(ctx, d); err != nil {
			t.Fatal(err)
		}
		got := titlesOn(t, s, d)
		for _, x := range titles {
			if got[x] != 1 {
				t.Errorf("%s: want %q once, got %v", d, x, got)
			}
		}
		if got["Virtual contest"]+got["LeetCode Biweekly Contest"]+got["LeetCode Weekly Contest"] != 1 {
			t.Errorf("%s: exactly one contest, got %v", d, got)
		}
	}
	s.PlanFromRoutine(ctx, "2027-03-01")
	if got := titlesOn(t, s, "2027-03-01"); got["Virtual contest"]+got["Upsolve the contest"] != 0 {
		t.Errorf("after 28 Feb: %v", got)
	}
	var rows int
	s.DB.QueryRow(`SELECT COUNT(*) FROM routine WHERE what = 'A contest a day until 28 Feb'`).Scan(&rows)
	if rows != 1 {
		t.Errorf("routine row added once, got %d", rows)
	}
}
