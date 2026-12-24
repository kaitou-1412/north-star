package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// migrations bring a database from schema.sql's first shape to the current one.
// migrations[i] moves PRAGMA user_version from i to i+1. Never edit an entry
// that has shipped: add a new one.
var migrations = []func(ctx context.Context, tx *sql.Tx) error{
	migrateDesignV1,
	migrateGoalSteps,
	migrateUsageDays,
	migrateRoutineDates,
	migrateReviewGaps,
}

// migrate applies every migration the database hasn't seen, each in its own transaction.
func migrate(ctx context.Context, db *sql.DB) error {
	var v int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	for ; v < len(migrations); v++ {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := migrations[v](ctx, tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// migrateDesignV1 adds what the reviewed design needs: editable and closable
// applications, a structured routine, milestone sources, target pace, goals,
// the AI learning path, interview prep progress and a richer Tell Claude inbox.
func migrateDesignV1(ctx context.Context, tx *sql.Tx) error {
	stmts := []string{
		`ALTER TABLE applications ADD COLUMN link TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE applications ADD COLUMN closed_at TEXT`,
		`ALTER TABLE applications ADD COLUMN close_reason TEXT NOT NULL DEFAULT ''`,

		// Bit i set = the row applies on weekday i (0 = Sunday, like time.Weekday).
		`ALTER TABLE routine ADD COLUMN days INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE targets ADD COLUMN days INTEGER NOT NULL DEFAULT 127`,

		// kind: manual (a + button), fixed (no control), prep (counts Got it answers in a prep section)
		`ALTER TABLE milestones ADD COLUMN kind TEXT NOT NULL DEFAULT 'manual'`,
		`ALTER TABLE milestones ADD COLUMN source TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE milestones ADD COLUMN unit TEXT NOT NULL DEFAULT ''`,

		`CREATE TABLE goals (
			key         TEXT PRIMARY KEY,
			position    INTEGER NOT NULL DEFAULT 0,
			area        TEXT NOT NULL,
			title       TEXT NOT NULL,
			detail      TEXT NOT NULL DEFAULT '',
			target_date TEXT,
			status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','soon','done')),
			measure     TEXT NOT NULL CHECK (measure IN ('stage','proof'))
		)`,
		`CREATE TABLE learning_items (
			key         TEXT PRIMARY KEY,
			goal_key    TEXT NOT NULL,
			position    INTEGER NOT NULL,
			phase       TEXT NOT NULL,
			kind        TEXT NOT NULL CHECK (kind IN ('course','book')),
			title       TEXT NOT NULL,
			authors     TEXT NOT NULL DEFAULT '',
			project     TEXT NOT NULL DEFAULT '',
			details     TEXT NOT NULL DEFAULT '',
			status      TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned','learning','proof','done')),
			finished_at TEXT,
			proof_url   TEXT NOT NULL DEFAULT '',
			proof_kind  TEXT NOT NULL DEFAULT '',
			CHECK (status != 'done' OR proof_url != '')
		)`,
		`CREATE TABLE prep_reviews (
			id       INTEGER PRIMARY KEY,
			entry_id TEXT NOT NULL,
			rating   TEXT NOT NULL CHECK (rating IN ('again','shaky','got')),
			at       TEXT NOT NULL
		)`,
		`CREATE INDEX prep_reviews_by_entry ON prep_reviews (entry_id, at)`,
		`CREATE TABLE prep_practice (
			entry_id TEXT NOT NULL,
			item     TEXT NOT NULL,
			done_at  TEXT NOT NULL,
			PRIMARY KEY (entry_id, item)
		)`,

		// The inbox gains cancelled and queued states, so its CHECK must be rebuilt.
		`CREATE TABLE inbox_v2 (
			id             INTEGER PRIMARY KEY,
			created_at     TEXT NOT NULL,
			note           TEXT NOT NULL,
			status         TEXT NOT NULL CHECK (status IN ('thinking','ready','applied','dismissed','failed','undone','cancelled','queued')),
			rationale      TEXT NOT NULL DEFAULT '',
			proposals_json TEXT NOT NULL DEFAULT '[]',
			applied_json   TEXT NOT NULL DEFAULT '[]',
			undo_json      TEXT NOT NULL DEFAULT '[]',
			error          TEXT NOT NULL DEFAULT '',
			error_kind     TEXT NOT NULL DEFAULT '',
			step           INTEGER NOT NULL DEFAULT 0,
			send_at        TEXT,
			session_id     TEXT NOT NULL DEFAULT '',
			applied_at     TEXT,
			finished_at    TEXT
		)`,
		`INSERT INTO inbox_v2 (id, created_at, note, status, rationale, proposals_json, applied_json, undo_json, error, session_id, applied_at, finished_at)
		 SELECT id, created_at, note, status, rationale, proposals_json, applied_json, undo_json, error, session_id, applied_at, finished_at FROM inbox`,
		`DROP TABLE inbox`,
		`ALTER TABLE inbox_v2 RENAME TO inbox`,
	}
	for _, q := range stmts {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", firstLine(q), err)
		}
	}
	// Turn the existing routine labels ("Monday to Friday") into day masks.
	rows, err := tx.QueryContext(ctx, `SELECT id, when_label FROM routine`)
	if err != nil {
		return err
	}
	type lab struct {
		id   int64
		when string
	}
	var labels []lab
	for rows.Next() {
		var l lab
		if err := rows.Scan(&l.id, &l.when); err != nil {
			rows.Close()
			return err
		}
		labels = append(labels, l)
	}
	rows.Close()
	for _, l := range labels {
		if _, err := tx.ExecContext(ctx, `UPDATE routine SET days = ? WHERE id = ?`, ParseDays(l.when), l.id); err != nil {
			return err
		}
	}
	return nil
}

// migrateReviewGaps lets a rating say what was missing, so the next session starts there.
func migrateReviewGaps(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `ALTER TABLE prep_reviews ADD COLUMN gap TEXT NOT NULL DEFAULT ''`)
	return err
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i > 0 {
		return s[:i]
	}
	return s
}

var dayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// ParseDays reads labels like "Monday to Friday", "Tuesday, Thursday" or "Every day" into a day mask.
func ParseDays(label string) int {
	l := strings.ToLower(label)
	if strings.Contains(l, "every day") || strings.Contains(l, "daily") {
		return 127
	}
	idx := func(name string) int {
		for i, d := range dayNames {
			if strings.HasPrefix(strings.ToLower(d), name) {
				return i
			}
		}
		return -1
	}
	mask := 0
	if parts := strings.SplitN(l, " to ", 2); len(parts) == 2 {
		a, b := idx(strings.TrimSpace(parts[0])), idx(strings.TrimSpace(parts[1]))
		if a >= 0 && b >= 0 {
			for i := a; ; i = (i + 1) % 7 {
				mask |= 1 << i
				if i == b {
					break
				}
			}
			return mask
		}
	}
	for _, w := range strings.FieldsFunc(l, func(r rune) bool { return r == ',' || r == ' ' || r == '&' }) {
		if w == "and" || len(w) < 3 {
			continue
		}
		if i := idx(w); i >= 0 {
			mask |= 1 << i
		}
	}
	return mask
}

// DaysLabel renders a day mask the way people say it: "Monday to Friday", "Tuesday, Thursday".
func DaysLabel(mask int) string {
	mask &= 127
	switch mask {
	case 0:
		return "No days yet"
	case 127:
		return "Every day"
	case 0b0111110:
		return "Monday to Friday"
	case 0b1000001:
		return "Weekends"
	}
	var out []string
	for _, i := range []int{1, 2, 3, 4, 5, 6, 0} { // Monday first
		if mask&(1<<i) != 0 {
			out = append(out, dayNames[i])
		}
	}
	return strings.Join(out, ", ")
}
