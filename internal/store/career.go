package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Stages, in pipeline order.
var Stages = []string{"drafted", "applied", "interviewing", "offer", "closed"}

// ValidStage reports whether s is a known stage.
func ValidStage(s string) bool {
	for _, v := range Stages {
		if v == s {
			return true
		}
	}
	return false
}

// Application is one job in the pipeline.
type Application struct {
	ID         int64  `json:"id"`
	Company    string `json:"company"`
	Role       string `json:"role"`
	Stage      string `json:"stage"`
	LastTouch  string `json:"last_touch"`
	NextAction string `json:"next_action"`
	NextDate   string `json:"next_date"`
	Note       string `json:"note"`
}

const appCols = `id, company, role, stage, COALESCE(last_touch, ''), next_action, COALESCE(next_date, ''), note`

func scanApp(sc interface{ Scan(...any) error }) (Application, error) {
	var a Application
	err := sc.Scan(&a.ID, &a.Company, &a.Role, &a.Stage, &a.LastTouch, &a.NextAction, &a.NextDate, &a.Note)
	return a, err
}

// Applications returns every application that isn't closed, soonest next action first.
func (s *Store) Applications(ctx context.Context) ([]Application, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+appCols+` FROM applications WHERE stage != 'closed'
		ORDER BY CASE WHEN next_date IS NULL THEN 1 ELSE 0 END, next_date, company`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ApplicationByID returns one application.
func (s *Store) ApplicationByID(ctx context.Context, q querier, id int64) (Application, error) {
	return scanApp(q.QueryRowContext(ctx, `SELECT `+appCols+` FROM applications WHERE id = ?`, id))
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AddApplication inserts an application and returns its id.
func (s *Store) AddApplication(ctx context.Context, q querier, a Application) (int64, error) {
	if a.Company == "" {
		return 0, errors.New("company is required")
	}
	if a.Stage == "" {
		a.Stage = "applied"
	}
	if !ValidStage(a.Stage) {
		return 0, fmt.Errorf("unknown stage %q", a.Stage)
	}
	if a.LastTouch == "" {
		a.LastTouch = s.Today()
	}
	now := s.stamp()
	res, err := q.ExecContext(ctx,
		`INSERT INTO applications (company, role, stage, last_touch, next_action, next_date, note, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Company, a.Role, a.Stage, nullable(a.LastTouch), a.NextAction, nullable(a.NextDate), a.Note, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SaveApplication overwrites every field of an existing application.
func (s *Store) SaveApplication(ctx context.Context, q querier, a Application) error {
	if !ValidStage(a.Stage) {
		return fmt.Errorf("unknown stage %q", a.Stage)
	}
	res, err := q.ExecContext(ctx,
		`UPDATE applications SET company = ?, role = ?, stage = ?, last_touch = ?, next_action = ?, next_date = ?, note = ?, updated_at = ? WHERE id = ?`,
		a.Company, a.Role, a.Stage, nullable(a.LastTouch), a.NextAction, nullable(a.NextDate), a.Note, s.stamp(), a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("application %d not found", a.ID)
	}
	return nil
}

// DeleteApplication removes an application (used by undo of an add).
func (s *Store) DeleteApplication(ctx context.Context, q querier, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM applications WHERE id = ?`, id)
	return err
}

// CompleteNextAction records that the next action was done today and clears it.
func (s *Store) CompleteNextAction(ctx context.Context, id int64) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		a, err := s.ApplicationByID(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("application %d: %w", id, err)
		}
		a.LastTouch = s.Today()
		a.NextAction = ""
		a.NextDate = ""
		return s.SaveApplication(ctx, tx, a)
	})
}

// NeedsYou reports whether the application's next action is due (today, overdue, or undated).
func NeedsYou(a Application, today string) bool {
	if a.NextAction == "" {
		return false
	}
	return a.NextDate == "" || a.NextDate <= today
}

// ---- prep, routine, targets, metrics ----

// Milestone is a long-running prep goal.
type Milestone struct {
	ID    int64   `json:"id"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Total float64 `json:"total"`
	Note  string  `json:"note"`
}

// Milestones returns prep milestones in order.
func (s *Store) Milestones(ctx context.Context) ([]Milestone, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label, value, total, note FROM milestones ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Milestone{}
	for rows.Next() {
		var m Milestone
		if err := rows.Scan(&m.ID, &m.Label, &m.Value, &m.Total, &m.Note); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RoutineItem is one line of the weekly routine.
type RoutineItem struct {
	When string `json:"when"`
	What string `json:"what"`
}

// Routine returns the weekly routine lines.
func (s *Store) Routine(ctx context.Context) ([]RoutineItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT when_label, what FROM routine ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoutineItem{}
	for rows.Next() {
		var r RoutineItem
		if err := rows.Scan(&r.When, &r.What); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Target is a weekly goal with this week's progress.
type Target struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Goal  float64 `json:"goal"`
	Value float64 `json:"value"`
}

// WeekStart returns the Monday of the week containing t, as YYYY-MM-DD.
func WeekStart(t time.Time) string {
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return t.AddDate(0, 0, 1-wd).Format(dateLayout)
}

// TargetsThisWeek returns weekly targets with progress since Monday.
func (s *Store) TargetsThisWeek(ctx context.Context) ([]Target, error) {
	from := WeekStart(s.Now())
	rows, err := s.DB.QueryContext(ctx, `
		SELECT t.key, t.label, t.goal, COALESCE((SELECT SUM(m.value) FROM metrics m WHERE m.key = t.key AND m.date >= ?), 0)
		FROM targets t ORDER BY t.position`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Target{}
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.Key, &t.Label, &t.Goal, &t.Value); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// LogMetric records progress for a target key and returns the row id.
func (s *Store) LogMetric(ctx context.Context, q querier, key string, value float64, date, source string) (int64, error) {
	if key == "" {
		return 0, errors.New("metric key is required")
	}
	if date == "" {
		date = s.Today()
	}
	res, err := q.ExecContext(ctx, `INSERT INTO metrics (key, date, value, source) VALUES (?, ?, ?, ?)`, key, date, value, source)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// TargetExists reports whether key is a configured target.
func (s *Store) TargetExists(ctx context.Context, key string) bool {
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM targets WHERE key = ?`, key).Scan(&n)
	return n > 0
}
