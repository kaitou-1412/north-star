package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kaitou-1412/north-star/internal/plan"
	"github.com/kaitou-1412/north-star/internal/store"
)

const testPlan = "# Phase 0 — Foundation\n\n## Chapter 1: Hello, Database\n- [ ] it runs\n- [ ] it stops\n\n## Chapter 2: Jobs\n- [ ] table exists\n"

func withProject(t *testing.T, s *store.Store) string {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "PLAN.md"), []byte(testPlan), 0o644)
	if _, err := s.AddProject(context.Background(), store.Project{Name: "Workflow engine", Category: "system", Folder: dir, GoalKey: "offer"}); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "PLAN.md")
}

func TestBacklogRanksMixesAndSkipsPulled(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	planPath := withProject(t, s)
	steps, err := Backlog(ctx, s, &PrepFiles{}, 240)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) < 3 {
		t.Fatalf("want at least 3 steps, got %+v", steps)
	}
	kinds := map[string]bool{}
	for _, st := range steps[:3] {
		if kinds[st.Kind] {
			t.Errorf("top 3 repeat a source: %+v", steps[:3])
		}
		kinds[st.Kind] = true
		if st.Goal == "" || st.Moves == "" || st.Why == "" || st.Est == "" {
			t.Errorf("step missing its goal, moves, why or estimate: %+v", st)
		}
	}
	var chapter *Step
	for i := range steps {
		if steps[i].Kind == "project" {
			chapter = &steps[i]
		}
	}
	if chapter == nil || chapter.ID != "chapter:workflow-engine:1" || chapter.MetricKey != "project" {
		t.Fatalf("next chapter missing: %+v", chapter)
	}

	// Pulled into today: it leaves the backlog.
	top := steps[0]
	if _, err := s.AddTask(ctx, s.DB, store.NewTask{Title: top.Title, Area: top.Area, EstMin: top.Min, Source: top.ID}); err != nil {
		t.Fatal(err)
	}
	again, _ := Backlog(ctx, s, &PrepFiles{}, 240)
	for _, st := range again {
		if st.ID == top.ID {
			t.Errorf("pulled step %s still offered", top.ID)
		}
	}

	// Little time left: something short leads.
	short, _ := Backlog(ctx, s, &PrepFiles{}, 10)
	if len(short) > 0 && short[0].Min > 20 {
		t.Errorf("with 10 minutes free the first step takes %d", short[0].Min)
	}

	// Tick chapter 1 done in the file: the next step moves to chapter 2.
	pl, _ := plan.Load(planPath)
	for _, k := range pl.Phases[0].Chapters[0].Checks {
		if err := plan.SetCheck(planPath, k.Line, k.Text, true); err != nil {
			t.Fatal(err)
		}
	}
	st, ok := FindStep(ctx, s, &PrepFiles{}, "chapter:workflow-engine:2")
	if !ok || st.Title != "Workflow engine, Chapter 2: Jobs" {
		t.Errorf("after ticking chapter 1: %+v %v", st, ok)
	}
}

func TestProjectViewAndGlance(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	withProject(t, s)
	ps, err := BuildProjects(ctx, s)
	if err != nil || len(ps) != 1 {
		t.Fatalf("%v %+v", err, ps)
	}
	p := ps[0]
	if !p.HasPlan || p.Status != "Not started" || p.Progress.Chapters != 2 || p.Now.N != 1 || len(p.Upcoming) != 1 || p.LastCommit != "" {
		t.Errorf("project view: %+v", p)
	}
	if _, err := s.AddProject(ctx, store.Project{Name: "Key-value store", Folder: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	kv := BuildProject(ctx, s, mustProject(t, s, "key-value-store"))
	if kv.HasPlan || kv.Status != "No plan yet" {
		t.Errorf("no plan: %+v", kv)
	}
	if _, err := s.AddProject(ctx, store.Project{Name: "Key-value store"}); err == nil {
		t.Error("duplicate project name should be refused")
	}
	g := Glance(ctx, s, nil)
	if len(g) == 0 || g[len(g)-1].Key != "later" {
		t.Errorf("glance: %+v", g)
	}
}

func mustProject(t *testing.T, s *store.Store, key string) store.Project {
	p, err := s.ProjectByKey(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBacklogDoesNotPromoteWhatDoesNotFit(t *testing.T) {
	steps := []Step{{ID: "a", Kind: "prep", Min: 20}, {ID: "b", Kind: "career", Min: 10}}
	later := []Step{{ID: "urgent", Kind: "career", Min: 45}, {ID: "chapter", Kind: "project", Min: 120}}
	got := append(mixTop(steps, 3), later...)
	if got[2].ID != "urgent" {
		t.Errorf("third should be the urgent step that doesn't fit, not a mixed-in source: %+v", got)
	}
}
