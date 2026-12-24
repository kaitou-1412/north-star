package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Review is the latest rating of one prep question.
type Review struct {
	ID      int64  `json:"id"`
	EntryID string `json:"entry_id"`
	Rating  string `json:"rating"` // again | shaky | got
	At      string `json:"at"`     // RFC 3339
	Gap     string `json:"gap"`    // what was missing, in a line
}

// Interval is how long each rating waits before the question is due again.
var Interval = map[string]int{"again": 1, "shaky": 3, "got": 10}

// DueOn is the date (YYYY-MM-DD, local) a review comes back.
func (r Review) DueOn() string {
	t, err := time.Parse(time.RFC3339, r.At)
	if err != nil {
		return ""
	}
	return t.Local().AddDate(0, 0, Interval[r.Rating]).Format(dateLayout)
}

// LatestReviews returns each question's most recent rating, keyed by entry id.
func (s *Store) LatestReviews(ctx context.Context) (map[string]Review, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.entry_id, r.rating, r.at, r.gap FROM prep_reviews r
		WHERE r.id = (SELECT MAX(id) FROM prep_reviews x WHERE x.entry_id = r.entry_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Review{}
	for rows.Next() {
		var r Review
		if err := rows.Scan(&r.ID, &r.EntryID, &r.Rating, &r.At, &r.Gap); err != nil {
			return nil, err
		}
		out[r.EntryID] = r
	}
	return out, rows.Err()
}

// AddReview records a rating and returns it (its id is what Undo removes).
func (s *Store) AddReview(ctx context.Context, q querier, entryID, rating, gap string) (Review, error) {
	if _, ok := Interval[rating]; !ok {
		return Review{}, fmt.Errorf("unknown rating %q", rating)
	}
	if entryID == "" {
		return Review{}, fmt.Errorf("entry id is required")
	}
	r := Review{EntryID: entryID, Rating: rating, At: s.stamp(), Gap: strings.TrimSpace(gap)}
	res, err := q.ExecContext(ctx, `INSERT INTO prep_reviews (entry_id, rating, at, gap) VALUES (?, ?, ?, ?)`, r.EntryID, r.Rating, r.At, r.Gap)
	if err != nil {
		return r, err
	}
	r.ID, err = res.LastInsertId()
	return r, err
}
