// Package app builds the screens' data from the store: Next up, the briefing,
// the career page. It holds the product rules; the store only reads and writes.
package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/kaitou-1412/north-star/internal/store"
)

// HomeTask is a task as the Home screen shows it.
type HomeTask struct {
	store.Task
	IsNext bool   `json:"is_next"`
	Est    string `json:"est"`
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
	Targets    []store.Target   `json:"targets"`
	Inbox      *store.InboxItem `json:"inbox"`
	CanPlanDay bool             `json:"can_plan_day"`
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
func BuildHome(ctx context.Context, s *store.Store) (Home, error) {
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
		Targets:   targets,
		Inbox:     inbox,
		Tasks:     []HomeTask{},
		Total:     len(tasks),
	}
	next := PickNext(tasks)
	planned, left := 0, 0
	for _, t := range tasks {
		planned += t.EstMin
		if t.Done {
			h.DoneCount++
		} else {
			left += t.EstMin
		}
		ht := HomeTask{Task: t, Est: FormatMinutes(t.EstMin), IsNext: next != nil && t.ID == next.ID}
		h.Tasks = append(h.Tasks, ht)
		if ht.IsNext {
			cp := ht
			h.Next = &cp
		}
	}
	h.Planned = FormatMinutes(planned)
	h.CanPlanDay = len(tasks) == 0
	h.Summary = summary(len(tasks), h.DoneCount, left, apps, today)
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
	Goal       string                         `json:"goal"`
	Funnel     map[string]int                 `json:"funnel"`
	Open       int                            `json:"open"`
	Needs      []NeedsItem                    `json:"needs"`
	Groups     map[string][]store.Application `json:"groups"`
	Milestones []store.Milestone              `json:"milestones"`
	Routine    []store.RoutineItem            `json:"routine"`
	Targets    []store.Target                 `json:"targets"`
}

// BuildCareer assembles the Career screen.
func BuildCareer(ctx context.Context, s *store.Store) (Career, error) {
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
	goal, _ := s.Setting(ctx, "goal", "")
	c := Career{
		Goal:       goal,
		Funnel:     map[string]int{"drafted": 0, "applied": 0, "interviewing": 0, "offer": 0},
		Needs:      []NeedsItem{},
		Groups:     map[string][]store.Application{},
		Milestones: ms,
		Routine:    rt,
		Targets:    tg,
		Open:       len(apps),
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
	return c, nil
}
