// Package api serves the JSON API and the built web UI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/claude"
	"github.com/kaitou-1412/north-star/internal/store"
	"github.com/kaitou-1412/north-star/internal/usage"
	"github.com/kaitou-1412/north-star/internal/weather"
)

// Server holds the API's dependencies.
type Server struct {
	Store      *store.Store
	Runner     *claude.Runner
	Usage      *usage.Scanner
	LimitsPath string
	ChatDir    string // Claude Code working directory used for chats and sends
	Web        fs.FS  // built UI (index.html at the root)
	Log        *slog.Logger
	Prep       *app.PrepFiles
	Restart    Restart // how to start the server again, shown when it is down
	DataDir    string  // holds context.md
	Weather    *weather.Client

	thoughtMu   sync.Mutex
	thoughtBusy bool // a thought is being written
}

// Restart tells the page how to bring the server back, so the offline banner
// (shown when the page can no longer reach it) can name the right command.
type Restart struct {
	Command string `json:"command"`
	Managed bool   `json:"managed"` // launchd runs it and restarts it after a crash
}

// Routes returns the HTTP handler.
func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Route("/api", func(r chi.Router) {
		r.Get("/meta", s.meta)
		r.Get("/home", s.home)
		r.Post("/plan-day", s.planDay)
		r.Post("/tasks/{id}/done", s.taskDone)
		r.Post("/tasks/{id}/skip", s.taskSkip)
		r.Post("/tasks/{id}/unskip", s.taskUnskip)
		r.Post("/day-time", s.dayTime)
		r.Get("/career", s.career)
		r.Post("/applications", s.addApplication)
		r.Put("/applications/{id}", s.saveApplication)
		r.Delete("/applications/{id}", s.deleteApplication)
		r.Post("/applications/{id}/complete", s.completeNext)
		r.Post("/applications/{id}/close", s.closeApplication)
		r.Post("/milestones/{id}/add", s.addMilestone)
		r.Put("/routine", s.saveRoutine)
		r.Post("/metrics", s.logMetric)
		r.Delete("/metrics/{id}", s.deleteMetric)
		r.Get("/prep", s.prep)
		r.Post("/prep/reviews", s.addReview)
		r.Delete("/prep/reviews/{id}", s.deleteReview)
		r.Post("/prep/practice", s.setPractice)
		r.Get("/ai", s.ai)
		r.Put("/learning/{key}", s.setLearning)
		r.Post("/inbox", s.createInbox)
		r.Get("/inbox/recent", s.recentInbox)
		r.Get("/inbox/{id}", s.getInbox)
		r.Post("/inbox/{id}/apply", s.applyInbox)
		r.Post("/inbox/{id}/undo", s.undoInbox)
		r.Post("/inbox/{id}/dismiss", s.dismissInbox)
		r.Post("/inbox/{id}/cancel", s.cancelInbox)
		r.Post("/inbox/{id}/queue", s.queueInbox)
		r.Post("/inbox/{id}/unqueue", s.unqueueInbox)
		r.Get("/usage", s.usage)
		r.Get("/usage/history", s.usageHistory)
		r.Get("/limits", s.limits)
		s.goalRoutes(r)
		s.ambientRoutes(r)
	})
	r.Handle("/*", s.spa())
	return r
}

// spa serves files from the build, falling back to index.html for app routes.
func (s *Server) spa() http.Handler {
	files := http.FileServer(http.FS(s.Web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(s.Web, p); err == nil {
				files.ServeHTTP(w, r)
				return
			}
		}
		b, err := fs.ReadFile(s.Web, "index.html")
		if err != nil {
			http.Error(w, "UI not built: run `make build`", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, code int, err error) {
	if code >= 500 {
		s.Log.Error("request failed", "err", err)
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func idParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(v)
}

func (s *Server) ok(w http.ResponseWriter, err error) {
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	name, _ := s.Store.Setting(r.Context(), "display_name", "")
	title := "North Star"
	if first := strings.Fields(name); len(first) > 0 {
		title = first[0] + "'s North Star"
	}
	restart := s.Restart
	if restart.Command == "" {
		restart.Command = "./bin/north-star serve"
	}
	writeJSON(w, http.StatusOK, map[string]any{"display_name": name, "app_name": title, "restart": restart})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	h, err := app.BuildHome(r.Context(), s.Store, s.Prep)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) planDay(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.PlanFromRoutine(r.Context(), s.Store.Today())
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"created": n})
}

func (s *Server) taskDone(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Done bool `json:"done"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.SetTaskDone(r.Context(), id, body.Done))
}

func (s *Server) taskSkip(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.SkipTask(r.Context(), id))
}

func (s *Server) career(w http.ResponseWriter, r *http.Request) {
	c, err := app.BuildCareer(r.Context(), s.Store, s.Prep)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) addApplication(w http.ResponseWriter, r *http.Request) {
	var a store.Application
	if err := decode(r, &a); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	id, err := s.Store.AddApplication(r.Context(), s.Store.DB, a)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func (s *Server) saveApplication(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var a store.Application
	if err := decode(r, &a); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	a.ID = id
	s.ok(w, s.Store.SaveApplication(r.Context(), s.Store.DB, a))
}

func (s *Server) deleteApplication(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.DeleteApplication(r.Context(), s.Store.DB, id))
}

func (s *Server) closeApplication(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var b struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.CloseApplication(r.Context(), id, b.Reason))
}

func (s *Server) addMilestone(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var b struct {
		Delta float64 `json:"delta"`
	}
	if err := decode(r, &b); err != nil || (b.Delta != 1 && b.Delta != -1) {
		s.fail(w, http.StatusBadRequest, errors.New("delta must be 1 or -1"))
		return
	}
	m, err := s.Store.AddToMilestone(r.Context(), id, b.Delta)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) saveRoutine(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Items  []store.RoutineItem `json:"items"`
		Budget store.Budget        `json:"budget"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.SaveRoutine(r.Context(), b.Items, b.Budget))
}

func (s *Server) taskUnskip(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var b struct {
		SkippedAt string `json:"skipped_at"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.SetSkipped(r.Context(), id, b.SkippedAt))
}

// dayTime changes today's time for tasks (adjust_min, in 30-minute steps) and/or the stop-by time.
func (s *Server) dayTime(w http.ResponseWriter, r *http.Request) {
	var b struct {
		AdjustMin *int    `json:"adjust_min"`
		StopBy    *string `json:"stop_by"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	ctx := r.Context()
	if b.AdjustMin != nil {
		if *b.AdjustMin < -24*60 || *b.AdjustMin > 24*60 {
			s.fail(w, http.StatusBadRequest, errors.New("adjust_min out of range"))
			return
		}
		if err := s.Store.SetSetting(ctx, "adjust:"+s.Store.Today(), strconv.Itoa(*b.AdjustMin)); err != nil {
			s.fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	if b.StopBy != nil {
		if _, err := time.Parse("15:04", *b.StopBy); err != nil {
			s.fail(w, http.StatusBadRequest, errors.New("stop_by must be HH:MM"))
			return
		}
		if err := s.Store.SetSetting(ctx, "stop_by", *b.StopBy); err != nil {
			s.fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	s.ok(w, nil)
}

func (s *Server) deleteMetric(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `DELETE FROM metrics WHERE id = ? AND source = 'manual'`, id)
	s.ok(w, err)
}

func (s *Server) prep(w http.ResponseWriter, r *http.Request) {
	p, err := app.BuildPrep(r.Context(), s.Store, s.Prep)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"error": err.Error(), "path": p.Path})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) addReview(w http.ResponseWriter, r *http.Request) {
	var b struct {
		EntryID string `json:"entry_id"`
		Rating  string `json:"rating"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	rv, err := s.Store.AddReview(r.Context(), b.EntryID, b.Rating)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": rv.ID, "due_on": rv.DueOn()})
}

func (s *Server) deleteReview(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.DeleteReview(r.Context(), id))
}

func (s *Server) setPractice(w http.ResponseWriter, r *http.Request) {
	var b struct {
		EntryID string `json:"entry_id"`
		Item    string `json:"item"`
		Done    bool   `json:"done"`
	}
	if err := decode(r, &b); err != nil || b.EntryID == "" || b.Item == "" {
		s.fail(w, http.StatusBadRequest, errors.New("entry_id and item are required"))
		return
	}
	s.ok(w, s.Store.SetPractice(r.Context(), b.EntryID, b.Item, b.Done))
}

func (s *Server) ai(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	goals, err := s.Store.Goals(ctx)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	var goal *store.Goal
	for i := range goals {
		if goals[i].Measure == "proof" {
			goal = &goals[i]
			break
		}
	}
	if goal == nil {
		writeJSON(w, http.StatusOK, map[string]any{"goal": nil, "items": []store.LearningItem{}})
		return
	}
	items, err := s.Store.Learning(ctx, goal.Key)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"goal": goal, "items": items, "next": app.LearningNext(items), "segments": app.LearningSegments(items)})
}

func (s *Server) setLearning(w http.ResponseWriter, r *http.Request) {
	var st store.LearningState
	if err := decode(r, &st); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	it, err := s.Store.SetLearningState(r.Context(), chi.URLParam(r, "key"), st)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) recentInbox(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.RecentInbox(r.Context(), 5)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) cancelInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	stopped, err := s.Store.CancelInbox(r.Context(), id)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	if stopped {
		s.Runner.Cancel(id)
	}
	s.ok(w, nil)
}

// queueInbox sends a failed note again when the usage limit resets.
func (s *Server) queueInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	at := usage.NextReset(usage.LoadLimits(s.LimitsPath, s.Store.Now()), s.Store.Now())
	if err := s.Store.QueueInbox(r.Context(), id, at); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"send_at": at.Format(time.RFC3339), "label": at.Format("3:04 PM")})
}

func (s *Server) unqueueInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.UnqueueInbox(r.Context(), id))
}

// RunQueued sends queued notes whose time has come. It runs until ctx ends.
func (s *Server) RunQueued(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		items, err := s.Store.ClaimDueQueued(ctx)
		if err != nil {
			s.Log.Error("claim queued notes", "err", err)
		}
		for _, it := range items {
			go s.Runner.Run(it.ID, it.Note)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) completeNext(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.CompleteNextAction(r.Context(), id))
}

func (s *Server) logMetric(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Key   string  `json:"key"`
		Value float64 `json:"value"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if !s.Store.TargetExists(r.Context(), b.Key) {
		s.fail(w, http.StatusBadRequest, errors.New("unknown target "+b.Key))
		return
	}
	_, err := s.Store.LogMetric(r.Context(), s.Store.DB, b.Key, b.Value, "", "manual")
	s.ok(w, err)
}

func (s *Server) createInbox(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Note string `json:"note"`
	}
	if err := decode(r, &b); err != nil || strings.TrimSpace(b.Note) == "" {
		s.fail(w, http.StatusBadRequest, errors.New("note is required"))
		return
	}
	id, err := s.Store.CreateInbox(r.Context(), strings.TrimSpace(b.Note))
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	go s.Runner.Run(id, strings.TrimSpace(b.Note))
	writeJSON(w, http.StatusAccepted, map[string]int64{"id": id})
}

func (s *Server) getInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	it, err := s.Store.Inbox(r.Context(), id)
	if err != nil {
		s.fail(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) applyInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var b struct {
		Picks []int `json:"picks"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.ApplyInbox(r.Context(), id, b.Picks))
}

func (s *Server) undoInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.UndoInbox(r.Context(), id))
}

func (s *Server) dismissInbox(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.DismissInbox(r.Context(), id))
}

// limits is the cheap call behind the top-right Claude button.
func (s *Server) limits(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, usage.Pill(usage.LoadLimits(s.LimitsPath, s.Store.Now()), s.Store.Now()))
}

func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	now := s.Store.Now()
	sessions, err := s.Store.DashboardSessionIDs(ctx)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	var sends int
	s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM inbox WHERE session_id != '' AND created_at >= ?`,
		now.AddDate(0, 0, -30).Format(time.RFC3339)).Scan(&sends)
	since := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0)
	if weekAgo := now.AddDate(0, 0, -31); weekAgo.Before(since) {
		since = weekAgo
	}
	rep := usage.Build(s.Usage.Entries(since), usage.Inputs{
		Now:              now,
		Limits:           usage.LoadLimits(s.LimitsPath, now),
		ChatProject:      usage.EncodeProjectDir(s.ChatDir),
		ChatLabel:        "Chats (" + filepath.Base(s.ChatDir) + ")",
		DashboardSession: sessions,
		Sends30d:         sends,
	})
	writeJSON(w, http.StatusOK, rep)
}

// RecordUsage saves each day's Claude token total from the logs, so the history
// outlives Claude Code's roughly 30 days of logs. Totals only ever go up.
func (s *Server) RecordUsage(ctx context.Context) error {
	if s.Usage == nil {
		return nil
	}
	days := map[string]store.DayTokens{}
	for k, d := range usage.Daily(s.Usage.Entries(time.Time{}), s.Store.Now().Location()) {
		days[k] = store.DayTokens{Total: d.Total, CacheRd: d.CacheRd}
	}
	return s.Store.SaveUsageDays(ctx, days)
}

// RecordUsageEvery records daily totals now and then every interval until ctx ends.
func (s *Server) RecordUsageEvery(ctx context.Context, every time.Duration) {
	for {
		if err := s.RecordUsage(ctx); err != nil && ctx.Err() == nil {
			s.Log.Warn("record usage", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// usageHistory is the Usage page's History chart: ?view=day (default), week or month.
func (s *Server) usageHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.RecordUsage(ctx); err != nil {
		s.Log.Warn("record usage", "err", err)
	}
	saved, err := s.Store.UsageDays(ctx)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	days := map[string]usage.DayTotal{}
	for k, d := range saved {
		days[k] = usage.DayTotal{Total: d.Total, CacheRd: d.CacheRd}
	}
	writeJSON(w, http.StatusOK, usage.BuildHistory(days, r.URL.Query().Get("view"), s.Store.Now()))
}
