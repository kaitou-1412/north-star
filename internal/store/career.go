package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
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
	ID          int64  `json:"id"`
	Company     string `json:"company"`
	Role        string `json:"role"`
	Stage       string `json:"stage"`
	LastTouch   string `json:"last_touch"`
	NextAction  string `json:"next_action"`
	NextDate    string `json:"next_date"`
	Note        string `json:"note"`
	Link        string `json:"link"`
	ClosedAt    string `json:"closed_at"`    // YYYY-MM-DD when closed, else ""
	CloseReason string `json:"close_reason"` // rejected | withdrew | no_reply
}

// CloseReasons are the ways an application can end without an offer being taken.
var CloseReasons = []string{"rejected", "withdrew", "no_reply"}

const appCols = `id, company, role, stage, COALESCE(last_touch, ''), next_action, COALESCE(next_date, ''), note, link, COALESCE(closed_at, ''), close_reason`

func scanApp(sc interface{ Scan(...any) error }) (Application, error) {
	var a Application
	err := sc.Scan(&a.ID, &a.Company, &a.Role, &a.Stage, &a.LastTouch, &a.NextAction, &a.NextDate, &a.Note, &a.Link, &a.ClosedAt, &a.CloseReason)
	return a, err
}

// Applications returns every application that isn't closed, soonest next action first.
func (s *Store) Applications(ctx context.Context) ([]Application, error) {
	return s.queryApps(ctx, `SELECT `+appCols+` FROM applications WHERE closed_at IS NULL AND stage != 'closed'
		ORDER BY CASE WHEN next_date IS NULL THEN 1 ELSE 0 END, next_date, company`)
}

// ClosedApplications returns closed applications, most recently closed first.
func (s *Store) ClosedApplications(ctx context.Context) ([]Application, error) {
	return s.queryApps(ctx, `SELECT `+appCols+` FROM applications WHERE closed_at IS NOT NULL OR stage = 'closed'
		ORDER BY closed_at DESC, company`)
}

func (s *Store) queryApps(ctx context.Context, q string) ([]Application, error) {
	rows, err := s.DB.QueryContext(ctx, q)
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
		`INSERT INTO applications (company, role, stage, last_touch, next_action, next_date, note, link, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Company, a.Role, a.Stage, nullable(a.LastTouch), a.NextAction, nullable(a.NextDate), a.Note, a.Link, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SaveApplication overwrites every field of an existing application, including whether it is closed.
func (s *Store) SaveApplication(ctx context.Context, q querier, a Application) error {
	if !ValidStage(a.Stage) {
		return fmt.Errorf("unknown stage %q", a.Stage)
	}
	if strings.TrimSpace(a.Company) == "" {
		return errors.New("company is required")
	}
	if a.ClosedAt != "" && !validReason(a.CloseReason) {
		return fmt.Errorf("unknown close reason %q", a.CloseReason)
	}
	if a.ClosedAt == "" {
		a.CloseReason = ""
	}
	res, err := q.ExecContext(ctx,
		`UPDATE applications SET company = ?, role = ?, stage = ?, last_touch = ?, next_action = ?, next_date = ?, note = ?, link = ?,
		 closed_at = ?, close_reason = ?, updated_at = ? WHERE id = ?`,
		a.Company, a.Role, a.Stage, nullable(a.LastTouch), a.NextAction, nullable(a.NextDate), a.Note, a.Link,
		nullable(a.ClosedAt), a.CloseReason, s.stamp(), a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("application %d not found", a.ID)
	}
	return nil
}

func validReason(r string) bool {
	for _, v := range CloseReasons {
		if v == r {
			return true
		}
	}
	return false
}

// CloseApplication closes an application with a reason. Its stage is kept, so
// the funnel and the response rate can still count where it ended.
func (s *Store) CloseApplication(ctx context.Context, id int64, reason string) error {
	if !validReason(reason) {
		return fmt.Errorf("unknown close reason %q", reason)
	}
	return s.Tx(ctx, func(tx *sql.Tx) error {
		a, err := s.ApplicationByID(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("application %d: %w", id, err)
		}
		return s.saveClosed(ctx, tx, a, reason)
	})
}

func (s *Store) saveClosed(ctx context.Context, q querier, a Application, reason string) error {
	a.ClosedAt, a.CloseReason, a.LastTouch = s.Today(), reason, s.Today()
	a.NextAction, a.NextDate = "", ""
	return s.SaveApplication(ctx, q, a)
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
	ID     int64   `json:"id"`
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	Total  float64 `json:"total"`
	Note   string  `json:"note"`
	Kind   string  `json:"kind"`   // manual | fixed | prep
	Source string  `json:"source"` // prep: the section title whose Got it answers count
	Unit   string  `json:"unit"`   // manual: what one + means, e.g. "mock interview"
}

// Milestones returns prep milestones in order.
func (s *Store) Milestones(ctx context.Context) ([]Milestone, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label, value, total, note, kind, source, unit FROM milestones ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Milestone{}
	for rows.Next() {
		var m Milestone
		if err := rows.Scan(&m.ID, &m.Label, &m.Value, &m.Total, &m.Note, &m.Kind, &m.Source, &m.Unit); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddToMilestone changes a manual milestone's value by delta (+1 from the page, -1 to undo).
func (s *Store) AddToMilestone(ctx context.Context, id int64, delta float64) (Milestone, error) {
	var m Milestone
	err := s.Tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT id, label, value, total, note, kind, source, unit FROM milestones WHERE id = ?`, id).
			Scan(&m.ID, &m.Label, &m.Value, &m.Total, &m.Note, &m.Kind, &m.Source, &m.Unit); err != nil {
			return fmt.Errorf("milestone %d: %w", id, err)
		}
		if m.Kind != "manual" {
			return fmt.Errorf("%s is counted automatically", m.Label)
		}
		m.Value = max(0, min(m.Total, m.Value+delta))
		_, err := tx.ExecContext(ctx, `UPDATE milestones SET value = ? WHERE id = ?`, m.Value, id)
		return err
	})
	return m, err
}

// RoutineItem is one line of the weekly routine.
type RoutineItem struct {
	Days int    `json:"days"` // bit i = weekday i, 0 = Sunday
	When string `json:"when"` // rendered from Days
	What string `json:"what"`
}

// Routine returns the weekly routine lines.
func (s *Store) Routine(ctx context.Context) ([]RoutineItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT days, when_label, what FROM routine ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoutineItem{}
	for rows.Next() {
		var r RoutineItem
		if err := rows.Scan(&r.Days, &r.When, &r.What); err != nil {
			return nil, err
		}
		if r.Days != 0 {
			r.When = DaysLabel(r.Days)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Budget is the time for tasks on each kind of day, in minutes.
type Budget struct {
	Weekday  int `json:"weekday"`
	Saturday int `json:"saturday"`
	Sunday   int `json:"sunday"`
}

// TimeBudget returns the routine's time budget (defaults: 2 h 30 min weekdays, 4 h Saturday, 3 h Sunday).
func (s *Store) TimeBudget(ctx context.Context) Budget {
	get := func(k string, def int) int {
		v, _ := s.Setting(ctx, k, "")
		var n int
		if _, err := fmt.Sscan(v, &n); err != nil || n < 0 {
			return def
		}
		return n
	}
	return Budget{Weekday: get("budget_weekday", 150), Saturday: get("budget_saturday", 240), Sunday: get("budget_sunday", 180)}
}

// For returns the budget for a weekday.
func (b Budget) For(wd time.Weekday) int {
	switch wd {
	case time.Saturday:
		return b.Saturday
	case time.Sunday:
		return b.Sunday
	}
	return b.Weekday
}

// SaveRoutine replaces the routine and its time budget in one transaction.
func (s *Store) SaveRoutine(ctx context.Context, items []RoutineItem, b Budget) error {
	for i, r := range items {
		if strings.TrimSpace(r.What) == "" {
			return fmt.Errorf("row %d has no text", i+1)
		}
		if r.Days&127 == 0 {
			return fmt.Errorf("row %d has no days", i+1)
		}
	}
	if b.Weekday < 0 || b.Saturday < 0 || b.Sunday < 0 || b.Weekday > 24*60 || b.Saturday > 24*60 || b.Sunday > 24*60 {
		return errors.New("time budget must be between 0 and 24 hours")
	}
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM routine`); err != nil {
			return err
		}
		for i, r := range items {
			if _, err := tx.ExecContext(ctx, `INSERT INTO routine (position, when_label, what, days) VALUES (?, ?, ?, ?)`,
				i, DaysLabel(r.Days), strings.TrimSpace(r.What), r.Days&127); err != nil {
				return err
			}
		}
		for k, v := range map[string]int{"budget_weekday": b.Weekday, "budget_saturday": b.Saturday, "budget_sunday": b.Sunday} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
				k, fmt.Sprint(v)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Target is a weekly goal with this week's progress.
type Target struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Goal  float64 `json:"goal"`
	Value float64 `json:"value"`
	Days  int     `json:"days"` // the weekdays the goal is spread over (bit i = weekday i, 0 = Sunday)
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
		SELECT t.key, t.label, t.goal, COALESCE((SELECT SUM(m.value) FROM metrics m WHERE m.key = t.key AND m.date >= ?), 0), t.days
		FROM targets t ORDER BY t.position`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Target{}
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.Key, &t.Label, &t.Goal, &t.Value, &t.Days); err != nil {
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
