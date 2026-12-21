package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

// GoalGlance is one "How far you are" row on Home.
type GoalGlance struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	When    string   `json:"when"`
	Segs    []string `json:"segs"` // on | off | done | proof | learning
	Measure string   `json:"measure"`
	Href    string   `json:"href"`
}

// Glance builds a row per goal, recomputed on every load, plus one for the areas that open later.
func Glance(ctx context.Context, s *store.Store, apps []store.Application) []GoalGlance {
	out := []GoalGlance{}
	gs, err := s.Goals(ctx)
	if err != nil {
		return out
	}
	now := s.Now()
	for _, g := range gs {
		row := GoalGlance{Key: g.Key, Title: GoalShort(g.Title), Href: "/career"}
		switch g.Measure {
		case "stage":
			best, open, interviewing := -1, 0, 0
			for _, a := range apps {
				open++
				if a.Stage == "interviewing" {
					interviewing++
				}
				best = max(best, stageIndex(a.Stage))
			}
			for i := 0; i < len(stageNames); i++ {
				row.Segs = append(row.Segs, map[bool]string{true: "on", false: "off"}[i <= best])
			}
			furthest := "nothing sent yet"
			if best >= 0 {
				furthest = stageNames[best]
			}
			ivs := "1 interview in progress"
			if interviewing > 1 {
				ivs = fmt.Sprintf("%d interviews in progress", interviewing)
			}
			row.Measure = fmt.Sprintf("Furthest stage: %s. %s, %d applications open.", furthest, ivs, open)
			if interviewing == 0 {
				row.Measure = fmt.Sprintf("Furthest stage: %s. %d applications open.", furthest, open)
			}
		case "proof":
			row.Href = "/ai"
			items, _ := s.Learning(ctx, g.Key)
			row.Segs = LearningSegments(items)
			proven, proof := 0, ""
			for _, it := range items {
				if it.Status == "done" {
					proven++
				}
				if it.Status == "proof" && proof == "" {
					proof = it.Title
				}
			}
			row.Measure = fmt.Sprintf("%d of %d proven.", proven, len(items))
			if proof != "" {
				if p, ok := s.ProjectForLearning(ctx, firstProofKey(items)); ok {
					row.Measure += " " + proof + " needs its proof: the " + strings.ToLower(p.Name) + "."
				} else {
					row.Measure += " " + proof + " needs its proof."
				}
			}
		default:
			continue
		}
		row.When = goalWhenShort(g.TargetDate, g.Status, now)
		out = append(out, row)
	}
	days := s.CareerDays(ctx)
	out = append(out, GoalGlance{Key: "later", Title: "Health and Finances", When: "Later", Href: "/health",
		Segs: []string{"off"}, Measure: fmt.Sprintf("Open after 21 days of using Career: day %d of 21.", min(days, 21))})
	return out
}

var stageNames = []string{"Drafted", "Applied", "Interviewing", "Offer"}

func firstProofKey(items []store.LearningItem) string {
	for _, it := range items {
		if it.Status == "proof" {
			return it.Key
		}
	}
	return ""
}

func goalWhenShort(target, status string, now time.Time) string {
	if target != "" {
		if t, err := time.ParseInLocation("2006-01-02", target, now.Location()); err == nil {
			d := int(t.Sub(now).Hours()/24) + 1
			if d >= 0 {
				return fmt.Sprintf("%d days left", d)
			}
			return "Past its date"
		}
	}
	if status == "soon" {
		return "Not started"
	}
	return ""
}

// taskGoal says which goal a task moves and what it moves.
func taskGoal(t store.Task, names map[string]string, labels map[string]string) (string, string) {
	goal := names["offer"]
	switch {
	case strings.Contains(t.Area, "AI engineering"):
		goal = names["ai"]
	case strings.HasPrefix(t.Area, "Life"):
		goal = "All goals"
	case !strings.HasPrefix(t.Area, "Career"):
		goal = t.Area
	}
	if goal == "" {
		goal = "Career"
	}
	moves := t.Why
	if t.MetricKey != "" && labels[t.MetricKey] != "" {
		amount := t.MetricAmount
		if amount == 0 {
			amount = 1
		}
		moves = fmt.Sprintf("%s +%g", labels[t.MetricKey], amount)
	}
	return goal, moves
}
