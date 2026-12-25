package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Date(2026, 1, 4, 9, 0, 0, 0, time.Local) // a Sunday
	s.Now = func() time.Time { return now }
	if err := s.SeedFromFile(context.Background(), "../../testdata/sample-seed.json"); err != nil {
		t.Fatal(err)
	}
	return s
}

func ptr(s string) *string { return &s }

func TestSeedRefusesSecondRun(t *testing.T) {
	s := newTestStore(t)
	if err := s.SeedFromFile(context.Background(), "../../testdata/sample-seed.json"); err == nil {
		t.Fatal("second seed should fail")
	}
}

func TestTaskDoneLogsMetricAndUndoRemovesIt(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	tasks, _ := s.TasksOn(ctx, s.Today())
	if len(tasks) != 2 {
		t.Fatalf("want 2 seeded tasks, got %d", len(tasks))
	}
	if err := s.SetTaskDone(ctx, tasks[0].ID, true); err != nil {
		t.Fatal(err)
	}
	tg, _ := s.TargetsThisWeek(ctx)
	if tg[0].Key != "dsa" || tg[0].Value != 1 {
		t.Fatalf("dsa progress = %+v, want 1", tg[0])
	}
	if err := s.SetTaskDone(ctx, tasks[0].ID, false); err != nil {
		t.Fatal(err)
	}
	tg, _ = s.TargetsThisWeek(ctx)
	if tg[0].Value != 0 {
		t.Fatalf("metric not removed on undo: %+v", tg[0])
	}
}

func TestPlanFromRoutineOnlyFillsEmptyDays(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	n, err := s.PlanFromRoutine(ctx, "2026-01-05") // Monday
	if err != nil || n != 2 {
		t.Fatalf("monday plan: n=%d err=%v", n, err)
	}
	n, _ = s.PlanFromRoutine(ctx, "2026-01-05")
	if n != 0 {
		t.Fatalf("second plan should add nothing, added %d", n)
	}
	n, _ = s.PlanFromRoutine(ctx, s.Today()) // Sunday already has seeded tasks
	if n != 0 {
		t.Fatalf("non-empty day should not be planned, added %d", n)
	}
}

func TestNeedsYou(t *testing.T) {
	today := "2026-01-04"
	cases := []struct {
		a    Application
		want bool
	}{
		{Application{NextAction: ""}, false},
		{Application{NextAction: "x"}, true},                          // undated
		{Application{NextAction: "x", NextDate: "2026-01-04"}, true},  // today
		{Application{NextAction: "x", NextDate: "2026-01-01"}, true},  // overdue
		{Application{NextAction: "x", NextDate: "2026-01-09"}, false}, // later
	}
	for i, c := range cases {
		if got := NeedsYou(c.a, today); got != c.want {
			t.Errorf("case %d: got %v want %v", i, got, c.want)
		}
	}
}

func TestProposeApplyUndo(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	tasks, _ := s.TasksOn(ctx, s.Today())
	apps, _ := s.Applications(ctx)
	acme := apps[0]
	id, _ := s.CreateInbox(ctx, "Acme moved the interview; low energy today")

	actions := []Action{
		{Type: "add_task", Summary: "Add interview prep first", Title: "Interview prep", EstMin: 45, First: true},
		{Type: "move_task", Summary: "Move the follow-up to Monday", TaskID: tasks[1].ID, PlanDate: "2026-01-05"},
		{Type: "update_application", Summary: "Acme interview on Tuesday", ApplicationID: acme.ID, NextAction: ptr("Interview"), NextDate: ptr("2026-01-06")},
		{Type: "add_application", Summary: "Add Umbrella", Company: "Umbrella", Stage: ptr("applied")},
		{Type: "log_metric", Summary: "Log 1 design answer", Key: "design", Value: 1},
	}
	if err := s.Propose(ctx, id, "", actions); err == nil {
		t.Fatal("empty rationale should be rejected")
	}
	if err := s.Propose(ctx, id, "Interview first.", []Action{{Type: "move_task", Summary: "bad", TaskID: 999, PlanDate: "2026-01-05"}}); err == nil {
		t.Fatal("unknown task should be rejected")
	}
	if err := s.Propose(ctx, id, "Interview first.", actions); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyInbox(ctx, id, []int{0, 1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}

	after, _ := s.TasksOn(ctx, s.Today())
	if len(after) != 2 || after[0].Title != "Interview prep" {
		t.Fatalf("today after apply = %+v", after)
	}
	a, _ := s.ApplicationByID(ctx, s.DB, acme.ID)
	if a.NextDate != "2026-01-06" || a.LastTouch != s.Today() {
		t.Fatalf("acme after apply = %+v", a)
	}
	if all, _ := s.Applications(ctx); len(all) != 4 {
		t.Fatalf("want 4 applications, got %d", len(all))
	}

	if err := s.UndoInbox(ctx, id); err != nil {
		t.Fatal(err)
	}
	back, _ := s.TasksOn(ctx, s.Today())
	if len(back) != 2 || back[1].ID != tasks[1].ID {
		t.Fatalf("today after undo = %+v", back)
	}
	a, _ = s.ApplicationByID(ctx, s.DB, acme.ID)
	if a != acme {
		t.Fatalf("acme not restored: %+v vs %+v", a, acme)
	}
	if all, _ := s.Applications(ctx); len(all) != 3 {
		t.Fatalf("want 3 applications after undo, got %d", len(all))
	}
	tg, _ := s.TargetsThisWeek(ctx)
	for _, x := range tg {
		if x.Key == "design" && x.Value != 0 {
			t.Fatalf("design metric not undone: %v", x.Value)
		}
	}
	if err := s.UndoInbox(ctx, id); err == nil {
		t.Fatal("double undo should fail")
	}
}

func TestFinishInboxMarksFailureOnlyWhileThinking(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	id, _ := s.CreateInbox(ctx, "hi")
	if err := s.FinishInbox(ctx, id, "sess-1", "", ""); err != nil {
		t.Fatal(err)
	}
	it, _ := s.Inbox(ctx, id)
	if it.Status != "failed" || it.SessionID != "sess-1" || it.Error == "" {
		t.Fatalf("got %+v", it)
	}

	id2, _ := s.CreateInbox(ctx, "hi again")
	if err := s.Propose(ctx, id2, "Nothing to change.", nil); err != nil {
		t.Fatal(err)
	}
	s.FinishInbox(ctx, id2, "sess-1", "should be ignored", "other")
	it2, _ := s.Inbox(ctx, id2)
	if it2.Status != "ready" {
		t.Fatalf("ready item was overwritten: %+v", it2)
	}
	ids, _ := s.DashboardSessionIDs(ctx)
	if !ids["sess-1"] {
		t.Fatal("session id not recorded")
	}
}

func TestWeekStart(t *testing.T) {
	sun := time.Date(2026, 1, 4, 12, 0, 0, 0, time.Local)
	if got := WeekStart(sun); got != "2025-12-29" {
		t.Fatalf("WeekStart(Sunday) = %s", got)
	}
	mon := time.Date(2026, 1, 5, 12, 0, 0, 0, time.Local)
	if got := WeekStart(mon); got != "2026-01-05" {
		t.Fatalf("WeekStart(Monday) = %s", got)
	}
}

func TestProposedTaskCountsTowardItsTarget(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	id, _ := s.CreateInbox(ctx, "plan my evening")

	for _, bad := range []Action{
		{Type: "add_task", Summary: "x", Title: "x", MetricKey: "nope"},
		{Type: "add_task", Summary: "x", Title: "x", MetricAmount: 2},
		{Type: "add_task", Summary: "x", Title: "x", MetricKey: "dsa", MetricAmount: -1},
	} {
		if err := s.Propose(ctx, id, "because", []Action{bad}); err == nil {
			t.Errorf("should refuse %+v", bad)
		}
	}

	err := s.Propose(ctx, id, "Two problems fit before dinner.", []Action{
		{Type: "add_task", Summary: "Add NeetCode revision", Title: "NeetCode revision: 2 problems", MetricKey: "dsa", MetricAmount: 2},
		{Type: "add_task", Summary: "Add a follow-up", Title: "Follow up with Acme", MetricKey: "apps"}, // amount defaults to 1
		{Type: "add_task", Summary: "Add a walk", Title: "Evening walk"},                                // counts toward nothing
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyInbox(ctx, id, []int{0, 1, 2}); err != nil {
		t.Fatal(err)
	}
	tasks, _ := s.TasksOn(ctx, s.Today())
	for _, tk := range tasks {
		if err := s.SetTaskDone(ctx, tk.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	// The seed's two tasks add dsa 1 and apps 1; the proposals add dsa 2 and apps 1.
	if got := targetValue(t, s, "dsa"); got != 1+2 {
		t.Errorf("dsa = %v, want 3", got)
	}
	if got := targetValue(t, s, "apps"); got != 1+1 {
		t.Errorf("apps = %v, want 2 (seed 1 + default amount 1)", got)
	}
	for _, tk := range tasks {
		if tk.Title == "NeetCode revision: 2 problems" {
			s.SetTaskDone(ctx, tk.ID, false)
		}
	}
	if got := targetValue(t, s, "dsa"); got != 1 {
		t.Errorf("unticking should take the 2 back off: dsa = %v", got)
	}
}

func targetValue(t *testing.T, s *Store, key string) float64 {
	t.Helper()
	tg, err := s.TargetsThisWeek(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range tg {
		if x.Key == key {
			return x.Value
		}
	}
	t.Fatalf("no target %q", key)
	return 0
}

func TestUsageDaysOnlyGoUp(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if err := s.SaveUsageDays(ctx, map[string]DayTokens{"2026-12-01": {100, 60}, "2026-12-02": {50, 5}}); err != nil {
		t.Fatal(err)
	}
	// Later the logs for 1 Dec are partly gone: the smaller total is ignored; 2 Dec grew.
	s.SaveUsageDays(ctx, map[string]DayTokens{"2026-12-01": {40, 1}, "2026-12-02": {80, 9}})
	d, err := s.UsageDays(ctx)
	if err != nil || d["2026-12-01"] != (DayTokens{100, 60}) || d["2026-12-02"] != (DayTokens{80, 9}) {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestProposedCloseKeepsHistoryAndUndoes(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	apps, _ := s.Applications(ctx)
	before := apps[0]
	before.Note = "Met at a conference."
	if err := s.SaveApplication(ctx, s.DB, before); err != nil {
		t.Fatal(err)
	}
	closeWith := func(reason string) Action {
		return Action{Type: "close_application", Summary: "Close it", ApplicationID: before.ID, Reason: reason, Note: ptr("Not shortlisted.")}
	}
	for name, bad := range map[string]Action{
		"unknown reason": closeWith("bored"),
		"unknown id":     {Type: "close_application", Summary: "x", ApplicationID: 999, Reason: "rejected"},
		"stage closed":   {Type: "update_application", Summary: "x", ApplicationID: before.ID, Stage: ptr("closed")},
	} {
		if s.Validate(ctx, bad) == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	id, _ := s.CreateInbox(ctx, "They said no")
	if err := s.Propose(ctx, id, "Nothing left to chase.", []Action{closeWith("rejected")}); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyInbox(ctx, id, []int{0}); err != nil {
		t.Fatal(err)
	}
	a, _ := s.ApplicationByID(ctx, s.DB, before.ID)
	if a.ClosedAt != s.Today() || a.CloseReason != "rejected" || a.Stage != before.Stage || a.NextAction != "" || a.NextDate != "" || a.Note != "Not shortlisted.\n\nMet at a conference." {
		t.Errorf("closed: %+v", a)
	}
	if s.Validate(ctx, closeWith("rejected")) == nil {
		t.Error("closing twice should be refused")
	}
	if err := s.UndoInbox(ctx, id); err != nil {
		t.Fatal(err)
	}
	if a, _ = s.ApplicationByID(ctx, s.DB, before.ID); a != before {
		t.Errorf("undo: %+v, want %+v", a, before)
	}
}
