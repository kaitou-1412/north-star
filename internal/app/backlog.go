package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

// Step is one next step from the backlog: something that moves a goal, ready to add to today.
type Step struct {
	ID           string  `json:"id"` // stable, e.g. followup:12, chapter:workflow-engine:1
	Title        string  `json:"title"`
	Area         string  `json:"area"`
	Goal         string  `json:"goal"`  // short goal name it moves
	Moves        string  `json:"moves"` // what it moves, e.g. "Design answers out loud +2"
	Why          string  `json:"why"`   // why now
	Min          int     `json:"min"`
	Est          string  `json:"est"`
	MetricKey    string  `json:"metric_key,omitempty"`
	MetricAmount float64 `json:"metric_amount,omitempty"`
	Kind         string  `json:"kind"` // career | prep | ring | project | ai: the top 3 mix sources
	rank         int
	about        string // a course or book: any task today that starts with its title covers this step
}

// goalNames maps a goal key to its short name ("Senior offer").
func goalNames(gs []store.Goal) map[string]string {
	out := map[string]string{"": "All goals"}
	for _, g := range gs {
		out[g.Key] = GoalShort(g.Title)
	}
	return out
}

func dueWord(date, today, tomorrow string) string {
	switch {
	case date == "" || date < today:
		return "Overdue"
	case date == today:
		return "Due today"
	case date == tomorrow:
		return "Due tomorrow"
	}
	return "Due " + date
}

// Backlog collects next steps from every source and ranks them: due soon and live
// interviews first, the offer (it has a deadline) before longer goals, then whatever
// ring is furthest behind; steps that fit the free time lead, and the top 3 come from
// different sources. Steps already pulled into today are left out.
func Backlog(ctx context.Context, s *store.Store, files *PrepFiles, freeMin int) ([]Step, error) {
	now := s.Now()
	today := s.Today()
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	gs, err := s.Goals(ctx)
	if err != nil {
		return nil, err
	}
	names := goalNames(gs)
	offer, ai := names["offer"], names["ai"]
	if offer == "" {
		offer = "Career"
	}
	if ai == "" {
		ai = "AI engineering"
	}
	offerBoost := 0
	for _, g := range gs {
		if g.Key == "offer" && g.TargetDate != "" {
			if t, err := time.ParseInLocation("2006-01-02", g.TargetDate, now.Location()); err == nil && t.Sub(now) < 90*24*time.Hour {
				offerBoost = 10
			}
		}
	}
	var steps []Step
	add := func(st Step) {
		if st.Goal == offer {
			st.rank += offerBoost
		}
		steps = append(steps, st)
	}

	// Career: follow-ups and applications that are due.
	apps, err := s.Applications(ctx)
	if err != nil {
		return nil, err
	}
	interviewing := false
	for _, a := range apps {
		if a.Stage == "interviewing" {
			interviewing = true
		}
		if a.NextAction == "" || (a.NextDate != "" && a.NextDate > tomorrow) {
			continue
		}
		when := dueWord(a.NextDate, today, tomorrow)
		rank := 100
		if when == "Overdue" {
			rank = 105
		} else if when == "Due tomorrow" {
			rank = 80
		}
		title := a.Company + ": " + lowerFirst(a.NextAction)
		min := 10
		if a.Stage == "drafted" {
			title, min = "Submit the "+a.Company+" application", 45
		}
		add(Step{ID: fmt.Sprintf("app:%d", a.ID), Title: title, Area: "Career · Applications", Goal: offer,
			Moves: "Applications and follow-ups +1", Why: when, Min: min, MetricKey: "apps", MetricAmount: 1, Kind: "career", rank: rank})
	}

	todayTasks, err := s.TasksOn(ctx, today)
	if err != nil {
		return nil, err
	}
	// Prep, practised with Claude: blank answers (resume deep-dives first), then what's due.
	nextDrill := ""
	if p, err := BuildPrep(ctx, s, files); err == nil {
		mine := make([]HomeTask, len(todayTasks))
		for i, t := range todayTasks {
			mine[i].Task = t
		}
		if q, n := p.Queue(kindDrill), practiceFor(p, mine); n < len(q) {
			nextDrill = q[n].Name()
		}
		blanks := resumeFirst(p.Blanks)
		if len(blanks) > 0 {
			b := blanks[0]
			rank := 70
			why := fmt.Sprintf("%d answers still need your facts", len(blanks))
			if interviewing {
				rank, why = 85, why+"; you're interviewing"
			}
			add(Step{ID: "blank:" + b.ID, Title: blankTitle + b.Title, Area: "Career · Interview prep", Goal: offer,
				Moves: "Interview prep: fills a blank answer", Why: why, Min: 20, Kind: "prep", rank: rank})
		}
		if p.DueCount > 0 {
			add(Step{ID: "due:" + today, Title: "Practise what’s due, with Claude", Area: "Career · Interview prep", Goal: offer,
				Moves: "Interview prep: keeps answers fresh", Why: plural(p.DueCount, "answer is", "answers are") + " due", Min: min(30, 10*p.DueCount), Kind: "prep", rank: 75})
		}
	}

	// Weekly rings that are behind the routine's pace.
	targets, err := s.TargetsThisWeek(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		tp := Pace(t, now.Weekday())
		behind := tp.Expected - t.Value
		if behind < 1 {
			continue
		}
		var st Step
		switch t.Key {
		case "dsa":
			st = Step{Title: "Solve 2 timed DSA problems", Min: 60, MetricAmount: 2}
		case "design":
			st = Step{Title: "“What breaks?” design drill, out loud", Min: 15, MetricAmount: 1}
		default:
			continue // applications come from the pipeline, project hours from projects
		}
		st.ID, st.Area, st.Goal, st.MetricKey, st.Kind = "ring:"+t.Key+":"+today, "Career · Prep", offer, t.Key, "ring"
		st.Moves = fmt.Sprintf("%s +%g", t.Label, st.MetricAmount)
		st.Why = fmt.Sprintf("%g behind this week's pace", behind)
		if t.Key == "design" && nextDrill != "" {
			st.Why = "Next: " + quoted(nextDrill) + " · " + st.Why
		}
		st.rank = 60 + int(behind)*2
		add(st)
	}

	// Projects: the next chapter of the first System project with a plan; a plan to write for a proof project.
	projects, err := BuildProjects(ctx, s)
	if err != nil {
		return nil, err
	}
	chapterDone := false
	for _, pv := range projects {
		switch {
		case pv.HasPlan && pv.Now != nil && !chapterDone && pv.Category == "system":
			chapterDone = true
			add(Step{ID: fmt.Sprintf("chapter:%s:%d", pv.Key, pv.Now.N), Title: fmt.Sprintf("%s, Chapter %d: %s", pv.Name, pv.Now.N, pv.Now.Title),
				Area: "Career · Project", Goal: orDefault(names[pv.GoalKey], offer), Moves: fmt.Sprintf("Project hours +2, %s %d of %d", strings.ToLower(pv.Name), pv.Progress.ChaptersDone+1, pv.Progress.Chapters),
				Why: "Next chapter of your System project", Min: 120, MetricKey: "project", MetricAmount: 2, Kind: "project", rank: 40})
		case !pv.HasPlan && pv.ProofFor != "":
			add(Step{ID: "plan:" + pv.Key, Title: "Draft PLAN.md for the " + strings.ToLower(pv.Name), Area: "Career · AI engineering", Goal: ai,
				Moves: "Unblocks " + pv.ProofTitle + "’s proof", Why: "You’ve finished it; this is its proof", Min: 30, Kind: "project", rank: 20})
		}
	}

	// AI path: a session of what's in progress, else the first step.
	if items, err := s.Learning(ctx, "ai"); err == nil {
		learning := false
		for _, it := range items {
			if it.Status == "learning" {
				learning = true
				add(Step{ID: "learn:" + it.Key + ":" + today, Title: it.Title + ": one session", Area: "Career · AI engineering", Goal: ai, about: it.Title,
					Moves: "AI path: keeps " + it.Title + " moving", Why: "In progress", Min: 60, Kind: "ai", rank: 30})
			}
		}
		if it := LearningNextItem(items); !learning && it != nil && it.Status == "planned" {
			title := "Start " + it.Title
			if it.Kind == "book" {
				title = "Read " + it.Title + " for 30 minutes"
			}
			add(Step{ID: "start:" + it.Key, Title: title, Area: "Career · AI engineering", Goal: ai, about: it.Title,
				Moves: "AI path: next step", Why: "Nothing on the AI path is in progress", Min: 30, Kind: "ai", rank: 25})
		}
	}

	// Leave out what's already in today, then rank.
	kept := steps[:0]
	for _, st := range steps {
		if !s.HasSourceOn(ctx, today, st.ID) && !planned(todayTasks, st) {
			st.Est = FormatMinutes(st.Min)
			kept = append(kept, st)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].rank > kept[j].rank })
	room := max(freeMin, 20)
	var fits, later []Step
	for _, st := range kept {
		if st.Min <= room {
			fits = append(fits, st)
		} else {
			later = append(later, st)
		}
	}
	// Mix sources only among steps that fit; the rest follow by urgency.
	return append(mixTop(fits, 3), later...), nil
}

// planned reports whether today already has this step, added by hand or by Claude.
func planned(tasks []store.Task, st Step) bool {
	for _, t := range tasks {
		if st.Kind != "ring" && strings.EqualFold(t.Title, st.Title) {
			return true
		}
		if st.about != "" && strings.HasPrefix(t.Title, st.about) {
			return true
		}
	}
	return false
}

// mixTop reorders so the first n come from different sources where possible.
func mixTop(steps []Step, n int) []Step {
	var top, rest []Step
	seen := map[string]bool{}
	for _, st := range steps {
		if len(top) < n && !seen[st.Kind] {
			seen[st.Kind] = true
			top = append(top, st)
		} else {
			rest = append(rest, st)
		}
	}
	return append(top, rest...)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// FindStep returns the backlog step with id, ignoring how much time is free.
func FindStep(ctx context.Context, s *store.Store, files *PrepFiles, id string) (Step, bool) {
	steps, err := Backlog(ctx, s, files, 24*60)
	if err != nil {
		return Step{}, false
	}
	for _, st := range steps {
		if st.ID == id {
			return st, true
		}
	}
	return Step{}, false
}
