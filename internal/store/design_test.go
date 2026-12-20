package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	return s
}

func TestCloseKeepsStageAndReopens(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	id, err := s.AddApplication(ctx, s.DB, Application{Company: "Acme", Stage: "interviewing", NextAction: "Call", NextDate: "2026-12-22"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CloseApplication(ctx, id, "maybe"); err == nil {
		t.Fatal("unknown reason should fail")
	}
	if err := s.CloseApplication(ctx, id, "rejected"); err != nil {
		t.Fatal(err)
	}
	open, _ := s.Applications(ctx)
	closed, _ := s.ClosedApplications(ctx)
	if len(open) != 0 || len(closed) != 1 || closed[0].Stage != "interviewing" || closed[0].CloseReason != "rejected" || closed[0].NextAction != "" {
		t.Fatalf("open=%v closed=%+v", open, closed)
	}
	a := closed[0]
	a.ClosedAt, a.CloseReason = "", ""
	if err := s.SaveApplication(ctx, s.DB, a); err != nil {
		t.Fatal(err)
	}
	if open, _ := s.Applications(ctx); len(open) != 1 {
		t.Fatalf("reopen failed: %v", open)
	}
}

func TestLearningDoneNeedsProof(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	err := s.Import(ctx, ImportFile{
		Goals:    []Goal{{Key: "ai", Area: "career", Title: "AI", Measure: "proof"}},
		Learning: []LearningItem{{Key: "b1", GoalKey: "ai", Kind: "book", Title: "Book"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetLearningState(ctx, "b1", LearningState{Status: "done", ProofKind: "project"}); err == nil {
		t.Fatal("done without a link should fail")
	}
	if _, err := s.SetLearningState(ctx, "b1", LearningState{Status: "done", ProofURL: "ftp://x", ProofKind: "project"}); err == nil {
		t.Fatal("done with a non-http link should fail")
	}
	it, err := s.SetLearningState(ctx, "b1", LearningState{Status: "proof"})
	if err != nil || it.FinishedAt != "2026-12-20" {
		t.Fatalf("proof: %+v %v", it, err)
	}
	it, err = s.SetLearningState(ctx, "b1", LearningState{Status: "done", FinishedAt: it.FinishedAt, ProofURL: "https://github.com/x/kv", ProofKind: "project"})
	if err != nil || it.Status != "done" {
		t.Fatalf("done: %+v %v", it, err)
	}
	// Re-importing keeps progress.
	if err := s.Import(ctx, ImportFile{Learning: []LearningItem{{Key: "b1", GoalKey: "ai", Kind: "book", Title: "Book, 2nd ed"}}}); err != nil {
		t.Fatal(err)
	}
	items, _ := s.Learning(ctx, "ai")
	if items[0].Status != "done" || items[0].Title != "Book, 2nd ed" {
		t.Fatalf("after re-import: %+v", items[0])
	}
}

func TestRecentInboxUndoOnlyWhileUntouched(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	tid, _ := s.AddTask(ctx, s.DB, NewTask{Title: "Task"})
	apply := func(note string, a Action) int64 {
		id, _ := s.CreateInbox(ctx, note)
		if err := s.Propose(ctx, id, "because", []Action{a}); err != nil {
			t.Fatal(err)
		}
		if err := s.ApplyInbox(ctx, id, []int{0}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := apply("one", Action{Type: "move_task", Summary: "move", TaskID: tid, PlanDate: "2026-12-21"})
	other := apply("two", Action{Type: "add_task", Summary: "add", Title: "New"})
	items, err := s.RecentInbox(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	can := map[int64]bool{}
	for _, it := range items {
		can[it.ID] = it.CanUndo
	}
	if !can[first] || !can[other] {
		t.Fatalf("both should be undoable: %v", can)
	}
	third := apply("three", Action{Type: "complete_task", Summary: "done", TaskID: tid})
	items, _ = s.RecentInbox(ctx, 5)
	for _, it := range items {
		can[it.ID] = it.CanUndo
	}
	if can[first] || !can[third] || !can[other] {
		t.Fatalf("first touched the same task as third, so only it loses undo: %v", can)
	}
}

func TestQueueAndClaim(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	id, _ := s.CreateInbox(ctx, "note")
	s.FinishInbox(ctx, id, "", "limit hit", "limit")
	if err := s.QueueInbox(ctx, id, s.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ClaimDueQueued(ctx); len(got) != 0 {
		t.Fatal("claimed too early")
	}
	later := s.Now().Add(2 * time.Hour)
	s.Now = func() time.Time { return later }
	got, _ := s.ClaimDueQueued(ctx)
	if len(got) != 1 || got[0].Status != "thinking" {
		t.Fatalf("claim = %+v", got)
	}
}
