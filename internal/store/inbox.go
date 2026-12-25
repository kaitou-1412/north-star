package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Action is one change Claude proposes. Only Apply turns it into a write.
type Action struct {
	Type    string `json:"type"`    // add_task | move_task | complete_task | update_application | add_application | log_metric | rate_question | close_application
	Summary string `json:"summary"` // one line shown to the user

	TaskID   int64  `json:"task_id,omitempty"`
	Title    string `json:"title,omitempty"`
	Area     string `json:"area,omitempty"`
	Why      string `json:"why,omitempty"`
	EstMin   int    `json:"est_min,omitempty"`
	PlanDate string `json:"plan_date,omitempty"`
	First    bool   `json:"first,omitempty"`
	// add_task: the weekly target the task counts toward when ticked, and by how much (default 1).
	MetricKey    string  `json:"metric_key,omitempty"`
	MetricAmount float64 `json:"metric_amount,omitempty"`

	ApplicationID int64   `json:"application_id,omitempty"`
	Company       string  `json:"company,omitempty"`
	Role          string  `json:"role,omitempty"`
	Stage         *string `json:"stage,omitempty"`
	NextAction    *string `json:"next_action,omitempty"`
	NextDate      *string `json:"next_date,omitempty"`
	Note          *string `json:"note,omitempty"`

	Key   string  `json:"key,omitempty"`
	Value float64 `json:"value,omitempty"`
	Date  string  `json:"date,omitempty"`

	// rate_question: how one prep question went.
	EntryID string `json:"entry_id,omitempty"`
	Rating  string `json:"rating,omitempty"` // again | shaky | got
	Gap     string `json:"gap,omitempty"`

	Reason string `json:"reason,omitempty"` // close_application: one of CloseReasons
}

func validDate(d string) bool {
	_, err := time.Parse(dateLayout, d)
	return err == nil
}

// Validate checks an action's shape and references before it is stored.
func (s *Store) Validate(ctx context.Context, a Action) error {
	if strings.TrimSpace(a.Summary) == "" {
		return errors.New("summary is required")
	}
	switch a.Type {
	case "add_task":
		if a.Title == "" {
			return errors.New("add_task needs title")
		}
		if a.PlanDate != "" && !validDate(a.PlanDate) {
			return fmt.Errorf("bad plan_date %q", a.PlanDate)
		}
		if a.MetricKey == "" && a.MetricAmount != 0 {
			return errors.New("add_task: metric_amount needs metric_key")
		}
		if a.MetricKey != "" && !s.TargetExists(ctx, a.MetricKey) {
			return fmt.Errorf("add_task: unknown target %q (use a key from get_goals)", a.MetricKey)
		}
		if a.MetricAmount < 0 {
			return errors.New("add_task: metric_amount can't be negative")
		}
	case "move_task":
		if !validDate(a.PlanDate) {
			return fmt.Errorf("move_task needs plan_date YYYY-MM-DD, got %q", a.PlanDate)
		}
		if _, err := s.TaskByID(ctx, s.DB, a.TaskID); err != nil {
			return fmt.Errorf("task %d not found", a.TaskID)
		}
	case "complete_task":
		if _, err := s.TaskByID(ctx, s.DB, a.TaskID); err != nil {
			return fmt.Errorf("task %d not found", a.TaskID)
		}
	case "update_application":
		if _, err := s.ApplicationByID(ctx, s.DB, a.ApplicationID); err != nil {
			return fmt.Errorf("application %d not found", a.ApplicationID)
		}
		if a.Stage != nil && *a.Stage == "closed" {
			return errors.New("use close_application with a reason to close one")
		}
		if a.Stage != nil && !ValidStage(*a.Stage) {
			return fmt.Errorf("unknown stage %q", *a.Stage)
		}
		if a.NextDate != nil && *a.NextDate != "" && !validDate(*a.NextDate) {
			return fmt.Errorf("bad next_date %q", *a.NextDate)
		}
	case "add_application":
		if a.Company == "" {
			return errors.New("add_application needs company")
		}
		if a.Stage != nil && *a.Stage == "closed" {
			return errors.New("use close_application with a reason to close one")
		}
		if a.Stage != nil && !ValidStage(*a.Stage) {
			return fmt.Errorf("unknown stage %q", *a.Stage)
		}
		if a.NextDate != nil && *a.NextDate != "" && !validDate(*a.NextDate) {
			return fmt.Errorf("bad next_date %q", *a.NextDate)
		}
	case "log_metric":
		if !s.TargetExists(ctx, a.Key) {
			return fmt.Errorf("unknown metric key %q", a.Key)
		}
		if a.Value == 0 {
			return errors.New("log_metric needs a non-zero value")
		}
	case "close_application":
		app, err := s.ApplicationByID(ctx, s.DB, a.ApplicationID)
		if err != nil {
			return fmt.Errorf("application %d not found", a.ApplicationID)
		}
		if app.ClosedAt != "" {
			return fmt.Errorf("%s is already closed", app.Company)
		}
		if !validReason(a.Reason) {
			return fmt.Errorf("close_application: unknown reason %q (%s)", a.Reason, strings.Join(CloseReasons, ", "))
		}
	case "rate_question":
		if a.EntryID == "" {
			return errors.New("rate_question needs entry_id")
		}
		if _, ok := Interval[a.Rating]; !ok {
			return fmt.Errorf("rate_question: unknown rating %q (again, shaky or got)", a.Rating)
		}
	default:
		return fmt.Errorf("unknown action type %q", a.Type)
	}
	return nil
}

// undoOp reverses one applied action.
type undoOp struct {
	Kind string       `json:"kind"` // delete_task | restore_task | undone_task | delete_app | restore_app | delete_metric | delete_review
	ID   int64        `json:"id"`
	Task *Task        `json:"task,omitempty"`
	App  *Application `json:"app,omitempty"`
}

func (s *Store) applyOne(ctx context.Context, tx *sql.Tx, a Action) (undoOp, error) {
	switch a.Type {
	case "add_task":
		amount := a.MetricAmount
		if a.MetricKey != "" && amount == 0 {
			amount = 1
		}
		id, err := s.AddTask(ctx, tx, NewTask{PlanDate: a.PlanDate, Title: a.Title, Area: a.Area, Why: a.Why, EstMin: a.EstMin, First: a.First,
			MetricKey: a.MetricKey, MetricAmount: amount})
		return undoOp{Kind: "delete_task", ID: id}, err
	case "move_task":
		before, err := s.TaskByID(ctx, tx, a.TaskID)
		if err != nil {
			return undoOp{}, err
		}
		return undoOp{Kind: "restore_task", ID: a.TaskID, Task: &before}, s.MoveTask(ctx, tx, a.TaskID, a.PlanDate)
	case "complete_task":
		before, err := s.TaskByID(ctx, tx, a.TaskID)
		if err != nil {
			return undoOp{}, err
		}
		if before.Done {
			return undoOp{Kind: "noop"}, nil
		}
		return undoOp{Kind: "undone_task", ID: a.TaskID}, s.setTaskDone(ctx, tx, a.TaskID, true)
	case "update_application":
		before, err := s.ApplicationByID(ctx, tx, a.ApplicationID)
		if err != nil {
			return undoOp{}, err
		}
		after := before
		if a.Stage != nil {
			after.Stage = *a.Stage
		}
		if a.NextAction != nil {
			after.NextAction = *a.NextAction
		}
		if a.NextDate != nil {
			after.NextDate = *a.NextDate
		}
		if a.Note != nil {
			after.Note = *a.Note
		}
		if a.Role != "" {
			after.Role = a.Role
		}
		after.LastTouch = s.Today()
		return undoOp{Kind: "restore_app", ID: before.ID, App: &before}, s.SaveApplication(ctx, tx, after)
	case "add_application":
		app := Application{Company: a.Company, Role: a.Role, Stage: "applied"}
		if a.Stage != nil {
			app.Stage = *a.Stage
		}
		if a.NextAction != nil {
			app.NextAction = *a.NextAction
		}
		if a.NextDate != nil {
			app.NextDate = *a.NextDate
		}
		if a.Note != nil {
			app.Note = *a.Note
		}
		id, err := s.AddApplication(ctx, tx, app)
		return undoOp{Kind: "delete_app", ID: id}, err
	case "log_metric":
		id, err := s.LogMetric(ctx, tx, a.Key, a.Value, a.Date, "claude")
		return undoOp{Kind: "delete_metric", ID: id}, err
	case "close_application":
		before, err := s.ApplicationByID(ctx, tx, a.ApplicationID)
		if err != nil {
			return undoOp{}, err
		}
		after := before
		if a.Note != nil && strings.TrimSpace(*a.Note) != "" { // on top of the history, never instead of it
			after.Note = strings.TrimSpace(strings.TrimSpace(*a.Note) + "\n\n" + before.Note)
		}
		return undoOp{Kind: "restore_app", ID: before.ID, App: &before}, s.saveClosed(ctx, tx, after, a.Reason)
	case "rate_question":
		r, err := s.AddReview(ctx, tx, a.EntryID, a.Rating, a.Gap)
		return undoOp{Kind: "delete_review", ID: r.ID}, err
	}
	return undoOp{}, fmt.Errorf("unknown action type %q", a.Type)
}

func (s *Store) undoOne(ctx context.Context, tx *sql.Tx, u undoOp) error {
	switch u.Kind {
	case "noop":
		return nil
	case "delete_task":
		_, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, u.ID)
		return err
	case "restore_task":
		_, err := tx.ExecContext(ctx, `UPDATE tasks SET plan_date = ?, position = ?, skipped_at = ? WHERE id = ?`,
			u.Task.PlanDate, u.Task.Position, nullable(u.Task.SkippedAt), u.ID)
		return err
	case "undone_task":
		return s.setTaskDone(ctx, tx, u.ID, false)
	case "delete_app":
		return s.DeleteApplication(ctx, tx, u.ID)
	case "restore_app":
		return s.SaveApplication(ctx, tx, *u.App)
	case "delete_metric":
		_, err := tx.ExecContext(ctx, `DELETE FROM metrics WHERE id = ?`, u.ID)
		return err
	case "delete_review": // the rating before it, if any, counts again
		_, err := tx.ExecContext(ctx, `DELETE FROM prep_reviews WHERE id = ?`, u.ID)
		return err
	}
	return fmt.Errorf("unknown undo kind %q", u.Kind)
}

// InboxItem is one "Tell Claude" note and what came of it.
type InboxItem struct {
	ID        int64    `json:"id"`
	CreatedAt string   `json:"created_at"`
	Note      string   `json:"note"`
	Status    string   `json:"status"`
	Rationale string   `json:"rationale"`
	Proposals []Action `json:"proposals"`
	Applied   []int    `json:"applied"`
	Error     string   `json:"error"`
	ErrorKind string   `json:"error_kind"` // not_installed | logged_out | limit | timeout | other
	Step      int      `json:"step"`       // 0 reading plan, 1 reading pipeline, 2 writing suggestions
	SendAt    string   `json:"send_at"`    // queued: when it will be sent (RFC 3339)
	SessionID string   `json:"session_id"`
	CanUndo   bool     `json:"can_undo"`
	Changed   int      `json:"changed"` // how many changes were applied
}

// CreateInbox stores a new note in the "thinking" state.
func (s *Store) CreateInbox(ctx context.Context, note string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO inbox (created_at, note, status) VALUES (?, ?, 'thinking')`, s.stamp(), note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Inbox returns one inbox item.
func (s *Store) Inbox(ctx context.Context, id int64) (InboxItem, error) {
	var it InboxItem
	var props, applied string
	err := s.DB.QueryRowContext(ctx,
		`SELECT `+inboxCols+` FROM inbox WHERE id = ?`, id).
		Scan(&it.ID, &it.CreatedAt, &it.Note, &it.Status, &it.Rationale, &props, &applied, &it.Error, &it.ErrorKind, &it.Step, &it.SendAt, &it.SessionID)
	if err != nil {
		return it, err
	}
	return it, decodeInbox(&it, props, applied)
}

const inboxCols = `id, created_at, note, status, rationale, proposals_json, applied_json, error, error_kind, step, COALESCE(send_at, ''), session_id`

func decodeInbox(it *InboxItem, props, applied string) error {
	if err := json.Unmarshal([]byte(props), &it.Proposals); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(applied), &it.Applied); err != nil {
		return err
	}
	it.Changed = len(it.Applied)
	return nil
}

// RecentInbox returns the newest notes, with CanUndo set where Undo is still
// safe: the item is applied and no newer applied item touched the same rows.
func (s *Store) RecentInbox(ctx context.Context, limit int) ([]InboxItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+inboxCols+`, undo_json FROM inbox ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxItem{}
	touchedLater := map[string]bool{}
	for rows.Next() {
		var it InboxItem
		var props, applied, undo string
		if err := rows.Scan(&it.ID, &it.CreatedAt, &it.Note, &it.Status, &it.Rationale, &props, &applied, &it.Error, &it.ErrorKind, &it.Step, &it.SendAt, &it.SessionID, &undo); err != nil {
			return nil, err
		}
		if err := decodeInbox(&it, props, applied); err != nil {
			return nil, err
		}
		keys := touched(undo)
		if it.Status == "applied" {
			it.CanUndo = true
			for _, k := range keys {
				if touchedLater[k] {
					it.CanUndo = false
				}
			}
			for _, k := range keys {
				touchedLater[k] = true
			}
		}
		if len(out) < limit {
			out = append(out, it)
		}
	}
	return out, rows.Err()
}

// touched lists the rows an applied item changed, as "task:3", "app:5", "metric:9".
func touched(undoJSON string) []string {
	var ops []undoOp
	if json.Unmarshal([]byte(undoJSON), &ops) != nil {
		return nil
	}
	var out []string
	for _, o := range ops {
		switch o.Kind {
		case "delete_task", "restore_task", "undone_task":
			out = append(out, fmt.Sprintf("task:%d", o.ID))
		case "delete_app", "restore_app":
			out = append(out, fmt.Sprintf("app:%d", o.ID))
		case "delete_metric":
			out = append(out, fmt.Sprintf("metric:%d", o.ID))
		case "delete_review":
			out = append(out, fmt.Sprintf("review:%d", o.ID))
		}
	}
	return out
}

// FailInterrupted marks notes left "thinking" by a stopped server as failed.
func (s *Store) FailInterrupted(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE inbox SET status = 'failed', error_kind = 'other',
		error = 'North Star stopped while Claude was working, so nothing was changed.', finished_at = ? WHERE status = 'thinking'`, s.stamp())
	return err
}

// SetInboxStep records progress while Claude works (only while thinking).
func (s *Store) SetInboxStep(ctx context.Context, id int64, step int) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE inbox SET step = MAX(step, ?) WHERE id = ? AND status = 'thinking'`, step, id)
	return err
}

// CancelInbox marks a running item cancelled. It reports whether it was still running.
func (s *Store) CancelInbox(ctx context.Context, id int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE inbox SET status = 'cancelled', finished_at = ? WHERE id = ? AND status = 'thinking'`, s.stamp(), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// QueueInbox schedules a failed item to be sent again at sendAt (after a usage limit resets).
func (s *Store) QueueInbox(ctx context.Context, id int64, sendAt time.Time) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE inbox SET status = 'queued', send_at = ? WHERE id = ? AND status = 'failed'`, sendAt.Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("item %d can't be queued", id)
	}
	return nil
}

// UnqueueInbox undoes QueueInbox: the item goes back to failed.
func (s *Store) UnqueueInbox(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE inbox SET status = 'failed', send_at = NULL WHERE id = ? AND status = 'queued'`, id)
	return err
}

// ClaimDueQueued moves queued items whose time has come back to thinking and returns them.
func (s *Store) ClaimDueQueued(ctx context.Context) ([]InboxItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM inbox WHERE status = 'queued' AND send_at <= ?`, s.stamp())
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	var out []InboxItem
	for _, id := range ids {
		res, err := s.DB.ExecContext(ctx, `UPDATE inbox SET status = 'thinking', step = 0, error = '', error_kind = '', send_at = NULL WHERE id = ? AND status = 'queued'`, id)
		if err != nil {
			return out, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			it, err := s.Inbox(ctx, id)
			if err != nil {
				return out, err
			}
			out = append(out, it)
		}
	}
	return out, nil
}

// LatestOpenInbox returns the newest item still thinking or ready, if any.
func (s *Store) LatestOpenInbox(ctx context.Context) (*InboxItem, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT id FROM inbox WHERE status IN ('thinking','ready','failed','queued') AND created_at >= ? ORDER BY id DESC LIMIT 1`,
		s.Now().Add(-12*time.Hour).Format(time.RFC3339)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	it, err := s.Inbox(ctx, id)
	return &it, err
}

// Propose stores Claude's proposal. Every action is validated first.
func (s *Store) Propose(ctx context.Context, id int64, rationale string, actions []Action) error {
	if strings.TrimSpace(rationale) == "" {
		return errors.New("rationale is required")
	}
	for i, a := range actions {
		if err := s.Validate(ctx, a); err != nil {
			return fmt.Errorf("action %d (%s): %w", i, a.Type, err)
		}
	}
	b, err := json.Marshal(actions)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx,
		`UPDATE inbox SET status = 'ready', rationale = ?, proposals_json = ?, finished_at = ? WHERE id = ? AND status = 'thinking'`,
		rationale, string(b), s.stamp(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("inbox item %d is not waiting for a proposal", id)
	}
	return nil
}

// FinishInbox records the Claude session and, if nothing was proposed, the failure.
func (s *Store) FinishInbox(ctx context.Context, id int64, sessionID, errMsg, errKind string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE inbox SET session_id = ? WHERE id = ?`, sessionID, id)
	if err != nil {
		return err
	}
	if errMsg == "" {
		errMsg = "Claude finished without proposing changes."
	}
	_, err = s.DB.ExecContext(ctx,
		`UPDATE inbox SET status = 'failed', error = ?, error_kind = ?, finished_at = ? WHERE id = ? AND status = 'thinking'`, errMsg, errKind, s.stamp(), id)
	return err
}

// ApplyInbox applies the chosen proposals in one transaction and keeps what's needed to undo them.
func (s *Store) ApplyInbox(ctx context.Context, id int64, picks []int) error {
	it, err := s.Inbox(ctx, id)
	if err != nil {
		return err
	}
	if it.Status != "ready" {
		return fmt.Errorf("item %d is %s, not ready", id, it.Status)
	}
	return s.Tx(ctx, func(tx *sql.Tx) error {
		var undo []undoOp
		for _, i := range picks {
			if i < 0 || i >= len(it.Proposals) {
				return fmt.Errorf("no proposal %d", i)
			}
			u, err := s.applyOne(ctx, tx, it.Proposals[i])
			if err != nil {
				return fmt.Errorf("%s: %w", it.Proposals[i].Summary, err)
			}
			undo = append(undo, u)
		}
		ub, _ := json.Marshal(undo)
		pb, _ := json.Marshal(picks)
		_, err := tx.ExecContext(ctx, `UPDATE inbox SET status = 'applied', undo_json = ?, applied_json = ?, applied_at = ? WHERE id = ?`,
			string(ub), string(pb), s.stamp(), id)
		return err
	})
}

// UndoInbox reverses an applied item, newest change first.
func (s *Store) UndoInbox(ctx context.Context, id int64) error {
	var status, ub string
	if err := s.DB.QueryRowContext(ctx, `SELECT status, undo_json FROM inbox WHERE id = ?`, id).Scan(&status, &ub); err != nil {
		return err
	}
	if status != "applied" {
		return fmt.Errorf("item %d is %s, not applied", id, status)
	}
	var undo []undoOp
	if err := json.Unmarshal([]byte(ub), &undo); err != nil {
		return err
	}
	return s.Tx(ctx, func(tx *sql.Tx) error {
		for i := len(undo) - 1; i >= 0; i-- {
			if err := s.undoOne(ctx, tx, undo[i]); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE inbox SET status = 'undone' WHERE id = ?`, id)
		return err
	})
}

// DismissInbox closes an item without applying anything.
func (s *Store) DismissInbox(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE inbox SET status = 'dismissed' WHERE id = ? AND status IN ('ready','failed','thinking')`, id)
	return err
}

// DashboardSessionIDs returns every Claude session id the dashboard has used.
func (s *Store) DashboardSessionIDs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT session_id FROM inbox WHERE session_id != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
