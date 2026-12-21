// Package store owns the SQLite database: schema, reads and writes.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

const dateLayout = "2006-01-02"

// Store wraps the database handle. Now is the clock, swappable in tests.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// Open opens (and creates, if needed) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite: one writer; keeps transactions simple
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if err := migrate(context.Background(), db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{DB: db, Now: time.Now}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// Today is the local calendar date as YYYY-MM-DD.
func (s *Store) Today() string { return s.Now().Format(dateLayout) }

func (s *Store) stamp() string { return s.Now().Format(time.RFC3339) }

// ---- settings and context ----

// Setting returns a setting, or def when unset.
func (s *Store) Setting(ctx context.Context, key, def string) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	return v, err
}

// SetSetting upserts a setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Context returns the planner context, or "" when none was imported.
func (s *Store) Context(ctx context.Context) (string, error) {
	var body string
	err := s.DB.QueryRowContext(ctx, `SELECT body_md FROM context WHERE id = 1`).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return body, err
}

// SetContext replaces the planner context.
func (s *Store) SetContext(ctx context.Context, body string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO context (id, body_md, updated_at) VALUES (1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET body_md = excluded.body_md, updated_at = excluded.updated_at`, body, s.stamp())
	return err
}

// ---- tasks ----

// Task is one item in a day's plan.
type Task struct {
	ID           int64   `json:"id"`
	PlanDate     string  `json:"plan_date"`
	Position     int     `json:"position"`
	Title        string  `json:"title"`
	Area         string  `json:"area"`
	Why          string  `json:"why"`
	EstMin       int     `json:"est_min"`
	MetricKey    string  `json:"metric_key,omitempty"`
	MetricAmount float64 `json:"metric_amount,omitempty"`
	Done         bool    `json:"done"`
	Skipped      bool    `json:"skipped"`
	SkippedAt    string  `json:"skipped_at,omitempty"`
	Source       string  `json:"source,omitempty"` // the backlog step it was pulled from, if any
}

const taskCols = `id, plan_date, position, title, area, why, est_min, metric_key, metric_amount, done_at IS NOT NULL, COALESCE(skipped_at, ''), source`

func scanTask(sc interface{ Scan(...any) error }) (Task, error) {
	var t Task
	err := sc.Scan(&t.ID, &t.PlanDate, &t.Position, &t.Title, &t.Area, &t.Why, &t.EstMin, &t.MetricKey, &t.MetricAmount, &t.Done, &t.SkippedAt, &t.Source)
	t.Skipped = t.SkippedAt != ""
	return t, err
}

// TasksOn returns the plan for a date, in order.
func (s *Store) TasksOn(ctx context.Context, date string) ([]Task, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+taskCols+` FROM tasks WHERE plan_date = ? ORDER BY position, id`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TaskByID returns one task.
func (s *Store) TaskByID(ctx context.Context, q querier, id int64) (Task, error) {
	return scanTask(q.QueryRowContext(ctx, `SELECT `+taskCols+` FROM tasks WHERE id = ?`, id))
}

// NewTask is the input for AddTask.
type NewTask struct {
	PlanDate     string  `json:"plan_date"`
	Title        string  `json:"title"`
	Area         string  `json:"area"`
	Why          string  `json:"why"`
	EstMin       int     `json:"est_min"`
	MetricKey    string  `json:"metric_key"`
	MetricAmount float64 `json:"metric_amount"`
	First        bool    `json:"first"`  // put it at the top of the day
	Source       string  `json:"source"` // backlog step id, when pulled from the backlog
}

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// AddTask inserts a task at the end (or top) of its day and returns its id.
func (s *Store) AddTask(ctx context.Context, q querier, t NewTask) (int64, error) {
	if t.Title == "" {
		return 0, errors.New("task title is required")
	}
	if t.PlanDate == "" {
		t.PlanDate = s.Today()
	}
	if t.EstMin <= 0 {
		t.EstMin = 30
	}
	var pos int
	if t.First {
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(MIN(position), 1) - 1 FROM tasks WHERE plan_date = ?`, t.PlanDate).Scan(&pos); err != nil {
			return 0, err
		}
	} else {
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM tasks WHERE plan_date = ?`, t.PlanDate).Scan(&pos); err != nil {
			return 0, err
		}
	}
	res, err := q.ExecContext(ctx,
		`INSERT INTO tasks (plan_date, position, title, area, why, est_min, metric_key, metric_amount, source, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.PlanDate, pos, t.Title, t.Area, t.Why, t.EstMin, t.MetricKey, t.MetricAmount, t.Source, s.stamp())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SetTaskDone marks a task done or not done, logging or removing its metric.
func (s *Store) SetTaskDone(ctx context.Context, id int64, done bool) error {
	return s.Tx(ctx, func(tx *sql.Tx) error { return s.setTaskDone(ctx, tx, id, done) })
}

func (s *Store) setTaskDone(ctx context.Context, q querier, id int64, done bool) error {
	t, err := s.TaskByID(ctx, q, id)
	if err != nil {
		return fmt.Errorf("task %d: %w", id, err)
	}
	src := fmt.Sprintf("task:%d", id)
	if done {
		if t.Done {
			return nil
		}
		if _, err := q.ExecContext(ctx, `UPDATE tasks SET done_at = ? WHERE id = ?`, s.stamp(), id); err != nil {
			return err
		}
		if t.MetricKey != "" && t.MetricAmount != 0 {
			_, err = q.ExecContext(ctx, `INSERT INTO metrics (key, date, value, source) VALUES (?, ?, ?, ?)`, t.MetricKey, s.Today(), t.MetricAmount, src)
		}
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE tasks SET done_at = NULL WHERE id = ?`, id); err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `DELETE FROM metrics WHERE source = ?`, src)
	return err
}

// SkipTask pushes a task to the end of today's queue ("Not now").
func (s *Store) SkipTask(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE tasks SET skipped_at = ? WHERE id = ?`, s.Now().Format(time.RFC3339Nano), id)
	return err
}

// SetSkipped restores a task's "Not now" time (Undo); "" clears it.
func (s *Store) SetSkipped(ctx context.Context, id int64, skippedAt string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE tasks SET skipped_at = ? WHERE id = ?`, nullable(skippedAt), id)
	return err
}

// MoveTask moves a task to another day (end of that day's list).
func (s *Store) MoveTask(ctx context.Context, q querier, id int64, date string) error {
	var pos int
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM tasks WHERE plan_date = ?`, date).Scan(&pos); err != nil {
		return err
	}
	res, err := q.ExecContext(ctx, `UPDATE tasks SET plan_date = ?, position = ?, skipped_at = NULL WHERE id = ?`, date, pos, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %d not found", id)
	}
	return nil
}

// PlanFromRoutine copies the weekday template into date, if the day is empty.
// It returns how many tasks were created.
func (s *Store) PlanFromRoutine(ctx context.Context, date string) (int, error) {
	d, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		return 0, err
	}
	n := 0
	err = s.Tx(ctx, func(tx *sql.Tx) error {
		var existing int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE plan_date = ?`, date).Scan(&existing); err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		rows, err := tx.QueryContext(ctx,
			`SELECT title, area, why, est_min, metric_key, metric_amount, starts, ends, every_weeks FROM routine_tasks WHERE weekday = ? ORDER BY position, id`, int(d.Weekday()))
		if err != nil {
			return err
		}
		var tpl []NewTask
		for rows.Next() {
			var t NewTask
			var starts, ends string
			var every int
			if err := rows.Scan(&t.Title, &t.Area, &t.Why, &t.EstMin, &t.MetricKey, &t.MetricAmount, &starts, &ends, &every); err != nil {
				rows.Close()
				return err
			}
			if !routineApplies(starts, ends, every, date) {
				continue
			}
			t.PlanDate = date
			tpl = append(tpl, t)
		}
		rows.Close()
		for _, t := range tpl {
			if _, err := s.AddTask(ctx, tx, t); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// Tx runs fn in a transaction.
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
