package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// migrateRoutineDates lets a routine task run for a stretch of dates, and every
// other week: a contest every day until 28 Feb, the biweekly one on alternate Saturdays.
func migrateRoutineDates(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`ALTER TABLE routine_tasks ADD COLUMN starts TEXT NOT NULL DEFAULT ''`, // YYYY-MM-DD; also the anchor for every_weeks
		`ALTER TABLE routine_tasks ADD COLUMN ends TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE routine_tasks ADD COLUMN every_weeks INTEGER NOT NULL DEFAULT 1`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// routineApplies reports whether a routine task with these dates runs on date
// (YYYY-MM-DD; the weekday is checked by the caller).
func routineApplies(starts, ends string, everyWeeks int, date string) bool {
	if starts != "" && date < starts || ends != "" && date > ends {
		return false
	}
	if everyWeeks > 1 && starts != "" {
		a, err1 := time.Parse(dateLayout, starts)
		d, err2 := time.Parse(dateLayout, date)
		if err1 != nil || err2 != nil {
			return false
		}
		days := int(d.Sub(a).Hours()/24 + 0.5)
		return (days/7)%everyWeeks == 0
	}
	return true
}

// importRoutine adds routine tasks (matched by weekday, title and start date, so a
// repeat import changes nothing) and routine rows (matched by text). A dated routine
// task is also added to days from today that are already planned, since planning
// from the routine only fills empty days.
func (s *Store) importRoutine(ctx context.Context, tx *sql.Tx, f ImportFile) error {
	for i, r := range f.RoutineTasks {
		if r.Title == "" || len(r.Weekdays) == 0 {
			return fmt.Errorf("routine task %d needs a title and weekdays", i)
		}
		if r.EveryWeeks < 1 {
			r.EveryWeeks = 1
		}
		if r.EveryWeeks > 1 && r.Starts == "" {
			return fmt.Errorf("routine task %q repeats every %d weeks, so it needs a start date", r.Title, r.EveryWeeks)
		}
		for _, v := range []string{r.Starts, r.Ends} {
			if _, err := time.Parse(dateLayout, v); v != "" && err != nil {
				return fmt.Errorf("routine task %q: bad date %q", r.Title, v)
			}
		}
		if r.EstMin <= 0 {
			r.EstMin = 30
		}
		for _, wd := range r.Weekdays {
			if wd < 0 || wd > 6 {
				return fmt.Errorf("routine task %q: weekday %d", r.Title, wd)
			}
			var n int
			tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM routine_tasks WHERE weekday = ? AND title = ? AND starts = ?`, wd, r.Title, r.Starts).Scan(&n)
			if n > 0 {
				if _, err := tx.ExecContext(ctx, `UPDATE routine_tasks SET area = ?, why = ?, est_min = ?, metric_key = ?, metric_amount = ?, ends = ?, every_weeks = ?
					WHERE weekday = ? AND title = ? AND starts = ?`, r.Area, r.Why, r.EstMin, r.MetricKey, r.MetricAmount, r.Ends, r.EveryWeeks, wd, r.Title, r.Starts); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO routine_tasks (weekday, position, title, area, why, est_min, metric_key, metric_amount, starts, ends, every_weeks)
				VALUES (?, (SELECT COALESCE(MAX(position), 0) + 1 FROM routine_tasks), ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				wd, r.Title, r.Area, r.Why, r.EstMin, r.MetricKey, r.MetricAmount, r.Starts, r.Ends, r.EveryWeeks); err != nil {
				return err
			}
		}
		if r.Starts == "" && r.Ends == "" {
			continue
		}
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT plan_date FROM tasks WHERE plan_date >= ? ORDER BY plan_date`, s.Today())
		if err != nil {
			return err
		}
		var dates []string
		for rows.Next() {
			var d string
			rows.Scan(&d)
			dates = append(dates, d)
		}
		rows.Close()
		for _, d := range dates {
			t, err := time.Parse(dateLayout, d)
			if err != nil || !hasInt(r.Weekdays, int(t.Weekday())) || !routineApplies(r.Starts, r.Ends, r.EveryWeeks, d) {
				continue
			}
			var n int
			tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE plan_date = ? AND title = ?`, d, r.Title).Scan(&n)
			if n > 0 {
				continue
			}
			if _, err := s.AddTask(ctx, tx, NewTask{PlanDate: d, Title: r.Title, Area: r.Area, Why: r.Why, EstMin: r.EstMin,
				MetricKey: r.MetricKey, MetricAmount: r.MetricAmount}); err != nil {
				return err
			}
		}
	}
	for _, it := range f.Routine {
		what := strings.TrimSpace(it.What)
		if what == "" || it.Days&127 == 0 {
			return fmt.Errorf("routine row %q needs text and days", it.What)
		}
		var n int
		tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM routine WHERE what = ?`, what).Scan(&n)
		if n > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO routine (position, when_label, what, days) VALUES ((SELECT COALESCE(MAX(position), -1) + 1 FROM routine), ?, ?, ?)`,
			DaysLabel(it.Days), what, it.Days&127); err != nil {
			return err
		}
	}
	return nil
}

func hasInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
