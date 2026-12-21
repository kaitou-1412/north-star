package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/store"
	"github.com/kaitou-1412/north-star/internal/weather"
)

const apiPlan = "# Phase 0 — Foundation\n\n## Chapter 1: Hello, Database\n- [ ] it runs\n- [ ] it stops\n\n## Chapter 2: Jobs\n- [ ] table exists\n"

func TestProjectsTickInPlanAndRefuseStaleLines(t *testing.T) {
	s, h := newServer(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "PLAN.md")
	os.WriteFile(path, []byte(apiPlan), 0o644)
	var p app.ProjectView
	if code := do(t, h, "POST", "/api/projects", `{"name":"Workflow engine","category":"system","folder":"`+dir+`","goal_key":"offer"}`, &p); code != 200 || !p.HasPlan || p.Progress.Chapters != 2 {
		t.Fatalf("add: %d %+v", code, p)
	}
	if code := do(t, h, "POST", "/api/projects", `{"name":"Workflow engine"}`, nil); code != 400 {
		t.Errorf("duplicate: %d", code)
	}
	var list []app.ProjectView
	do(t, h, "GET", "/api/projects", "", &list)
	if len(list) != 1 || list[0].Key != "workflow-engine" {
		t.Fatalf("list: %+v", list)
	}
	k := p.Now.Checks[0]
	body := `{"line":` + itoa(int64(k.Line)) + `,"text":"` + k.Text + `","done":true}`
	if code := do(t, h, "POST", "/api/projects/workflow-engine/check", body, &p); code != 200 || p.Progress.ChecksDone != 1 {
		t.Fatalf("tick: %d %+v", code, p.Progress)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "- [x] it runs") || strings.Count(string(b), "[x]") != 1 {
		t.Fatalf("file after tick:\n%s", b)
	}
	os.WriteFile(path, []byte(strings.Replace(string(b), "- [ ] it stops", "- [ ] it stops cleanly", 1)), 0o644)
	k2 := p.Now.Checks[1]
	stale := `{"line":` + itoa(int64(k2.Line)) + `,"text":"it stops","done":true}`
	if code := do(t, h, "POST", "/api/projects/workflow-engine/check", stale, nil); code != 409 {
		t.Errorf("edited line: want 409, got %d", code)
	}
	if code := do(t, h, "GET", "/api/projects/nope", "", nil); code != 404 {
		t.Errorf("missing project: %d", code)
	}
	var added struct {
		TaskID int64 `json:"task_id"`
	}
	if code := do(t, h, "POST", "/api/projects/workflow-engine/today", "", &added); code != 200 || added.TaskID == 0 {
		t.Fatalf("chapter to today: %d", code)
	}
	tk, _ := s.Store.TaskByID(context.Background(), s.Store.DB, added.TaskID)
	if tk.Source != "chapter:workflow-engine:1" || tk.MetricKey != "project" || tk.EstMin != 120 {
		t.Errorf("chapter task: %+v", tk)
	}
}

func TestBacklogPullAndUndo(t *testing.T) {
	_, h := newServer(t)
	var home app.Home
	do(t, h, "GET", "/api/home", "", &home)
	if len(home.Backlog) == 0 || len(home.Goals) == 0 {
		t.Fatalf("home has no backlog or goals: %+v %+v", home.Backlog, home.Goals)
	}
	for _, task := range home.Tasks {
		if task.Goal == "" {
			t.Errorf("task without a goal: %+v", task)
		}
	}
	step := home.Backlog[0]
	var added struct {
		TaskID int64 `json:"task_id"`
	}
	if code := do(t, h, "POST", "/api/backlog/pull", `{"id":"`+step.ID+`"}`, &added); code != 200 {
		t.Fatalf("pull: %d", code)
	}
	do(t, h, "GET", "/api/home", "", &home)
	for _, st := range home.Backlog {
		if st.ID == step.ID {
			t.Errorf("pulled step still in the backlog")
		}
	}
	if code := do(t, h, "POST", "/api/backlog/pull", `{"id":"`+step.ID+`"}`, nil); code != 404 {
		t.Errorf("pulling twice: %d", code)
	}
	if code := do(t, h, "DELETE", "/api/tasks/"+itoa(added.TaskID), "", nil); code != 200 {
		t.Fatalf("undo: %d", code)
	}
	do(t, h, "GET", "/api/home", "", &home)
	found := false
	for _, st := range home.Backlog {
		found = found || st.ID == step.ID
	}
	if !found {
		t.Error("undone step should come back to the backlog")
	}
	if code := do(t, h, "POST", "/api/applications/1/today", "", &added); code != 200 {
		t.Errorf("follow-up to today: %d", code)
	}
}

func TestPrepFillWritesOnlyTheBlank(t *testing.T) {
	s, h := newServer(t)
	path := filepath.Join(t.TempDir(), "prep.md")
	md := "# Prep\n\n## 4. Resume Deep-Dives\n\n### 4.8 Observability\n\n**Q: You say 99.9% uptime — how did you measure it?**\n\n> \"At **[ingress / Istio]** over 30 days.\"\n"
	os.WriteFile(path, []byte(md), 0o600)
	s.Store.SetSetting(context.Background(), "prep_file", path)
	var p app.Prep
	do(t, h, "GET", "/api/prep", "", &p)
	if len(p.Blanks) != 1 {
		t.Fatalf("blanks: %+v", p.Blanks)
	}
	bl := p.Blanks[0]
	if code := do(t, h, "POST", "/api/prep/fill", `{"entry_id":"`+bl.ID+`","placeholder":"`+bl.Placeholders[0]+`","text":"the Istio ingress"}`, nil); code != 200 {
		t.Fatalf("fill: %d", code)
	}
	b, _ := os.ReadFile(path)
	if string(b) != strings.Replace(md, "**[ingress / Istio]**", "the Istio ingress", 1) {
		t.Fatalf("file:\n%s", b)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("permissions changed: %v", info.Mode().Perm())
	}
	if code := do(t, h, "POST", "/api/prep/fill", `{"entry_id":"`+bl.ID+`","placeholder":"`+bl.Placeholders[0]+`","text":"again"}`, nil); code != 409 {
		t.Errorf("filling a gone blank: want 409, got %d", code)
	}
	if code := do(t, h, "POST", "/api/prep/today", `{"entry_id":"`+bl.ID+`","title":"`+bl.Title+`"}`, nil); code != 200 {
		t.Errorf("prep to today: %d", code)
	}
}

func TestContextSyncsBothWaysAndRefusesStaleSaves(t *testing.T) {
	s, h := newServer(t)
	s.DataDir = t.TempDir()
	path := filepath.Join(s.DataDir, "context.md")
	os.WriteFile(path, []byte("# Context\nv1\n"), 0o600)
	var c struct {
		Body string `json:"body"`
		Hash string `json:"hash"`
	}
	do(t, h, "GET", "/api/context", "", &c)
	if c.Body != "# Context\nv1\n" || c.Hash == "" {
		t.Fatalf("get: %+v", c)
	}
	if db, _ := s.Store.Context(context.Background()); db != c.Body {
		t.Errorf("database copy should follow the file: %q", db)
	}
	var saved struct {
		Hash string `json:"hash"`
	}
	if code := do(t, h, "PUT", "/api/context", `{"body":"# Context\nv2\n","base_hash":"`+c.Hash+`"}`, &saved); code != 200 {
		t.Fatalf("save: %d", code)
	}
	if b, _ := os.ReadFile(path); string(b) != "# Context\nv2\n" {
		t.Fatalf("file: %q", b)
	}
	os.WriteFile(path, []byte("# Context\nedited in the editor\n"), 0o600)
	if code := do(t, h, "PUT", "/api/context", `{"body":"# Context\nmine\n","base_hash":"`+saved.Hash+`"}`, nil); code != 409 {
		t.Errorf("stale save: want 409, got %d", code)
	}
	if code := do(t, h, "PUT", "/api/context", `{"body":"# Context\nmine\n","base_hash":"x","force":true}`, nil); code != 200 {
		t.Errorf("keep mine: %d", code)
	}
}

func TestAmbientWeatherAndThought(t *testing.T) {
	s, h := newServer(t)
	var got map[string]any
	do(t, h, "GET", "/api/ambient", "", &got)
	if got["thought"] == nil || got["needs_location"] != false {
		t.Fatalf("no weather client: %+v", got)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"current":{"temperature_2m":24,"weather_code":0,"is_day":1},"hourly":{"time":[],"precipitation_probability":[]},"daily":{"temperature_2m_max":[27],"temperature_2m_min":[15],"uv_index_max":[6]}}`))
	}))
	defer srv.Close()
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"address":{"city":"Pune"}}`))
	}))
	defer geo.Close()
	s.Weather = &weather.Client{BaseURL: srv.URL, GeoURL: geo.URL}
	do(t, h, "GET", "/api/ambient", "", &got)
	if got["needs_location"] != true || got["weather"] != nil {
		t.Fatalf("before a location: %+v", got)
	}
	if code := do(t, h, "POST", "/api/weather/location", `{"lat":12.971598,"lon":77.594566,"city":"Bengaluru"}`, nil); code != 200 {
		t.Fatalf("location: %d", code)
	}
	if v, _ := s.Store.Setting(context.Background(), "weather_lat", ""); v != "12.97" {
		t.Errorf("saved lat %q: must be rounded to 2 decimals", v)
	}
	do(t, h, "GET", "/api/ambient", "", &got)
	wx, _ := got["weather"].(map[string]any)
	if wx == nil || wx["city"] != "Bengaluru" || wx["tip"] == "" || wx["live"] != true {
		t.Fatalf("weather: %+v", got)
	}
	// Moving with no city given: the place is looked up once.
	var moved map[string]any
	do(t, h, "POST", "/api/weather/location", `{"lat":18.5204,"lon":73.8567}`, &moved)
	if moved["city"] != "Pune" || moved["moved"] != true {
		t.Errorf("after moving: %+v", moved)
	}
	do(t, h, "POST", "/api/weather/location", `{"lat":18.5204,"lon":73.8567}`, &moved)
	if moved["moved"] != false || moved["city"] != "Pune" {
		t.Errorf("same place again: %+v", moved)
	}
	var u map[string]int
	do(t, h, "GET", "/api/unlock", "", &u)
	if u["need"] != 21 {
		t.Errorf("unlock: %+v", u)
	}
	_ = store.Project{}
}

func TestThoughtIsPickedByClaudeOnceThenReused(t *testing.T) {
	s, h := newServer(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	os.WriteFile(bin, []byte("#!/bin/sh\necho x >> "+filepath.Join(dir, "calls")+"\necho '{\"type\":\"result\",\"is_error\":false,\"result\":\"2\"}'\n"), 0o755)
	s.Runner.ClaudeBin = bin
	s.Runner.DataDir = dir
	var a map[string]any
	do(t, h, "GET", "/api/ambient", "", &a)
	th := a["thought"].(map[string]any)
	if a["thought_pending"] != true || th["text"] == "" || th["by"] == "" {
		t.Fatalf("first call: a quote right away while Claude picks: %+v", a)
	}
	for i := 0; i < 500 && !s.thoughtDone(); i++ { // up to 10 s: process start is slow when the whole suite runs at once
		time.Sleep(20 * time.Millisecond)
	}
	do(t, h, "GET", "/api/ambient", "", &a)
	th = a["thought"].(map[string]any)
	if th["picked"] != "claude" || a["thought_pending"] != false || th["text"] == "" {
		t.Fatalf("second call: %+v", a)
	}
	first := th["text"]
	do(t, h, "GET", "/api/ambient", "", &a)
	if b, _ := os.ReadFile(filepath.Join(dir, "calls")); strings.Count(string(b), "x") != 1 || a["thought"].(map[string]any)["text"] != first {
		t.Errorf("same moment should keep the quote, Claude ran %d times", strings.Count(string(b), "x"))
	}
	if v, _ := s.Store.Setting(context.Background(), "thought_seen", ""); v == "" {
		t.Error("the shown quote should be remembered as seen")
	}
}

func TestThoughtFallsBackToRulesWhenClaudeFails(t *testing.T) {
	s, h := newServer(t) // its runner's claude doesn't exist
	var a map[string]any
	do(t, h, "GET", "/api/ambient", "", &a)
	for i := 0; i < 500 && !s.thoughtDone(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	do(t, h, "GET", "/api/ambient", "", &a)
	th := a["thought"].(map[string]any)
	if th["picked"] != "rules" || th["text"] == "" || a["thought_pending"] != false {
		t.Fatalf("after a failed run: a rules pick, no retry for this moment: %+v", a)
	}
}
