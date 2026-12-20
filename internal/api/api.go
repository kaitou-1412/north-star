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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/claude"
	"github.com/kaitou-1412/north-star/internal/store"
	"github.com/kaitou-1412/north-star/internal/usage"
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
		r.Get("/career", s.career)
		r.Post("/applications", s.addApplication)
		r.Post("/applications/{id}/complete", s.completeNext)
		r.Post("/metrics", s.logMetric)
		r.Post("/inbox", s.createInbox)
		r.Get("/inbox/{id}", s.getInbox)
		r.Post("/inbox/{id}/apply", s.applyInbox)
		r.Post("/inbox/{id}/undo", s.undoInbox)
		r.Post("/inbox/{id}/dismiss", s.dismissInbox)
		r.Get("/usage", s.usage)
		r.Get("/limits", s.limits)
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
	writeJSON(w, http.StatusOK, map[string]string{"display_name": name, "app_name": title})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	h, err := app.BuildHome(r.Context(), s.Store)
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
	c, err := app.BuildCareer(r.Context(), s.Store)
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
	_, err := s.Store.AddApplication(r.Context(), s.Store.DB, a)
	s.ok(w, err)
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

// limits is the cheap call behind the top-right Claude pill.
func (s *Server) limits(w http.ResponseWriter, r *http.Request) {
	l := usage.LoadLimits(s.LimitsPath, s.Store.Now())
	var pct *int
	if l != nil && l.FiveHour != nil {
		v := int(l.FiveHour.UsedPercentage + 0.5)
		pct = &v
	}
	writeJSON(w, http.StatusOK, map[string]*int{"session_pct": pct})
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
