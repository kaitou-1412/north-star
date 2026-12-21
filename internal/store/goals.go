package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Goal is a long-range goal for an area. Measure says how progress is counted:
// "stage" = furthest pipeline stage reached, "proof" = learning items proven.
type Goal struct {
	Key        string `json:"key"`
	Area       string `json:"area"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	TargetDate string `json:"target_date"`
	Status     string `json:"status"` // active | soon | done
	Measure    string `json:"measure"`
}

// Goals returns every goal in order.
func (s *Store) Goals(ctx context.Context) ([]Goal, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key, area, title, detail, COALESCE(target_date, ''), status, measure FROM goals ORDER BY position, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.Key, &g.Area, &g.Title, &g.Detail, &g.TargetDate, &g.Status, &g.Measure); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// LearningItem is a course or book on a learning path. It is done only with public proof.
type LearningItem struct {
	Key        string `json:"key"`
	GoalKey    string `json:"goal_key"`
	Phase      string `json:"phase"`
	Kind       string `json:"kind"` // course | book
	Title      string `json:"title"`
	Authors    string `json:"authors"`
	Project    string `json:"project"`
	Details    string `json:"details"`
	Status     string `json:"status"` // planned | learning | proof | done
	FinishedAt string `json:"finished_at"`
	ProofURL   string `json:"proof_url"`
	ProofKind  string `json:"proof_kind"` // project | blog
}

const learnCols = `key, goal_key, phase, kind, title, authors, project, details, status, COALESCE(finished_at, ''), proof_url, proof_kind`

func scanLearning(sc interface{ Scan(...any) error }) (LearningItem, error) {
	var l LearningItem
	err := sc.Scan(&l.Key, &l.GoalKey, &l.Phase, &l.Kind, &l.Title, &l.Authors, &l.Project, &l.Details, &l.Status, &l.FinishedAt, &l.ProofURL, &l.ProofKind)
	return l, err
}

// Learning returns a goal's learning items in path order.
func (s *Store) Learning(ctx context.Context, goalKey string) ([]LearningItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+learnCols+` FROM learning_items WHERE goal_key = ? ORDER BY position, key`, goalKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LearningItem{}
	for rows.Next() {
		l, err := scanLearning(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LearningState is the part of a learning item the page changes.
type LearningState struct {
	Status     string `json:"status"`
	FinishedAt string `json:"finished_at"`
	ProofURL   string `json:"proof_url"`
	ProofKind  string `json:"proof_kind"`
}

// SetLearningState moves an item along its path. Done needs a public http(s) link.
func (s *Store) SetLearningState(ctx context.Context, key string, st LearningState) (LearningItem, error) {
	switch st.Status {
	case "planned", "learning", "proof", "done":
	default:
		return LearningItem{}, fmt.Errorf("unknown status %q", st.Status)
	}
	st.ProofURL = strings.TrimSpace(st.ProofURL)
	if st.Status == "done" {
		u, err := url.Parse(st.ProofURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return LearningItem{}, errors.New("proof must be a public http(s) link")
		}
		if st.ProofKind != "project" && st.ProofKind != "blog" {
			return LearningItem{}, errors.New("proof kind must be project or blog")
		}
	} else {
		st.ProofURL, st.ProofKind = "", ""
	}
	if st.Status == "proof" && st.FinishedAt == "" {
		st.FinishedAt = s.Today()
	}
	if st.Status == "planned" || st.Status == "learning" {
		st.FinishedAt = ""
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE learning_items SET status = ?, finished_at = ?, proof_url = ?, proof_kind = ? WHERE key = ?`,
		st.Status, nullable(st.FinishedAt), st.ProofURL, st.ProofKind, key)
	if err != nil {
		return LearningItem{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return LearningItem{}, fmt.Errorf("learning item %q not found", key)
	}
	return scanLearning(s.DB.QueryRowContext(ctx, `SELECT `+learnCols+` FROM learning_items WHERE key = ?`, key))
}

// ImportFile is personal plan data loaded with `north-star import`. It lives
// outside the repository (e.g. ~/.north-star/plan.json). Every section is
// optional and importing the same file twice changes nothing more.
type ImportFile struct {
	Settings         map[string]string `json:"settings"`
	Goals            []Goal            `json:"goals"`
	Learning         []LearningItem    `json:"learning"`
	Milestones       []Milestone       `json:"milestones"`        // matched by label: kind, source, unit, value, total, note
	RemoveMilestones []string          `json:"remove_milestones"` // labels
	Targets          []Target          `json:"targets"`           // matched by key: days
	Projects         []Project         `json:"projects"`          // matched by key
	RoutineTasks     []RoutineTask     `json:"routine_tasks"`     // matched by weekday, title and start date
	Routine          []RoutineItem     `json:"routine"`           // added when its text isn't there yet
}

// ImportFromFile loads an import file.
func (s *Store) ImportFromFile(ctx context.Context, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var f ImportFile
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return s.Import(ctx, f)
}

// Import applies f in one transaction. Learning progress already recorded is kept.
func (s *Store) Import(ctx context.Context, f ImportFile) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.importRoutine(ctx, tx, f); err != nil {
			return err
		}
		for k, v := range f.Settings {
			if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
				return err
			}
		}
		for i, g := range f.Goals {
			if g.Key == "" || g.Title == "" {
				return fmt.Errorf("goal %d needs key and title", i)
			}
			if g.Status == "" {
				g.Status = "active"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO goals (key, position, area, title, detail, target_date, status, measure) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET position = excluded.position, area = excluded.area, title = excluded.title, detail = excluded.detail,
				target_date = excluded.target_date, status = excluded.status, measure = excluded.measure`,
				g.Key, i, g.Area, g.Title, g.Detail, nullable(g.TargetDate), g.Status, g.Measure); err != nil {
				return fmt.Errorf("goal %s: %w", g.Key, err)
			}
		}
		for i, l := range f.Learning {
			if l.Key == "" || l.Title == "" || l.GoalKey == "" {
				return fmt.Errorf("learning item %d needs key, goal_key and title", i)
			}
			status := l.Status
			if status == "" {
				status = "planned"
			}
			// New rows take the file's status; existing rows keep their progress.
			if _, err := tx.ExecContext(ctx, `INSERT INTO learning_items (key, goal_key, position, phase, kind, title, authors, project, details, status, finished_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET goal_key = excluded.goal_key, position = excluded.position, phase = excluded.phase, kind = excluded.kind,
				title = excluded.title, authors = excluded.authors, project = excluded.project, details = excluded.details`,
				l.Key, l.GoalKey, i, l.Phase, l.Kind, l.Title, l.Authors, l.Project, l.Details, status, nullable(l.FinishedAt)); err != nil {
				return fmt.Errorf("learning item %s: %w", l.Key, err)
			}
		}
		for _, m := range f.Milestones {
			if m.Kind == "" {
				m.Kind = "manual"
			}
			res, err := tx.ExecContext(ctx, `UPDATE milestones SET kind = ?, source = ?, unit = ?, total = CASE WHEN ? > 0 THEN ? ELSE total END WHERE label = ?`,
				m.Kind, m.Source, m.Unit, m.Total, m.Total, m.Label)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return fmt.Errorf("milestone %q not found", m.Label)
			}
		}
		for _, label := range f.RemoveMilestones {
			if _, err := tx.ExecContext(ctx, `DELETE FROM milestones WHERE label = ?`, label); err != nil {
				return err
			}
		}
		for i, p := range f.Projects {
			if err := upsertProject(ctx, tx, p, i, s.stamp()); err != nil {
				return err
			}
		}
		for _, t := range f.Targets {
			if _, err := tx.ExecContext(ctx, `UPDATE targets SET days = ? WHERE key = ?`, t.Days&127, t.Key); err != nil {
				return err
			}
		}
		return nil
	})
}
