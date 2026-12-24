package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

const testBank = `# Prep

## 1. System Design: Fundamentals

### Q: What is idempotency?

> Same effect twice.

**Scenario: The node died**

It sent, then died.

### Q: How do queues help?

> They absorb bursts.

**Scenario: The queue backs up**

It grows.

## 2. System Design: Practice Problems

### Q: Design a URL shortener

> Hash it.

**Scenario: Short links**

Draw it.

## 4. Resume Deep-Dives

### 4.1 First project

**Q: What is it?**

> A **[your answer]**.

### 4.2 Second project

**Q: Why build it?**

> Because.
`

func withBank(t *testing.T, s *store.Store) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "prep.md")
	os.WriteFile(p, []byte(testBank), 0o600)
	s.SetSetting(context.Background(), "prep_file", p)
}

func bankID(t *testing.T, s *store.Store, query string) string {
	t.Helper()
	p, err := BuildPrep(context.Background(), s, &PrepFiles{})
	if err != nil {
		t.Fatal(err)
	}
	ts := p.Search(query)
	if len(ts) != 1 {
		t.Fatalf("search %q: %+v", query, ts)
	}
	return ts[0].ID
}

func TestQueuePicksDueThenNew(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	withBank(t, s)
	names := func(kind string) string {
		p, _ := BuildPrep(ctx, s, &PrepFiles{})
		var out []string
		for _, t := range p.Queue(kind) {
			out = append(out, t.Name())
		}
		return strings.Join(out, ", ")
	}
	if got := names(kindDrill); got != "The node died, The queue backs up" {
		t.Errorf("new ones keep file order: %s", got)
	}
	if got := names(kindProblem); got != "Short links" {
		t.Errorf("problems: %s", got)
	}
	// Practised today: it steps behind the new one, then leads again once due.
	node := bankID(t, s, "“Node died?”")
	if _, err := s.AddReview(ctx, s.DB, node, "shaky", "thought a transaction covers an API call"); err != nil {
		t.Fatal(err)
	}
	if got := names(kindDrill); got != "The queue backs up, The node died" {
		t.Errorf("just rated: %s", got)
	}
	now := s.Now()
	s.Now = func() time.Time { return now.AddDate(0, 0, 3) }
	if got := names(kindDrill); got != "The node died, The queue backs up" {
		t.Errorf("due again after 3 days: %s", got)
	}
	p, _ := BuildPrep(ctx, s, &PrepFiles{})
	o := p.Overview()
	if len(o.Due) != 1 || len(o.Gaps) != 1 || !strings.Contains(o.Gaps[0].Gap, "transaction") || o.Next[kindDeepDive].Title != "4.1 First project" {
		t.Errorf("overview %+v", o)
	}
	if r, err := p.Read(node); err != nil || !strings.Contains(r[0].Text, "It sent, then died.") {
		t.Errorf("read: %v %+v", err, r)
	}
	if _, err := p.Read("nope"); err == nil {
		t.Error("unknown id should fail")
	}
}

func TestPracticeTasksGetTheirOwnTopic(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	withBank(t, s)
	add := func(title, source string) int64 {
		id, err := s.AddTask(ctx, s.DB, store.NewTask{Title: title, Area: "Career · System design", EstMin: 15, MetricKey: "design", MetricAmount: 1, Source: source})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := add("\"What breaks?\" design drill, out loud", "")
	add("One more design drill", "ring:design:2026-01-04")
	add("System design problem, drawn in 45 min", "")
	add("Resume deep-dive, out loud", "")
	add("Write your answer: What is it?", "blank:x")
	ask := func() map[string]string {
		h, err := BuildHome(ctx, s, &PrepFiles{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, t := range h.Tasks {
			out[t.Title] = t.Ask
		}
		return out
	}
	a := ask()
	for title, want := range map[string]string{
		"\"What breaks?\" design drill, out loud": "Drill me on: The node died",
		"One more design drill":                   "Drill me on: The queue backs up",
		"System design problem, drawn in 45 min":  "Drill me on: Short links",
		"Resume deep-dive, out loud":              "Drill me on: 4.1 First project",
		"LeetCode daily question":                 "",
	} {
		if a[title] != want {
			t.Errorf("%s: %q, want %q", title, a[title], want)
		}
	}
	if !strings.Contains(a["Write your answer: What is it?"], "for: What is it?") {
		t.Errorf("blank prompt %q", a["Write your answer: What is it?"])
	}
	if err := s.SetTaskDone(ctx, first, true); err != nil {
		t.Fatal(err)
	}
	if got := ask()["\"What breaks?\" design drill, out loud"]; got != "" {
		t.Errorf("a done task has nothing to copy, got %q", got)
	}
}

func TestLearningFollowsThePlanOrder(t *testing.T) {
	items := []store.LearningItem{
		{Key: "a", Phase: "path", Kind: "book", Title: "First", Status: "planned", Project: "A chatbot"},
		{Key: "b", Phase: "read", Kind: "book", Title: "Old one", Status: "proof", Project: "A store"},
		{Key: "c", Phase: "later", Kind: "course", Title: "Maybe", Status: "planned"},
	}
	if got := LearningNext(items); got != "Start First." {
		t.Errorf("next: %s", got)
	}
	if got := LearningState(items); got != "Not started" {
		t.Errorf("an older read doesn't start the path: %s", got)
	}
	items[0].Status = "proof"
	if got := LearningNext(items); got != "Ship the proof for First: a chatbot." || LearningState(items) != "In progress" {
		t.Errorf("next: %s", got)
	}
	items[0].Status = "done"
	if got := LearningNextItem(items); got.Key != "b" {
		t.Errorf("then the older proof: %+v", got)
	}
	if segs := LearningSegments(items); segs[0] != "done" || segs[1] != "proof" || segs[2] != "planned" {
		t.Errorf("segments %v", segs)
	}
	ph := LearningPhases(items)
	if len(ph) != 3 || ph[0].Proven != 1 || ph[1].Title != "Already read" || len(ph[2].Items) != 1 {
		t.Errorf("phases %+v", ph)
	}
}

func TestBacklogLeavesOutWhatTodayHas(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	withProject(t, s)
	if err := s.Import(ctx, store.ImportFile{Goals: []store.Goal{{Key: "ai", Area: "career", Title: "AI path", Measure: "proof"}},
		Learning: []store.LearningItem{{Key: "b1", GoalKey: "ai", Phase: "path", Kind: "book", Title: "AI Book"}}}); err != nil {
		t.Fatal(err)
	}
	has := func(id string) bool { _, ok := FindStep(ctx, s, &PrepFiles{}, id); return ok }
	if !has("start:b1") || !has("chapter:workflow-engine:1") {
		t.Fatal("both steps should be offered first")
	}
	for _, title := range []string{"AI Book, ch. 1: Intro", "Workflow engine, Chapter 1: Hello, Database"} {
		if _, err := s.AddTask(ctx, s.DB, store.NewTask{Title: title, EstMin: 30}); err != nil {
			t.Fatal(err)
		}
	}
	if has("start:b1") || has("chapter:workflow-engine:1") {
		t.Error("tasks added by hand should take their step out of the backlog")
	}
}
