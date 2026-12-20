package store

import (
	"context"
	"fmt"
	"time"
)

// Review is the latest rating of one prep question.
type Review struct {
	ID      int64  `json:"id"`
	EntryID string `json:"entry_id"`
	Rating  string `json:"rating"` // again | shaky | got
	At      string `json:"at"`     // RFC 3339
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
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.entry_id, r.rating, r.at FROM prep_reviews r
		WHERE r.id = (SELECT MAX(id) FROM prep_reviews x WHERE x.entry_id = r.entry_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Review{}
	for rows.Next() {
		var r Review
		if err := rows.Scan(&r.ID, &r.EntryID, &r.Rating, &r.At); err != nil {
			return nil, err
		}
		out[r.EntryID] = r
	}
	return out, rows.Err()
}

// AddReview records a rating and returns it (its id is what Undo removes).
func (s *Store) AddReview(ctx context.Context, entryID, rating string) (Review, error) {
	if _, ok := Interval[rating]; !ok {
		return Review{}, fmt.Errorf("unknown rating %q", rating)
	}
	if entryID == "" {
		return Review{}, fmt.Errorf("entry id is required")
	}
	r := Review{EntryID: entryID, Rating: rating, At: s.stamp()}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO prep_reviews (entry_id, rating, at) VALUES (?, ?, ?)`, r.EntryID, r.Rating, r.At)
	if err != nil {
		return r, err
	}
	r.ID, err = res.LastInsertId()
	return r, err
}

// DeleteReview removes one rating (Undo). The previous rating, if any, becomes the latest again.
func (s *Store) DeleteReview(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM prep_reviews WHERE id = ?`, id)
	return err
}

// PracticeDone returns the practice items ticked for each practice entry.
func (s *Store) PracticeDone(ctx context.Context) (map[string]map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT entry_id, item FROM prep_practice`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]bool{}
	for rows.Next() {
		var e, it string
		if err := rows.Scan(&e, &it); err != nil {
			return nil, err
		}
		if out[e] == nil {
			out[e] = map[string]bool{}
		}
		out[e][it] = true
	}
	return out, rows.Err()
}

// SetPractice ticks or unticks one practice item.
func (s *Store) SetPractice(ctx context.Context, entryID, item string, done bool) error {
	if done {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO prep_practice (entry_id, item, done_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, entryID, item, s.stamp())
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM prep_practice WHERE entry_id = ? AND item = ?`, entryID, item)
	return err
}
