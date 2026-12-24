package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/kaitou-1412/north-star/internal/prep"
	"github.com/kaitou-1412/north-star/internal/store"
)

// Practice happens in a chat with Claude, because follow-ups must react to the
// answer. North Star picks the topic, hands over a prompt and keeps the score.

// Topic is one thing to practise: a question, or a deep-dive with several.
type Topic struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Scenario string `json:"scenario,omitempty"` // title of the scenario that opens it
	Section  string `json:"section"`
	Rating   string `json:"rating,omitempty"` // latest: again | shaky | got
	DueOn    string `json:"due_on,omitempty"`
	Due      bool   `json:"due"`
	Gap      string `json:"gap,omitempty"` // what was missing last time
}

// Name is what the user sees: the scenario if there is one, else the question.
func (t Topic) Name() string {
	if t.Scenario != "" {
		return t.Scenario
	}
	return t.Title
}

const (
	kindDrill    = "drill"     // a "what breaks?" scenario
	kindProblem  = "problem"   // a system design problem to draw
	kindDeepDive = "deep_dive" // one resume project, several questions
)

// Topics lists every rateable question in file order.
func (p Prep) Topics() []Topic {
	out := []Topic{}
	for _, sec := range p.Doc.Sections {
		for _, e := range sec.Entries {
			switch e.Kind {
			case "q":
				out = append(out, p.topic(e.ID, e.Title, e.Scenario(), sec.Title))
			case "topic":
				for _, q := range e.Questions {
					out = append(out, p.topic(q.ID, q.Title, q.Scenario(), sec.Title+" · "+e.Title))
				}
			}
		}
	}
	return out
}

func (p Prep) topic(id, title, scenario, section string) Topic {
	r := p.Reviews[id]
	return Topic{ID: id, Title: title, Scenario: scenario, Section: section, Rating: r.Rating, DueOn: r.DueOn, Due: r.Due, Gap: r.Gap}
}

var ratingRank = map[string]int{"again": 0, "shaky": 1, "got": 2}

// byNeed puts due topics first (weakest, then longest waiting), then new ones in
// file order, then whatever comes back soonest.
func byNeed(ts []Topic) {
	group := func(t Topic) int {
		switch {
		case t.Due:
			return 0
		case t.Rating == "":
			return 1
		}
		return 2
	}
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if ga, gb := group(a), group(b); ga != gb {
			return ga < gb
		} else if ga == 1 {
			return false
		} else if ga == 0 && ratingRank[a.Rating] != ratingRank[b.Rating] {
			return ratingRank[a.Rating] < ratingRank[b.Rating]
		}
		return a.DueOn < b.DueOn
	})
}

// Queue is what to practise next for one kind of session, best first.
func (p Prep) Queue(kind string) []Topic {
	out := []Topic{}
	if kind == kindDeepDive {
		for _, sec := range p.Doc.Sections {
			if !strings.HasPrefix(sec.Title, "Resume") {
				continue
			}
			for _, e := range sec.Entries {
				if e.Kind != "topic" || len(e.Questions) == 0 {
					continue
				}
				// A deep-dive needs what its neediest question needs.
				qs := make([]Topic, 0, len(e.Questions))
				for _, q := range e.Questions {
					qs = append(qs, p.topic(q.ID, q.Title, "", sec.Title))
				}
				byNeed(qs)
				t := qs[0]
				t.ID, t.Title = e.ID, e.Title
				out = append(out, t)
			}
		}
	} else {
		for _, t := range p.Topics() {
			if t.Scenario == "" {
				continue
			}
			if strings.Contains(strings.ToLower(t.Section), "practice problem") == (kind == kindProblem) {
				out = append(out, t)
			}
		}
	}
	byNeed(out)
	return out
}

// practiceKind says which session a planned task is, from its title ("" = not practice).
func practiceKind(t store.Task) string {
	title := strings.ToLower(t.Title)
	switch {
	case strings.Contains(title, "design drill"):
		return kindDrill
	case strings.HasPrefix(title, "system design problem"):
		return kindProblem
	case strings.HasPrefix(title, "resume deep-dive"):
		return kindDeepDive
	}
	return ""
}

// practiceFor gives each open practice task its own topic and the prompt to paste
// to Claude, and returns how many drills it handed out so the backlog offers the next.
func practiceFor(p Prep, tasks []HomeTask) int {
	used := map[string]int{}
	for i := range tasks {
		t := &tasks[i]
		if t.Done {
			continue
		}
		switch {
		case strings.HasPrefix(t.Source, "blank:"):
			t.Ask = askBlank(strings.TrimPrefix(t.Title, blankTitle))
			continue
		case strings.HasPrefix(t.Source, "due:"):
			t.Ask = askDue
			continue
		}
		kind := practiceKind(t.Task)
		if kind == "" {
			continue
		}
		if q := p.Queue(kind); used[kind] < len(q) {
			name := q[used[kind]].Name()
			t.Topic, t.Ask = quoted(name), askDrill(name)
			used[kind]++
		}
	}
	return used[kindDrill]
}

const (
	blankTitle = "Write your answer: "
	askDue     = "Drill me on what's due in my North Star prep."
)

func askDrill(topic string) string { return "Drill me on: " + topic }
func askBlank(title string) string {
	return "Help me fill in the blanks in my prep file for: " + title + ". Ask me for the facts, then write them in."
}

// PrepOverview is what Claude reads before a session.
type PrepOverview struct {
	File      string            `json:"file"`
	Total     int               `json:"total"`
	Confident int               `json:"confident"`
	Next      map[string]*Topic `json:"next"` // drill, problem, deep_dive
	Due       []Topic           `json:"due"`
	Gaps      []Topic           `json:"open_gaps"`     // not solid yet, with what was missing
	Blanks    []prep.Blank      `json:"blank_answers"` // the first few, resume deep-dives first
	BlankAll  int               `json:"blank_answers_total"`
}

// resumeFirst puts blanks in resume deep-dives ahead of the rest: every round asks about them.
func resumeFirst(bs []prep.Blank) []prep.Blank {
	out := append([]prep.Blank{}, bs...)
	sort.SliceStable(out, func(i, j int) bool {
		return strings.HasPrefix(out[i].Section, "Resume") && !strings.HasPrefix(out[j].Section, "Resume")
	})
	return out
}

// quoted wraps a topic in quotes, turning any quotes inside it into single ones.
func quoted(s string) string {
	return "“" + strings.NewReplacer("“", "‘", "”", "’").Replace(s) + "”"
}

// Overview sums up the bank without its text.
func (p Prep) Overview() PrepOverview {
	o := PrepOverview{File: p.Path, Total: p.Rateable, Confident: p.Confident, Next: map[string]*Topic{}, Due: []Topic{}, Gaps: []Topic{}, BlankAll: len(p.Blanks)}
	blanks := resumeFirst(p.Blanks)
	o.Blanks = blanks[:min(5, len(blanks))]
	for _, k := range []string{kindDrill, kindProblem, kindDeepDive} {
		if q := p.Queue(k); len(q) > 0 {
			t := q[0]
			o.Next[k] = &t
		}
	}
	for _, t := range p.Topics() {
		if t.Due {
			o.Due = append(o.Due, t)
		}
		if t.Gap != "" && t.Rating != "got" {
			o.Gaps = append(o.Gaps, t)
		}
	}
	byNeed(o.Due)
	return o
}

// Search returns the questions whose title, scenario or section holds every word.
func (p Prep) Search(query string) []Topic {
	words := strings.Fields(strings.ToLower(query))
	out := []Topic{}
	for _, t := range p.Topics() {
		hay := strings.ToLower(t.Title + " " + t.Scenario + " " + t.Section)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(hay, strings.Trim(w, "“”\"'‘’.,:?!"))
		}
		if ok {
			out = append(out, t)
		}
	}
	return out
}

// PrepText is one question with its answer and follow-ups as Markdown.
type PrepText struct {
	Topic
	Text string `json:"text"`
}

// Read returns a question, or every question of a deep-dive, by id.
func (p Prep) Read(id string) ([]PrepText, error) {
	for _, sec := range p.Doc.Sections {
		for _, e := range sec.Entries {
			if e.ID == id && e.Kind == "q" {
				return []PrepText{{p.topic(e.ID, e.Title, e.Scenario(), sec.Title), e.Markdown()}}, nil
			}
			var out []PrepText
			for _, q := range e.Questions {
				if e.ID == id || q.ID == id {
					out = append(out, PrepText{p.topic(q.ID, q.Title, q.Scenario(), sec.Title+" · "+e.Title), q.Markdown()})
				}
			}
			if len(out) > 0 {
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("no question %q in the prep file (find ids with get_prep and a query)", id)
}

// CheckRatings makes sure every rate_question names a question in the prep file.
func CheckRatings(ctx context.Context, s *store.Store, files *PrepFiles, actions []store.Action) error {
	var known map[string]bool
	for i, a := range actions {
		if a.Type != "rate_question" {
			continue
		}
		if known == nil {
			p, err := BuildPrep(ctx, s, files)
			if err != nil {
				return err
			}
			known = map[string]bool{}
			for _, t := range p.Topics() {
				known[t.ID] = true
			}
		}
		if !known[a.EntryID] {
			return fmt.Errorf("action %d (rate_question): no question %q in the prep file (find ids with get_prep)", i, a.EntryID)
		}
	}
	return nil
}
