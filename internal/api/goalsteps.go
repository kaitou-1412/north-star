package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/plan"
	"github.com/kaitou-1412/north-star/internal/prep"
	"github.com/kaitou-1412/north-star/internal/store"
)

// goalRoutes: every page's next step can go into today; projects and prep answers
// write back to their Markdown files, which stay the only record.
func (s *Server) goalRoutes(r chi.Router) {
	r.Get("/projects", s.projects)
	r.Post("/projects", s.addProject)
	r.Get("/projects/{key}", s.project)
	r.Post("/projects/{key}/check", s.projectCheck)
	r.Post("/projects/{key}/today", s.projectToday)
	r.Post("/backlog/pull", s.pullStep)
	r.Delete("/tasks/{id}", s.deleteTask)
	r.Post("/applications/{id}/today", s.applicationToday)
	r.Post("/prep/today", s.prepToday)
	r.Post("/prep/fill", s.prepFill)
	r.Post("/learning/{key}/today", s.learningToday)
	r.Post("/learning/{key}/project", s.learningProject)
	r.Get("/unlock", s.unlock)
}

func (s *Server) added(w http.ResponseWriter, id int64, err error) {
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"task_id": id})
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	ps, err := app.BuildProjects(r.Context(), s.Store)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *Server) projectFor(w http.ResponseWriter, r *http.Request) (store.Project, bool) {
	p, err := s.Store.ProjectByKey(r.Context(), chi.URLParam(r, "key"))
	if err != nil {
		s.fail(w, http.StatusNotFound, fmt.Errorf("no project %q", chi.URLParam(r, "key")))
		return p, false
	}
	return p, true
}

func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.projectFor(w, r); ok {
		writeJSON(w, http.StatusOK, app.BuildProject(r.Context(), s.Store, p))
	}
}

func (s *Server) addProject(w http.ResponseWriter, r *http.Request) {
	var p store.Project
	if err := decode(r, &p); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	p.Key = ""
	p, err := s.Store.AddProject(r.Context(), p)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, app.BuildProject(r.Context(), s.Store, p))
}

// projectCheck ticks one box in PLAN.md. If that line changed in the file since
// the page loaded, nothing is written and the page reloads (409).
func (s *Server) projectCheck(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projectFor(w, r)
	if !ok {
		return
	}
	var b struct {
		Line int    `json:"line"`
		Text string `json:"text"`
		Done bool   `json:"done"`
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	path := filepath.Join(app.Expand(p.Folder), p.PlanFile)
	if err := plan.SetCheck(path, b.Line, b.Text, b.Done); err != nil {
		if errors.Is(err, plan.ErrConflict) {
			s.fail(w, http.StatusConflict, err)
			return
		}
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, app.BuildProject(r.Context(), s.Store, p))
}

func (s *Server) projectToday(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projectFor(w, r)
	if !ok {
		return
	}
	v := app.BuildProject(r.Context(), s.Store, p)
	if v.Now == nil {
		s.fail(w, http.StatusBadRequest, errors.New("this project has no next chapter"))
		return
	}
	id, err := s.Store.AddTask(r.Context(), s.Store.DB, store.NewTask{
		Title: fmt.Sprintf("%s, Chapter %d: %s", p.Name, v.Now.N, v.Now.Title), Area: "Career · Project",
		Why: "Next chapter", EstMin: 120, MetricKey: "project", MetricAmount: 2, Source: fmt.Sprintf("chapter:%s:%d", p.Key, v.Now.N)})
	s.added(w, id, err)
}

func (s *Server) pullStep(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID string `json:"id"`
	}
	if err := decode(r, &b); err != nil || b.ID == "" {
		s.fail(w, http.StatusBadRequest, errors.New("id is required"))
		return
	}
	st, ok := app.FindStep(r.Context(), s.Store, s.Prep, b.ID)
	if !ok {
		s.fail(w, http.StatusNotFound, errors.New("that step isn't in the backlog any more"))
		return
	}
	id, err := s.Store.AddTask(r.Context(), s.Store.DB, store.NewTask{Title: st.Title, Area: st.Area, Why: st.Why, EstMin: st.Min,
		MetricKey: st.MetricKey, MetricAmount: st.MetricAmount, Source: st.ID})
	s.added(w, id, err)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.ok(w, s.Store.DeleteTask(r.Context(), id))
}

func (s *Server) applicationToday(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	a, err := s.Store.ApplicationByID(r.Context(), s.Store.DB, id)
	if err != nil {
		s.fail(w, http.StatusNotFound, err)
		return
	}
	next := a.NextAction
	if next == "" {
		next = "Follow up"
	}
	tid, err := s.Store.AddTask(r.Context(), s.Store.DB, store.NewTask{Title: a.Company + ": " + next, Area: "Career · Applications",
		Why: "From Needs you", EstMin: 10, MetricKey: "apps", MetricAmount: 1, Source: fmt.Sprintf("app:%d", a.ID)})
	s.added(w, tid, err)
}

func (s *Server) prepToday(w http.ResponseWriter, r *http.Request) {
	var b struct {
		EntryID string `json:"entry_id"`
		Title   string `json:"title"`
	}
	if err := decode(r, &b); err != nil || b.EntryID == "" || b.Title == "" {
		s.fail(w, http.StatusBadRequest, errors.New("entry_id and title are required"))
		return
	}
	id, err := s.Store.AddTask(r.Context(), s.Store.DB, store.NewTask{Title: "Answer out loud: " + b.Title, Area: "Career · Interview prep",
		Why: "From Interview prep", EstMin: 20, Source: "prep:" + b.EntryID})
	s.added(w, id, err)
}

// prepFill writes your words into the prep file in place of one **[…]** blank.
func (s *Server) prepFill(w http.ResponseWriter, r *http.Request) {
	var b struct {
		EntryID     string `json:"entry_id"`
		Placeholder string `json:"placeholder"`
		Text        string `json:"text"`
	}
	if err := decode(r, &b); err != nil || b.EntryID == "" || b.Placeholder == "" {
		s.fail(w, http.StatusBadRequest, errors.New("entry_id and placeholder are required"))
		return
	}
	path, _ := s.Store.Setting(r.Context(), "prep_file", "")
	raw, err := os.ReadFile(path)
	if err != nil {
		s.fail(w, http.StatusBadRequest, fmt.Errorf("couldn't read your prep file at %s", path))
		return
	}
	var title string
	for _, bl := range prep.Blanks(prep.Parse(string(raw))) {
		if bl.ID == b.EntryID {
			title = bl.Title
		}
	}
	if title == "" {
		s.fail(w, http.StatusConflict, prep.ErrBlankGone)
		return
	}
	out, err := prep.FillIn(string(raw), title, b.Placeholder, b.Text)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, prep.ErrBlankGone) {
			code = http.StatusConflict
		}
		s.fail(w, code, err)
		return
	}
	if err := plan.WriteAtomic(path, []byte(out)); err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.ok(w, nil)
}

func (s *Server) learningItem(w http.ResponseWriter, r *http.Request) (store.LearningItem, bool) {
	key := chi.URLParam(r, "key")
	items, err := s.Store.Learning(r.Context(), "ai")
	if err == nil {
		for _, it := range items {
			if it.Key == key {
				return it, true
			}
		}
	}
	s.fail(w, http.StatusNotFound, fmt.Errorf("no learning item %q", key))
	return store.LearningItem{}, false
}

func (s *Server) learningToday(w http.ResponseWriter, r *http.Request) {
	it, ok := s.learningItem(w, r)
	if !ok {
		return
	}
	id, err := s.Store.AddTask(r.Context(), s.Store.DB, store.NewTask{Title: it.Title + ": one session", Area: "Career · AI engineering",
		Why: "AI path", EstMin: 60, Source: "learn:" + it.Key + ":" + s.Store.Today()})
	s.added(w, id, err)
}

// learningProject creates the proof project for an item at Proof needed, linked both ways.
func (s *Server) learningProject(w http.ResponseWriter, r *http.Request) {
	it, ok := s.learningItem(w, r)
	if !ok {
		return
	}
	if p, ok := s.Store.ProjectForLearning(r.Context(), it.Key); ok {
		writeJSON(w, http.StatusOK, app.BuildProject(r.Context(), s.Store, p))
		return
	}
	name := strings.TrimSpace(it.Project)
	if name == "" || strings.HasPrefix(strings.ToLower(name), "decide") {
		name = it.Title + " project"
	}
	p, err := s.Store.AddProject(r.Context(), store.Project{Name: name, Category: "system", Folder: "~/Developer/" + store.ProjectKey(name),
		ProofFor: it.Key, GoalKey: it.GoalKey, Pitch: "The proof for " + it.Title + "."})
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, app.BuildProject(r.Context(), s.Store, p))
}

func (s *Server) unlock(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]int{"days": s.Store.CareerDays(r.Context()), "need": 21})
}
