package prep

import (
	"encoding/json"
	"os"
	"testing"
)

const sample = `# Prep

## Contents
- [1. DSA](#1-dsa)

## 1. DSA

Speed over coverage now.

### How should I practise? *(prep advice)*
- Timed problems.
- **Resources:** "NeetCode 250", "Grind 169".

### Q: Explain Union-Find.

> "It tracks **connected components** with near O(1) — amortised — operations.
>
> In my work, **[we used it for X]**."

**Follow-up: Why path compression?**

> "It flattens trees."

- **Resources:** DDIA 2e Ch6, "Union find, Princeton".

## 2. Resume Deep-Dives

### 4.1 Sample service (led team of 3)

**Q: What is it?**

> "A service."

**Q: How did you lead?** *(Your version, STAR format.)*

> **Situation:** "A thing."

## 3. Low-Level Design / Machine Coding

### Practice problems (with the key idea for each)

| Problem | Key idea |
|---|---|
| LRU cache | Hash map + **list** |
| Rate limiter | Token bucket |

## 4. Weekly Plan

| Day | Focus |
|---|---|
| Mon | DSA |
`

func TestParse(t *testing.T) {
	d := Parse(sample)
	if len(d.Sections) != 3 {
		t.Fatalf("sections = %d, want 3 (Contents and Weekly Plan skipped)", len(d.Sections))
	}
	dsa := d.Sections[0]
	if dsa.Title != "DSA" || dsa.Entries[0].Kind != "intro" {
		t.Fatalf("dsa = %q, first entry %q", dsa.Title, dsa.Entries[0].Kind)
	}
	adv := dsa.Entries[1]
	if adv.Kind != "advice" || adv.Title != "How should I practise?" || len(adv.Resources) != 2 {
		t.Fatalf("advice entry = %+v", adv)
	}
	q := dsa.Entries[2]
	if q.Kind != "q" || q.ID != "dsa/explain-union-find" {
		t.Fatalf("question = %q %q", q.Kind, q.ID)
	}
	ans := q.Blocks[0]
	if ans.Type != "answer" || len(ans.Paras) != 2 {
		t.Fatalf("answer = %+v", ans)
	}
	if ans.Paras[0][0].T != "It tracks " || ans.Paras[0][1].K != "b" {
		t.Fatalf("quotes not stripped or bold not split: %+v", ans.Paras[0])
	}
	foundFill := false
	for _, g := range ans.Paras[1] {
		if g.K == "fill" && g.T == "[we used it for X]" {
			foundFill = true
		}
	}
	if !foundFill {
		t.Fatalf("fill-in missing: %+v", ans.Paras[1])
	}
	if len(q.Follow) != 1 || q.Follow[0].Q != "Why path compression?" || len(q.Resources) != 2 || q.Resources[1] != "Union find, Princeton" {
		t.Fatalf("follow-ups/resources = %+v %+v", q.Follow, q.Resources)
	}
	topic := d.Sections[1].Entries[0]
	if topic.Kind != "topic" || len(topic.Questions) != 2 || topic.Questions[1].Tag != "Your version" || topic.Questions[1].Title != "How did you lead?" {
		t.Fatalf("topic = %+v", topic)
	}
	if d.Sections[1].Title != "Resume deep-dives" || d.Sections[2].Title != "Low-level design / machine coding" {
		t.Fatalf("titles = %q %q", d.Sections[1].Title, d.Sections[2].Title)
	}
	pr := d.Sections[2].Entries[0]
	if pr.Kind != "practice" || len(pr.Practice) != 2 || pr.Practice[0].ID != "lru-cache" {
		t.Fatalf("practice = %+v", pr)
	}
	if d.Rateable() != 3 {
		t.Fatalf("rateable = %d, want 3", d.Rateable())
	}
}

// TestRealFile checks the parser against a real prep file without putting it in
// the repo: PREP_FILE=/path/to/file.md go test ./internal/prep -run Real -v
func TestRealFile(t *testing.T) {
	p := os.Getenv("PREP_FILE")
	if p == "" {
		t.Skip("PREP_FILE not set")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	d := Parse(string(b))
	kinds := map[string]int{}
	subs := 0
	ids := map[string]bool{}
	for _, s := range d.Sections {
		t.Logf("section %-40q entries=%d", s.Title, len(s.Entries))
		for _, e := range s.Entries {
			kinds[e.Kind]++
			subs += len(e.Questions)
			if ids[e.ID] {
				t.Errorf("duplicate id %s", e.ID)
			}
			ids[e.ID] = true
			for _, q := range e.Questions {
				if ids[q.ID] {
					t.Errorf("duplicate id %s", q.ID)
				}
				ids[q.ID] = true
				if len(q.Blocks) == 0 {
					t.Errorf("empty question %s", q.ID)
				}
			}
			if (e.Kind == "q" || e.Kind == "advice") && len(e.Blocks) == 0 {
				t.Errorf("empty entry %s", e.ID)
			}
		}
	}
	t.Logf("kinds=%v deep-dive questions=%d rateable=%d", kinds, subs, d.Rateable())
	if os.Getenv("PREP_DUMP") != "" {
		out, _ := json.MarshalIndent(d, "", " ")
		os.WriteFile(os.Getenv("PREP_DUMP"), out, 0o600)
	}
}
