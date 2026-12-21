package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kaitou-1412/north-star/internal/plan"
	"github.com/kaitou-1412/north-star/internal/store"
)

// ProjectLink is one "Connected to" row on a project page.
type ProjectLink struct {
	Kind string `json:"kind"` // Proof for, Counts toward, Goal, Repository, Portfolio
	Text string `json:"text"`
	Href string `json:"href"` // in-app path, or "" for plain text
}

// PhaseView is a phase with its chapter counts.
type PhaseView struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Total int    `json:"total"`
	Done  int    `json:"done"`
}

// ProjectView is a project with progress read from its PLAN.md.
type ProjectView struct {
	store.Project
	PlanPath   string         `json:"plan_path"`
	HasPlan    bool           `json:"has_plan"`
	PlanError  string         `json:"plan_error,omitempty"`
	Hash       string         `json:"hash"`
	Progress   plan.Progress  `json:"progress"`
	Phases     []PhaseView    `json:"phases"`
	NowPhase   string         `json:"now_phase"`
	Now        *plan.Chapter  `json:"now"`
	Upcoming   []plan.Chapter `json:"upcoming"`
	LastCommit string         `json:"last_commit"` // "" when the folder has no git repo yet
	Status     string         `json:"status"`      // No plan yet | Not started | In progress | Done
	ProofTitle string         `json:"proof_title"`
	Links      []ProjectLink  `json:"links"`
}

// Expand turns a leading ~ into the home folder.
func Expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func lastCommit(folder string) string {
	if _, err := os.Stat(filepath.Join(folder, ".git")); err != nil {
		return ""
	}
	out, err := exec.Command("git", "-C", folder, "log", "-1", "--format=%cs").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// BuildProject reads one project's plan and connections.
func BuildProject(ctx context.Context, s *store.Store, p store.Project) ProjectView {
	v := ProjectView{Project: p, Phases: []PhaseView{}, Upcoming: []plan.Chapter{}, Links: []ProjectLink{}}
	folder := Expand(p.Folder)
	v.PlanPath = filepath.Join(folder, p.PlanFile)
	v.LastCommit = lastCommit(folder)
	pl, err := plan.Load(v.PlanPath)
	switch {
	case err == nil:
		v.HasPlan = true
		v.Hash = pl.Hash
		v.Progress = pl.Progress()
		for _, ph := range pl.Phases {
			pv := PhaseView{Name: ph.Name, Title: ph.Title, Total: len(ph.Chapters)}
			for _, c := range ph.Chapters {
				if c.Done() {
					pv.Done++
				}
			}
			v.Phases = append(v.Phases, pv)
		}
		if ph, c := pl.Next(); c != nil {
			v.NowPhase = ph.Name + ": " + ph.Title
			v.Now = c
			v.Upcoming = pl.Upcoming(3)
		}
	case os.IsNotExist(err):
	default:
		v.PlanError = err.Error()
	}
	switch {
	case !v.HasPlan:
		v.Status = "No plan yet"
	case v.Progress.Chapters > 0 && v.Progress.ChaptersDone == v.Progress.Chapters:
		v.Status = "Done"
	case v.Progress.ChecksDone > 0:
		v.Status = "In progress"
	default:
		v.Status = "Not started"
	}
	if p.ProofFor != "" {
		if items, err := s.Learning(ctx, "ai"); err == nil {
			for _, it := range items {
				if it.Key == p.ProofFor {
					v.ProofTitle = it.Title
					v.Links = append(v.Links, ProjectLink{Kind: "Proof for", Text: it.Title + " on the AI engineering path", Href: "/ai"})
				}
			}
		}
	}
	if v.HasPlan {
		v.Links = append(v.Links, ProjectLink{Kind: "Counts toward", Text: "Project hours, when a chapter task is done", Href: "/"})
	}
	if ms, err := s.Milestones(ctx); err == nil {
		for _, m := range ms {
			if m.Kind == "project" && m.Source == p.Key {
				v.Links = append(v.Links, ProjectLink{Kind: "Career milestone", Text: m.Label, Href: "/career"})
			}
		}
	}
	if p.GoalKey != "" {
		if gs, err := s.Goals(ctx); err == nil {
			for _, g := range gs {
				if g.Key == p.GoalKey {
					v.Links = append(v.Links, ProjectLink{Kind: "Goal", Text: GoalShort(g.Title), Href: "/career"})
				}
			}
		}
	}
	if v.LastCommit == "" {
		v.Links = append(v.Links, ProjectLink{Kind: "Repository", Text: "Not created yet"})
	} else {
		v.Links = append(v.Links, ProjectLink{Kind: "Repository", Text: "Last commit " + shortDay(v.LastCommit)})
	}
	return v
}

// GoalShort is a goal's title up to its first colon ("Senior offer: US/EU…" → "Senior offer").
func GoalShort(title string) string {
	if i := strings.Index(title, ":"); i > 0 {
		return title[:i]
	}
	return title
}

func shortDay(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format("2 Jan")
}

// BuildProjects reads every project.
func BuildProjects(ctx context.Context, s *store.Store) ([]ProjectView, error) {
	ps, err := s.Projects(ctx)
	if err != nil {
		return nil, err
	}
	out := []ProjectView{}
	for _, p := range ps {
		out = append(out, BuildProject(ctx, s, p))
	}
	return out, nil
}
