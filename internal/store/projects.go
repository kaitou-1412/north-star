package store

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// Project is public proof for a goal: a folder whose PLAN.md holds its progress.
// The database keeps only what the project is; progress stays in the file.
type Project struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Category string `json:"category"` // system | user
	Pitch    string `json:"pitch"`
	Stack    string `json:"stack"`
	Folder   string `json:"folder"`    // absolute; ~ is expanded by the app
	PlanFile string `json:"plan_file"` // relative to Folder, default PLAN.md
	ProofFor string `json:"proof_for"` // learning item key it proves, if any
	GoalKey  string `json:"goal_key"`  // the goal it moves
}

// migrateGoalSteps adds projects and remembers which backlog step a task was pulled from.
func migrateGoalSteps(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`CREATE TABLE projects (
			key        TEXT PRIMARY KEY,
			position   INTEGER NOT NULL DEFAULT 0,
			name       TEXT NOT NULL,
			category   TEXT NOT NULL DEFAULT 'system',
			pitch      TEXT NOT NULL DEFAULT '',
			stack      TEXT NOT NULL DEFAULT '',
			folder     TEXT NOT NULL DEFAULT '',
			plan_file  TEXT NOT NULL DEFAULT 'PLAN.md',
			proof_for  TEXT NOT NULL DEFAULT '',
			goal_key   TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`ALTER TABLE tasks ADD COLUMN source TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

const projectCols = `key, name, category, pitch, stack, folder, plan_file, proof_for, goal_key`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var p Project
	err := sc.Scan(&p.Key, &p.Name, &p.Category, &p.Pitch, &p.Stack, &p.Folder, &p.PlanFile, &p.ProofFor, &p.GoalKey)
	return p, err
}

// Projects returns every project: System ones first, then User facing, in import order.
func (s *Store) Projects(ctx context.Context) ([]Project, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+projectCols+` FROM projects ORDER BY CASE category WHEN 'system' THEN 0 ELSE 1 END, position, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ProjectByKey returns one project.
func (s *Store) ProjectByKey(ctx context.Context, key string) (Project, error) {
	return scanProject(s.DB.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE key = ?`, key))
}

var keyRe = regexp.MustCompile(`[^a-z0-9]+`)

// ProjectKey makes a key from a name: "Distributed key-value store" → "distributed-key-value-store".
func ProjectKey(name string) string {
	return strings.Trim(keyRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func validProject(p *Project) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return fmt.Errorf("a project needs a name")
	}
	if p.Key == "" {
		p.Key = ProjectKey(p.Name)
	}
	if p.Category == "" {
		p.Category = "system"
	}
	if p.Category != "system" && p.Category != "user" {
		return fmt.Errorf("category must be system or user, not %q", p.Category)
	}
	if p.PlanFile == "" {
		p.PlanFile = "PLAN.md"
	}
	return nil
}

func upsertProject(ctx context.Context, q querier, p Project, pos int, stamp string) error {
	if err := validProject(&p); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO projects (key, position, name, category, pitch, stack, folder, plan_file, proof_for, goal_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET position = excluded.position, name = excluded.name, category = excluded.category, pitch = excluded.pitch,
		stack = excluded.stack, folder = excluded.folder, plan_file = excluded.plan_file, proof_for = excluded.proof_for, goal_key = excluded.goal_key`,
		p.Key, pos, p.Name, p.Category, p.Pitch, p.Stack, p.Folder, p.PlanFile, p.ProofFor, p.GoalKey, stamp)
	if err != nil {
		return fmt.Errorf("project %s: %w", p.Key, err)
	}
	return nil
}

// AddProject creates a project (refusing a key that exists) and returns it as stored.
func (s *Store) AddProject(ctx context.Context, p Project) (Project, error) {
	if err := validProject(&p); err != nil {
		return p, err
	}
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE key = ?`, p.Key).Scan(&n)
	if n > 0 {
		return p, fmt.Errorf("a project called %q already exists", p.Name)
	}
	var pos int
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), -1) + 1 FROM projects`).Scan(&pos)
	return p, upsertProject(ctx, s.DB, p, pos, s.stamp())
}

// ProjectForLearning returns the project proving a learning item, if there is one.
func (s *Store) ProjectForLearning(ctx context.Context, learningKey string) (Project, bool) {
	p, err := scanProject(s.DB.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE proof_for = ? LIMIT 1`, learningKey))
	return p, err == nil
}

// DeleteTask removes a task that isn't done (undo of adding one to today).
func (s *Store) DeleteTask(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM tasks WHERE id = ? AND done_at IS NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %d is done or gone; untick it first", id)
	}
	return nil
}

// HasSourceOn reports whether a task pulled from source already exists on date.
func (s *Store) HasSourceOn(ctx context.Context, date, source string) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE plan_date = ? AND source = ?`, date, source).Scan(&n)
	return n > 0
}

// CareerDays counts the days with at least one finished Career task (Health and Finances unlock at 21).
func (s *Store) CareerDays(ctx context.Context) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT plan_date) FROM tasks WHERE done_at IS NOT NULL AND area LIKE 'Career%'`).Scan(&n)
	return n
}
