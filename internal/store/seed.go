package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
)

// SeedFile is the shape of a seed JSON file. Real seeds live outside the
// repository (e.g. ~/.north-star/seed.json); testdata/sample-seed.json is fake.
type SeedFile struct {
	DisplayName  string        `json:"display_name"`
	Goal         string        `json:"goal"`
	Targets      []Target      `json:"targets"`
	Milestones   []Milestone   `json:"milestones"`
	Routine      []RoutineItem `json:"routine"`
	RoutineTasks []RoutineTask `json:"routine_tasks"`
	Applications []Application `json:"applications"`
	Today        []NewTask     `json:"today"`
}

// RoutineTask is a weekday template entry.
type RoutineTask struct {
	Weekdays     []int   `json:"weekdays"` // 0 = Sunday
	Title        string  `json:"title"`
	Area         string  `json:"area"`
	Why          string  `json:"why"`
	EstMin       int     `json:"est_min"`
	MetricKey    string  `json:"metric_key"`
	MetricAmount float64 `json:"metric_amount"`
	Starts       string  `json:"starts,omitempty"`      // YYYY-MM-DD: first day it runs, and the anchor for every_weeks
	Ends         string  `json:"ends,omitempty"`        // YYYY-MM-DD: last day it runs
	EveryWeeks   int     `json:"every_weeks,omitempty"` // 2 = every other week from starts
}

// SeedFromFile loads a seed file into an empty database. It refuses to run
// twice so it can never duplicate or overwrite real data.
func (s *Store) SeedFromFile(ctx context.Context, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var f SeedFile
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return s.Seed(ctx, f)
}

// Seed loads f into an empty database.
func (s *Store) Seed(ctx context.Context, f SeedFile) error {
	if done, _ := s.Setting(ctx, "seeded_at", ""); done != "" {
		return fmt.Errorf("database was already seeded at %s", done)
	}
	return s.Tx(ctx, func(tx *sql.Tx) error {
		set := func(k, v string) error {
			if v == "" {
				return nil
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v)
			return err
		}
		if err := set("display_name", f.DisplayName); err != nil {
			return err
		}
		if err := set("goal", f.Goal); err != nil {
			return err
		}
		for i, t := range f.Targets {
			if _, err := tx.ExecContext(ctx, `INSERT INTO targets (key, position, label, goal) VALUES (?, ?, ?, ?)`, t.Key, i, t.Label, t.Goal); err != nil {
				return err
			}
		}
		for i, m := range f.Milestones {
			if _, err := tx.ExecContext(ctx, `INSERT INTO milestones (position, label, value, total, note) VALUES (?, ?, ?, ?, ?)`, i, m.Label, m.Value, m.Total, m.Note); err != nil {
				return err
			}
		}
		for i, r := range f.Routine {
			if _, err := tx.ExecContext(ctx, `INSERT INTO routine (position, when_label, what) VALUES (?, ?, ?)`, i, r.When, r.What); err != nil {
				return err
			}
		}
		for i, r := range f.RoutineTasks {
			est := r.EstMin
			if est <= 0 {
				est = 30
			}
			for _, wd := range r.Weekdays {
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO routine_tasks (weekday, position, title, area, why, est_min, metric_key, metric_amount, starts, ends, every_weeks) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					wd, i, r.Title, r.Area, r.Why, est, r.MetricKey, r.MetricAmount, r.Starts, r.Ends, max(1, r.EveryWeeks)); err != nil {
					return err
				}
			}
		}
		for _, a := range f.Applications {
			if _, err := s.AddApplication(ctx, tx, a); err != nil {
				return fmt.Errorf("application %s: %w", a.Company, err)
			}
		}
		for _, t := range f.Today {
			t.PlanDate = s.Today()
			if _, err := s.AddTask(ctx, tx, t); err != nil {
				return err
			}
		}
		return set("seeded_at", s.stamp())
	})
}
