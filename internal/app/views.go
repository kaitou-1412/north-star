// Package app builds the screens' data from the store: Next up, the briefing,
// the career page. It holds the product rules; the store only reads and writes.
package app

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

// HomeTask is a task as the Home screen shows it.
type HomeTask struct {
	store.Task
	IsNext bool   `json:"is_next"`
	Est    string `json:"est"`
	Goal   string `json:"goal"`  // the goal it moves
	Moves  string `json:"moves"` // what it moves, e.g. "DSA problems +2"
}

// Home is everything the Home screen needs.
type Home struct {
	DateLabel  string           `json:"date_label"`
	Greeting   string           `json:"greeting"`
	Summary    string           `json:"summary"`
	Next       *HomeTask        `json:"next"`
	DoneCount  int              `json:"done_count"`
	Total      int              `json:"total"`
	Planned    string           `json:"planned"`
	Tasks      []HomeTask       `json:"tasks"`
	Targets    []TargetPace     `json:"targets"`
	Inbox      *store.InboxItem `json:"inbox"`
	CanPlanDay bool             `json:"can_plan_day"`

	LeftMin     int    `json:"left_min"`   // estimates of open tasks
	FreeMin     int    `json:"free_min"`   // time still free for tasks today
	BudgetMin   int    `json:"budget_min"` // today's routine budget before adjustments
	AdjustMin   int    `json:"adjust_min"` // today's change from the routine budget
	StopBy      string `json:"stop_by"`    // HH:MM
	FitText     string `json:"fit_text"`   // "3 h 55 min left, 3 h free · 55 min won't fit"
	Over        bool   `json:"over"`       // more work than time
	NextTooLong bool   `json:"next_too_long"`
	DayName     string `json:"day_name"`

	SpareMin int          `json:"spare_min"` // free time beyond what's planned
	Goals    []GoalGlance `json:"goals"`     // How far you are
	Backlog  []Step       `json:"backlog"`   // ranked next steps (Keep going); Next up uses the first when the plan is done
}

// TargetPace is a weekly target with where the plan says it should be today.
type TargetPace struct {
	store.Target
	Expected float64 `json:"expected"`  // by the end of today
	Pace     string  `json:"pace"`      // "On pace", "2 behind today's pace", ...
	Tone     string  `json:"pace_tone"` // good | warn | muted
	Unit     string  `json:"unit"`      // "" or " h"
}

// Pace works out where a target should be by the end of today. The goal is
// spread evenly over the target's days (Monday to Sunday).
func Pace(t store.Target, today time.Weekday) TargetPace {
	tp := TargetPace{Target: t, Tone: "muted"}
	if strings.Contains(strings.ToLower(t.Label), "hour") {
		tp.Unit = " h"
	}
	mask := t.Days & 127
	if mask == 0 {
		mask = 127
	}
	order := []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}
	planned, elapsed, lastPlanned := 0, 0, time.Monday
	var first time.Weekday = -1
	passedToday := false
	for _, d := range order {
		on := mask&(1<<int(d)) != 0
		if on {
			planned++
			lastPlanned = d
			if first < 0 {
				first = d
			}
			if !passedToday {
				elapsed++
			}
		}
		if d == today {
			passedToday = true
		}
	}
	if planned > 0 {
		tp.Expected = math.Round(t.Goal*float64(elapsed)/float64(planned)*10) / 10
	}
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	switch {
	case t.Value >= t.Goal:
		tp.Pace, tp.Tone = "Done for the week", "good"
	case tp.Expected == 0:
		tp.Pace = "Planned from " + first.String()
	case t.Value >= tp.Expected:
		tp.Pace, tp.Tone = "On pace", "good"
	default:
		gap := num(math.Ceil((tp.Expected-t.Value)*10) / 10)
		tp.Tone = "warn"
		if today == lastPlanned || today == time.Sunday {
			tp.Pace = gap + tp.Unit + " left, last day of the week"
		} else {
			tp.Pace = gap + tp.Unit + " behind today's pace"
		}
	}
	return tp
}

// minutesUntil returns minutes from now until hh:mm today (0 if past or unparsable).
func minutesUntil(now time.Time, hhmm string) (int, bool) {
	t, err := time.ParseInLocation("15:04", hhmm, now.Location())
	if err != nil {
		return 0, false
	}
	stop := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	return max(0, int(stop.Sub(now).Minutes())), true
}

// FormatMinutes renders 95 as "1 h 35 min".
func FormatMinutes(m int) string {
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

// PickNext chooses the task to do now: the first open task in plan order that
// wasn't pushed back, else the one pushed back longest ago.
func PickNext(tasks []store.Task) *store.Task {
	var skipped []store.Task
	for _, t := range tasks {
		if t.Done {
			continue
		}
		if !t.Skipped {
			t := t
			return &t
		}
		skipped = append(skipped, t)
	}
	if len(skipped) == 0 {
		return nil
	}
	sort.SliceStable(skipped, func(i, j int) bool { return skipped[i].SkippedAt < skipped[j].SkippedAt })
	return &skipped[0]
}

func greeting(hour int) string {
	switch {
	case hour < 12:
		return "Good morning"
	case hour < 17:
		return "Good afternoon"
	default:
		return "Good evening"
	}
}

func firstName(display string) string {
	f := strings.Fields(display)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// BuildHome assembles the Home screen.
func BuildHome(ctx context.Context, s *store.Store, files *PrepFiles) (Home, error) {
	now := s.Now()
	today := s.Today()
	tasks, err := s.TasksOn(ctx, today)
	if err != nil {
		return Home{}, err
	}
	apps, err := s.Applications(ctx)
	if err != nil {
		return Home{}, err
	}
	targets, err := s.TargetsThisWeek(ctx)
	if err != nil {
		return Home{}, err
	}
	inbox, err := s.LatestOpenInbox(ctx)
	if err != nil {
		return Home{}, err
	}
	name, _ := s.Setting(ctx, "display_name", "")

	h := Home{
		DateLabel: now.Format("Monday, 2 January"),
		Greeting:  strings.TrimSuffix(greeting(now.Hour())+", "+firstName(name), ", "),
		Inbox:     inbox,
		Tasks:     []HomeTask{},
		Targets:   []TargetPace{},
		Total:     len(tasks),
		DayName:   now.Weekday().String(),
	}
	for _, t := range targets {
		h.Targets = append(h.Targets, Pace(t, now.Weekday()))
	}
	gs, _ := s.Goals(ctx)
	names := goalNames(gs)
	labels := map[string]string{}
	for _, t := range targets {
		labels[t.Key] = t.Label
	}
	next := PickNext(tasks)
	planned, left, doneMin := 0, 0, 0
	for _, t := range tasks {
		planned += t.EstMin
		if t.Done {
			h.DoneCount++
			doneMin += t.EstMin
		} else {
			left += t.EstMin
		}
		ht := HomeTask{Task: t, Est: FormatMinutes(t.EstMin), IsNext: next != nil && t.ID == next.ID}
		ht.Goal, ht.Moves = taskGoal(t, names, labels)
		h.Tasks = append(h.Tasks, ht)
		if ht.IsNext {
			cp := ht
			h.Next = &cp
		}
	}
	h.Planned = FormatMinutes(planned)
	h.CanPlanDay = len(tasks) == 0
	h.BudgetMin = s.TimeBudget(ctx).For(now.Weekday())
	adj, _ := s.Setting(ctx, "adjust:"+today, "0")
	h.AdjustMin, _ = strconv.Atoi(adj)
	h.StopBy, _ = s.Setting(ctx, "stop_by", "22:30")
	h.LeftMin = left
	h.FreeMin = max(0, h.BudgetMin+h.AdjustMin-doneMin)
	if until, ok := minutesUntil(now, h.StopBy); ok && until < h.FreeMin {
		h.FreeMin = until
	}
	h.Over = left > h.FreeMin
	switch {
	case len(tasks) == 0:
		h.FitText = FormatMinutes(h.FreeMin) + " free today"
	case left == 0:
		h.FitText = "Nothing left today"
	default:
		free := FormatMinutes(h.FreeMin)
		if h.FreeMin == 0 {
			free = "no time"
		}
		h.FitText = FormatMinutes(left) + " left, " + free + " free"
		if h.Over {
			h.FitText += " · " + FormatMinutes(left-h.FreeMin) + " won't fit"
		}
	}
	h.NextTooLong = h.Next != nil && h.Next.EstMin > h.FreeMin
	h.Summary = summary(len(tasks), h.DoneCount, left, apps, today)
	h.SpareMin = max(0, h.FreeMin-left)
	h.Goals = Glance(ctx, s, apps)
	if h.Backlog, err = Backlog(ctx, s, files, h.SpareMin); err != nil {
		return Home{}, err
	}
	return h, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func summary(total, done, leftMin int, apps []store.Application, today string) string {
	var parts []string
	switch {
	case total == 0:
		parts = append(parts, "Nothing planned yet today.")
	case done == total:
		parts = append(parts, "Everything for today is done.")
	default:
		parts = append(parts, fmt.Sprintf("%d of %d tasks left, about %s.", total-done, total, FormatMinutes(leftMin)))
	}
	interviewing, due := 0, 0
	for _, a := range apps {
		if a.Stage == "interviewing" {
			interviewing++
		}
		if store.NeedsYou(a, today) {
			due++
		}
	}
	var p []string
	if interviewing > 0 {
		p = append(p, plural(interviewing, "interview in progress", "interviews in progress"))
	}
	if due > 0 {
		p = append(p, plural(due, "follow-up due", "follow-ups due"))
	}
	if len(p) > 0 {
		parts = append(parts, strings.ToUpper(p[0][:1])+strings.Join(p, " and ")[1:]+".")
	}
	return strings.Join(parts, " ")
}

// NeedsItem is a pipeline action that is due.
type NeedsItem struct {
	store.Application
	Due string `json:"due"` // Today | Overdue | No date
}

// Career is everything the Career screen needs.
type Career struct {
	Goal         string                         `json:"goal"`
	Funnel       map[string]int                 `json:"funnel"`
	Open         int                            `json:"open"`
	Needs        []NeedsItem                    `json:"needs"`
	Groups       map[string][]store.Application `json:"groups"`
	Closed       []store.Application            `json:"closed"`
	ResponseLine string                         `json:"response_line"`
	Milestones   []MilestoneView                `json:"milestones"`
	Routine      []store.RoutineItem            `json:"routine"`
	Budget       store.Budget                   `json:"budget"`
	Targets      []store.Target                 `json:"targets"`
	Goals        []GoalView                     `json:"goals"`
}

// MilestoneView is a milestone with where its number comes from.
type MilestoneView struct {
	store.Milestone
	SourceText string `json:"source_text"`
	CanAdd     bool   `json:"can_add"`
	Href       string `json:"href,omitempty"`
	LinkLabel  string `json:"link_label,omitempty"`
}

// GoalView is a goal with its honest measure, what moves it, and the next action.
type GoalView struct {
	store.Goal
	When       string       `json:"when"`        // "by 28 Feb 2027 · 10 weeks left"
	StageIndex int          `json:"stage_index"` // stage: furthest stage reached (0 drafted .. 3 offer)
	Proven     int          `json:"proven"`      // proof: items with proof
	ProofDue   int          `json:"proof_due"`   // proof: items finished but not proven
	Learning   int          `json:"learning"`    // proof: items in progress
	Total      int          `json:"total"`
	Drivers    []GoalDriver `json:"drivers"`
	Next       string       `json:"next"`
	NextHref   string       `json:"next_href"`
	Segments   []string     `json:"segments"` // proof: one status per item, done first
}

// GoalDriver is one thing that moves a goal, with its current count.
type GoalDriver struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Of    float64 `json:"of"`
	Href  string  `json:"href"`
	Note  string  `json:"note"`
}

var openStages = []string{"drafted", "applied", "interviewing", "offer"}

func stageIndex(st string) int {
	for i, v := range openStages {
		if v == st {
			return i
		}
	}
	return -1
}

// goalWhen renders a target date as "by 28 Feb 2027 · 10 weeks left".
func goalWhen(target string, now time.Time) string {
	if target == "" {
		return ""
	}
	t, err := time.ParseInLocation("2006-01-02", target, now.Location())
	if err != nil {
		return ""
	}
	s := "by " + t.Format("2 Jan 2006")
	days := int(math.Ceil(t.Sub(now).Hours() / 24))
	switch {
	case days < 0:
		s += " · passed"
	case days < 14:
		s += " · " + plural(days, "day left", "days left")
	default:
		s += " · " + plural(days/7, "week left", "weeks left")
	}
	return s
}

// LearningNext names the next action on a learning path: ship proof first,
// then keep going, then start the next item.
func LearningNext(items []store.LearningItem) string {
	for _, it := range items {
		if it.Status == "proof" {
			p := it.Project
			if p != "" {
				p = strings.ToLower(p[:1]) + p[1:]
			}
			return "Ship the proof for " + it.Title + ": " + p + "."
		}
	}
	for _, it := range items {
		if it.Status == "learning" {
			return "Keep going with " + it.Title + "."
		}
	}
	for _, it := range items {
		if it.Status == "planned" {
			return "Start " + it.Title + "."
		}
	}
	if len(items) == 0 {
		return "Add the courses and books for this path."
	}
	return "Every item is proven. Time to pick the next path."
}

// LearningSegments orders item statuses done, proof, learning, planned for the progress bar.
func LearningSegments(items []store.LearningItem) []string {
	rank := map[string]int{"done": 0, "proof": 1, "learning": 2, "planned": 3}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Status)
	}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i]] < rank[out[j]] })
	return out
}

// BuildCareer assembles the Career screen.
func BuildCareer(ctx context.Context, s *store.Store, files *PrepFiles) (Career, error) {
	today := s.Today()
	apps, err := s.Applications(ctx)
	if err != nil {
		return Career{}, err
	}
	ms, err := s.Milestones(ctx)
	if err != nil {
		return Career{}, err
	}
	rt, err := s.Routine(ctx)
	if err != nil {
		return Career{}, err
	}
	tg, err := s.TargetsThisWeek(ctx)
	if err != nil {
		return Career{}, err
	}
	closed, err := s.ClosedApplications(ctx)
	if err != nil {
		return Career{}, err
	}
	goal, _ := s.Setting(ctx, "goal", "")
	c := Career{
		Goal:       goal,
		Funnel:     map[string]int{"drafted": 0, "applied": 0, "interviewing": 0, "offer": 0},
		Needs:      []NeedsItem{},
		Groups:     map[string][]store.Application{},
		Closed:     closed,
		Milestones: []MilestoneView{},
		Routine:    rt,
		Budget:     s.TimeBudget(ctx),
		Targets:    tg,
		Open:       len(apps),
		Goals:      []GoalView{},
	}
	counts, prepGot, prepAll := prepCounts(ctx, s, files)
	for _, m := range ms {
		v := MilestoneView{Milestone: m}
		switch m.Kind {
		case "project":
			// Counted from the project's PLAN.md; the file is the only record.
			if pr, err := s.ProjectByKey(ctx, m.Source); err == nil {
				pv := BuildProject(ctx, s, pr)
				v.Value, v.Total = float64(pv.Progress.ChaptersDone), float64(pv.Progress.Chapters)
				if !pv.HasPlan {
					v.Total = m.Total
				}
			}
			v.SourceText = "Read from PLAN.md: a chapter counts when all its Done when boxes are ticked"
			v.Href, v.LinkLabel = "/projects/"+m.Source, "Open project"
		case "prep":
			n := counts[m.Source]
			v.Value, v.Total = float64(n[0]), float64(n[1])
			if n[1] == 0 {
				v.Total = m.Total
			}
			v.SourceText = "Counts Got it answers in Interview prep"
		case "fixed":
			v.SourceText = "Finished"
			if m.Value < m.Total {
				v.SourceText = m.Note
			}
		default:
			v.CanAdd = m.Value < m.Total
			v.SourceText = "Press + after each " + m.Unit
			if m.Unit == "" {
				v.SourceText = "Press + to log progress"
			}
			if m.Note != "" && !strings.HasPrefix(m.Note, fmt.Sprintf("%g of", m.Value)) && m.Note != "Not started" {
				v.SourceText = m.Note + " · " + v.SourceText
			}
		}
		c.Milestones = append(c.Milestones, v)
	}
	sent, replied := 0, 0
	for _, a := range append(append([]store.Application{}, apps...), closed...) {
		if a.Stage == "drafted" {
			continue
		}
		sent++
		if a.Stage == "interviewing" || a.Stage == "offer" || a.CloseReason == "rejected" {
			replied++
		}
	}
	if sent >= 10 {
		c.ResponseLine = fmt.Sprintf("Response rate %d%%: %d of %d sent applications got a reply.", int(math.Round(float64(replied)*100/float64(sent))), replied, sent)
	} else {
		c.ResponseLine = fmt.Sprintf("Response rate appears after 10 sent applications (%d so far). Closed ones still count.", sent)
	}
	goals, err := s.Goals(ctx)
	if err != nil {
		return Career{}, err
	}
	now := s.Now()
	for _, g := range goals {
		if g.Area != "career" {
			continue
		}
		gv := GoalView{Goal: g, When: goalWhen(g.TargetDate, now), Drivers: []GoalDriver{}, Segments: []string{}}
		switch g.Measure {
		case "stage":
			gv.StageIndex = -1
			for _, a := range append(append([]store.Application{}, apps...), closed...) {
				gv.StageIndex = max(gv.StageIndex, stageIndex(a.Stage))
			}
			for _, t := range tg {
				gv.Drivers = append(gv.Drivers, GoalDriver{Label: t.Label, Value: t.Value, Of: t.Goal, Href: "/", Note: "this week"})
			}
			if prepAll > 0 {
				gv.Drivers = append(gv.Drivers, GoalDriver{Label: "Interview prep, confident", Value: float64(prepGot), Of: float64(prepAll), Href: "/prep"})
			}
			gv.Next = "Nothing waiting on you. Practise a due question or add an application."
			gv.NextHref = "#needs-h"
		case "proof":
			items, err := s.Learning(ctx, g.Key)
			if err != nil {
				return Career{}, err
			}
			courses, books := [2]int{}, [2]int{}
			for _, it := range items {
				switch it.Status {
				case "done":
					gv.Proven++
				case "proof":
					gv.ProofDue++
				case "learning":
					gv.Learning++
				}
				p := &books
				if it.Kind == "course" {
					p = &courses
				}
				p[1]++
				if it.Status == "done" {
					p[0]++
				}
			}
			gv.Total = len(items)
			gv.Segments = LearningSegments(items)
			gv.Drivers = append(gv.Drivers,
				GoalDriver{Label: "Courses, proven", Value: float64(courses[0]), Of: float64(courses[1]), Href: "/ai"},
				GoalDriver{Label: "Books, proven", Value: float64(books[0]), Of: float64(books[1]), Href: "/ai"})
			gv.Next = LearningNext(items)
			gv.NextHref = "/ai"
		}
		c.Goals = append(c.Goals, gv)
	}
	for _, a := range apps {
		c.Funnel[a.Stage]++
		c.Groups[a.Stage] = append(c.Groups[a.Stage], a)
		if store.NeedsYou(a, today) {
			due := "Today"
			switch {
			case a.NextDate == "":
				due = "No date"
			case a.NextDate < today:
				due = "Overdue"
			}
			c.Needs = append(c.Needs, NeedsItem{Application: a, Due: due})
		}
	}
	rank := map[string]int{"Overdue": 0, "Today": 1, "No date": 2}
	sort.SliceStable(c.Needs, func(i, j int) bool { return rank[c.Needs[i].Due] < rank[c.Needs[j].Due] })
	for i := range c.Goals {
		if c.Goals[i].Measure == "stage" && len(c.Needs) > 0 {
			n := c.Needs[0]
			act := n.NextAction
			if act != "" {
				act = strings.ToLower(act[:1]) + act[1:]
			}
			c.Goals[i].Next = n.Company + ": " + act
		}
	}
	return c, nil
}
