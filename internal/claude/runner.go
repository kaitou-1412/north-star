// Package claude runs Claude Code headlessly for "Tell Claude" notes.
//
// Each run gets the planner context (from the database), the user's Claude Code
// memory (by running from Cwd), the north-star MCP tools, and the dashboard's own
// Claude Code session, resumed between runs. Claude can only propose changes.
package claude

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

// Runner launches `claude -p` for inbox items.
type Runner struct {
	Store     *store.Store
	ClaudeBin string        // "claude"
	SelfBin   string        // absolute path of this north-star binary (serves MCP)
	DBPath    string        // passed to the MCP server
	DataDir   string        // where the MCP config file is written
	Cwd       string        // working directory for Claude (loads memory for that folder)
	Timeout   time.Duration // per run
	Log       *slog.Logger

	mu      sync.Mutex
	running map[int64]context.CancelFunc
}

var tools = []string{
	"mcp__north-star__get_today",
	"mcp__north-star__get_pipeline",
	"mcp__north-star__get_goals",
	"mcp__north-star__get_prep",
	"mcp__north-star__propose_changes",
}

const maxSessionAge = 7 * 24 * time.Hour
const maxSessionRuns = 30

type result struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	IsError   bool   `json:"is_error"`
	Result    string `json:"result"`
	SessionID string `json:"session_id"`
}

// MCPConfigPath writes (and returns) the MCP config Claude Code loads.
func (r *Runner) MCPConfigPath() (string, error) {
	cfg := map[string]any{"mcpServers": map[string]any{
		"north-star": map[string]any{"command": r.SelfBin, "args": []string{"mcp", "--db", r.DBPath}},
	}}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	p := filepath.Join(r.DataDir, "north-star.mcp.json")
	return p, os.WriteFile(p, b, 0o600)
}

// Run handles one inbox item end to end. It never returns an error: failures
// are recorded on the inbox item so the UI can show them.
func (r *Runner) Run(inboxID int64, note string) {
	ctx, cancel := context.WithTimeout(context.Background(), r.Timeout)
	defer cancel()
	r.mu.Lock()
	if r.running == nil {
		r.running = map[int64]context.CancelFunc{}
	}
	r.running[inboxID] = cancel
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.running, inboxID)
		r.mu.Unlock()
	}()
	sessionID, errMsg, kind := r.run(ctx, inboxID, note)
	if err := r.Store.FinishInbox(context.Background(), inboxID, sessionID, errMsg, kind); err != nil {
		r.Log.Error("finish inbox", "id", inboxID, "err", err)
	}
}

// Cancel stops a running item's Claude process. The caller marks it cancelled first.
func (r *Runner) Cancel(inboxID int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.running[inboxID]; c != nil {
		c()
	}
}

// Error kinds the Home page explains with their own message and next step.
const (
	ErrNotInstalled = "not_installed"
	ErrLoggedOut    = "logged_out"
	ErrLimit        = "limit"
	ErrTimeout      = "timeout"
	ErrOther        = "other"
)

// Classify names the kind of failure from what Claude Code printed.
func Classify(err error, text string) string {
	// A bare name missing from PATH gives ErrNotFound; a missing absolute path, ErrNotExist.
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return ErrNotInstalled
	}
	// "Context limit reached" means the conversation is too long, not the plan's limit.
	t := strings.ReplaceAll(strings.ToLower(text), "context limit reached", "")
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(t, s) {
				return true
			}
		}
		return false
	}
	switch {
	// Claude Code 2.x says "You've hit your limit · resets 7:50am" (also session,
	// usage and monthly spend limit); older versions said "usage limit reached".
	case strings.Contains(t, "hit your") && strings.Contains(t, "limit"),
		has("usage limit", "rate limit", "limit reached", "limit will reset", "out of extra usage"):
		return ErrLimit
	case has("not logged in", "not signed in", "/login", "log in", "login expired", "session expired",
		"invalid api key", "oauth token", "access token is invalid", "invalid bearer token", "authentication"):
		return ErrLoggedOut
	}
	return ErrOther
}

func (r *Runner) run(ctx context.Context, inboxID int64, note string) (string, string, string) {
	body, err := r.contextBody(ctx)
	if err != nil {
		return "", "Couldn't read your context: " + err.Error(), ErrOther
	}
	mcpPath, err := r.MCPConfigPath()
	if err != nil {
		return "", "Couldn't write the MCP config: " + err.Error(), ErrOther
	}
	resume := r.sessionToResume(ctx)
	prompt := r.prompt(inboxID, note)
	onTool := func(name string) {
		step := 0
		switch {
		case strings.HasSuffix(name, "get_today"), strings.HasSuffix(name, "get_goals"):
			step = 1
		case strings.HasSuffix(name, "get_pipeline"):
			step = 2
		case strings.HasSuffix(name, "propose_changes"):
			step = 3
		}
		if step > 0 {
			r.Store.SetInboxStep(context.Background(), inboxID, step)
		}
	}

	res, stderr, err := r.exec(ctx, prompt, body, mcpPath, resume, onTool)
	if err != nil && resume != "" && ctx.Err() == nil && !errors.Is(err, exec.ErrNotFound) && Classify(err, stderr) == ErrOther {
		// The saved session may be gone; start a fresh one.
		r.Log.Warn("resume failed, starting a new session", "session", resume, "err", err, "stderr", stderr)
		r.Store.SetSetting(context.Background(), "dashboard_session_id", "")
		res, stderr, err = r.exec(ctx, prompt, body, mcpPath, "", onTool)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Sprintf("Claude didn't finish within %d minutes.", int(r.Timeout.Minutes())), ErrTimeout
		}
		if ctx.Err() != nil {
			return "", "Cancelled.", ErrOther // the item is already marked cancelled
		}
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = err.Error()
		}
		kind := Classify(err, msg)
		if kind == ErrNotInstalled {
			r.Log.Warn("claude not found", "bin", r.ClaudeBin, "path", os.Getenv("PATH"))
			return "", "The claude command isn't on North Star's PATH.", kind
		}
		return "", truncate(msg, 300), kind
	}
	r.rememberSession(res.SessionID, resume)
	if res.IsError {
		return res.SessionID, truncate(res.Result, 300), Classify(nil, res.Result)
	}
	return res.SessionID, strings.TrimSpace("Claude replied without proposing changes: " + truncate(res.Result, 300)), ErrOther
}

// streamEvent is the part of a stream-json line the runner reads.
type streamEvent struct {
	Type    string `json:"type"`
	Message struct {
		Content []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"content"`
	} `json:"message"`
	result
}

func (r *Runner) exec(ctx context.Context, prompt, system, mcpPath, resume string, onTool func(string)) (result, string, error) {
	args := []string{"-p", prompt,
		"--output-format", "stream-json", "--verbose",
		"--mcp-config", mcpPath,
		"--strict-mcp-config",
		"--allowedTools", strings.Join(tools, ","),
	}
	if system != "" {
		args = append(args, "--append-system-prompt", system)
	}
	if resume != "" {
		args = append(args, "--resume", resume)
	}
	cmd := exec.CommandContext(ctx, r.ClaudeBin, args...)
	cmd.Dir = r.Cwd
	cmd.Env = cleanEnv(os.Environ())
	var errb bytes.Buffer
	cmd.Stderr = &errb
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return result{}, "", err
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return result{}, err.Error(), err
	}
	var res result
	var gotResult bool
	var tail []string // last non-JSON or result lines, for error messages
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 32<<20)
	for sc.Scan() {
		line := sc.Bytes()
		var ev streamEvent
		if json.Unmarshal(line, &ev) != nil {
			tail = append(tail, string(line))
			continue
		}
		switch ev.Type {
		case "assistant":
			for _, c := range ev.Message.Content {
				if c.Type == "tool_use" && onTool != nil {
					onTool(c.Name)
				}
			}
		case "result":
			res, gotResult = ev.result, true
		}
	}
	err = cmd.Wait()
	r.Log.Info("claude run", "resume", resume != "", "took", time.Since(start).Round(time.Second), "err", err)
	if err != nil {
		text := errb.String()
		if gotResult && res.Result != "" {
			text += "\n" + res.Result
		}
		return result{}, text + strings.Join(tail, "\n"), err
	}
	if !gotResult {
		return result{}, errb.String(), fmt.Errorf("claude ended without a result")
	}
	return res, errb.String(), nil
}

// contextBody is context.md as it is now (the file is the only record; the database
// copy follows it), or the database copy when there is no file.
func (r *Runner) contextBody(ctx context.Context) (string, error) {
	if b, err := os.ReadFile(filepath.Join(r.DataDir, "context.md")); err == nil {
		body := string(b)
		if cur, _ := r.Store.Context(ctx); cur != body {
			r.Store.SetContext(ctx, body)
		}
		return body, nil
	}
	return r.Store.Context(ctx)
}

// cleanEnv drops variables that mark this process as running inside another
// Claude Code session, so the child starts as a normal headless run.
func cleanEnv(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		k := kv[:strings.IndexByte(kv, '=')+1]
		if k == "CLAUDECODE=" || strings.HasPrefix(k, "CLAUDE_CODE_ENTRYPOINT") || strings.HasPrefix(k, "CLAUDE_CODE_SSE_PORT") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func (r *Runner) sessionToResume(ctx context.Context) string {
	id, _ := r.Store.Setting(ctx, "dashboard_session_id", "")
	if id == "" {
		return ""
	}
	started, _ := r.Store.Setting(ctx, "dashboard_session_started", "")
	runs, _ := r.Store.Setting(ctx, "dashboard_session_runs", "0")
	n, _ := strconv.Atoi(runs)
	t, err := time.Parse(time.RFC3339, started)
	if err != nil || time.Since(t) > maxSessionAge || n >= maxSessionRuns {
		return "" // start fresh; context and memory carry the facts
	}
	return id
}

func (r *Runner) rememberSession(id, resumed string) {
	if id == "" {
		return
	}
	ctx := context.Background()
	if id != resumed {
		r.Store.SetSetting(ctx, "dashboard_session_id", id)
		r.Store.SetSetting(ctx, "dashboard_session_started", time.Now().Format(time.RFC3339))
		r.Store.SetSetting(ctx, "dashboard_session_runs", "1")
		return
	}
	runs, _ := r.Store.Setting(ctx, "dashboard_session_runs", "0")
	n, _ := strconv.Atoi(runs)
	r.Store.SetSetting(ctx, "dashboard_session_runs", strconv.Itoa(n+1))
}

func (r *Runner) prompt(inboxID int64, note string) string {
	now := r.Store.Now()
	return fmt.Sprintf(`You are the planner inside the North Star dashboard (inbox item %d).
Today is %s (%s), local time %s.

The user wrote:
"""
%s
"""

Do this:
1. Call get_today, get_pipeline and get_goals to see the current plan, applications and weekly progress.
2. Decide which changes would help, following the planner context in your system prompt. When you add a task that a weekly target measures, set its metric_key and metric_amount so ticking it counts toward the week.
3. Call propose_changes exactly once with inbox_id=%d, a one- or two-sentence rationale that names the trade-off, and the actions (an empty list is fine if nothing should change).
If the note says how a practice question went, find its id with get_prep and include a rate_question action.
Do not use any other tools and do not claim anything was changed: the user reviews and applies your proposal.
Reply with one short sentence after calling propose_changes.`,
		inboxID, now.Format("2006-01-02"), now.Format("Monday"), now.Format("15:04"), note, inboxID)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
