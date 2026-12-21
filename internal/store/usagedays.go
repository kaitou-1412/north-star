package store

import (
	"context"
	"database/sql"
	"time"
)

// migrateUsageDays adds daily Claude token totals. Claude Code keeps about 30 days of
// logs, so North Star saves each day's total to keep a longer history.
func migrateUsageDays(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE usage_days (
		day        TEXT PRIMARY KEY, -- YYYY-MM-DD, local time
		total      INTEGER NOT NULL, -- input + output + cache write + cache read
		cache_read INTEGER NOT NULL,
		updated_at TEXT NOT NULL
	)`)
	return err
}

// DayTokens is one day's Claude token use.
type DayTokens struct {
	Total   int64
	CacheRd int64
}

// SaveUsageDays records daily totals. A day's total only ever goes up: once Claude
// Code deletes old logs, re-reading them gives smaller numbers, which are ignored.
func (s *Store) SaveUsageDays(ctx context.Context, days map[string]DayTokens) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.Now().Format(time.RFC3339)
	for day, d := range days {
		if _, err := tx.ExecContext(ctx, `INSERT INTO usage_days (day, total, cache_read, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(day) DO UPDATE SET
				cache_read = CASE WHEN excluded.total > usage_days.total THEN excluded.cache_read ELSE usage_days.cache_read END,
				updated_at = CASE WHEN excluded.total > usage_days.total THEN excluded.updated_at ELSE usage_days.updated_at END,
				total      = max(usage_days.total, excluded.total)`, day, d.Total, d.CacheRd, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UsageDays returns every recorded day.
func (s *Store) UsageDays(ctx context.Context) (map[string]DayTokens, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT day, total, cache_read FROM usage_days`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]DayTokens{}
	for rows.Next() {
		var day string
		var d DayTokens
		if err := rows.Scan(&day, &d.Total, &d.CacheRd); err != nil {
			return nil, err
		}
		out[day] = d
	}
	return out, rows.Err()
}
