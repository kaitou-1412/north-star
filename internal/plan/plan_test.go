package plan

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = "# Build It\n\nIntro with a stray box:\n- [ ] not in a chapter\n\n" +
	"# Phase 0 — Foundation\n\n## Chapter 1: Hello, `Database`\n\nDo things.\n\n**Done when**\n" +
	"- [x] `make run` → 200.\n- [ ] Ctrl+C exits 0.\n\n```\n- [ ] inside a code fence\n```\n\n" +
	"## Chapter 2: The Jobs Table\n- [ ] migration runs\n\n" +
	"# Phase 1 — Scaling — Out\n\n## Chapter 3: Raft — Leader Election\n- [ ] elects a leader\n\n## Chapter 4: Notes — ADR\n"

func TestParse(t *testing.T) {
	p := Parse([]byte(sample))
	if len(p.Phases) != 2 || p.Phases[0].Title != "Foundation" || p.Phases[1].Title != "Scaling: Out" {
		t.Fatalf("phases: %+v", p.Phases)
	}
	c1 := p.Phases[0].Chapters[0]
	if c1.N != 1 || c1.Title != "Hello, Database" || len(c1.Checks) != 2 {
		t.Fatalf("chapter 1: %+v", c1)
	}
	if c1.Checks[0].Text != "make run → 200." || !c1.Checks[0].Done || c1.Checks[0].Line != 13 {
		t.Errorf("check: %+v", c1.Checks[0])
	}
	if got := p.Phases[1].Chapters[0].Title; got != "Raft: Leader Election" {
		t.Errorf("em dash title: %q", got)
	}
	if got := p.Phases[1].Chapters[1].Title; got != "Notes (ADR)" {
		t.Errorf("ADR title: %q", got)
	}
	pr := p.Progress()
	if pr != (Progress{Chapters: 4, ChaptersDone: 0, Checks: 4, ChecksDone: 1}) {
		t.Errorf("progress: %+v (code fence and pre-phase boxes must not count)", pr)
	}
	ph, ch := p.Next()
	if ph.Name != "Phase 0" || ch.N != 1 {
		t.Errorf("next: %v %v", ph, ch)
	}
	if up := p.Upcoming(3); len(up) != 3 || up[0].N != 2 {
		t.Errorf("upcoming: %+v", up)
	}
}

func TestSetCheckWritesOneLineAndRefusesStaleEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "PLAN.md")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	p := Parse([]byte(sample))
	k := p.Phases[0].Chapters[0].Checks[1] // "Ctrl+C exits 0."
	if err := SetCheck(path, k.Line, k.Text, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := strings.Replace(sample, "- [ ] Ctrl+C exits 0.", "- [x] Ctrl+C exits 0.", 1)
	if string(b) != want {
		t.Fatalf("file changed beyond the one line:\n%s", b)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("permissions changed: %v", info.Mode().Perm())
	}
	if !Parse(b).Phases[0].Chapters[0].Done() {
		t.Error("chapter 1 should be done after both checks")
	}
	// The file was edited elsewhere: the line now says something else.
	os.WriteFile(path, []byte(strings.Replace(string(b), "Ctrl+C exits 0.", "Ctrl+C exits cleanly.", 1)), 0o600)
	if err := SetCheck(path, k.Line, k.Text, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
	if err := SetCheck(path, 9999, k.Text, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("out of range: want ErrConflict, got %v", err)
	}
	// Untick works and only touches that line.
	if err := SetCheck(path, 13, "make run → 200.", false); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(path)
	if !strings.Contains(string(b2), "- [ ] `make run` → 200.") {
		t.Errorf("untick lost the code marks or failed:\n%s", b2)
	}
}

func TestRealPlansParse(t *testing.T) {
	for _, path := range []string{os.Getenv("HOME") + "/Developer/workflow-engine/PLAN.md", os.Getenv("HOME") + "/Developer/booking-app/docs/PLAN.md"} {
		p, err := Load(path)
		if err != nil {
			t.Skip("plan not on this machine:", path)
		}
		pr := p.Progress()
		if len(p.Phases) == 0 || pr.Chapters == 0 || pr.Checks == 0 {
			t.Errorf("%s: %+v", path, pr)
		}
		t.Logf("%s: %d phases, %+v", filepath.Base(filepath.Dir(path)), len(p.Phases), pr)
	}
}
