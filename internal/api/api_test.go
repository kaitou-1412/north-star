package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/claude"
	"github.com/kaitou-1412/north-star/internal/store"
	"github.com/kaitou-1412/north-star/internal/usage"
)

// newServer returns the API over a fresh store seeded with the sample data, a
// fake built UI, and a Runner whose claude binary does not exist.
func newServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "t.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 1, 5, 9, 30, 0, 0, time.Local) // a Monday
	st.Now = func() time.Time { return now }
	if err := st.SeedFromFile(context.Background(), "../../testdata/sample-seed.json"); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{
		Store: st, Log: log, Prep: &app.PrepFiles{},
		Runner: &claude.Runner{
			Store: st, ClaudeBin: "north-star-test-no-such-claude", SelfBin: "/bin/false",
			DBPath: dbPath, DataDir: dir, Cwd: dir, Timeout: 10 * time.Second, Log: log,
		},
		Usage:      usage.NewScanner(filepath.Join(dir, "projects")),
		LimitsPath: filepath.Join(dir, "limits.json"),
		ChatDir:    dir,
		Web: fstest.MapFS{
			"index.html":    {Data: []byte("<!doctype html><title>app</title>")},
			"assets/app.js": {Data: []byte("console.log(1)")},
		},
	}
	return s, s.Routes()
}

// do sends a request and decodes a JSON reply into out (when out is not nil).
func do(t *testing.T, h http.Handler, method, path, body string, out any) int {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: decoding %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

func TestMetaNamesTheApp(t *testing.T) {
	_, h := newServer(t)
	var m struct {
		AppName string  `json:"app_name"`
		Restart Restart `json:"restart"`
	}
	if code := do(t, h, "GET", "/api/meta", "", &m); code != 200 {
		t.Fatalf("code %d", code)
	}
	if m.AppName != "Alex's North Star" {
		t.Errorf("app_name %q", m.AppName)
	}
	if m.Restart.Command != "./bin/north-star serve" || m.Restart.Managed {
		t.Errorf("default restart %+v", m.Restart)
	}
}

func TestMetaReportsLaunchdRestart(t *testing.T) {
	s, h := newServer(t)
	s.Restart = Restart{Command: "launchctl kickstart -k gui/501/x", Managed: true}
	var m struct {
		Restart Restart `json:"restart"`
	}
	do(t, h, "GET", "/api/meta", "", &m)
	if m.Restart != s.Restart {
		t.Errorf("restart %+v", m.Restart)
	}
}

func TestSPAServesTheUIButNotForAPITypos(t *testing.T) {
	_, h := newServer(t)
	for path, want := range map[string]string{
		"/":              "<!doctype html>",
		"/career":        "<!doctype html>", // client-side route
		"/assets/app.js": "console.log",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), want) {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/nope", nil))
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "<!doctype") {
		t.Errorf("/api/nope should be a plain 404, got %d %q", rec.Code, rec.Body.String())
	}
}

func TestBadInputIsRejected(t *testing.T) {
	_, h := newServer(t)
	cases := []struct{ method, path, body string }{
		{"POST", "/api/tasks/abc/done", `{"done":true}`},
		{"POST", "/api/tasks/1/done", `{`},
		{"POST", "/api/applications", `{}`},
		{"POST", "/api/applications", `{"company":"X","stage":"daydreaming"}`},
		{"PUT", "/api/applications/x", `{"company":"X"}`},
		{"POST", "/api/applications/1/close", `{"reason":"bored"}`},
		{"POST", "/api/milestones/1/add", `{"delta":5}`},
		{"POST", "/api/day-time", `{"adjust_min":99999}`},
		{"POST", "/api/day-time", `{"stop_by":"25:99"}`},
		{"POST", "/api/metrics", `{"key":"nope","value":1}`},
		{"POST", "/api/prep/reviews", `{"entry_id":"q1","rating":"meh"}`},
		{"POST", "/api/prep/practice", `{}`},
		{"PUT", "/api/learning/b1", `{"status":"weird"}`},
		{"POST", "/api/inbox", `{"note":"   "}`},
		{"POST", "/api/inbox", `{"note":"` + strings.Repeat("x", 2<<20) + `"}`}, // over the 1 MiB body limit
	}
	for _, c := range cases {
		var e struct {
			Error string `json:"error"`
		}
		code := do(t, h, c.method, c.path, c.body, &e)
		if code != 400 || e.Error == "" {
			t.Errorf("%s %s %.40q: got %d %q, want 400 with an error", c.method, c.path, c.body, code, e.Error)
		}
	}
	if code := do(t, h, "GET", "/api/inbox/999", "", nil); code != 404 {
		t.Errorf("missing inbox item: %d", code)
	}
}

func TestApplicationLifecycle(t *testing.T) {
	_, h := newServer(t)
	var c app.Career
	do(t, h, "GET", "/api/career", "", &c)
	open := c.Open

	var added struct {
		ID int64 `json:"id"`
	}
	if code := do(t, h, "POST", "/api/applications", `{"company":"Initech","role":"SRE","stage":"applied"}`, &added); code != 200 || added.ID == 0 {
		t.Fatalf("add: %d %+v", code, added)
	}
	do(t, h, "GET", "/api/career", "", &c)
	if c.Open != open+1 || !hasCompany(c.Groups["applied"], "Initech") {
		t.Fatalf("after add: open %d, applied %+v", c.Open, c.Groups["applied"])
	}

	id := itoa(added.ID)
	if code := do(t, h, "PUT", "/api/applications/"+id, `{"company":"Initech","role":"SRE","stage":"interviewing","next_action":"Prep"}`, nil); code != 200 {
		t.Fatalf("edit: %d", code)
	}
	do(t, h, "GET", "/api/career", "", &c)
	if !hasCompany(c.Groups["interviewing"], "Initech") {
		t.Fatalf("edit didn't move it: %+v", c.Groups)
	}

	if code := do(t, h, "POST", "/api/applications/"+id+"/close", `{"reason":"rejected"}`, nil); code != 200 {
		t.Fatalf("close: %d", code)
	}
	do(t, h, "GET", "/api/career", "", &c)
	if c.Open != open || !hasCompany(c.Closed, "Initech") {
		t.Fatalf("after close: open %d, closed %+v", c.Open, c.Closed)
	}

	if code := do(t, h, "DELETE", "/api/applications/"+id, "", nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	do(t, h, "GET", "/api/career", "", &c)
	if hasCompany(c.Closed, "Initech") {
		t.Fatal("delete left it in Closed")
	}
}

func TestTasksDoneSkipAndDayTime(t *testing.T) {
	_, h := newServer(t)
	var home app.Home
	do(t, h, "GET", "/api/home", "", &home)
	if len(home.Tasks) == 0 {
		t.Fatal("sample seed should plan today")
	}
	first := home.Tasks[0]
	id := itoa(first.ID)

	do(t, h, "POST", "/api/tasks/"+id+"/done", `{"done":true}`, nil)
	do(t, h, "GET", "/api/home", "", &home)
	if home.DoneCount != 1 {
		t.Fatalf("done count %d", home.DoneCount)
	}
	do(t, h, "POST", "/api/tasks/"+id+"/done", `{"done":false}`, nil)

	do(t, h, "POST", "/api/tasks/"+id+"/skip", "", nil)
	do(t, h, "GET", "/api/home", "", &home)
	if home.Next != nil && home.Next.ID == first.ID && len(home.Tasks) > 1 {
		t.Fatal("a skipped task shouldn't stay next")
	}
	do(t, h, "POST", "/api/tasks/"+id+"/unskip", `{"skipped_at":""}`, nil)

	if code := do(t, h, "POST", "/api/day-time", `{"adjust_min":30,"stop_by":"21:30"}`, nil); code != 200 {
		t.Fatalf("day-time: %d", code)
	}
	do(t, h, "GET", "/api/home", "", &home)
	if home.AdjustMin != 30 || home.StopBy != "21:30" {
		t.Fatalf("day-time not saved: adjust %d stop %q", home.AdjustMin, home.StopBy)
	}
}

func TestMetricsAndMilestones(t *testing.T) {
	_, h := newServer(t)
	if code := do(t, h, "POST", "/api/metrics", `{"key":"dsa","value":2}`, nil); code != 200 {
		t.Fatalf("log metric: %d", code)
	}
	var home app.Home
	do(t, h, "GET", "/api/home", "", &home)
	if v := targetValue(home.Targets, "dsa"); v < 2 {
		t.Fatalf("dsa value %v", v)
	}

	var m store.Milestone
	if code := do(t, h, "POST", "/api/milestones/1/add", `{"delta":1}`, &m); code != 200 || m.Label == "" {
		t.Fatalf("milestone +1: %d %+v", code, m)
	}
	before := m.Value
	do(t, h, "POST", "/api/milestones/1/add", `{"delta":-1}`, &m)
	if m.Value != before-1 {
		t.Fatalf("milestone -1: %v after %v", m.Value, before)
	}
}

func TestReviewsAndLearning(t *testing.T) {
	s, h := newServer(t)
	var rv struct {
		ID    int64  `json:"id"`
		DueOn string `json:"due_on"`
	}
	if code := do(t, h, "POST", "/api/prep/reviews", `{"entry_id":"q1","rating":"shaky"}`, &rv); code != 200 || rv.ID == 0 {
		t.Fatalf("review: %d %+v", code, rv)
	}
	if rv.DueOn != "2026-01-08" {
		t.Errorf("shaky comes back in 3 days, got %s", rv.DueOn)
	}
	if code := do(t, h, "DELETE", "/api/prep/reviews/"+itoa(rv.ID), "", nil); code != 200 {
		t.Errorf("undo review: %d", code)
	}
	if code := do(t, h, "POST", "/api/prep/practice", `{"entry_id":"lld","item":"Parking lot","done":true}`, nil); code != 200 {
		t.Errorf("practice: %d", code)
	}

	// Without a prep file the page still loads and says why.
	var p map[string]any
	if code := do(t, h, "GET", "/api/prep", "", &p); code != 200 || p["error"] == nil {
		t.Errorf("prep without a file: %d %v", code, p)
	}

	var ai map[string]any
	do(t, h, "GET", "/api/ai", "", &ai)
	if ai["goal"] != nil {
		t.Fatalf("no proof goal yet, got %v", ai["goal"])
	}
	err := s.Store.Import(context.Background(), store.ImportFile{
		Goals:    []store.Goal{{Key: "ai", Area: "career", Title: "AI", Measure: "proof"}},
		Learning: []store.LearningItem{{Key: "b1", GoalKey: "ai", Kind: "book", Title: "Book"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var it store.LearningItem
	if code := do(t, h, "PUT", "/api/learning/b1", `{"status":"learning"}`, &it); code != 200 || it.Status != "learning" {
		t.Fatalf("start: %d %+v", code, it)
	}
	if code := do(t, h, "PUT", "/api/learning/b1", `{"status":"done","proof_kind":"project"}`, nil); code != 400 {
		t.Fatalf("done without a link should be refused, got %d", code)
	}
	do(t, h, "GET", "/api/ai", "", &ai)
	if items, _ := ai["items"].([]any); len(items) != 1 {
		t.Fatalf("ai items %v", ai["items"])
	}
}

func TestInboxWhenClaudeIsMissing(t *testing.T) {
	_, h := newServer(t)
	var created struct {
		ID int64 `json:"id"`
	}
	if code := do(t, h, "POST", "/api/inbox", `{"note":"  I only have an hour today  "}`, &created); code != 202 {
		t.Fatalf("create: %d", code)
	}
	id := itoa(created.ID)

	var it store.InboxItem
	deadline := time.Now().Add(5 * time.Second)
	for {
		do(t, h, "GET", "/api/inbox/"+id, "", &it)
		if it.Status != "thinking" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if it.Status != "failed" || it.ErrorKind != claude.ErrNotInstalled {
		t.Fatalf("want failed/not_installed, got %s/%s %q", it.Status, it.ErrorKind, it.Error)
	}
	if it.Note != "I only have an hour today" {
		t.Errorf("note not trimmed: %q", it.Note)
	}

	var recent []store.InboxItem
	do(t, h, "GET", "/api/inbox/recent", "", &recent)
	if len(recent) == 0 || recent[0].ID != created.ID {
		t.Fatalf("recent %+v", recent)
	}

	var q struct {
		SendAt string `json:"send_at"`
		Label  string `json:"label"`
	}
	if code := do(t, h, "POST", "/api/inbox/"+id+"/queue", "", &q); code != 200 || q.SendAt == "" || q.Label == "" {
		t.Fatalf("queue: %d %+v", code, q)
	}
	do(t, h, "GET", "/api/inbox/"+id, "", &it)
	if it.Status != "queued" {
		t.Fatalf("after queue: %s", it.Status)
	}
	if code := do(t, h, "POST", "/api/inbox/"+id+"/unqueue", "", nil); code != 200 {
		t.Fatalf("unqueue: %d", code)
	}
	if code := do(t, h, "POST", "/api/inbox/"+id+"/dismiss", "", nil); code != 200 {
		t.Fatalf("dismiss: %d", code)
	}
}

func TestUsageAndLimitsWithoutData(t *testing.T) {
	_, h := newServer(t)
	var pill map[string]any
	if code := do(t, h, "GET", "/api/limits", "", &pill); code != 200 {
		t.Fatalf("limits: %d", code)
	}
	var rep map[string]any
	if code := do(t, h, "GET", "/api/usage", "", &rep); code != 200 {
		t.Fatalf("usage: %d", code)
	}
}

func hasCompany(as []store.Application, name string) bool {
	for _, a := range as {
		if a.Company == name {
			return true
		}
	}
	return false
}

func targetValue(ts []app.TargetPace, key string) float64 {
	for _, t := range ts {
		if t.Key == key {
			return t.Value
		}
	}
	return -1
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestApplyAndUndoAProposal(t *testing.T) {
	s, h := newServer(t)
	ctx := context.Background()
	id, err := s.Store.CreateInbox(ctx, "add a mock interview")
	if err != nil {
		t.Fatal(err)
	}
	err = s.Store.Propose(ctx, id, "There's room after the DSA block.", []store.Action{
		{Type: "add_task", Summary: "Add a mock interview", Title: "Mock interview", Area: "Career", EstMin: 45},
	})
	if err != nil {
		t.Fatal(err)
	}
	var home app.Home
	do(t, h, "GET", "/api/home", "", &home)
	before := len(home.Tasks)

	sid := itoa(id)
	if code := do(t, h, "POST", "/api/inbox/"+sid+"/apply", `{"picks":[0]}`, nil); code != 200 {
		t.Fatalf("apply: %d", code)
	}
	do(t, h, "GET", "/api/home", "", &home)
	if len(home.Tasks) != before+1 {
		t.Fatalf("apply added %d tasks", len(home.Tasks)-before)
	}
	if code := do(t, h, "POST", "/api/inbox/"+sid+"/apply", `{"picks":[0]}`, nil); code != 400 {
		t.Errorf("applying twice should fail, got %d", code)
	}
	if code := do(t, h, "POST", "/api/inbox/"+sid+"/undo", "", nil); code != 200 {
		t.Fatalf("undo: %d", code)
	}
	do(t, h, "GET", "/api/home", "", &home)
	if len(home.Tasks) != before {
		t.Fatalf("undo left %d tasks, want %d", len(home.Tasks), before)
	}
}

func TestCancelAThinkingNote(t *testing.T) {
	s, h := newServer(t)
	id, err := s.Store.CreateInbox(context.Background(), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if code := do(t, h, "POST", "/api/inbox/"+itoa(id)+"/cancel", "", nil); code != 200 {
		t.Fatalf("cancel: %d", code)
	}
	var it store.InboxItem
	do(t, h, "GET", "/api/inbox/"+itoa(id), "", &it)
	if it.Status != "cancelled" {
		t.Fatalf("status %s", it.Status)
	}
}

func TestQueuedNoteIsSentWhenDue(t *testing.T) {
	s, h := newServer(t)
	ctx := context.Background()
	id, _ := s.Store.CreateInbox(ctx, "send me later")
	if err := s.Store.FinishInbox(ctx, id, "", "You've hit your limit", claude.ErrLimit); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.QueueInbox(ctx, id, s.Store.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	loop, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { s.RunQueued(loop); close(done) }()
	defer func() { stop(); <-done }()

	// The loop claims it at once and sends it; with no claude it fails again.
	var it store.InboxItem
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		do(t, h, "GET", "/api/inbox/"+itoa(id), "", &it)
		if it.Status == "failed" && it.ErrorKind == claude.ErrNotInstalled {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("queued note wasn't sent: %s/%s", it.Status, it.ErrorKind)
}

func TestRoutineMetricsNextActionAndPlanDay(t *testing.T) {
	s, h := newServer(t)
	ctx := context.Background()

	body := `{"items":[{"days":62,"what":"Two DSA problems"}],"budget":{"weekday":120,"saturday":240,"sunday":0}}`
	if code := do(t, h, "PUT", "/api/routine", body, nil); code != 200 {
		t.Fatalf("save routine: %d", code)
	}
	var c app.Career
	do(t, h, "GET", "/api/career", "", &c)
	if len(c.Routine) != 1 || c.Routine[0].What != "Two DSA problems" || c.Budget.Weekday != 120 {
		t.Fatalf("routine %+v budget %+v", c.Routine, c.Budget)
	}

	mid, err := s.Store.LogMetric(ctx, s.Store.DB, "dsa", 3, "", "manual")
	if err != nil {
		t.Fatal(err)
	}
	var home app.Home
	do(t, h, "GET", "/api/home", "", &home)
	withMetric := targetValue(home.Targets, "dsa")
	if code := do(t, h, "DELETE", "/api/metrics/"+itoa(mid), "", nil); code != 200 {
		t.Fatalf("delete metric: %d", code)
	}
	do(t, h, "GET", "/api/home", "", &home)
	if got := targetValue(home.Targets, "dsa"); got != withMetric-3 {
		t.Fatalf("dsa %v after delete, want %v", got, withMetric-3)
	}

	if code := do(t, h, "POST", "/api/applications/1/complete", "", nil); code != 200 {
		t.Fatalf("complete next: %d", code)
	}
	a, err := s.Store.ApplicationByID(ctx, s.Store.DB, 1)
	if err != nil || a.NextAction != "" {
		t.Fatalf("next action not cleared: %+v %v", a, err)
	}

	var planned struct {
		Created int `json:"created"`
	}
	if code := do(t, h, "POST", "/api/plan-day", "", &planned); code != 200 {
		t.Fatalf("plan-day: %d", code)
	}
}
